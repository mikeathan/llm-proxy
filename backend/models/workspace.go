package models

import "time"

type TriggerType string

const (
	TriggerCron     TriggerType = "cron"
	TriggerInterval TriggerType = "interval"
	TriggerManual   TriggerType = "manual"
	// The event triggers (SPEC-007): they start a run when something happens, not on a clock.
	TriggerAfter TriggerType = "after" // another automation of the workspace finished
	TriggerFile  TriggerType = "file"  // a file matching a glob arrived in the workspace
	TriggerWatch TriggerType = "watch" // an address's content changed
)

// Workspace File and Directory Constants
const (
	ConfigFilename    = "config.yaml"
	StateFilename     = "state.json"
	HeartbeatFilename = "heartbeat.md"
	RulesFilename     = "AGENTS.md"
	InternalDirName   = ".internal"
	LockFilename      = ".lock"
	WorkspacesDirName = "workspaces"

	// System root files
	SystemConfigFilename = "config.json"
	SecretsFilename      = "secrets.json"
	// SecretsSetAsidePrefix starts the name of a secrets file that could not be read and was kept when a new one was started.
	SecretsSetAsidePrefix = "secrets.json.unreadable"
	RegistryFilename      = "registry.json"
	SettingsFilename      = "settings.yml"
	ProcessLogFilename    = "process.log"

	// MasterKeyFilename decrypts secrets.json; the hash file beside it checks the key's integrity. No agent surface may name, read or list either
	// (core/tools internalBlockedPaths), so the key stays unreachable even when an allowed root is widened to cover the data root.
	MasterKeyFilename     = "master.key"
	MasterKeyHashFilename = "master.key.hash"

	// API Parameter Names
	WorkspaceIDParam = "workspace"

	// Sandbox execution paths
	SandboxTmpDir = "/tmp"
	SandboxRunDir = "/run"
)

// TreeEntryType is the kind of a workspace tree entry.
type TreeEntryType string

const (
	TreeEntryFile TreeEntryType = "file"
	TreeEntryDir  TreeEntryType = "dir"
)

// TreeEntry is one path in a workspace file tree (GET …/workspaces/{ws}/tree).
// Path is workspace-root-relative and slash-separated. Collapsed marks a heavy
// directory (node_modules, .venv, …) that is listed but not descended into.
type TreeEntry struct {
	Path      string        `json:"path"`
	Type      TreeEntryType `json:"type"`
	Collapsed bool          `json:"collapsed,omitempty"`
}

// ReportFile is one more file saved beside a run's report in the run's folder (an audit's typed record, say). Name is a plain file name.
type ReportFile struct {
	Name    string
	Content string
}

// SavedReport is one saved final report of an automation run: reports/<automation>/<start time>-<run id>/report.md, with the
// run's other files beside it. Reports saved before runs had folders are reports/<automation>/<start time>-<run id>.md.
type SavedReport struct {
	Path      string    `json:"path"` // workspace-relative, slash-separated
	RunID     string    `json:"run_id"`
	StartedAt time.Time `json:"started_at"`
	SizeBytes int64     `json:"size_bytes"`
}

// SavedReports lists an automation's saved reports, newest first. Truncated is set when older ones were left out.
type SavedReports struct {
	Reports   []SavedReport `json:"reports"`
	Truncated bool          `json:"truncated"`
}

// WorkspaceTree is a bounded recursive listing of a workspace, sorted by path.
// Truncated reports that the entry cap cut off deeper entries.
type WorkspaceTree struct {
	Entries   []TreeEntry `json:"entries"`
	Truncated bool        `json:"truncated"`
}

// TriggerConfig describes a trigger for an automation.
type TriggerConfig struct {
	Type  TriggerType `yaml:"type"  json:"type"`  // "cron" | "interval" | "manual" | "after" | "file" | "watch"
	Value string      `yaml:"value" json:"value"` // "*/5 * * * *" | "15m" | "" | "nightly:completed" | "inbox/*.pdf" | "https://example.com/page"
	// Every is how often a watch trigger looks (a Go duration, at least five minutes); it is unused by the other types.
	Every string `yaml:"every,omitempty" json:"every,omitempty"`
}

// NetworkScope is the per-run agent network scope (plan D1/D8 grant model).
// The zero value "" means inherit — the run follows the workspace (L1) scope
// instead of overriding it. Explicit values name the reachable network:
// none (off), lan (LAN only), internet_only (internet, no LAN), internet (LAN
// + internet). The host (L0) sandboxing.network switch remains the ceiling above
// all of them.
type NetworkScope string

const (
	NetworkScopeInherit      NetworkScope = ""              // default: follow the workspace L1 scope
	NetworkScopeNone         NetworkScope = "none"          // no agent egress
	NetworkScopeLan          NetworkScope = "lan"           // local network only
	NetworkScopeInternet     NetworkScope = "internet"      // local network + internet
	NetworkScopeInternetOnly NetworkScope = "internet_only" // internet, local network blocked
)

// Valid reports whether s is a known scope value (empty = inherit is valid).
func (s NetworkScope) Valid() bool {
	switch s {
	case NetworkScopeInherit, NetworkScopeNone, NetworkScopeLan, NetworkScopeInternet, NetworkScopeInternetOnly:
		return true
	}
	return false
}

// NetworkOn reports whether a RESOLVED scope permits any agent egress. It is
// fail-safe: only explicit lan/internet/internet_only return true; none AND
// unresolved inherit/unknown return false, so an accidentally-unresolved grant
// can never open the network. The OS shell pool key in the plan (D8) derives
// from this. Note the shell cannot split LAN from internet (D8) — internet_only
// blocks the in-process LAN tools, not shell sockets.
func (s NetworkScope) NetworkOn() bool {
	return s == NetworkScopeLan || s == NetworkScopeInternet || s == NetworkScopeInternetOnly
}

type Automation struct {
	Name         string        `yaml:"name"          json:"name"`
	Trigger      TriggerConfig `yaml:"trigger"       json:"trigger"`
	TaskFile     string        `yaml:"task_file"     json:"task_file"`
	Strategy     string        `yaml:"strategy"      json:"strategy"`                          // "isolated" | "persistent"
	Model        string        `yaml:"model,omitempty"  json:"model,omitempty"`                // Model override for this automation
	LoopStrategy LoopStrategy  `yaml:"loop_strategy,omitempty" json:"loop_strategy,omitempty"` // per-run loop archetype override; "" = model config default
	AllowedTools []string      `yaml:"allowed_tools,omitempty" json:"allowed_tools,omitempty"` // restrict tools for unattended runs
	RecordingRef string        `yaml:"recording_ref,omitempty" json:"recording_ref,omitempty"` // Recording file ID for playback
	// NetworkGrant overrides the workspace network scope for THIS automation's
	// runs only. Empty (default) = inherit the workspace L1 scope; explicit
	// none/lan/internet_only/internet tighten or loosen for this automation. The
	// host L0 switch remains the ceiling (plan §4.4 grant model).
	NetworkGrant NetworkScope `yaml:"network_grant,omitempty" json:"network_grant,omitempty"`
	// MemoryMode overrides the global automation hot-memory default for this automation; empty inherits it.
	MemoryMode MemoryMode `yaml:"memory_mode,omitempty" json:"memory_mode,omitempty"`
	// Notify delivers each successful run's report (and failures) through a
	// communication connector, optionally skipping items already reported.
	// nil (default) = no delivery.
	Notify *NotifyConfig `yaml:"notify,omitempty" json:"notify,omitempty"`
	// SkipIfBusy makes a scheduled fire disposable: if the run lane cannot start
	// it immediately (a chat or another run holds it) the tick is skipped, not
	// queued, and a run preempted by a chat is dropped, not restarted. Meant for
	// heartbeat-style checks whose next tick repeats the work; manual triggers
	// always queue. Default false.
	SkipIfBusy bool `yaml:"skip_if_busy,omitempty" json:"skip_if_busy,omitempty"`
	// Journal gives the automation a learning journal: short notes it rewrites at
	// the end of each run and sees at the start of the next (queries that worked,
	// sources to skip). Off by default; see models.SanitizeJournal.
	Journal bool `yaml:"journal,omitempty" json:"journal,omitempty"`
	// Profile is the prompt profile this automation's runs use (a built-in's or a user file's id); empty runs the
	// default for automations.
	Profile string `yaml:"profile,omitempty" json:"profile,omitempty"`
	// Scan is a network audit's own settings (what it scans and how), applied by code when the audit runs. Nil means
	// the defaults for a network audit (see EffectiveScan) and no constraint for any other automation.
	Scan *ScanSettings `yaml:"scan,omitempty" json:"scan,omitempty"`
}

// WorkspaceConfig represents the metadata from workspaces/{id}/config.yaml
type WorkspaceConfig struct {
	Model       string  `yaml:"model" json:"model"`
	Temperature float64 `yaml:"temperature" json:"temperature"`
	// automations array (N:M model)
	Automations []*Automation `yaml:"automations" json:"automations"`
	// per-workspace guardrail overrides
	Guardrails *AgentGuardrailsConfig `yaml:"guardrails,omitempty" json:"guardrails,omitempty"`
	// Grants are the folders the owner granted beyond the workspace (ADR-0094): the one list the file tools and the terminal read. They are
	// not part of the guardrail layer: a workspace with grants and no layer still uses the global policy as it is. Only the grants routes
	// change them.
	Grants []FolderGrant `yaml:"granted_folders,omitempty" json:"granted_folders,omitempty"`
	// Heartbeat is the workspace's frequent low-cost check; nil or disabled schedules nothing.
	Heartbeat *HeartbeatConfig `yaml:"heartbeat,omitempty" json:"heartbeat,omitempty"`
	// AssistantMemory overrides the global assistant hot-memory default for this workspace's chats; empty inherits it.
	AssistantMemory MemoryMode `yaml:"assistant_memory,omitempty" json:"assistant_memory,omitempty"`
	// AssistantProfile is the prompt profile this workspace's chats start with; empty uses the default for chats.
	AssistantProfile string `yaml:"assistant_profile,omitempty" json:"assistant_profile,omitempty"`
}

// AutomationRun represents a single execution of an automation.
type AutomationRun struct {
	ID             string    `json:"id"`
	WorkspaceID    string    `json:"workspace_id"`
	AutomationName string    `json:"automation_name"`
	Timestamp      time.Time `json:"timestamp"`
	Output         string    `json:"output"`
	Error          string    `json:"error"`
	DurationMs     int64     `json:"duration_ms"`
	Model          string    `json:"model"`
	RecordingRef   string    `json:"recording_ref"`
	// RunDirName is the last path segment of the on-disk run directory
	// (data/runs/{workspace}/{model}/{automation}/{RunDirName}), used by the UI
	// to prune individual run artifacts. Empty when run logging is disabled.
	RunDirName string `json:"run_dir_name,omitempty"`
	// ReportPath is the workspace-relative path of the run's saved final report (reports/<automation>/...),
	// empty when none was saved: a failed run, no reply, or a quiet heartbeat.
	ReportPath string `json:"report_path,omitempty"`
	Events     []any  `json:"events"` // Full event log for "Live Console" reconstruction
	// Warnings records non-fatal tool failures (e.g. a delivery connector being
	// down). A run with warnings but an empty Error is still a success — the
	// work product exists, only delivery was impaired (tool-error-classification).
	Warnings []string `json:"warnings,omitempty"`
	// Reason says why a run that no operator started happened (a follow-up the assistant set for itself). nil for a
	// scheduled or manual automation, so their history entries are unchanged.
	Reason *RunReason `json:"reason,omitempty"`
	// Tokens are what the provider reported for the whole run (zero values when it reported none: most local servers report, some cloud
	// streams do not). They are the provider's own counts, never an estimate.
	Tokens RunTokens `json:"tokens,omitzero"`
}

// RunTokens is the token usage a provider reported for one run, summed over its LLM calls.
type RunTokens struct {
	Prompt     int `json:"prompt,omitempty"`
	Completion int `json:"completion,omitempty"`
	// Cached is how many of the prompt tokens the provider's prompt cache already held (0 when not reported).
	Cached int `json:"cached,omitempty"`
}

// RunReasonFollowUp is the reason kind of a run the assistant scheduled for itself (ADR-0117).
const RunReasonFollowUp = "followup"

// RunReasonGoal is the reason kind of one check of a standing goal.
const RunReasonGoal = "goal"

// The reason kinds of a run an event trigger started (SPEC-007). Their summaries are fixed wording that names only owner-chosen
// words (an automation's name, a glob), never what a file or a page contained.
const (
	RunReasonAfter = "after"
	RunReasonFile  = "file"
	RunReasonWatch = "watch"
)

// RunReason is the recorded cause of a run: what kind of thing started it, a short fixed-wording summary and the id of
// the record that did (a follow-up's id). It is recorded in the run history for the "why" view and is never put in the
// run's prompt, so it cannot change what the model sees.
type RunReason struct {
	Kind     string `json:"kind"`
	Summary  string `json:"summary,omitempty"`
	SourceID string `json:"source_id,omitempty"`
}

// AgentState represents the execution history and state from workspaces/{id}/state.json
type AgentState struct {
	NextRunAt        time.Time `json:"next_run_at"`
	ActiveAutomation string    `json:"active_automation,omitempty"`
	LastPulse        time.Time `json:"last_pulse"` // For HEARTBEAT_OK suppression

	// History and per-automation state
	History  []AutomationRun           `json:"history"`
	LastRuns map[string]*AutomationRun `json:"last_runs"`
}

// IsRunning returns true if an automation is currently active.
func (s *AgentState) IsRunning() bool {
	return s.ActiveAutomation != ""
}

// SetRunning updates the active automation and ensures the state is consistent.
// Pass an empty string to clear the active status.
func (s *AgentState) SetRunning(name string) {
	s.ActiveAutomation = name
}

// MaxStateHistory caps AgentState.History so state.json stays small.
const MaxStateHistory = 30

// AppendRun records a finished run: it joins the capped history and becomes the
// automation's latest run (what the UI's "Last result" reads).
func (s *AgentState) AppendRun(run AutomationRun) {
	s.History = append(s.History, run)
	if len(s.History) > MaxStateHistory {
		s.History = s.History[len(s.History)-MaxStateHistory:]
	}
	if s.LastRuns == nil {
		s.LastRuns = make(map[string]*AutomationRun)
	}
	s.LastRuns[run.AutomationName] = &run
}

// AddRunWarning appends a warning to a finished run, found by id, in both places that run is stored (the history
// entry and, if it is still the automation's latest run, that record). It reports whether the run was found. Used for
// outcomes known only after the run was recorded, such as a failed report delivery.
func (s *AgentState) AddRunWarning(runID, warning string) bool {
	found := false
	for i := range s.History {
		if s.History[i].ID == runID {
			s.History[i].Warnings = append(s.History[i].Warnings, warning)
			found = true
		}
	}
	for _, last := range s.LastRuns {
		if last != nil && last.ID == runID {
			last.Warnings = append(last.Warnings, warning)
			found = true
		}
	}
	return found
}

// Workspace represents an entire workspace object
type Workspace struct {
	ID        string          `json:"id"`
	Config    WorkspaceConfig `json:"config"`
	State     AgentState      `json:"state"`
	Heartbeat string          `json:"heartbeat"`
}

type TerminalSessionView struct {
	WorkspaceID string    `json:"workspace_id"`
	LastUsed    time.Time `json:"last_used"`
	HostPath    string    `json:"host_path"`
	NetworkOn   bool      `json:"network_on"` // D8: which pool key this session serves
}
