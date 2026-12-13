package guardrails

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"llm-proxy/internal/core"
	"llm-proxy/internal/core/lockdown"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// ErrNetworkDisabled is the security-boundary denial raised when agent network
// is OFF for the current context: the host switch is explicitly OFF, or the
// run's resolved scope (automation grant) is none (plan D1/R4). Consumers must
// treat it as synchronous and non-approvable (never the approval flow) and
// overrides must never re-enable past it. Classified via errors.Is in the agent
// loop (isGuardrailSecurityBoundary).
var ErrNetworkDisabled = errors.New("agent network is denied by security policy")

// ErrAsksFirst is the refusal of a call to a tool a stack offers at run time (an MCP server's) whose server is set to ask: the call may be approved
// once, in the approval flow, and never passes on its own. Its words must not contain the ones the agent reads as a hard boundary.
var ErrAsksFirst = errors.New("this tool's server asks for your approval before each call")

// hostNetworkGatedTools are the agent tools whose execution requires agent
// egress. When the host network switch is off they are hidden from the schema
// (DisabledToolNames) and hard-denied (ValidateToolCall) regardless of workspace
// overrides or persisted approvals. notify_user (connector sends) and
// internet_search are agent egress and are included; inbound webhook receipt is
// server-side and unaffected.
var hostNetworkGatedTools = models.HostNetworkGatedTools()

// hostNetworkGatedSet mirrors hostNetworkGatedTools for O(1) lookup.
var hostNetworkGatedSet = func() map[string]bool {
	set := make(map[string]bool, len(hostNetworkGatedTools))
	for _, n := range hostNetworkGatedTools {
		set[n] = true
	}
	return set
}()

// GuardrailEngine evaluates tool calls against configured boundaries.
type GuardrailEngine struct {
	configProvider func() models.AgentGuardrailsConfig
	resolver       storage.Resolver
	persistence    ConfigWriter
	readConfig     func(workspaceID string) (*models.WorkspaceConfig, error) // cached reader (O3)
	regexCache     sync.Map

	// overrideCache stores in-memory guardrail approvals per (workspaceID, toolName)
	// so that "Allow & Remember" decisions are effective immediately without waiting
	// for the workspace config file write to propagate.  Key format: "workspaceID/toolName".
	// Entries are reaped after overrideTTL (PL-5) by the cache's background reaper.
	// Cleared on server restart (config file is the durable source).
	overrideCache *core.TTLCache[string, struct{}]

	// reaperInterval is the override-cache reaper cadence. The reaper is started
	// lazily on the first override write so engines that never persist overrides
	// (e.g. NewAgent's nil-safety fallback engine) do not leak a goroutine.
	reaperInterval time.Duration

	// hostNetworkAllowed reports whether the host sandboxing.network switch
	// permits agent network. nil ⇒ no host gate (network governed purely by the
	// guardrail tier). The gate sits OUTSIDE the MergeWith override stack: when
	// it reports false, network-gated tools are schema-hidden and hard-denied
	// regardless of workspace overrides or persisted approvals (plan D1/R4).
	hostNetworkAllowed func() bool

	// searchAvailable reports whether an internet-search provider is usable
	// (provider registered and its key present). nil ⇒ no gate (search
	// availability governed purely by the Search.Enabled tier), so engines built
	// without this predicate keep their previous behaviour. When it reports
	// false, internet_search is hidden from the schema.
	searchAvailable func() bool

	// lockedDown reports whether lock down is on: the terminal and every network-gated tool are then refused before any
	// override or approval. nil ⇒ no lock down gate.
	lockedDown func() bool

	// dynamicPolicy says, for a tool a stack offers at run time, whether it is one and whether its server asks first (ADR-0069). nil ⇒ no such
	// tools exist as far as this engine knows, and a call is judged as before.
	dynamicPolicy func(name string) (managed, ask bool)

	// serviceHosts lists the hosts of the owner's saved HTTP sources and MCP servers; a terminal command that names one is refused
	// (ADR-0104). nil ⇒ no such guard.
	serviceHosts func(ctx context.Context) []ServiceHost
}

// SetLockedDown installs the lock down switch (lockdown.Manager.On) from the composition root.
func (e *GuardrailEngine) SetLockedDown(on func() bool) {
	e.lockedDown = on
}

// lockedDownRefuses reports whether a tool is refused while lock down is on: the terminal, every tool that needs agent egress, and
// every tool outside the built-in catalog (an MCP tool runs in its own server and may reach the network from there).
func lockedDownRefuses(name string) bool {
	if _, builtin := models.SpecOf(name); !builtin {
		return true
	}
	return name == models.ToolTerminalExecute || hostNetworkGatedSet[name]
}

// SetDynamicToolPolicy installs the policy of the tools a stack offers at run time: managed says the name is one of them (or looks like one the
// service no longer offers, which must ask and never pass), ask says the owner wants to approve each call. Called from the composition root.
func (e *GuardrailEngine) SetDynamicToolPolicy(policy func(name string) (managed, ask bool)) {
	e.dynamicPolicy = policy
}

// dynamicRememberReason is the prompt's answer to "Allow and remember" for a tool of a server that asks first: nothing is written to the workspace,
// because the choice belongs to the server's setting. Empty for any other tool.
const dynamicRememberReason = "To stop being asked, set this server to Allow under Agents → Tools."

// DynamicRememberReason is dynamicRememberReason for a tool that asks first, and "" for any other.
func (e *GuardrailEngine) DynamicRememberReason(name string) string {
	if e.dynamicPolicy != nil {
		if managed, ask := e.dynamicPolicy(name); managed && ask {
			return dynamicRememberReason
		}
	}
	return ""
}

// SetHostNetworkAllowed installs the host-level network allowance provider
// (e.g. a closure over AppContext host settings). A nil provider leaves the
// host gate inert — call with func() bool { return cfg.NetworkAllowed() } from
// the composition root.
func (e *GuardrailEngine) SetHostNetworkAllowed(allowed func() bool) {
	e.hostNetworkAllowed = allowed
}

// SetSearchAvailable installs the live internet-search availability provider
// (a closure over AppContext config + secrets, returned by initSearchTools). A
// nil provider leaves the gate inert — call from the composition root.
func (e *GuardrailEngine) SetSearchAvailable(available func() bool) {
	e.searchAvailable = available
}

// searchUnavailable reports an explicit "no provider configured" state. A nil
// predicate leaves the gate inert (existing behaviour unchanged).
func (e *GuardrailEngine) searchUnavailable() bool {
	return e.searchAvailable != nil && !e.searchAvailable()
}

// searchDisabled reports whether internet_search cannot run: its guardrail tier
// is disabled or no usable provider is configured. One helper feeds every schema
// surface so availability and policy cannot drift.
func (e *GuardrailEngine) searchDisabled(cfg models.AgentGuardrailsConfig) bool {
	return !cfg.Search.Enabled || e.searchUnavailable()
}

// hostNetworkOff reports an explicit host-level network denial. Undecided host
// config (nil pointer ⇒ legacy allowed) is NOT off — only an explicit false
// trips the gate (models.HostSandboxingConfig.NetworkAllowed semantics).
func (e *GuardrailEngine) hostNetworkOff() bool {
	return e.hostNetworkAllowed != nil && !e.hostNetworkAllowed()
}

// networkDenied reports whether agent network is denied for the current run
// context: an explicitly stamped run scope of none (automation grant) wins over
// the host switch; otherwise the host switch decides.
func (e *GuardrailEngine) networkDenied(ctx context.Context) bool {
	if s, ok := models.RunNetworkScopeFrom(ctx); ok {
		return s == models.NetworkScopeNone
	}
	return e.hostNetworkOff()
}

// mergedCfg returns the guardrail config with the workspace override stack
// merged (settings default + {workspace}/config.yaml overrides). Single source
// for validation, schema resolution, and run-scope resolution so they never
// diverge.
// grantsOf are the granted folders of a workspace: its own list, apart from the guardrail layers.
func (e *GuardrailEngine) grantsOf(workspaceID string) []models.FolderGrant {
	if workspaceID == "" || e.readConfig == nil {
		return nil
	}
	if wsCfg, err := e.readConfig(workspaceID); err == nil && wsCfg != nil {
		return wsCfg.Grants
	}
	return nil
}

func (e *GuardrailEngine) mergedCfg(workspaceID string) models.AgentGuardrailsConfig {
	cfg := e.configProvider()
	if workspaceID != "" && e.readConfig != nil {
		if wsCfg, err := e.readConfig(workspaceID); err == nil && wsCfg.Guardrails != nil {
			cfg.MergeWith(wsCfg.Guardrails)
		}
	}
	return cfg
}

// ResolveRunScope resolves the effective per-run network scope for an agent
// run: host ceiling (L0) ∩ workspace guardrails (L1) overridden by an explicit
// automation grant (L2). Used by the executor to stamp the run context.
func (e *GuardrailEngine) ResolveRunScope(workspaceID string, grant models.NetworkScope) models.NetworkScope {
	hostAllowed := !e.hostNetworkOff()
	return e.mergedCfg(workspaceID).Network.EffectiveScope(hostAllowed, grant)
}

// defaultOverrideTTL and defaultReaperInterval bound override-cache growth.
const (
	defaultOverrideTTL    = 30 * time.Minute
	defaultReaperInterval = time.Minute
)

// ConfigWriter is the one thing the engine needs from storage: saving a workspace's config when the owner chooses
// "remember" on a guardrail. *persistence.WorkspaceManager satisfies it.
type ConfigWriter interface {
	WriteConfig(workspaceID string, cfg *models.WorkspaceConfig) error
}

var _ ConfigWriter = (*persistence.WorkspaceManager)(nil)

// ConfigWriterOf hands a possibly absent manager to NewGuardrailEngine. A nil *WorkspaceManager put straight into the
// interface is a non-nil interface, so PersistOverride's "persistence not available" check would not fire and the
// write would panic; this returns a true nil in that case.
func ConfigWriterOf(pm *persistence.WorkspaceManager) ConfigWriter {
	if pm == nil {
		return nil
	}
	return pm
}

// NewGuardrailEngine creates a new validation engine
func NewGuardrailEngine(provider func() models.AgentGuardrailsConfig, resolver storage.Resolver, persistence ConfigWriter, readConfig func(workspaceID string) (*models.WorkspaceConfig, error)) *GuardrailEngine {
	return newGuardrailEngine(provider, resolver, persistence, readConfig, defaultOverrideTTL, defaultReaperInterval)
}

func newGuardrailEngine(provider func() models.AgentGuardrailsConfig, resolver storage.Resolver, persistence ConfigWriter, readConfig func(workspaceID string) (*models.WorkspaceConfig, error), overrideTTL, reaperInterval time.Duration) *GuardrailEngine {
	e := &GuardrailEngine{
		configProvider: provider,
		resolver:       resolver,
		persistence:    persistence,
		readConfig:     readConfig,
		regexCache:     sync.Map{},
		overrideCache:  core.NewTTLCache[string, struct{}](0, overrideTTL, nil),
		reaperInterval: reaperInterval,
	}
	return e
}

// ensureReaper starts the override-cache reaper on the first override write.
// Construction never starts a goroutine: engines that never persist or mark an
// override (notably NewAgent's nil-safety fallback engine) would otherwise
// leak one reaper goroutine per instance (Constitution II.14).
func (e *GuardrailEngine) ensureReaper() {
	e.overrideCache.Start(e.reaperInterval)
}

// Stop terminates the override reaper goroutine. Safe to call multiple times.
func (e *GuardrailEngine) Stop() {
	e.overrideCache.Stop()
}

// ValidateToolCall checks a tool call against global and category-specific safety rules.
func (e *GuardrailEngine) ValidateToolCall(ctx context.Context, call proxy.ToolCall, workspaceID string) error {
	// Security hard gate FIRST — before the override fast path and the MergeWith
	// stack: overrides must never re-enable a network-gated tool when the run
	// scope or the host switch denies network (plan D1/R4).
	if err := e.securityHardGates(ctx, call); err != nil {
		return err
	}

	// Fast path: a call the user approved just now passes without waiting for the config file write (the file I/O
	// race between PersistOverride and this function). It matches the exact call, never the tool: "allow once" must
	// not leave every other command or path open for the TTL.
	if workspaceID != "" && e.hasApproval(workspaceID, call) {
		return nil
	}

	cfg := e.mergedCfg(workspaceID)
	// 1. Global Guardrails (Sensitive Data)
	if err := e.validateGlobal(call, cfg.Global); err != nil {
		return err
	}

	// 2. Category-Specific Guardrails
	return e.validateCategory(ctx, call, cfg, workspaceID)
}

// securityHardGates holds the non-approvable, override-proof denials that must
// fire before any config merge: the host/run network ceiling (D1/R4) and the
// scope-forbidden egress tools (lan ⇔ internet-only, internet_only ⇔ local
// network). The forbidden sets come from scopeForbiddenTools — the same source
// the schema uses — so availability and denial can never drift.
func (e *GuardrailEngine) securityHardGates(ctx context.Context, call proxy.ToolCall) error {
	if e.lockedDown != nil && e.lockedDown() && lockedDownRefuses(call.Function.Name) {
		return lockdown.ErrLockedDown
	}
	if e.networkDenied(ctx) && hostNetworkGatedSet[call.Function.Name] {
		return ErrNetworkDisabled
	}
	if scope, ok := models.RunNetworkScopeFrom(ctx); ok {
		for _, forbidden := range scopeForbiddenTools(scope) {
			if forbidden == call.Function.Name {
				return fmt.Errorf("%w: %s is not permitted at this run's network scope (%s)", ErrNetworkDisabled, call.Function.Name, scope)
			}
		}
	}
	return nil
}

// validateCategory dispatches a call to its category validator against the
// merged (workspace-tier) config.
func (e *GuardrailEngine) validateCategory(ctx context.Context, call proxy.ToolCall, cfg models.AgentGuardrailsConfig, workspaceID string) error {
	wsDir := ""
	if workspaceID != "" {
		wsDir = e.resolver.WorkspaceDir(workspaceID)
	}
	cfg = cfg.WithRoots(wsDir, e.grantsOf(workspaceID))
	switch call.Function.Name {
	case models.ToolTerminalExecute:
		if err := e.validateTerminal(call, cfg.Terminal, workspaceID, cfg.FileSystem.BlockedFilenames); err != nil {
			return err
		}
		return e.checkServiceHosts(ctx, call.Function.Arguments)
	case models.ToolInternetSearch:
		return e.validateSearch(call, cfg.Search)
	case models.ToolNotifyUser:
		return e.validateCommunication(call, cfg.Communication)
	case models.ToolDirectoryList, models.ToolFileRead, models.ToolFileWrite, models.ToolFileAppend, models.ToolFileEditBlock:
		return e.validateFileSystem(call, cfg.FileSystem)
	}
	if models.GateOf(call.Function.Name) == models.GateNetwork {
		// An explicitly stamped run scope (automation grant) replaces the
		// workspace L1 net flags for this run: it may loosen (grant in a
		// none-workspace) within the host ceiling. Scope mapping is centralized
		// in models.WithRunScope — scope none is already hard-denied above
		// (securityHardGates), lan/internet validate against the scope-derived
		// config so lan cannot reach the internet.
		if s, ok := models.RunNetworkScopeFrom(ctx); ok {
			if vcfg, scoped := cfg.Network.WithRunScope(s); scoped {
				return e.validateNetwork(call, vcfg)
			}
		}
		return e.validateNetwork(call, cfg.Network)
	}
	return e.validateDynamic(call.Function.Name)
}

// validateDynamic holds a tool a stack offers at run time to its server's trust: a server that asks first makes the call an approvable refusal.
func (e *GuardrailEngine) validateDynamic(name string) error {
	if e.dynamicPolicy == nil {
		return nil
	}
	if managed, ask := e.dynamicPolicy(name); managed && ask {
		return fmt.Errorf("%w: %s", ErrAsksFirst, name)
	}
	return nil
}

func (e *GuardrailEngine) validateGlobal(call proxy.ToolCall, cfg models.GlobalGuardrailsConfig) error {
	if cfg.BlockSecrets {
		// Secret patterns live in tools.SecretPatterns — the same source the
		// terminal tool uses to scrub secret-shaped strings from output.
		for _, re := range tools.SecretPatterns {
			if re.Match([]byte(call.Function.Arguments)) {
				return fmt.Errorf("guardrail violation: sensitive data detected in tool arguments")
			}
		}
	}

	// Check manual user-defined patterns
	for _, p := range cfg.UserBlocked {
		if p == "" {
			continue
		}
		re, err := regexp.Compile(p)
		if err != nil {
			continue // Skip invalid regex
		}
		if re.Match([]byte(call.Function.Arguments)) {
			return fmt.Errorf("guardrail violation: blocked pattern detected (%s)", p)
		}
	}
	return nil
}

func (e *GuardrailEngine) validateTerminal(call proxy.ToolCall, cfg models.TerminalGuardrailsConfig, workspaceID string, blockedFilenames []string) error {
	if strings.TrimSpace(call.Function.Arguments) == "" {
		return fmt.Errorf("missing tool arguments: 'command' field is required")
	}

	var args struct {
		Command string `json:"command"`
		Cwd     string `json:"cwd"`
	}
	if err := proxy.DecodeToolArgs(call.Function.Arguments, &args); err != nil {
		return fmt.Errorf("malformed JSON arguments: %w", err)
	}

	jailPath := ""
	if workspaceID != "" {
		jailPath = e.resolver.WorkspaceDir(workspaceID)
	}

	// Compute effective CWD: if the model specified a subdirectory, the
	// guardrail path check needs it to correctly resolve '..' paths.
	effectiveCwd := jailPath
	if args.Cwd != "" && jailPath != "" {
		effectiveCwd = filepath.Join(jailPath, args.Cwd)
	}

	return tools.ValidateTerminalCommand(args.Command, cfg, blockedFilenames, &e.regexCache, jailPath, effectiveCwd)
}

func (e *GuardrailEngine) validateSearch(call proxy.ToolCall, cfg models.SearchGuardrailsConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("internet search is disabled by guardrails policy")
	}

	if cfg.MaxQueryLen > 0 && len(call.Function.Arguments) > cfg.MaxQueryLen {
		return fmt.Errorf("search query too long (max %d characters)", cfg.MaxQueryLen)
	}

	// Check for blocked domains in arguments
	for _, site := range cfg.BlockedSites {
		if strings.Contains(string(call.Function.Arguments), site) {
			return fmt.Errorf("guardrail violation: search query contains blocked domain '%s'", site)
		}
	}
	return nil
}

func (e *GuardrailEngine) validateCommunication(call proxy.ToolCall, cfg models.CommunicationGuardrailsConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("communication tools are disabled by guardrails policy")
	}

	if cfg.RequireReview {
		return fmt.Errorf("guardrail check: manual approval required for this communication")
	}
	return nil
}

// validateFileSystem judges a file call against cfg, whose roots validateCategory has already derived (workspace first, then the grants).
func (e *GuardrailEngine) validateFileSystem(call proxy.ToolCall, cfg models.FileSystemGuardrailsConfig) error {
	if strings.TrimSpace(call.Function.Arguments) == "" {
		return fmt.Errorf("missing tool arguments: 'path' field is required")
	}

	var args struct {
		Path string `json:"path"`
	}
	if err := proxy.DecodeToolArgs(call.Function.Arguments, &args); err != nil {
		return fmt.Errorf("failed to parse path: %w", err)
	}

	isWrite := call.Function.Name == models.ToolFileWrite || call.Function.Name == models.ToolFileAppend || call.Function.Name == models.ToolFileEditBlock
	_, err := tools.ValidateFileSystemPath(args.Path, isWrite, cfg)
	return err
}

func (e *GuardrailEngine) validateNetwork(call proxy.ToolCall, cfg models.NetworkGuardrailsConfig) error {
	if !cfg.Enabled {
		return fmt.Errorf("network tools are disabled by guardrails policy")
	}

	if call.Function.Name == models.ToolNetworkScan && !cfg.AllowLanAccess {
		return fmt.Errorf("local network scanning is blocked by guardrails policy")
	}

	if call.Function.Name == models.ToolNetworkInfo && !cfg.AllowLanAccess {
		return fmt.Errorf("local network discovery is blocked by guardrails policy")
	}

	// For fetch_url, check domains in arguments
	if call.Function.Name == models.ToolNetworkFetch {
		var args struct {
			URL string `json:"url"`
		}
		if err := proxy.DecodeToolArgs(call.Function.Arguments, &args); err == nil {
			// Reuse the same boundary check logic from the tool itself
			host := tools.ExtractHost(args.URL)
			if err := tools.ValidateDomainBoundary(host, cfg.BlockedDomains); err != nil {
				return fmt.Errorf("guardrail violation: %w", err)
			}
		}
	}

	return nil
}

// toolGates are the guardrail switches that statically enable a tool category, in the order
// DisabledToolNames lists their tools.
var toolGates = []models.ToolGate{models.GateCommunication, models.GateSearch, models.GateNetwork}

// gateClosed reports whether the workspace-merged config disables every tool behind a gate.
func (e *GuardrailEngine) gateClosed(gate models.ToolGate, cfg models.AgentGuardrailsConfig) bool {
	switch gate {
	case models.GateCommunication:
		return !cfg.Communication.Enabled
	case models.GateSearch:
		return e.searchDisabled(cfg)
	case models.GateNetwork:
		return !cfg.Network.Enabled
	}
	return false
}

// DisabledToolNames returns the tool names whose category is statically
// disabled by guardrail policy (the Communication/Search/Network `Enabled`
// gates), with workspace overrides merged exactly as ValidateToolCall resolves
// them. It mirrors ValidateToolCall's hard "disabled by policy" gates only —
// RequireReview and the allowlist/blocked-domain categories (terminal,
// filesystem) are execution-time gates and are intentionally NOT covered. Tools
// with an active in-memory override are skipped (consistent with the
// ValidateToolCall fast path). This is the single source the exposed tool
// schema derives from, so no strategy or channel can observe a tool the policy
// statically disables.
func (e *GuardrailEngine) DisabledToolNames(workspaceID string) []string {
	cfg := e.mergedCfg(workspaceID)
	var disabled []string
	add := func(name string, disabledByPolicy bool) {
		// Override skip mirrors ValidateToolCall's fast path exactly:
		// in-memory overrides only count for a non-empty workspaceID.
		if disabledByPolicy && (workspaceID == "" || !e.hasOverride(workspaceID, name)) {
			disabled = append(disabled, name)
		}
	}
	for _, gate := range toolGates {
		closed := e.gateClosed(gate, cfg)
		for _, name := range models.ToolsWithGate(gate) {
			add(name, closed)
		}
	}
	if e.hostNetworkOff() {
		// Host-level hard gate OUTSIDE the override stack: unlike the policy adds
		// above, an in-memory/persisted override must NOT keep the tool visible
		// when the host switch is off (plan D1/R4). Append unconditionally.
		for _, name := range hostNetworkGatedTools {
			if !containsString(disabled, name) {
				disabled = append(disabled, name)
			}
		}
	}
	return disabled
}

// ToolOffCause says which switch hides a tool DisabledToolNames lists, so the owner is told the one thing to change and not "a guardrail".
type ToolOffCause string

const (
	CauseNone           ToolOffCause = ""
	CauseCommunication  ToolOffCause = "communication"   // the Communication switch is off
	CauseNetwork        ToolOffCause = "network"         // the Agent network access switch is off
	CauseSearchTier     ToolOffCause = "search_tier"     // the workspace's search tier is off
	CauseSearchProvider ToolOffCause = "search_provider" // no search provider is set up
	CauseHostNetwork    ToolOffCause = "host_network"    // Settings, Sandboxing has agent network off
	// CauseWorkspaceNetwork: Settings has network access on, but this workspace's own guardrails turn it off (an explicit network block).
	CauseWorkspaceNetwork ToolOffCause = "workspace_network"
)

// ToolOffCause reports why DisabledToolNames lists name for the workspace: the guardrail switch of the tool's category first, then the
// host network switch (which hides every tool that reaches out). CauseNone for a tool that is not listed.
func (e *GuardrailEngine) ToolOffCause(workspaceID, name string) ToolOffCause {
	cfg := e.mergedCfg(workspaceID)
	for _, gate := range toolGates {
		if !containsString(models.ToolsWithGate(gate), name) || !e.gateClosed(gate, cfg) {
			continue
		}
		if workspaceID != "" && e.hasOverride(workspaceID, name) {
			continue
		}
		if gate == models.GateNetwork && e.configProvider().Network.Enabled {
			return CauseWorkspaceNetwork
		}
		return gateCause(gate, cfg)
	}
	if e.hostNetworkOff() && containsString(hostNetworkGatedTools, name) {
		return CauseHostNetwork
	}
	return CauseNone
}

func gateCause(gate models.ToolGate, cfg models.AgentGuardrailsConfig) ToolOffCause {
	switch gate {
	case models.GateCommunication:
		return CauseCommunication
	case models.GateSearch:
		if cfg.Search.Enabled {
			return CauseSearchProvider
		}
		return CauseSearchTier
	}
	return CauseNetwork
}

// DisabledToolNamesForScope resolves schema availability for a run with an
// explicitly resolved scope (automation grant, plan §4.4). Scope none hides
// every egress tool unconditionally (overrides cannot win). A lan scope shows
// the core LAN-able tools (fetch/scan/info) regardless of the workspace L1
// network gate (loosening within the host ceiling) but hides the internet-only
// tools (internet_search, notify_user — connector sends are internet egress);
// an internet scope additionally exposes those when their L1 tier is enabled.
// Scope-forbidden tools are hard-gated: overrides never re-expose them.
// Inherit/unknown delegates to DisabledToolNames.
func (e *GuardrailEngine) DisabledToolNamesForScope(workspaceID string, scope models.NetworkScope) []string {
	if scope == models.NetworkScopeInherit || !scope.Valid() {
		return e.DisabledToolNames(workspaceID)
	}
	if scope == models.NetworkScopeNone {
		// Every egress tool is hidden and overrides can never re-expose them
		// (return a copy — callers must not mutate the shared list).
		return append([]string(nil), hostNetworkGatedTools...)
	}
	cfg := e.mergedCfg(workspaceID)
	disabled := e.scopeTierDisabled(workspaceID, scope, cfg)
	// Hard gate: an override must not keep a scope-forbidden egress tool
	// visible (scope lan forbids the internet-only tools).
	for _, name := range scopeForbiddenTools(scope) {
		if !containsString(disabled, name) {
			disabled = append(disabled, name)
		}
	}
	return disabled
}

// scopeTierDisabled applies the L1-tier hides for a lan/internet scope,
// honoring in-memory overrides: a lan scope hides the internet-only egress
// tools (search + connector send) unless the operator's workspace tier already
// disables them. The LAN-only tools are hidden by scopeForbiddenTools for an
// internet_only scope instead.
func (e *GuardrailEngine) scopeTierDisabled(workspaceID string, scope models.NetworkScope, cfg models.AgentGuardrailsConfig) []string {
	lanScope := scope == models.NetworkScopeLan // LAN scope must not expose internet-only egress
	var disabled []string
	add := func(name string, disabledByPolicy bool) {
		if disabledByPolicy && (workspaceID == "" || !e.hasOverride(workspaceID, name)) {
			disabled = append(disabled, name)
		}
	}
	add(models.ToolInternetSearch, lanScope || e.searchDisabled(cfg))
	add(models.ToolNotifyUser, lanScope || !cfg.Communication.Enabled)
	return disabled
}

// scopeForbiddenTools returns the egress tools a resolved scope must never
// expose — even with an override: none forbids every network-gated tool, lan
// forbids the internet-only ones (search + connector send), internet_only
// forbids the local-network ones (scan + network info); internet forbids none
// (its ceiling is the host switch + L1 tiers).
func scopeForbiddenTools(scope models.NetworkScope) []string {
	return models.ScopeForbiddenTools(scope)
}

func containsString(list []string, want string) bool {
	for _, s := range list {
		if s == want {
			return true
		}
	}
	return false
}

// hasOverride checks the in-memory override cache for a (workspaceID, toolName) pair. It answers only whether the tool
// stays visible in the schema (DisabledToolNames); whether a call may run is hasApproval.
func (e *GuardrailEngine) hasOverride(workspaceID, toolName string) bool {
	return e.overrideCache.Contains(workspaceID + "/" + toolName)
}

// MarkOverride keeps a policy-disabled tool in the schema a run sees for the override TTL. It does not let any call
// through the guardrails: that is MarkApproved.
func (e *GuardrailEngine) MarkOverride(workspaceID, toolName string) {
	e.ensureReaper()
	e.overrideCache.Put(workspaceID+"/"+toolName, struct{}{})
}

// MarkApproved records the user's approval of one call: this tool with these exact arguments, in this workspace, for
// the override TTL, so the retry of the step they approved passes before a config write lands. It also keeps the tool
// visible (MarkOverride). A different command, path or query is a different call and is asked about again.
func (e *GuardrailEngine) MarkApproved(workspaceID string, call proxy.ToolCall) {
	e.MarkOverride(workspaceID, call.Function.Name)
	e.overrideCache.Put(approvalKey(workspaceID, call), struct{}{})
}

func (e *GuardrailEngine) hasApproval(workspaceID string, call proxy.ToolCall) bool {
	return e.overrideCache.Contains(approvalKey(workspaceID, call))
}

// approvalKey names one approved call. The arguments are hashed (they can be a whole file body) and compared
// byte for byte, so a retry with reformatted arguments is a new call and is asked about again. The "#" cannot appear
// in a tool name, so a call key never equals a visibility key.
func approvalKey(workspaceID string, call proxy.ToolCall) string {
	sum := sha256.Sum256([]byte(call.Function.Arguments))
	return workspaceID + "/" + call.Function.Name + "#" + hex.EncodeToString(sum[:])
}
