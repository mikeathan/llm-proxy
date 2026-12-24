package llm

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"sync"
	"time"

	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/testing/utils"
	"llm-proxy/models"
)

const (
	defaultLlamaBinary = "llama-server"
	defaultPortStart   = models.DefaultModelPortStart
	defaultReapPeriod  = 10 * time.Second
	shutdownTimeout    = 10 * time.Second
	logBufferSize      = 10000
)

var (
	ErrUnknownModel = errors.New("unknown model")
	ErrModelExists  = errors.New("model already exists")
)

type activeModelInfo struct {
	Name     string
	Provider string
	Host     string
	Port     int
	Started  time.Time
	LastUsed time.Time
	Ready    bool
}

type ModelInstance struct {
	Name    string
	ModelID string
	Host    string
	Port    int
	Path    string
	Args    []string
	URL     string
	Headers http.Header
	// Local reports that the model is a local workload (a llama.cpp server,
	// possibly behind an OpenAI-style URL), which decides the client built for it.
	Local bool
	// SessionHeader names a header the provider wants on every chat request with a stable per-conversation id
	// (providers.ConversationSessionID); empty for most providers.
	SessionHeader string
}

type ActiveModelInfo struct {
	Name     string
	Provider string
	Host     string
	Port     int
	PID      int
	Started  time.Time
	LastUsed time.Time
	Ready    bool
}

type RuntimeManager interface {
	EnsureModel(ctx context.Context, name string) (ModelInstance, error)
	GetInstance(ctx context.Context, name string) (ModelInstance, error)
	RecordActivity(name string)
	ListModels() []models.ModelConfig
	AddModel(models.ModelConfig) error
	UpdateModel(models.ModelConfig) error
	RemoveModel(name string) error
	ActiveInfo() *ActiveModelInfo
	ActiveLogs() string
	LastTokensPerSecond() (float64, time.Time)
	// LastModelError returns the most recent local-model startup/runtime
	// failure message (e.g. a llama-server that crashed on launch), or "".
	LastModelError() string
	StopActive() error
	ClearLogs() error
	ModelHost() string
	SetModelHost(host string)
	ListProviderModels(ctx context.Context, provider, apiKeyName string) ([]models.ProviderModelInfo, error)
	TestProviderConnection(ctx context.Context, provider, apiKey, apiKeyName, baseURL string) error
	ProbeModelAvailability(ctx context.Context, cfg models.ModelConfig) error
	// EffectiveToolCallFormat resolves the model's tool_call_format, probing
	// the endpoint for native tool support when the format is unset and the
	// workload is local (cached per model). Explicit "native"/"xml" overrides
	// always win.
	EffectiveToolCallFormat(ctx context.Context, name string) string
	SelectModels() (string, string)
	SetSecrets(models.SecretsStore)
	Sync()
	// RefreshServingFingerprints marks OpenAI-style models whose listing entry
	// identifies a llama.cpp server as local workloads (best-effort, run once
	// at startup from the app lifecycle).
	RefreshServingFingerprints(ctx context.Context)
	Shutdown()
	Registrar() *providers.ProviderRegistrar
	ApplyModelOverrides(overrides map[string]models.ModelOverride)
	// ClassifyModel returns the workload class using the fully-hydrated
	// effective endpoint (per-credential base_url overrides + provider
	// defaults applied).
	ClassifyModel(models.ModelConfig) models.WorkloadClass
}

type LLMRuntimeManager struct {
	mu                sync.Mutex
	activeModel       *providers.RunningModel
	activeProvider    models.Provider
	activeCloudConfig *models.ModelConfig
	models            map[string]models.ModelConfig
	registrar         *providers.ProviderRegistrar
	serverEnv         map[string]string
	idleTimeout       time.Duration
	stopCh            chan struct{}
	registrySource    func() models.RegistryData

	// lastModelError records the most recent local-model startup/runtime failure
	// so it can be surfaced in status/logs even after the dead model is cleared
	// (e.g. a llama-server that crashed on launch due to bad args).
	lastModelError string

	// lastModelLogs retains the captured stdout/stderr of the most recently
	// stopped/crashed local model so /admin/api/logs can still show WHY it exited
	// after the live buffer is dropped with activeModel (cleared on ClearLogs).
	lastModelLogs string

	// startFailures counts, per local model, the launches in a row that died before the server was ready, with when the last
	// one did and the launch they were made with. Starts are spaced from the second failure on (startSpacingLocked) so a
	// model that cannot start is not launched at every request; a changed launch or a success clears it.
	startFailures map[string]*startFailure

	// servingCtxSynced marks local models whose serving-context metadata has
	// been reconciled against the running server once per server start
	// (ReconcileLocalServingContext). Cleared on Sync (registry may have
	// re-introduced stale metadata) and on model stop.
	servingCtxSynced map[string]bool

	// servingCtxSilentSince records when a local model's server first failed to answer the serving-context probe
	// since it was started, so GetInstance holds the model back as "starting" for at most ServingContextGrace.
	// Cleared with servingCtxSynced, and once the server answers.
	servingCtxSilentSince map[string]time.Time

	// overrides is the last settings.yml per-model tuning applied, kept so a
	// model whose workload class changes at runtime can have it re-applied.
	overrides map[string]models.ModelOverride

	// residency refuses local-model evictions that would stop a model an
	// admitted run or inbound caller is using (residency.go). nil = unguarded.
	residency ResidencyGuard

	// stopping is the exit channel of the last local server told to stop. A stop clears activeModel at once, so a
	// start must wait on this until the old server has let go of the port (awaitStopLocked).
	stopping <-chan struct{}

	// trial is a server started with arguments being measured (trial.go); any request for a local model stops it.
	trial *Trial
}

func NewManagerFromRegistry(reg models.RegistryData, sys models.SystemConfig, settings models.UserSettings, secrets models.SecretsStore, regSource func() models.RegistryData) *LLMRuntimeManager {
	logging.Info("Initializing LLM Runtime Manager from registry", "models", len(reg.Catalogue))

	registrar := providers.NewProviderRegistrar(providers.GetRegistry(), secrets, sys.Server.ModelHost)
	registrar.RegisterLocal(settings.Local.LlamaServerBinary, settings.Local.ModelDir, settings.Local.DefaultArgs)

	m := &LLMRuntimeManager{
		models:         make(map[string]models.ModelConfig),
		registrar:      registrar,
		serverEnv:      sys.Server.Environment,
		idleTimeout:    time.Duration(sys.Server.IdleTimeoutSecs) * time.Second,
		stopCh:         make(chan struct{}),
		registrySource: regSource,
	}

	// 1. Map Registry Catalogue to Runtime Models
	for _, entry := range reg.Catalogue {
		cfg := models.ModelConfig{
			Name:     entry.Name,
			Provider: entry.ProviderID,
			Filename: entry.ModelID, // Bridge: Filename is the identifier
			Path:     entry.Path,
			Port:     entry.Port,
			Args:     entry.Args,
			Prefill:  entry.Prefill,
			Metadata: entry.Metadata,
			ProviderConfig: &models.ProviderConfig{
				APIKeyName: entry.CredentialID,
			},
		}
		m.models[entry.Name] = normalizeModelConfig(registrar.ListConfigs()[models.ProviderLocal], cfg)
	}

	// 2. Sync first to compute defaults from model metadata (context length, etc.)
	m.Sync()

	// 3. Apply per-model agent tuning overrides from settings.yml — these take
	//    precedence over computed defaults so explicit user config wins.
	m.ApplyModelOverrides(settings.ModelOverrides)

	go m.reapIdleModels(defaultReapPeriod)

	return m
}

func (m *LLMRuntimeManager) Registrar() *providers.ProviderRegistrar {
	return m.registrar
}

func New(modelConfigs []models.ModelConfig, modelHost string, idleTimeout time.Duration) *LLMRuntimeManager {
	return NewWithReapInterval(modelConfigs, modelHost, idleTimeout, defaultReapPeriod)
}

func NewManagerFromConfig(cfg *models.Config) *LLMRuntimeManager {
	logging.Debug("Initializing LLM Runtime Manager from legacy config")
	modelsOut := make([]models.ModelConfig, 0, len(cfg.Models))
	for _, m := range cfg.Models {
		modelsOut = append(modelsOut, configModelFromConfig(cfg, m))
	}

	m := NewWithReapInterval(modelsOut, cfg.Server.ModelHost, time.Duration(cfg.Server.IdleTimeoutSecs)*time.Second, defaultReapPeriod)
	m.serverEnv = cfg.Server.Environment

	// Configure Registrar
	m.registrar.SetModelHost(cfg.Server.ModelHost)

	// Register Providers
	for id, p := range cfg.Providers {
		if id == "local" {
			m.registrar.RegisterLocal(p.LlamaServerBinary, p.ModelDir, p.DefaultArgs)
		} else {
			m.registrar.RegisterCloud(id, p)
		}
	}

	return m
}

func NewWithReapInterval(modelConfigs []models.ModelConfig, modelHost string, idleTimeout, reapInterval time.Duration) *LLMRuntimeManager {
	m := &LLMRuntimeManager{
		models:      make(map[string]models.ModelConfig),
		registrar:   providers.NewProviderRegistrar(providers.GetRegistry(), nil, modelHost),
		serverEnv:   make(map[string]string),
		idleTimeout: idleTimeout,
		stopCh:      make(chan struct{}),
	}

	for _, mc := range modelConfigs {
		normalized := normalizeModelConfig(models.ProviderItem{}, mc)
		m.models[normalized.Name] = normalized
	}

	go m.reapIdleModels(reapInterval)

	return m
}

func (m *LLMRuntimeManager) TestProviderConnection(ctx context.Context, providerName, apiKey, apiKeyName, baseURL string) error {
	cfg := models.ModelConfig{
		Provider: providerName,
		ProviderConfig: &models.ProviderConfig{
			APIKey:     apiKey,
			APIKeyName: apiKeyName,
			BaseURL:    baseURL,
		},
	}
	p, err := m.registrar.Build(cfg)
	if err != nil {
		return err
	}
	return p.TestConnection(ctx)
}

// ProbeModelAvailability verifies the configured model ID is actually callable
// on its cloud provider via a minimal chat probe (warn-only at registration
// time). Public catalogs list models the key is not entitled to, so this is the
// only way to catch a wrong/not-entitled model ID early instead of surfacing a
// confusing upstream error on the first request. Local models and providers
// without a probe path return nil.
func (m *LLMRuntimeManager) ProbeModelAvailability(ctx context.Context, cfg models.ModelConfig) error {
	if cfg.Provider == "" || cfg.Provider == "local" {
		return nil
	}
	p, err := m.registrar.Build(cfg)
	if err != nil {
		return fmt.Errorf("build provider: %w", err)
	}
	op, ok := p.(*providers.OpenAICompatibleProvider)
	if !ok {
		return nil
	}
	return op.ProbeChatModel(ctx, cfg.Filename)
}

// EffectiveToolCallFormat resolves the model's effective tool_call_format:
//
//   - Explicit "native"/"xml" configuration always wins (Constitution II.5 —
//     an explicit "xml" forces XML text mode even when the endpoint supports
//     native tools).
//   - Cloud workloads default to "native" (ApplyMetadataDefaults).
//   - Local workloads with an unset format get a one-time capability probe
//     against the serving endpoint (cached): "native" when the endpoint can
//     return native tool calls, "" (XML text mode) otherwise. This removes the
//     per-model tool_call_format patching that weak XML-format models used to
//     require — any modern OpenAI-compatible local server (llama.cpp --jinja,
//     Ollama, LM Studio, vLLM) is detected automatically.
//
// Probe failures are NOT cached: a transiently unreachable server falls back
// to XML for that call and is re-probed on the next resolution. A definitive
// probe result is persisted onto the stored model config, so every consumer
// (agent builder, system prompt assembly, history normalization) sees the
// same effective format.
func (m *LLMRuntimeManager) EffectiveToolCallFormat(ctx context.Context, name string) string {
	m.mu.Lock()
	cfg, ok := m.models[name]
	m.mu.Unlock()
	if !ok {
		return ""
	}
	if cfg.ToolCallFormat != "" {
		return cfg.ToolCallFormat
	}

	supported, err := m.probeNativeToolSupport(ctx, cfg)
	if err != nil {
		logging.Warn("native-tool support probe failed; using XML text mode for this turn",
			"model", name, "error", err.Error())
		return ""
	}

	if supported {
		cfg.ToolCallFormat = "native"
	}
	m.mu.Lock()
	m.models[name] = cfg
	m.mu.Unlock()
	if supported {
		logging.Info("model supports native tool calling; enabled automatically", "model", name)
		return "native"
	}
	logging.Info("model does not support native tool calling; using XML text mode", "model", name)
	return ""
}

// probeNativeToolSupport asks the serving endpoint whether the model can emit
// native tool calls. Non-OpenAI-compatible providers and non-local workloads
// report unsupported without a probe (cloud defaults already cover them).
func (m *LLMRuntimeManager) probeNativeToolSupport(ctx context.Context, cfg models.ModelConfig) (bool, error) {
	if cfg.WorkloadClass == "" {
		// Sync hasn't run (or the stored copy predates it) — classify via the
		// registrar's pure classifier so the local gate is still enforced.
		cfg.WorkloadClass = m.registrar.Classify(cfg)
	}
	if cfg.WorkloadClass != models.WorkloadLocal {
		return false, nil
	}
	p, err := m.registrar.Build(cfg)
	if err != nil {
		return false, fmt.Errorf("build provider: %w", err)
	}
	// Any provider that can probe its OWN running endpoint participates —
	// OpenAI-style registrations AND manager-launched local llama.cpp (which
	// serves the same OpenAI-compatible wire). Without the local probe,
	// provider-local models could never be auto-detected as native and always
	// fell back to XML text mode.
	prober, ok := p.(nativeToolsProber)
	if !ok {
		return false, nil
	}
	return prober.ProbeNativeTools(ctx, cfg.Filename)
}

func (m *LLMRuntimeManager) ListProviderModels(ctx context.Context, providerName, apiKeyName string) ([]models.ProviderModelInfo, error) {
	p, err := m.registrar.Build(models.ModelConfig{
		Provider: providerName,
		ProviderConfig: &models.ProviderConfig{
			APIKeyName: apiKeyName,
		},
	})
	if err != nil {
		return nil, err
	}
	return p.ListModels(ctx)
}

func (m *LLMRuntimeManager) EnsureModel(ctx context.Context, name string) (ModelInstance, error) {
	inst, err := m.GetInstance(ctx, name)
	if err != nil {
		return inst, err
	}

	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, ok := m.models[name]
	if !ok {
		return inst, nil
	}

	if cfg.Provider != "" && cfg.Provider != "local" {
		p, err := m.registrar.Build(cfg)
		if err == nil {
			m.activeProvider = p
			m.activeCloudConfig = &cfg
		}
	}

	return inst, nil
}

func (m *LLMRuntimeManager) SelectModels() (string, string) {
	return "", ""
}

func (m *LLMRuntimeManager) GetInstance(ctx context.Context, name string) (ModelInstance, error) {
	m.mu.Lock()
	defer m.mu.Unlock()

	cfg, ok := m.models[name]
	if !ok {
		return ModelInstance{}, ErrUnknownModel
	}

	if cfg.Provider == "" || cfg.Provider == "local" {
		m.supersedeTrialLocked()
		// A local slot serves one model at a time, so reaching a different one
		// means stopping the running server. Refuse when an admitted run or
		// inbound caller is still using it — the caller waits or retries
		// instead of silently killing live work.
		if err := m.checkLocalEvictionLocked(ctx, name); err != nil {
			return ModelInstance{}, err
		}
		if a := m.activeModel; a != nil && a.Cfg.Name == name {
			a.AskedAt = time.Now()
		}
		for {
			cfg = m.syncPortWithActiveLocked(cfg)
			if inst, ok := m.readyInstanceLocked(name, cfg); ok {
				inst.ModelID = cfg.Filename
				// Serving-context reconciliation for manager-launched local
				// models: the running server's reported window is the
				// authoritative budget input (SPEC-005). Runs off-lock once per
				// server start (self-gated inside), before this call returns —
				// callers build agents/requests after GetInstance, so derived
				// budgets are correct up front even when stored metadata is
				// stale.
				if cfg.Provider == "" || cfg.Provider == models.ProviderLocal {
					m.mu.Unlock()
					settled := m.ReconcileLocalServingContext(ctx, name)
					m.mu.Lock()
					if settled {
						delete(m.startFailures, name) // it is serving: the failures are over
					}
					if !settled {
						// The port is open but the server is still loading: report "starting" so the caller waits
						// and builds its budgets from the window the server will report, not stale metadata.
						return ModelInstance{}, models.ErrModelStarting
					}
					// The model may have stopped while we probed — re-check
					// before handing out the instance.
					if inst2, ok := m.readyInstanceLocked(name, cfg); ok {
						inst2.ModelID = cfg.Filename
						return inst2, nil
					}
					continue
				}
				return inst, nil
			}

			if m.activeModel != nil && m.activeModel.Cfg.Name == name {
				// If the process crashed on launch, surface the failure and
				// clear the dead model so the next request starts a fresh one
				// instead of looping on ErrModelStarting forever. Detection and
				// error recording live in clearCrashedModelLocked (shared with
				// the reaper).
				if err := m.clearCrashedModelLocked(name); err != nil {
					return ModelInstance{}, err
				}
				return ModelInstance{}, models.ErrModelStarting
			}

			// Before the slot is cleared: a refused launch must not stop the model that is serving.
			if err := m.startSpacingLocked(ctx, name); err != nil {
				return ModelInstance{}, err
			}

			activePort := m.activePortLocked()
			if retry, err := m.clearSlotLocked(ctx); err != nil {
				return ModelInstance{}, err
			} else if retry {
				continue
			}

			cfg.Port = m.defaultPortLocked(cfg, activePort)
			m.models[name] = cfg

			// Apply latest environment triggers (ROCm, UMA, etc.)
			startingCfg := m.enrichModelLocked(cfg)
			err := m.startModelLocked(ctx, startingCfg)
			if err != nil {
				return ModelInstance{}, err
			}
			m.lastModelError = "" // a launch is under way; a failure of it is recorded again when it dies, so a stale one is never shown
			return ModelInstance{}, models.ErrModelStarting
		}
	}

	provider, err := m.registrar.Build(cfg)
	if err != nil {
		return ModelInstance{}, err
	}
	if err := provider.EnsureReady(ctx); err != nil {
		return ModelInstance{}, err
	}

	url, headers, err := provider.GetEndpoint(ctx)
	if err != nil {
		return ModelInstance{}, err
	}

	inst := ModelInstance{
		Name:    name,
		ModelID: cfg.Filename,
		URL:     url,
		Headers: headers,
		Local:   cfg.WorkloadClass == models.WorkloadLocal,
	}
	if s, ok := provider.(interface{ SessionHeader() string }); ok {
		inst.SessionHeader = s.SessionHeader()
	}
	return inst, nil
}

func (m *LLMRuntimeManager) StopActive() error {
	m.mu.Lock()
	waiter := m.signalStopLocked()
	m.mu.Unlock()
	if waiter != nil {
		waiter()
	}
	return nil
}

func (m *LLMRuntimeManager) ClearLogs() error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeModel != nil && m.activeModel.Logs != nil {
		m.activeModel.Logs.Clear()
	}
	m.lastModelLogs = ""
	return nil
}

func (m *LLMRuntimeManager) ActiveInfo() *ActiveModelInfo {
	m.mu.Lock()
	defer m.mu.Unlock()

	if m.activeModel != nil {
		cfg := m.activeModel.Cfg
		pid := 0
		if cmd := m.activeModel.Cmd; cmd != nil && cmd.Process != nil {
			pid = cmd.Process.Pid
		}
		return &ActiveModelInfo{
			Name:     cfg.Name,
			Provider: cfg.Provider,
			Host:     m.registrar.ModelHost(),
			Port:     cfg.Port,
			PID:      pid,
			Started:  m.activeModel.Started,
			LastUsed: m.activeModel.LastUsed,
			Ready:    portReady(cfg.Port),
		}
	}

	if m.activeProvider != nil && m.activeCloudConfig != nil {
		return &ActiveModelInfo{
			Name:     m.activeCloudConfig.Name,
			Provider: m.activeCloudConfig.Provider,
			Ready:    true,
		}
	}

	return nil
}

func (m *LLMRuntimeManager) ModelHost() string {
	return m.registrar.ModelHost()
}

func (m *LLMRuntimeManager) SetSecrets(s models.SecretsStore) {
	m.registrar.SetSecrets(s)
}

func (m *LLMRuntimeManager) SetModelHost(host string) {
	m.registrar.SetModelHost(host)
}

func (m *LLMRuntimeManager) defaultPortLocked(cfg models.ModelConfig, activePort int) int {
	if cfg.Port != 0 {
		return cfg.Port
	}
	if activePort != 0 {
		return activePort
	}
	port := defaultPortStart
	for _, mc := range m.models {
		if mc.Port >= port {
			port = mc.Port + 1
		}
	}
	return port
}

func (m *LLMRuntimeManager) Shutdown() {
	close(m.stopCh)
	m.mu.Lock()
	trial := m.trial
	waiter := m.signalStopLocked()
	m.mu.Unlock()
	if waiter != nil {
		waiter()
	}
	if trial != nil {
		trial.Stop()
	}
}

func (m *LLMRuntimeManager) syncPortWithActiveLocked(cfg models.ModelConfig) models.ModelConfig {
	if m.activeModel != nil && cfg.Name == m.activeModel.Cfg.Name {
		cfg.Port = m.activeModel.Cfg.Port
	}
	return cfg
}

func (m *LLMRuntimeManager) readyInstanceLocked(name string, cfg models.ModelConfig) (ModelInstance, bool) {
	if m.activeModel != nil && m.activeModel.Cfg.Name == name && portReady(m.activeModel.Cfg.Port) {
		m.activeModel.LastUsed = time.Now()
		return ModelInstance{
			Name: name,
			Host: m.registrar.ModelHost(),
			Port: m.activeModel.Cfg.Port,
		}, true
	}
	return ModelInstance{}, false
}

// servingCtxReconcileTimeout bounds the metadata probe that refreshes a local
// model's serving context from its running server (metadata endpoints only).
const servingCtxReconcileTimeout = 5 * time.Second

// ServingContextGrace is how long GetInstance holds a manager-launched local model back (as models.ErrModelStarting)
// while its server answers no serving-context probe. llama-server opens its port while it is still reading the
// weights and answers 503 "Loading model" until it has; handing the model out then would build a run's budgets from
// the stale metadata for the whole run. A server that never answers is used as it is once the grace has passed. A
// variable, like models.ModelStartPollInterval, so tests can shorten it.
var ServingContextGrace = 2 * time.Minute

// servingContextProber is implemented by providers that can report the serving
// context window their running server actually serves (llama.cpp /slots, then
// /v1/models meta).
type servingContextProber interface {
	ServingContext(context.Context) int
}

// nativeToolsProber is implemented by providers that can probe their OWN
// running endpoint for native tool-call support (OpenAI-style registrations
// and manager-launched local llama.cpp).
type nativeToolsProber interface {
	ProbeNativeTools(context.Context, string) (bool, error)
}

// ReconcileLocalServingContext refreshes a manager-launched local model's
// serving-context metadata from its RUNNING server and re-derives the model's
// budgets from the corrected window.
//
// Why: the stored metadata is captured at model save/discovery time and can
// fall back to the GGUF training window (n_ctx_train) when the server was down
// — e.g. 262144 stored while the launch serves 16384 — which inflates
// max_tokens/reasoning budgets and disables reasoning-stuck detection. The
// running server's reported window is the authoritative input the local budget
// must key on (SPEC-005). Best-effort: no-op when the model is not local or
// the metadata already matches. Marked synced on a successful probe so it runs
// once per server start (flag cleared on Sync and model stop). Runs off-lock.
//
// It reports whether the model may be used now. False only while the server
// answers no window yet and ServingContextGrace has not passed since the first
// silent probe: GetInstance then reports the model as still starting.
func (m *LLMRuntimeManager) ReconcileLocalServingContext(ctx context.Context, name string) (settled bool) {
	m.mu.Lock()
	cfg, ok := m.models[name]
	synced := m.servingCtxSynced != nil && m.servingCtxSynced[name]
	m.mu.Unlock()
	if !ok || synced || (cfg.Provider != "" && cfg.Provider != models.ProviderLocal) {
		return true
	}

	p, err := m.registrar.Build(cfg)
	if err != nil {
		return true
	}
	prober, ok := p.(servingContextProber)
	if !ok {
		return true
	}

	probeCtx, cancel := context.WithTimeout(ctx, servingCtxReconcileTimeout)
	defer cancel()
	serving := prober.ServingContext(probeCtx)
	if serving <= 0 {
		return m.servingProbeGraceExpired(name) // server not answering yet — retried on the next GetInstance
	}

	m.mu.Lock()
	defer m.mu.Unlock()
	if m.servingCtxSynced == nil {
		m.servingCtxSynced = make(map[string]bool)
	}
	m.servingCtxSynced[name] = true
	delete(m.servingCtxSilentSince, name)

	cur, ok := m.models[name]
	if !ok {
		return true
	}
	if cur.Metadata != nil && cur.Metadata.Nctx == serving {
		return true // already in sync
	}
	if cur.Metadata == nil {
		cur.Metadata = &models.ModelMetadata{}
	}
	cur.Metadata.Nctx = serving
	cur.Metadata.ContextLength = serving
	cur.MaxTokens = 0
	cur.ContextBudget = 0
	cur.ReasoningBudget = 0
	if cur.WorkloadClass == "" {
		cur.WorkloadClass = models.WorkloadLocal
	}
	orchestrator.ApplyMetadataDefaults(&cur)
	m.models[name] = cur
	logging.Warn("reconciled local model serving context from running server (stale metadata corrected)",
		"model", name, "serving_ctx", serving, "max_tokens", cur.MaxTokens, "context_budget", cur.ContextBudget)
	return true
}

// servingProbeGraceExpired notes a silent probe and reports whether the model has been silent for longer than
// ServingContextGrace (so it should be used with the metadata it has). The first silent probe starts the clock.
func (m *LLMRuntimeManager) servingProbeGraceExpired(name string) bool {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.servingCtxSilentSince == nil {
		m.servingCtxSilentSince = make(map[string]time.Time)
	}
	since, ok := m.servingCtxSilentSince[name]
	if !ok {
		m.servingCtxSilentSince[name] = time.Now()
		return false
	}
	if time.Since(since) <= ServingContextGrace {
		return false
	}
	logging.Warn("local model server answered no serving-context probe within the grace; using its stored metadata",
		"model", name, "grace", ServingContextGrace)
	return true
}

func (m *LLMRuntimeManager) activePortLocked() int {
	if m.activeModel != nil {
		return m.activeModel.Cfg.Port
	}
	return 0
}

func (m *LLMRuntimeManager) ActiveModel() *providers.RunningModel {
	m.mu.Lock()
	defer m.mu.Unlock()
	return m.activeModel
}

func (m *LLMRuntimeManager) RecordActivity(name string) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.activeModel != nil && m.activeModel.Cfg.Name == name {
		m.activeModel.LastUsed = time.Now()
	}
}

func (m *LLMRuntimeManager) ListModels() []models.ModelConfig {
	m.mu.Lock()
	defer m.mu.Unlock()
	list := make([]models.ModelConfig, 0, len(m.models))
	for _, mc := range m.models {
		list = append(list, mc)
	}
	// One line for the list, at Debug: ListModels fires on every model-list poll, and a line per model buried the rest of the log
	// (ops review 2026-08-28, UI audit 2026-12-23).
	logging.Debug("ListModels returning", "models", len(list))
	return list
}

func (m *LLMRuntimeManager) AddModel(cfg models.ModelConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if _, ok := m.models[cfg.Name]; ok {
		return ErrModelExists
	}
	local := m.registrar.ListConfigs()[models.ProviderLocal]
	m.models[cfg.Name] = normalizeModelConfig(local, cfg)
	return nil
}

func (m *LLMRuntimeManager) UpdateModel(cfg models.ModelConfig) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	local := m.registrar.ListConfigs()[models.ProviderLocal]
	next := normalizeModelConfig(local, cfg)
	m.models[cfg.Name] = next
	// Restart only when the server would be launched differently; a save that changes nothing about the launch (the
	// System settings handler pushes the same environment to every model) keeps it running.
	if m.activeModel != nil && m.activeModel.Cfg.Name == cfg.Name && m.launchChangedLocked(next) {
		waiter := m.signalStopLocked()
		if waiter != nil {
			go waiter()
		}
	}
	return nil
}

func (m *LLMRuntimeManager) RemoveModel(name string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	delete(m.models, name)
	if m.activeModel != nil && m.activeModel.Cfg.Name == name {
		waiter := m.signalStopLocked()
		if waiter != nil {
			go waiter()
		}
	}
	return nil
}

// Sync refreshes the runtime state by updating provider configurations and re-normalizing all models.
func (m *LLMRuntimeManager) Sync() {
	m.mu.Lock()
	defer m.mu.Unlock()

	var cloudProviders map[string]models.ProviderRegistryEntry
	if m.registrySource != nil {
		cloudProviders = m.registrySource().Providers
	}

	// 1. Update cloud provider configurations in the registrar
	for id, p := range cloudProviders {
		item := models.ProviderItem{
			Type:    p.Type,
			BaseURL: p.BaseURL,
		}
		m.registrar.RegisterCloud(id, item)
	}

	// 2. Re-normalize all model configurations
	local := m.registrar.ListConfigs()[models.ProviderLocal]

	for name, cfg := range m.models {
		cfg = normalizeModelConfig(local, cfg)
		cfg.MaxTokens = 0
		cfg.ContextBudget = 0
		cfg.ReasoningBudget = 0
		// Resolve the hydrated workload class on a deep-copied cfg.  The
		// resolver accesses the registrar/secrets only and never re-enters
		// manager locks (S3).  The computed field is non-persistent.
		cfg.WorkloadClass = m.registrar.Classify(cfg)
		// A Sync may re-introduce a stale serving-context metadata snapshot
		// (registry entries are the source of truth here). Clear the
		// reconcile-once-per-start flag so the next GetInstance refreshes it
		// from the running server before budgets are consumed.
		if m.servingCtxSynced != nil {
			delete(m.servingCtxSynced, name)
		}
		delete(m.servingCtxSilentSince, name)
		orchestrator.ApplyMetadataDefaults(&cfg)
		logging.Info("Sync: model metadata applied", "model", name, "max_tokens", cfg.MaxTokens, "context_budget", cfg.ContextBudget, "reasoning_budget", cfg.ReasoningBudget, "provider", cfg.Provider, "workload", cfg.WorkloadClass)
		m.models[name] = cfg
	}

	logging.Info("LLM Runtime Manager synchronized", "providers", len(cloudProviders), "models", len(m.models))
}

// ApplyModelOverrides merges per-model agent tuning overrides from settings.yml
// into the runtime models. Called at startup and when settings change.
func (m *LLMRuntimeManager) ApplyModelOverrides(overrides map[string]models.ModelOverride) {
	m.mu.Lock()
	defer m.mu.Unlock()
	logging.Info("ApplyModelOverrides called", "override_count", len(overrides))
	m.overrides = overrides
	for name, override := range overrides {
		cfg, ok := m.models[name]
		if !ok {
			logging.Info("ApplyModelOverrides: model not found", "model", name)
			continue
		}
		// Local workloads never persist budget overrides — their max_tokens /
		// context_budget are n_ctx-derived (Phase 3).  Stale persisted values
		// must not be reapplied.  Use the registrar's workload classifier as the
		// single source of truth (provider label + GGUF artifact + hydrated
		// endpoint) rather than re-implementing a partial check here.
		m.applyOverride(&cfg, name, override)
		m.models[name] = cfg
	}
}

// applyOverride merges one model's settings.yml tuning override into cfg.
// Local workloads never persist budget overrides — their max_tokens /
// context_budget are n_ctx-derived (Phase 3); the registrar's classifier is the
// single source of truth for that. The caller holds m.mu.
func (m *LLMRuntimeManager) applyOverride(cfg *models.ModelConfig, name string, override models.ModelOverride) {
	localWorkload := m.registrar.Classify(*cfg) == models.WorkloadLocal
	applyBudgetOverride(cfg, name, override, localWorkload)
	applyBehaviourOverride(cfg, name, override)
}

// applyBudgetOverride merges the budget, timeout and credit-weight overrides;
// a local workload keeps its n_ctx-derived max_tokens / context_budget.
func applyBudgetOverride(cfg *models.ModelConfig, name string, override models.ModelOverride, localWorkload bool) {
	if !localWorkload && override.ContextBudget > 0 {
		cfg.ContextBudget = override.ContextBudget
	}
	if !localWorkload && override.MaxTokens > 0 {
		cfg.MaxTokens = override.MaxTokens
		logging.Info("ApplyModelOverrides: MaxTokens override applied", "model", name, "value", override.MaxTokens)
	}
	if override.ReasoningBudget > 0 {
		cfg.ReasoningBudget = override.ReasoningBudget
	}
	if override.SlotTimeout > 0 {
		cfg.SlotTimeout = override.SlotTimeout
	}
	if override.TimeoutMinutes > 0 {
		cfg.TimeoutMinutes = override.TimeoutMinutes
	}
	if override.ICUWeight > 0 {
		if cfg.ProviderConfig == nil {
			cfg.ProviderConfig = &models.ProviderConfig{}
		}
		cfg.ProviderConfig.InternalCreditWeight = override.ICUWeight
	}
}

// applyBehaviourOverride merges the agent-behaviour overrides (steps, tool-call
// format, sampling, prefill, reasoning toggle, loop strategy).
func applyBehaviourOverride(cfg *models.ModelConfig, name string, override models.ModelOverride) {
	if override.MaxSteps > 0 {
		cfg.MaxSteps = override.MaxSteps
	}
	if override.ToolCallFormat != "" {
		cfg.ToolCallFormat = override.ToolCallFormat
	}
	if override.Temperature > 0 {
		cfg.Temperature = override.Temperature
		logging.Info("ApplyModelOverrides: Temperature override applied", "model", name, "value", override.Temperature)
	}
	if override.Prefill != nil {
		cfg.Prefill = override.Prefill
	}
	if override.ReasoningEnabled != nil {
		cfg.ReasoningEnabled = override.ReasoningEnabled
	}
	if override.LoopStrategy != "" {
		cfg.LoopStrategy = override.LoopStrategy
	}
}

func (m *LLMRuntimeManager) ClassifyModel(cfg models.ModelConfig) models.WorkloadClass {
	return m.registrar.Classify(cfg)
}

func portReady(port int) bool {
	return utils.PortReady(port)
}
