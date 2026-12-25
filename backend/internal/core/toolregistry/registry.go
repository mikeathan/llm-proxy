// registry.go — LocalToolRegistry, all tool registration, and
// InitializeAgentStack (the top-level wiring function).  The init helper
// functions (initTerminalTools, initCommunicationTools, etc.) are extracted
// here to keep InitializeAgentStack as a short orchestration function.
package toolregistry

import (
	"context"
	"fmt"
	"net/url"
	"os"
	"strings"
	"time"

	"llm-proxy/internal/core"
	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/attention"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/core/tools/searchproviders"
	"llm-proxy/internal/platform/isolation"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	platformnet "llm-proxy/internal/platform/network"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/safe"
	"llm-proxy/internal/platform/sizewatch"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/platform/units"
	"llm-proxy/internal/shell"
	"llm-proxy/models"
)

// readConfigFunc loads a workspace config, potentially from a cache.
type readConfigFunc func(workspaceID string) (*models.WorkspaceConfig, error)

// workspaceConfigCache bounds ReadConfig results per workspace, invalidated by
// file mtime and bounded by size + TTL to prevent unbounded growth (PL-3).
const (
	workspaceConfigCacheMaxEntries = 100
	workspaceConfigCacheTTL        = 5 * time.Minute
)

// workspaceConfigEntry is the cached value: the config plus the mtime it was
// read at, so the validity predicate can detect out-of-band file edits.
type workspaceConfigEntry struct {
	config  *models.WorkspaceConfig
	modTime time.Time
}

// newCachedConfigReader builds a readConfigFunc that caches per-workspace
// config reads, invalidated by mtime and bounded by TTL + size (PL-3).
func newCachedConfigReader(persistence interface {
	ReadConfig(workspaceID string) (*models.WorkspaceConfig, error)
}, resolver storage.Resolver) readConfigFunc {
	mtimeValid := func(wsID string, e *workspaceConfigEntry) bool {
		info, err := os.Stat(resolver.Config(wsID))
		return err == nil && info.ModTime().Equal(e.modTime)
	}
	cache := core.NewTTLCache[string, *workspaceConfigEntry](workspaceConfigCacheMaxEntries, workspaceConfigCacheTTL, mtimeValid)
	return func(wsID string) (*models.WorkspaceConfig, error) {
		e, err := cache.Get(wsID, func() (*workspaceConfigEntry, error) {
			cfg, err := persistence.ReadConfig(wsID)
			if err != nil {
				return nil, err
			}
			// ReadConfig and this Stat resolve to the same path, so a stat
			// failure here is anomalous. Serve the freshly read config but
			// decline caching (ErrNoCache) so a broken stat can never occupy
			// a bounded cache slot with an entry that can never be a hit.
			info, serr := os.Stat(resolver.Config(wsID))
			if serr != nil {
				return &workspaceConfigEntry{config: cfg}, core.ErrNoCache
			}
			return &workspaceConfigEntry{config: cfg, modTime: info.ModTime()}, nil
		})
		if err != nil {
			return nil, err
		}
		return e.config, nil
	}
}

// getEffectiveConfig retrieves the active configuration for a tool, prioritizing workspace-level overrides merged with defaults.
func getEffectiveConfig[T any](
	ctx context.Context,
	readConfig readConfigFunc,
	defaults models.AgentGuardrailsConfig,
	getSpecific func(*models.AgentGuardrailsConfig) T,
) T {
	wsID := models.GetWorkspaceID(ctx)
	if wsID != "" {
		if wsCfg, err := readConfig(wsID); err == nil && wsCfg.Guardrails != nil {
			// Merge workspace overrides into a copy of system defaults
			merged := defaults
			merged.MergeWith(wsCfg.Guardrails)
			return getSpecific(&merged)
		}
	}
	return getSpecific(&defaults)
}

// wsGrants are the granted folders of the run's workspace (none without one).
func wsGrants(ctx context.Context, readConfig readConfigFunc) []models.FolderGrant {
	wsID := models.GetWorkspaceID(ctx)
	if wsID == "" || readConfig == nil {
		return nil
	}
	if cfg, err := readConfig(wsID); err == nil && cfg != nil {
		return cfg.Grants
	}
	return nil
}

// registerTool simplifies the addition of a local tool and its handler to the registry. The tool's manifest is the
// file named after its category, taken from the one table in models.
func registerTool[T any](r *LocalToolRegistry, toolName string, fn func(context.Context, T) (any, error)) {
	r.addTool(models.CategoryOf(toolName), toolName)
	r.handlers[toolName] = Handle(fn)
}

// LocalToolRegistry manages Go-based tools implemented in this repository.
type LocalToolRegistry struct {
	toolDefinitions []proxy.Tool
	handlers        map[string]ToolHandler
	// scoped holds tools that are listed and callable only while their
	// predicate accepts the run context (see registerScopedTool).
	scoped map[string]func(context.Context) bool
	// fixes says how to turn a scoped tool on; the capabilities tool shows it while the tool is hidden.
	fixes         map[string]string
	Terminal      *tools.TerminalTools
	Communication *tools.CommunicationTools
	// Attention, when set, is the gate notify_user's message passes (the attention policy). Nil sends it at once, as always.
	Attention  AttentionGate
	Search     *tools.InternetTools
	FileSystem *tools.FileSystemTools
	Network    *tools.NetworkTools
	Memory     *tools.MemoryToolProvider
	Journal    *tools.AutomationJournalTools
	Reminders  *tools.ReminderTools
	Sessions   *tools.SessionSearchTools
	// Areas builds the capability panel for the chat's workspace, as the tools this chat is shown allow it; the capabilities tool answers
	// from it by area (ADR-0107). Nil when the app has not wired it: the tool then lists every tool, as before.
	Areas func(ctx context.Context) (capabilities.Panel, error)
	// ScanProfiles lists the network scan profiles with whether each is on; the capabilities tool shows them. Nil when scanning is not wired.
	ScanProfiles func() []capabilities.Profile
	// ValidTrigger is the scheduler's own check of a schedule; draft_setup uses it so a draft carries only a trigger Save will accept.
	// Nil makes draft_setup refuse every call.
	ValidTrigger func(models.TriggerConfig) error
	// DraftOffers is what an unattended run of the chat's workspace is offered, for the draft check: the registry's own offers under an
	// unattended context with the workspace's guardrails applied. Nil uses the registry's offers alone.
	DraftOffers func(ctx context.Context) []capabilities.Offer
	// DraftRefused counts a refused draft_setup request (the tool's name and the kind of refusal, never the request's words) so the owner
	// can see what keeps being asked for that cannot be set up. Nil records nothing.
	DraftRefused func(ctx context.Context, tool, kind string)
	// GrantedFolders lists the folders the owner granted the workspace in the context, for the capabilities tool. Nil when not wired. It is
	// read only when the model asks, so the list costs nothing in a chat that never does.
	GrantedFolders func(ctx context.Context) []models.FolderGrant
	// HiddenFix says how to turn on a tool the chat is not shown for a reason the registry does not know (a guardrail), for
	// the capabilities tool; "" when there is nothing the owner can switch. Nil says nothing beyond the default.
	HiddenFix func(ctx context.Context, name string) string
}

func NewLocalToolRegistry(
	terminal *tools.TerminalTools,
	comm *tools.CommunicationTools,
	searchTools *tools.InternetTools,
	fsTools *tools.FileSystemTools,
	network *tools.NetworkTools,
	memoryTools *tools.MemoryToolProvider,
) *LocalToolRegistry {
	r := &LocalToolRegistry{
		handlers:      make(map[string]ToolHandler),
		Terminal:      terminal,
		Communication: comm,
		Search:        searchTools,
		FileSystem:    fsTools,
		Network:       network,
		Memory:        memoryTools,
	}
	r.registerAll()
	return r
}

// AttentionGate is the attention policy as notify_user sees it: it delivers the notice now or holds it for the digest.
type AttentionGate interface {
	Submit(ctx context.Context, n attention.Notice) (attention.Outcome, error)
}

// ToolHandler is a function that executes a local tool.
type ToolHandler func(ctx context.Context, rawArgs string) (any, error)

// AgentStackDeps bundles the services InitializeAgentStack is wired from at
// bootstrap. Grouping keeps the stack constructor at ≤3 parameters (repo rule:
// 0–3 ideal, 4 ceiling, anything beyond 4 must be a struct) — the predecessor
// took 8 positional arguments that were order-sensitive at the call site.
type AgentStackDeps struct {
	Persistence  *persistence.WorkspaceManager
	Logger       logging.Logger
	ShellManager shell.ShellProvider
	Observer     tools.StreamObserver
	EgressProxy  *url.URL
	EgressEnv    func() []string
	// EgressAllows is the operator's host policy, the one the egress proxy enforces; nil when the proxy is off. A
	// connector that opens its own socket (email) asks it before dialling.
	EgressAllows func(host string) bool
	// OwnPort is the port the service listens on: refused to the agent's network tools on this computer's addresses, and to its shells on any.
	OwnPort *platformnet.OwnPort
}

// configSecretsReader is the live config + secret read surface the tool
// initializers need — narrow on purpose (interface segregation) rather than
// dragging the whole application context in.
type configSecretsReader interface {
	Secrets() models.SecretsStore
	GetRegistry() models.RegistryData
}

// AgentStackContext is the application-context surface InitializeAgentStack
// wires the stack from. It is declared here, in the consuming package, so
// *app.AppContext satisfies it implicitly without assistant importing app.
type AgentStackContext interface {
	configSecretsReader
	Resolver() storage.Resolver
	GetGuardrails() models.AgentGuardrailsConfig
	MemoryStore() *memory.Store
	SessionRetention() time.Duration // how long a session fact lives (settings memory.retention_days, read live)
	HostSettings() models.HostSettings
	SetSandboxProvider(isolation.Provider)
	// LockedDown reports whether lock down is on: the guardrails then refuse the terminal, the network and MCP tools.
	LockedDown() bool
}

// stackCtx is the shared wiring for the tool-provider constructors, built once
// in InitializeAgentStack so each init* helper takes exactly one argument.
type stackCtx struct {
	deps          AgentStackDeps
	resolver      storage.Resolver
	readConfig    readConfigFunc
	defaults      models.AgentGuardrailsConfig
	hostNetworkOn func() bool
	sandbox       isolation.Provider
	storageOver   func(workspaceID, workspaceRoot string) bool
}

func initTerminalTools(s stackCtx) *tools.TerminalTools {
	return tools.NewTerminalTools(tools.TerminalToolsDeps{
		ConfigProvider: func(ctx context.Context) models.TerminalGuardrailsConfig {
			return getEffectiveConfig(ctx, s.readConfig, s.defaults, func(c *models.AgentGuardrailsConfig) models.TerminalGuardrailsConfig {
				return c.WithRoots("", wsGrants(ctx, s.readConfig)).Terminal
			})
		},
		PathResolver: func(workspaceID string) string {
			if workspaceID == "" || s.deps.Persistence == nil {
				return ""
			}
			return s.resolver.WorkspaceDir(workspaceID)
		},
		ShellPool:   s.deps.ShellManager,
		Observer:    s.deps.Observer,
		NetworkOn:   s.hostNetworkOn,
		EgressEnv:   s.deps.EgressEnv,
		Sandbox:     s.sandbox,
		StorageOver: s.storageOver,
	})
}

// initCommunicationTools builds the shared connector set and keeps its source, so the app can Reload it when the
// connector config or secrets change (wired in app bootstrap). Webhook re-registration is a startup step only.
func initCommunicationTools(appCtx configSecretsReader, network *tools.NetworkTools) *tools.CommunicationTools {
	comm := tools.NewCommunicationTools()
	comm.SetSource(func() []tools.NamedConnector { return buildConnectors(appCtx, network) })
	for name, cfg := range appCtx.GetRegistry().Communication.Connectors {
		if conn, ok := comm.GetByName(name); ok {
			scheduleWebhookReregistration(name, cfg, conn)
		}
	}
	return comm
}

// buildConnectors turns the current connector config and secrets into connector instances: enabled entries whose
// type is known and whose credentials resolve.
func buildConnectors(appCtx configSecretsReader, network *tools.NetworkTools) []tools.NamedConnector {
	var out []tools.NamedConnector
	keep := map[string]bool{}
	for name, cfg := range appCtx.GetRegistry().Communication.Connectors {
		if !cfg.Enabled {
			continue
		}
		if conn, ok := buildConnector(name, cfg, appCtx.Secrets(), network); ok {
			out = append(out, tools.NamedConnector{Name: name, Type: cfg.Type, Conn: conn})
			keep[tools.ConnectorSecretOwner(name)] = true
		}
	}
	// A factory registers the password it holds with the exact-value scrubber; forget the ones whose connector is gone.
	tools.PruneExactSecrets(tools.ConnectorSecretPrefix, keep)
	return out
}

// buildConnector resolves and instantiates the registered factory for a
// connector config entry. ok=false means the type is unknown or its required
// credentials are missing, and the connector is skipped.
func buildConnector(name string, cfg models.ConnectorConfig, secrets models.SecretsStore, network *tools.NetworkTools) (tools.Connector, bool) {
	factory, ok := tools.GetConnectorFactory(cfg.Type)
	if !ok {
		logging.Warn("unknown communication connector type", "name", name, "type", cfg.Type)
		return nil, false
	}
	return factory(name, cfg, secrets, network)
}

// scheduleWebhookReregistration best-effort re-applies a connector's stored
// webhook URL on startup. Connectors that don't implement tools.WebhookAware are
// skipped. Failures are logged but never block startup.
func scheduleWebhookReregistration(name string, cfg models.ConnectorConfig, conn tools.Connector) {
	if cfg.WebhookURL == "" {
		return
	}
	wa, ok := conn.(tools.WebhookAware)
	if !ok {
		return
	}
	register := wa.RegisterWebhook
	if restorer, ok := conn.(tools.WebhookRestorer); ok {
		register = restorer.RestoreWebhook // keep what the platform queued while the app was down
	}
	safe.Go("webhook re-registration", func() {
		regCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		if err := register(regCtx, cfg.WebhookURL, cfg.Settings[models.ConnectorSettingWebhookToken]); err != nil {
			logging.Warn("failed to re-register webhook on startup", "connector", name, "error", err)
		} else {
			logging.Info("re-registered webhook on startup", "connector", name, "url", cfg.WebhookURL)
		}
	})
}

// shellPorts is where an agent's shell with its network on may connect: anywhere but the service's own port, or the egress proxy alone when the operator
// asked for that. The second holds even when the proxy did not start: its shells then reach nothing, not everything.
func shellPorts(cfg models.HostSandboxingConfig, own int) isolation.PortLimit {
	if port := cfg.EgressOnlyPort(); port > 0 {
		return isolation.PortLimit{Only: port}
	}
	return isolation.PortLimit{Except: own}
}

func initNetworkTools(s stackCtx) *tools.NetworkTools {
	netTools := tools.NewNetworkTools(func(ctx context.Context) models.NetworkGuardrailsConfig {
		cfg := getEffectiveConfig(ctx, s.readConfig, s.defaults, func(c *models.AgentGuardrailsConfig) models.NetworkGuardrailsConfig {
			return c.Network
		})
		// An explicitly stamped run scope (automation grant) overrides the
		// workspace L1 flags for this run's tool calls. The scope→config
		// mapping is centralized in models.WithRunScope (same source the
		// guardrail engine uses), so the runtime tools and the validator can
		// never disagree about what a scope means. Absent scope (chat) keeps
		// the merged workspace policy untouched.
		if scope, ok := models.RunNetworkScopeFrom(ctx); ok {
			if scoped, changed := cfg.WithRunScope(scope); changed {
				cfg = scoped
			}
		}
		return cfg
	}, s.deps.Logger)
	netTools.SetOwnPort(s.deps.OwnPort)
	if s.deps.EgressProxy != nil {
		netTools.SetProxy(s.deps.EgressProxy)
		netTools.SetEgressPolicy(s.deps.EgressAllows)
	}
	return netTools
}

// searchSelection is one live read of the internet-search configuration: the
// selected provider, its registered spec, the stored key, and the result cap.
// ok is false when no usable provider is configured (unknown/unregistered
// provider, or a key-requiring provider with no stored key).
type searchSelection struct {
	provider models.SearchProvider
	spec     tools.SearchProviderSpec
	key      string
	max      int
	ok       bool
}

// searchTarget reads the live registry config and secret once, so the tool
// resolver and the guardrail availability predicate can never drift. A provider
// is available iff its spec is registered and (it does not require a key OR the
// stored `search:<provider>` secret is non-empty). An unset provider falls back
// to the default. No I/O and no context — safe from the guardrail gate.
func searchTarget(registry func() models.RegistryData, secrets models.SecretsStore) searchSelection {
	cfg := models.DefaultSearchConfig()
	if registry != nil {
		cfg = registry().Search
	}
	provider := cfg.Provider
	if provider == "" {
		provider = models.DefaultSearchConfig().Provider
	}
	spec, registered := searchproviders.GetSearchProvider(provider)
	if !registered {
		return searchSelection{}
	}
	key := ""
	if spec.RequiresKey {
		if secrets == nil {
			return searchSelection{}
		}
		key = secrets.GetSecret(models.CategorySearch, string(provider))
		if key == "" {
			return searchSelection{}
		}
	}
	return searchSelection{provider: provider, spec: spec, key: key, max: cfg.MaxResults, ok: true}
}

// initSearchTools builds the internet_search tool with a lazy resolver plus the
// availability predicate the guardrail engine uses to schema-hide the tool when
// no provider is configured. Both read the same searchTarget, so the tool and
// the gate never disagree. The tool is nil-safe, so a residual call after the
// gate reaches it and returns ErrSearchNotConfigured.
func initSearchTools(appCtx configSecretsReader, network *tools.NetworkTools) (*tools.InternetTools, func() bool) {
	target := func() searchSelection {
		return searchTarget(appCtx.GetRegistry, appCtx.Secrets())
	}

	internet := tools.NewInternetTools(func(ctx context.Context) (tools.SearchProvider, error) {
		sel := target()
		if !sel.ok {
			return nil, tools.ErrSearchNotConfigured
		}
		provider, err := sel.spec.New(tools.SearchProviderConfig{
			APIKey:     sel.key,
			Client:     network.HTTPClient(),
			MaxResults: sel.max,
		})
		if err != nil {
			logging.Warn("internet search provider unavailable", "provider", string(sel.provider), "error", err)
			return nil, fmt.Errorf("internet search provider %q: %w", sel.provider, err)
		}
		return provider, nil
	})

	return internet, func() bool { return target().ok }
}

func initMemoryTools(store *memory.Store, retention func() time.Duration) *tools.MemoryToolProvider {
	if store == nil {
		return nil
	}
	return tools.NewMemoryToolProvider(store).WithSessionRetention(retention)
}

func initFileSystemTools(s stackCtx) *tools.FileSystemTools {
	return tools.NewFileSystemTools(func(ctx context.Context) models.FileSystemGuardrailsConfig {
		wsPath := ""
		if wsID := models.GetWorkspaceID(ctx); wsID != "" {
			wsPath = s.resolver.WorkspaceDir(wsID)
		}
		return getEffectiveConfig(ctx, s.readConfig, s.defaults, func(c *models.AgentGuardrailsConfig) models.FileSystemGuardrailsConfig {
			return c.WithRoots(wsPath, wsGrants(ctx, s.readConfig)).FileSystem
		})
	})
}
func InitializeAgentStack(
	appCtx AgentStackContext,
	dynamic DynamicTools,
	deps AgentStackDeps,
) (Provider, Engine, *guardrails.GuardrailEngine) {
	resolver := appCtx.Resolver()
	defaultGuardrails := appCtx.GetGuardrails()

	readConfig := newCachedConfigReader(deps.Persistence, resolver)
	// Host-level network state keys the shell pool (D8). Resolved live so a
	// sandboxing.network toggle splits/merges shells on the next command; an
	// automation run scope overrides it at the run level (Phase 0, executor
	// ResolveRunScope → ctx stamp → executeShell).
	hostNetworkOn := func() bool { return appCtx.HostSettings().Sandboxing.NetworkAllowed() }
	// OS confinement provider for agent children, built here at the single
	// composition root and shared by every spawn site (pooled shell +
	// executeLocal). The provider is snapshotted from the requested config at
	// boot — toggling sandboxing.filesystem applies on restart.
	sandboxProvider := isolation.New(isolation.Config{
		Filesystem:   appCtx.HostSettings().Sandboxing.FilesystemEnabled(),
		MaxStorageGB: appCtx.HostSettings().Sandboxing.MaxStorageGB,
		// Refused unless the operator wrote sandboxing.unix_sockets: the jail does not control a path-based Unix socket.
		AllowUnixSockets: appCtx.HostSettings().Sandboxing.UnixSocketsAllowed(),
		ShellPorts:       shellPorts(appCtx.HostSettings().Sandboxing, deps.OwnPort.Port()),
	})
	// Downgrade-never-bypass: make what is actually enforced visible at startup
	// and on the host-settings surface (SPEC-006 §II.7.4).
	appCtx.SetSandboxProvider(sandboxProvider)
	logging.Info("sandbox effective state", "state", sandboxProvider.Effective().String())
	// Workspace disk accounting (max_storage_gb, plan Phase 3): best-effort,
	// TTL-cached size checks that block shell spawns past the boundary. Honest
	// labeling: accounting, not a kernel-enforced quota (TOCTOU window exists).
	// max_storage_gb is read live so a settings edit applies on the next spawn.
	sizeCache := sizewatch.NewCache(0) // default 60s TTL
	storageOver := func(workspaceID, workspaceRoot string) bool {
		limitGB := appCtx.HostSettings().Sandboxing.MaxStorageGB
		if limitGB <= 0 || workspaceRoot == "" {
			return false
		}
		return sizeCache.Bytes(workspaceRoot, time.Now()) > units.GiB(limitGB)
	}
	stack := stackCtx{
		deps: deps, resolver: resolver, readConfig: readConfig, defaults: defaultGuardrails,
		hostNetworkOn: hostNetworkOn, sandbox: sandboxProvider, storageOver: storageOver,
	}
	terminal := initTerminalTools(stack)
	network := initNetworkTools(stack)
	searchTools, searchAvailable := initSearchTools(appCtx, network)
	grEngine := guardrails.NewGuardrailEngine(func() models.AgentGuardrailsConfig {
		return defaultGuardrails
	}, stack.resolver, guardrails.ConfigWriterOf(stack.deps.Persistence), func(workspaceID string) (*models.WorkspaceConfig, error) { return stack.readConfig(workspaceID) })
	// Host-level network hard gate (plan D1/R4): resolved live from host settings so
	// toggling sandboxing.network takes effect on the next validation/schema pass.
	// NetworkAllowed() treats an absent (legacy) key as allowed — only an explicit
	// false trips the gate.
	grEngine.SetHostNetworkAllowed(func() bool {
		return appCtx.HostSettings().Sandboxing.NetworkAllowed()
	})
	// internet_search is schema-hidden while no provider is configured (live
	// predicate over registry + secrets — takes effect on the next run without a
	// restart).
	grEngine.SetSearchAvailable(searchAvailable)
	grEngine.SetLockedDown(appCtx.LockedDown)
	// The tools a stack offers at run time (MCP servers) ask first unless the owner set their server to Allow (ADR-0069).
	grEngine.SetDynamicToolPolicy(dynamic.Policy)
	// The terminal does not reach the owner's saved services: their tools do (ADR-0104).
	if hosts, ok := dynamic.(ServiceHostLister); ok {
		grEngine.SetServiceHosts(hosts.ServiceHosts)
	}
	comm := initCommunicationTools(appCtx, network)
	fsTools := initFileSystemTools(stack)
	memTools := initMemoryTools(appCtx.MemoryStore(), appCtx.SessionRetention)

	localRegistry := NewLocalToolRegistry(terminal, comm, searchTools, fsTools, network, memTools)
	if deps.Persistence != nil {
		localRegistry.WithJournal(deps.Persistence).WithSessions(deps.Persistence)
	}
	provider := NewMultiToolProvider(false, localRegistry, dynamic)
	dynamicEngine := NewEngine(dynamic, deps.Logger)
	engine := NewCompositeEngine(localRegistry, dynamicEngine)

	return provider, engine, grEngine
}

// ListTools satisfies the Provider interface.
func (r *LocalToolRegistry) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	if len(r.scoped) == 0 {
		return r.toolDefinitions, nil
	}
	visible := make([]proxy.Tool, 0, len(r.toolDefinitions))
	for _, t := range r.toolDefinitions {
		if available, scoped := r.scoped[t.Function.Name]; scoped && !available(ctx) {
			continue
		}
		visible = append(visible, t)
	}
	return visible, nil
}

// UseNativeTools indicates if tools should be passed via the API.
// Local models default to text-only to avoid confusing non-function-calling
// models with API-level tool definitions they cannot process.  Models that
// support native function calling can opt in via ModelConfig.ToolCallFormat.
// UseNativeTools returns false because local models default to XML text mode.
// API-level tool schemas confuse non-function-calling local servers; models
// that support native tools opt in via ModelConfig.ToolCallFormat = "native".
func (r *LocalToolRegistry) UseNativeTools() bool {
	return false
}

var ErrToolNotInternal = fmt.Errorf("tool not found in local registry")

// ExecuteTool satisfies the Engine interface for local tools.
func (r *LocalToolRegistry) ExecuteTool(ctx context.Context, call proxy.ToolCall) (any, error) {
	handler, ok := r.handlers[call.Function.Name]
	if !ok {
		return nil, ErrToolNotInternal
	}
	return handler(ctx, call.Function.Arguments)
}

func (r *LocalToolRegistry) addTool(toolKey string, toolName string) {
	params, desc, err := tools.LoadManifestAsTool(toolKey, toolName)
	if err != nil {
		logging.Warn("failed to load tool manifest", "key", toolKey, "error", err)
		return
	}
	r.addDefinition(toolName, desc, params)
}

// addDefinition lists a tool in the schema.
func (r *LocalToolRegistry) addDefinition(toolName, desc string, params map[string]any) {
	r.toolDefinitions = append(r.toolDefinitions, proxy.Tool{
		Type: "function",
		Function: proxy.FunctionSchema{
			Name:        toolName,
			Description: desc,
			Parameters:  params,
		},
	})
}

// hideWhenUnavailable drops a tool from ListTools while available(ctx) is false.
func (r *LocalToolRegistry) hideWhenUnavailable(toolName string, available func(context.Context) bool, fix string) {
	if r.scoped == nil {
		r.scoped = make(map[string]func(context.Context) bool)
		r.fixes = make(map[string]string)
	}
	r.scoped[toolName] = available
	r.fixes[toolName] = fix
}

// Offers lists every tool the registry holds, hidden ones included, with whether each is on for this run and how to turn it on.
func (r *LocalToolRegistry) Offers(ctx context.Context) []capabilities.Offer {
	offers := make([]capabilities.Offer, 0, len(r.toolDefinitions))
	for _, t := range r.toolDefinitions {
		o := capabilities.Offer{Name: t.Function.Name, Description: t.Function.Description, Available: true}
		if available, scoped := r.scoped[o.Name]; scoped && !available(ctx) {
			o.Available, o.Fix = false, r.fixes[o.Name]
		}
		offers = append(offers, o)
	}
	return offers
}

// notShownFix is said for a tool this chat is not shown when no switch for it is known (an agent profile or a small window
// leaves it out).
const notShownFix = "Not available in this chat."

// outsideToolSummary describes a tool the chat is shown from outside the registry. Its own description may be an MCP
// server's text, so the program's own answer never repeats it; the model already reads it in the tool's schema.
const outsideToolSummary = "Offered to this chat from outside the built-in tools (an MCP server, a stack or a helper); its schema says what it does."

// shownOffers is Offers as this chat has them. When the run handed over the tools its model is shown, a tool the registry
// would offer but the chat does not show reads as not available with how to turn it on, and a tool the chat is shown from
// outside the registry (an MCP server, a stack, delegate) is listed as available, by name with a fixed summary. Without that
// list it is Offers.
func (r *LocalToolRegistry) shownOffers(ctx context.Context) []capabilities.Offer {
	offers := r.Offers(ctx)
	shown, ok := models.ShownToolsFrom(ctx)
	if !ok {
		return offers
	}
	known := make(map[string]bool, len(offers))
	for i := range offers {
		o := &offers[i]
		known[o.Name] = true
		if !o.Available || shown[o.Name] {
			continue
		}
		o.Available, o.Fix = false, notShownFix
		if r.HiddenFix != nil {
			if fix := r.HiddenFix(ctx, o.Name); fix != "" {
				o.Fix = fix
			}
		}
	}
	for name := range shown {
		if !known[name] {
			offers = append(offers, capabilities.Offer{Name: name, Description: outsideToolSummary, Available: true})
		}
	}
	return offers
}

func (r *LocalToolRegistry) registerAll() {
	r.registerTerminalTools()
	r.registerCommunicationTools()
	r.registerSearchTools()
	r.registerFileSystemTools()
	r.registerNetworkTools()
	r.registerMemoryTools()
	r.registerSystemTools()
}

func (r *LocalToolRegistry) registerTerminalTools() {
	registerTool(r, models.ToolTerminalExecute, func(ctx context.Context, args struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
	}) (any, error) {
		return r.Terminal.ExecuteCommand(ctx, args.Command, args.Cwd)
	})
}

func (r *LocalToolRegistry) registerCommunicationTools() {
	registerTool(r, models.ToolNotifyUser, func(ctx context.Context, args struct {
		Message   string `json:"message"`
		Connector string `json:"connector"` // optional — empty sends to all connectors
	}) (any, error) {
		if r.Communication == nil {
			return nil, fmt.Errorf("communication tools not configured")
		}
		// The policy gates what the assistant sends on its own (automation and follow-up runs). A turn with the owner in the chat is a direct
		// reply to them, so it is never held.
		if r.Attention != nil && models.IsUnattendedRun(ctx) {
			out, err := r.Attention.Submit(ctx, attention.Notice{Source: "agent", Urgency: attention.UrgencyNormal, Body: args.Message, Connector: args.Connector})
			if err != nil {
				return nil, err
			}
			if out == attention.Held {
				return prompts.NotifyHeldResult, nil
			}
			return "Notification sent successfully", nil
		}
		if err := r.Communication.NotifyAll(ctx, args.Message, args.Connector); err != nil {
			return nil, err
		}
		return "Notification sent successfully", nil
	})
}

func (r *LocalToolRegistry) registerSearchTools() {
	registerTool(r, models.ToolInternetSearch, func(ctx context.Context, args struct {
		Query     string `json:"query"`
		TimeRange string `json:"time_range"`
	}) (any, error) {
		timeRange, err := tools.ParseSearchTimeRange(args.TimeRange)
		if err != nil {
			return nil, err
		}
		// InternetTools is nil-safe (nil receiver or resolver ⇒
		// ErrSearchNotConfigured), so no nil check is needed here.
		return r.Search.Search(ctx, args.Query, timeRange)
	})
}

func (r *LocalToolRegistry) registerFileSystemTools() {
	registerTool(r, models.ToolDirectoryList, func(ctx context.Context, args struct {
		Path string `json:"path"`
	}) (any, error) {
		return r.FileSystem.ListDirectory(ctx, args.Path)
	})

	registerTool(r, models.ToolFileRead, func(ctx context.Context, args struct {
		Path   string         `json:"path"`
		Offset *tools.FlexInt `json:"offset"`
		Limit  *tools.FlexInt `json:"limit"`
	}) (any, error) {
		return r.FileSystem.ReadFileRange(ctx, args.Path, args.Offset.IntPtr(), args.Limit.IntPtr())
	})

	registerTool(r, models.ToolFileWrite, func(ctx context.Context, args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}) (any, error) {
		content, repaired, err := tools.RepairEscapedMarkup(args.Path, args.Content)
		if err != nil {
			return "", err
		}
		if err := r.FileSystem.WriteFile(ctx, args.Path, content); err != nil {
			return "", err
		}
		if repaired {
			return "File written successfully (its tags were written as HTML entities; they were turned into raw < and > characters. Write markup with raw < and > next time.)", nil
		}
		return "File written successfully", nil
	})

	registerTool(r, models.ToolFileAppend, func(ctx context.Context, args struct {
		Path    string `json:"path"`
		Content string `json:"content"`
	}) (any, error) {
		if err := r.FileSystem.AppendFile(ctx, args.Path, args.Content); err != nil {
			return "", err
		}
		return "Content appended successfully", nil
	})

	registerTool(r, models.ToolFileEditBlock, func(ctx context.Context, args struct {
		Path     string `json:"path"`
		OldBlock string `json:"old_block"`
		NewBlock string `json:"new_block"`
	}) (any, error) {
		return r.FileSystem.EditFileBlock(ctx, args.Path, args.OldBlock, args.NewBlock)
	})
}

func (r *LocalToolRegistry) registerNetworkTools() {
	registerTool(r, models.ToolNetworkFetch, func(ctx context.Context, args struct {
		URL string `json:"url"`
	}) (any, error) {
		if r.Network == nil {
			return nil, fmt.Errorf("network tools not configured")
		}
		return r.Network.FetchURL(ctx, args.URL)
	})

	registerTool(r, models.ToolNetworkInfo, func(ctx context.Context, args struct{}) (any, error) {
		if r.Network == nil {
			return nil, fmt.Errorf("network tools not configured")
		}
		return r.Network.GetNetworkInfo(ctx)
	})
}

// registerScopedTool registers a tool that exists only for runs whose context
// satisfies available: it is left out of ListTools (so out of the schema, the
// tool manual and argument validation) and its handler refuses other contexts.
func registerScopedTool[T any](r *LocalToolRegistry, toolName string, available func(context.Context) bool, fix string, fn func(context.Context, T) (any, error)) {
	r.hideWhenUnavailable(toolName, available, fix)
	registerTool(r, toolName, func(ctx context.Context, args T) (any, error) {
		if !available(ctx) {
			return nil, ErrToolNotInternal
		}
		return fn(ctx, args)
	})
}

// WithJournal enables the automation_journal tool, visible only to runs of
// automations that keep a journal (models.WithJournalRun). It is attached after
// construction so the constructor's signature does not grow.
func (r *LocalToolRegistry) WithJournal(store tools.JournalStore) *LocalToolRegistry {
	r.Journal = tools.NewAutomationJournalTools(store)
	registerScopedTool(r, models.ToolAutomationJournal, models.IsJournalRun, "Only runs of an automation that keeps a journal can write to it.", r.Journal.Write)
	return r
}

// WithSessions enables session_search over the conversation store. It is scoped to the operator's own chat, as memory_forget is: an
// unattended automation may be steered by content it read, and whoever writes to a connector chat is not the owner, so neither may read the
// owner's past conversations.
func (r *LocalToolRegistry) WithSessions(store tools.SessionReader) *LocalToolRegistry {
	r.Sessions = tools.NewSessionSearchTools(store)
	ownerChat := func(ctx context.Context) bool {
		return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == ""
	}
	registerScopedTool(r, models.ToolSessionSearch, ownerChat, "Past conversations are searched from the owner's own chat only.", r.Sessions.Search)
	return r
}

// WithReminders enables the reminder tools. Like WithJournal it is attached after
// construction so the constructor's signature does not grow; the app layer owns
// the reminder service and passes it in. They are scoped to attended runs: an
// unattended automation may be steered by content it read, and a reminder is a
// message to the owner that outlives the run. They are listed only while the
// Reminders module is on (on is read each time), so the model is never offered a tool that can only refuse.
func (r *LocalToolRegistry) WithReminders(svc tools.ReminderService, on func() bool) *LocalToolRegistry {
	r.Reminders = tools.NewReminderTools(svc)
	attended := func(ctx context.Context) bool { return !models.IsUnattendedRun(ctx) && on() }
	registerScopedTool(r, models.ToolScheduleReminder, attended, remindersFix, r.Reminders.Schedule)
	registerScopedTool(r, models.ToolListReminders, attended, remindersFix, r.Reminders.List)
	registerScopedTool(r, models.ToolCancelReminder, attended, remindersFix, r.Reminders.Cancel)
	return r
}

func (r *LocalToolRegistry) registerMemoryTools() {
	if r.Memory == nil {
		return
	}
	registerTool(r, models.ToolMemorySearch, r.Memory.Search)
	registerTool(r, models.ToolMemoryUpdate, r.Memory.Update)
	registerTool(r, models.ToolMemoryForget, r.Memory.Forget)
}

// remindersFix is shown for the reminder tools while they are hidden: they are offered in chat only, and only while Reminders is on.
const remindersFix = "Reminders are off, or this is an unattended run: they work in chat while Reminders is switched on."

// capabilityAreas is the grouped answer of the capabilities tool: the overview with no area, one area's lines for an id. It is not an answer
// (ok false) when areas are not wired, the panel cannot be built, or the owner asked for the flat list (area=tools); a name that is no area
// is an answer that says which areas there are. A connector reply is brief, as /can is: it leaves out where things are.
func (r *LocalToolRegistry) capabilityAreas(ctx context.Context, area string) (string, bool) {
	if r.Areas == nil || area == capabilities.AreaTools {
		return "", false
	}
	panel, err := r.Areas(ctx)
	if err != nil {
		return "", false
	}
	brief := models.OriginConnector(ctx) != ""
	if area == "" {
		return capabilities.RenderOverview(panel, brief), true
	}
	if text, found := capabilities.RenderArea(panel, area, brief); found {
		return text + r.areaExtras(ctx, area), true
	}
	return fmt.Sprintf("No area %q. The areas are: %s; or tools for every tool.", area, strings.Join(capabilities.AreaIDs(panel), ", ")), true
}

// areaExtras is what the panel's lines leave out and the model needs to act on: the granted folders (a full path in one is what the file tools
// take) with the files area, and the scan profiles (the name network_scan takes as its mode) with the network area. A connector chat gets no
// folders, as before.
func (r *LocalToolRegistry) areaExtras(ctx context.Context, area string) string {
	switch area {
	case "files":
		if r.GrantedFolders != nil {
			return capabilities.RenderFolders(r.GrantedFolders(ctx))
		}
	case "network":
		if r.ScanProfiles != nil {
			return capabilities.RenderProfiles(r.ScanProfiles())
		}
	}
	return ""
}

func (r *LocalToolRegistry) registerSystemTools() {
	registerTool(r, models.ToolCapabilities, func(ctx context.Context, args struct {
		Area string `json:"area"`
	}) (any, error) {
		if answer, ok := r.capabilityAreas(ctx, strings.ToLower(strings.TrimSpace(args.Area))); ok {
			return answer, nil
		}
		out := capabilities.Render(capabilities.Build(r.shownOffers(ctx)))
		if r.ScanProfiles != nil {
			out += capabilities.RenderProfiles(r.ScanProfiles())
		}
		if r.GrantedFolders != nil {
			out += capabilities.RenderFolders(r.GrantedFolders(ctx))
		}
		return out, nil
	})
	r.registerDraftSetup()
	registerTool(r, models.ToolSystemError, func(ctx context.Context, args struct {
		Error string `json:"error"`
	}) (any, error) {
		// This tool allows the system to send error feedback back to the agent
		// as a tool result when it makes a mistake in its tool-calling format.
		return fmt.Sprintf("SYSTEM ERROR: %s", args.Error), nil
	})

}
