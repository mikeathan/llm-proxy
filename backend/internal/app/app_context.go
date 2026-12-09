package app

import (
	"context"
	"fmt"
	"sync"
	"time"

	"llm-proxy/internal/core/dashboard"
	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/core/lockdown"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/platform/db"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/internal/platform/metrics"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/shell"
	"llm-proxy/models"
)

type AppContext struct {
	manager     llm.RuntimeManager
	orch        *orchestrator.Orchestrator
	dbProvider  db.Provider   // shared SQLite connection for ledger + memory
	memoryStore *memory.Store // agent memory, nil when disabled
	dataMgr     *storage.DataManager
	resolver    *storage.PathResolver
	rootDir     string
	gpuConfig   models.GPUConfig
	metrics     *metrics.MetricsService
	footprint   *metrics.FootprintReader // the service and model server's own CPU/memory/GPU; lives as long as the context (CPU % is a delta)
	terminal    shell.ShellProvider
	// sandboxProv is the OS-confinement provider selected at bootstrap; it
	// backs the Effective runtime projection on host-settings GETs. nil until
	// BuildAppServices wires it (SPEC-006 §II.7.4 downgrade reporting).
	sandboxProv   isolation.Provider
	configMu      sync.RWMutex
	cliEnableRuns bool

	// rootCtx is the application lifecycle context, injected by app.New so the
	// watcher restarted after factory reset stays tethered to a cancellable
	// root (Constitution II.2/II.14) instead of a leaked context.Background().
	rootCtx context.Context

	// activeWork reports whether any assistant run or automation is executing.
	// Registered at assembly time (buildHTTP); a nil checker is treated as
	// "no known active work" for shell-session-only guards.
	activeWork func() bool

	// resets are cleanups other subsystems registered to run after a successful factory reset (a cache they keep
	// outside the settings, registry and secrets the reset replaces).
	resets []resetCleanup

	// procLogMu guards procLoggers: one cached FileLogger per workspace so
	// process logs don't leak an fd + fsync goroutine per call (each
	// FileLogger runs a 1s syncLoop until closed).
	procLogMu   sync.Mutex
	procLoggers map[string]*logging.FileLogger

	// lockdown is the lock down switch, read on every tool call and before every automation starts.
	lockdown *lockdown.Manager
	// dashboard is the owner's dashboard layout, kept on the server so it follows the owner to every browser.
	dashboard *dashboard.Manager
}

func NewServer(mgr llm.RuntimeManager, dataMgr *storage.DataManager) *AppContext {
	logging.Info("Initializing AppContext server state")

	sys := dataMgr.System().Get()
	rootDir := dataMgr.RootDir()

	s := &AppContext{
		manager:     mgr,
		dataMgr:     dataMgr,
		resolver:    storage.NewPathResolver(rootDir, dataMgr.WorkspacesDir(), dataMgr.MetadataDir()),
		rootDir:     rootDir,
		gpuConfig:   sys.Metrics.GPU,
		procLoggers: make(map[string]*logging.FileLogger),
	}
	s.lockdown = lockdown.New(persistence.NewLockdownStore(rootDir), nil, time.Now)
	if err := s.lockdown.Load(); err != nil {
		logging.Error("lock down", "error", err.Error())
	}
	// A factory reset starts from nothing, lock down included.
	s.AfterFactoryReset("The lock down switch", func() error { _, err := s.lockdown.Release(); return err })

	s.dashboard = dashboard.New(persistence.NewDashboardStore(rootDir))
	s.AfterFactoryReset("The dashboard layout", s.dashboard.Reset)

	s.initOrchestrator()

	// Link manager to secrets
	if m, ok := mgr.(*llm.LLMRuntimeManager); ok {
		m.SetSecrets(dataMgr.Secrets())
	}

	logging.Debug("State initialized",
		"root", rootDir,
		"workspaces", s.resolver.WorkspacesRoot())

	s.refreshMetricsService()
	s.footprint = metrics.NewSystemFootprintReader()

	s.registerSubscribers()

	return s
}

func (s *AppContext) registerSubscribers() {
	// 1. Settings Changes -> Sync LLM Runtime & Local Paths
	s.dataMgr.Settings().OnChange(func(u models.UserSettings) {
		logging.Info("Settings change detected, syncing LLM runtime", "modelDir", u.Local.ModelDir)
		if reg := s.manager.Registrar(); reg != nil {
			reg.RegisterLocal(u.Local.LlamaServerBinary, u.Local.ModelDir, u.Local.DefaultArgs)
		}
		s.manager.Sync()
		logging.Info("Settings change: Sync completed, applying model overrides", "override_count", len(u.ModelOverrides))
		s.manager.ApplyModelOverrides(u.ModelOverrides)
		logging.Info("Settings change: model overrides applied")
	})

	// 2. System Config Changes -> Sync Infrastructure & Environment
	s.dataMgr.System().OnChange(func(sys models.SystemConfig) {
		logging.Info("System config change detected, syncing infrastructure")
		s.SetGPUConfig(sys.Metrics.GPU)
		s.manager.SetModelHost(sys.Server.ModelHost)

		// Push environment updates to active models
		for _, m := range s.manager.ListModels() {
			m.Environment = sys.Server.Environment
			_ = s.manager.UpdateModel(m)
		}
	})

	// 3. Registry Changes -> Sync LLM Runtime (Providers, Catalogue)
	s.dataMgr.Registry().OnChange(func(reg models.RegistryData) {
		logging.Info("Registry change detected, syncing LLM runtime")
		s.manager.Sync()
		s.manager.ApplyModelOverrides(s.GetSettings().ModelOverrides)
	})

	// 4. Secrets Changes -> Sync LLM Runtime (credentials updated)
	s.dataMgr.EncryptedSecretStore().OnChange(func(data models.EncryptedSecretData) {
		logging.Info("Secrets change detected, syncing LLM runtime")
		s.manager.Sync()
		s.manager.ApplyModelOverrides(s.GetSettings().ModelOverrides)
	})
}

func (a *AppContext) SelectModels() (string, string) {
	reg := a.dataMgr.Registry().Get()
	p := reg.PrimaryModel
	f := reg.FallbackModel

	// If no primary is set, fall back to the fallback model only — never an
	// arbitrary catalogue entry. Callers already error on an empty primary.
	if p == "" {
		p = f
	}

	return p, f
}

func (s *AppContext) Runtime() llm.RuntimeManager {
	return s.manager
}

func (s *AppContext) Orchestrator() *orchestrator.Orchestrator {
	return s.orch
}

func (s *AppContext) Manager() llm.RuntimeManager {
	return s.manager
}

// SessionRetention is how long a session fact lives, from the live memory.retention_days setting.
func (s *AppContext) SessionRetention() time.Duration {
	return s.GetSettings().Memory.SessionRetention()
}

func (s *AppContext) GetSettings() models.UserSettings {
	return s.dataMgr.Settings().Get()
}

func (s *AppContext) UpdateSettings(fn func(*models.UserSettings)) error {
	return s.dataMgr.Settings().Update(func(set *models.UserSettings) error {
		fn(set)
		return nil
	})
}

func (s *AppContext) Secrets() models.SecretsStore {
	return s.dataMgr.Secrets()
}

func (s *AppContext) RootDir() string {
	return s.resolver.RootDir()
}

func (s *AppContext) Resolver() storage.Resolver {
	return s.resolver
}

func (s *AppContext) WorkspacesDir() string {
	return s.resolver.WorkspacesRoot()
}

func (s *AppContext) MetadataDir() string {
	return s.resolver.MetadataRoot()
}

func (s *AppContext) SetModelDir(dir string) {
	_ = s.UpdateSettings(func(set *models.UserSettings) {
		set.Local.ModelDir = dir
	})
}

func (s *AppContext) SetWorkspacesDir(dir string) {
	s.resolver = storage.NewPathResolver(s.resolver.RootDir(), dir, s.dataMgr.MetadataDir())
}

func (s *AppContext) SetRootContext(ctx context.Context) {
	s.rootCtx = ctx
}

// HealthCheck reports whether the service can do its work: the shared database answers a ping. A service started
// without the database (it failed to open) has nothing to check here and reports healthy, as it runs that way.
func (s *AppContext) HealthCheck(ctx context.Context) error {
	if s.dbProvider == nil || s.dbProvider.DB() == nil {
		return nil
	}
	if err := s.dbProvider.DB().PingContext(ctx); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	return nil
}

// RootContext is the application lifecycle context set by app.New, or context.Background before it is set. Work that
// outlives a request (a connector's turn) derives from it, so shutdown ends it.
func (s *AppContext) RootContext() context.Context {
	if s.rootCtx == nil {
		return context.Background()
	}
	return s.rootCtx
}

func (s *AppContext) SetActiveWorkChecker(fn func() bool) {
	s.activeWork = fn
}

// hasActiveRuns reports whether any assistant or automation run is executing.
// Used by factory-reset: the reset wipes the registry under a live agent, so it
// must not proceed while a run is active. Shell sessions are intentionally NOT
// part of this check — factory-reset leaves workspaces/meta/shell state intact.
func (s *AppContext) hasActiveRuns() bool {
	return s.activeWork != nil && s.activeWork()
}

// hasActiveWork reports whether clear-runtime-data would clobber live state:
// any registered assistant/automation run, or any live persistent shell session.
func (s *AppContext) hasActiveWork() bool {
	if s.hasActiveRuns() {
		return true
	}
	if s.terminal != nil && len(s.terminal.ListSessions()) > 0 {
		return true
	}
	return false
}

// resetCleanup is one subsystem's cleanup after a factory reset.
type resetCleanup struct {
	what string
	run  func() error
}

// AfterFactoryReset registers a cleanup to run once a factory reset has succeeded, for data a subsystem keeps beside the
// settings that the reset does not replace. A failing cleanup is reported with the reset result and never undoes it.
func (s *AppContext) AfterFactoryReset(what string, run func() error) {
	s.resets = append(s.resets, resetCleanup{what: what, run: run})
}

// LockedDown reports whether lock down is on; the guardrails and the automation pre-flight read it.
func (s *AppContext) LockedDown() bool { return s.lockdown != nil && s.lockdown.On() }

// Lockdown is the lock down switch, for its handlers.
func (s *AppContext) Lockdown() *lockdown.Manager { return s.lockdown }

// Dashboard is the dashboard layout, for its handlers.
func (s *AppContext) Dashboard() *dashboard.Manager { return s.dashboard }
