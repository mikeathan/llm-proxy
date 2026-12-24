package models

import (
	"context"
	"encoding/json"
	"errors"
	"sort"
)

// ErrLocalOnly marks a run whose profile allows only a local model but whose model client is not local. The run
// stops before any prompt is sent.
var ErrLocalOnly = errors.New("this run may only use a local model")

// ErrToolUnavailable marks an operator-actionable tool failure: the tool cannot
// succeed until configuration is fixed (missing or rejected credential, disabled
// integration). Tools wrap it with %w where the failure is detected; the agent
// loop classifies it via errors.Is and stops retrying that tool (see
// docs/PLANS/ARCHIVE/cross-cutting/tool-error-classification.md). Transient and
// input/content errors stay plain — they are model-actionable.
var ErrToolUnavailable = errors.New("tool unavailable: operator action required")

// ToolUnavailableError is ErrToolUnavailable with a short reason for people (e.g. "brave rejected the API key
// (HTTP 422)"); Cause keeps the full detail (the provider's response) for logs and the model. errors.Is matches it to
// ErrToolUnavailable, so the loop classifies it the same way.
type ToolUnavailableError struct {
	Reason string
	Cause  error // optional
}

func (e *ToolUnavailableError) Error() string {
	msg := ErrToolUnavailable.Error() + ": " + e.Reason
	if e.Cause != nil && e.Cause.Error() != e.Reason { // a cause that only carries the reason is not said twice
		msg += ": " + e.Cause.Error()
	}
	return msg
}

func (e *ToolUnavailableError) Unwrap() []error {
	if e.Cause == nil {
		return []error{ErrToolUnavailable}
	}
	return []error{ErrToolUnavailable, e.Cause}
}

// ErrCorrectiveRefusal marks a refusal that carries the answer the call was checked against: a draft whose fields the tool's real answer does not
// hold, refused with that answer so the model can correct it. It is guidance, not a failure of the tool, so the agent loop does not count it with the
// consecutive failures; it bounds how often one tool may be revised instead (revisionsPerTool).
var ErrCorrectiveRefusal = errors.New("refused with guidance")

// CorrectiveRefusal is ErrCorrectiveRefusal with the refusal's words; its text reads as any failed tool's does.
type CorrectiveRefusal struct{ Text string }

func (e *CorrectiveRefusal) Error() string { return "tool execution error: " + e.Text }

// Is makes errors.Is(err, ErrCorrectiveRefusal) true.
func (e *CorrectiveRefusal) Is(target error) bool { return target == ErrCorrectiveRefusal }

// SetupKind says what the owner could grant to let a refused tool call go through.
type SetupKind string

// SetupScanRange: the call named addresses outside the declared scan ranges (or none are declared).
const SetupScanRange SetupKind = "scan_range"

// SetupFolder: a file tool named a place outside the workspace and the granted folders, or wrote where a folder is granted for reading.
const SetupFolder SetupKind = "folder"

// SetupNeeded is a refusal the owner alone can fix, as data the chat can offer a button for. It carries what a tool parsed from the
// request, never text the model wrote: Targets are canonical blocks the request named literally (an address or a block, never a name
// it asked to be resolved), or none when the request named nothing that could be added. It wraps the refusal, so errors.Is still
// matches the sentinel. Only the owner's own click, with the passphrase, widens anything. For a folder, Targets is the one real folder
// found on disk (never the model's own spelling) and Mode is what the refused call needed: read or write.
type SetupNeeded struct {
	Kind    SetupKind
	Targets []string
	Mode    GrantMode
	Cause   error
}

func (e *SetupNeeded) Error() string { return e.Cause.Error() }
func (e *SetupNeeded) Unwrap() error { return e.Cause }

// SetupDraft is a checked proposal for an automation, as the card shows it. Every field was validated by the tool before it got here.
type SetupDraft struct {
	Name    string        `json:"name"`
	Task    string        `json:"task"`
	Trigger TriggerConfig `json:"trigger"`
	Tools   []string      `json:"tools"`
	Notes   []string      `json:"notes,omitempty"`
}

// ToolCardResult is what a stack's tool returns when it asks the chat to show the owner a card (stacksdk.ToolCard): the text the model reads,
// and the card's kind and data, which the loop sends to an attended web chat only and never gives the model.
type ToolCardResult struct {
	Text string
	Kind string
	Data json.RawMessage
}

// DraftResult is what draft_setup returns: the text the model reads and the draft the owner is offered as a card. The loop sends the
// card (an attended web chat only) and gives the model only the text.
type DraftResult struct {
	Text  string
	Draft SetupDraft
}

// NextStep is one follow-up the owner is offered under the answer after a chat. Label is what the chip says; Prompt is what a tap puts
// in the message box (never sent by itself). Both are fixed sentences in code filled with typed values only (an address, a port number,
// a scan mode, a check's own title), never text a device, a page or the model wrote (ADR-0095).
type NextStep struct {
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
}

// DeviceStanding is what the program knows of a device: approved by the operator, not yet approved, or not on the device list.
type DeviceStanding string

const (
	StandingKnown    DeviceStanding = "known"
	StandingNew      DeviceStanding = "new"
	StandingUnlisted DeviceStanding = "unlisted"
)

// Valid reports whether s is one of the standings.
func (s DeviceStanding) Valid() bool {
	return s == StandingKnown || s == StandingNew || s == StandingUnlisted
}

// StepDevice is a device a tool's result named: an address that parsed, its standing and a class from the closed table (or none).
type StepDevice struct {
	Address  string
	Standing DeviceStanding
	Class    string
}

// StepPort is an open port or a finding on one device's port. From is the tool that found it, set by the code that records the run
// (nextsteps.Run.Add), never by the tool.
type StepPort struct {
	Address string
	Port    int
	From    string
}

// StepCheck is a finding of a check, by its id and the program's own title for it. From is the tool that found it, set like StepPort's.
type StepCheck struct {
	ID    string
	Title string
	From  string
}

// StepScan is a chat scan's mode and its targets written back in canonical form (addresses and blocks only). ServicesRead is true for a
// mode that read services (services, checks), so a services scan of the same targets would go no further.
type StepScan struct {
	Mode         string
	Scope        string
	ServicesRead bool
}

// StepServiceKind is what kind of the owner's services one is: an MCP server or an HTTP source (ADR-0099).
type StepServiceKind string

const (
	StepServiceMCP  StepServiceKind = "mcp"
	StepServiceHTTP StepServiceKind = "http"
)

// Valid reports whether k is one of the kinds.
func (k StepServiceKind) Valid() bool { return k == StepServiceMCP || k == StepServiceHTTP }

// StepService is one of the owner's services as next steps see it (ADR-0100): the name the owner saved, the tools the chat is offered for
// it, an HTTP source's saved read names, and whether a dashboard panel may read it. Every name was typed by the owner and checked when it
// was saved; a server's own text (a tool's description, a read's words) is never here.
type StepService struct {
	Kind  StepServiceKind
	Name  string
	Tools []string
	Reads []string
	// Cut is the saved reads whose last chat call was too large for the chat; a step offers to redraft one (ADR-0106).
	Cut   []string
	Panel bool
}

// StepFacts are the typed values a tool's result held that a next step may name. Each was parsed or comes from a table in code; none is
// text a device, a page, a file or the model wrote.
type StepFacts struct {
	Devices []StepDevice
	Ports   []StepPort
	Checks  []StepCheck
	// Scan is set after a chat scan whose targets were all addresses or blocks.
	Scan *StepScan
}

// Empty reports whether f holds nothing.
func (f StepFacts) Empty() bool {
	return len(f.Devices) == 0 && len(f.Ports) == 0 && len(f.Checks) == 0 && f.Scan == nil
}

// FactsResult is a tool result with facts: the text the model reads and the values next steps may be built from. The loop gives the
// model only the text and keeps the facts for the end of an attended web chat (ADR-0095). Any tool may return it.
type FactsResult struct {
	Text  string
	Facts StepFacts
}

// WithFacts is a tool's result with its facts when someone may be offered next steps: not an unattended run, not a connector chat, and
// only when there are facts. Otherwise it is the plain text.
func WithFacts(ctx context.Context, text string, facts StepFacts) any {
	if facts.Empty() || IsUnattendedRun(ctx) || OriginConnector(ctx) != "" {
		return text
	}
	return FactsResult{Text: text, Facts: facts}
}

// UnavailableReason is the short reason a ToolUnavailableError in err's chain carries, or err's own text when there is
// none. Warnings shown to the operator use it.
func UnavailableReason(err error) string {
	var unavailable *ToolUnavailableError
	if errors.As(err, &unavailable) && unavailable.Reason != "" {
		return unavailable.Reason
	}
	return err.Error()
}

// Tool Names
const (
	// Terminal
	ToolTerminalExecute = "execute_terminal_command"

	// Search
	ToolInternetSearch = "internet_search"

	// Communication
	ToolNotifyUser = "notify_user"

	// Reminders
	ToolScheduleReminder = "schedule_reminder"
	ToolListReminders    = "list_reminders"
	ToolCancelReminder   = "cancel_reminder"

	// Newsroom (the Newsroom stack's watches; attended chat only)
	ToolNewsroomFollow  = "newsroom_follow"
	ToolNewsroomWatches = "newsroom_watches"

	// ToolPlacesNearby finds what is around the owner, or around a place they name, and shows it on a map (the Places stack; attended chat only).
	ToolPlacesNearby = "places_nearby"
	// ToolPlaceDetails says what is known of one place: address, opening hours, website, and what an encyclopedia writes of it (the Places stack; attended chat only).
	ToolPlaceDetails = "place_details"

	// FileSystem
	ToolFileRead      = "read_file"
	ToolFileWrite     = "write_file"
	ToolFileAppend    = "append_file"
	ToolFileEditBlock = "edit_file_block"
	ToolDirectoryList = "list_directory"

	// Network
	ToolNetworkFetch = "fetch_url"
	ToolNetworkScan  = "network_scan" // the netaudit category
	ToolNetworkInfo  = "get_network_info"
	// ToolNetworkFindings reads the saved result of the network audit; it reaches no network (the netfindings category).
	ToolNetworkFindings = "network_findings"
	// ToolRadioDigest reads what the Radio stack's listening has found: counts and fixed wording, no address and no name (the netfindings category).
	ToolRadioDigest = "radio_digest"
	// ToolHostCheck is a quick, read-only look at the computer the service runs on, compared with the first look an audit took. It changes
	// nothing and is offered in attended chat only (the netfindings category).
	ToolHostCheck = "host_check"
	// ToolAgentSecrets looks in the run's own workspace for key- or token-shaped text that agents wrote, by place and kind only. It changes
	// nothing and is offered in attended chat only (the netfindings category).
	ToolAgentSecrets = "agent_secrets_check"
	// ToolTopProcesses reads what is using this computer's CPU and memory now: the machine and the processes that use the most, by short name
	// only. It changes nothing and is offered in attended chat only (the system category).
	ToolTopProcesses = "top_processes"
	// ToolDiskUsage reads how full each mounted volume of this computer is: mount, size, free space and percent used. It changes nothing, names
	// no file or folder, and is offered in attended chat only (the system category).
	ToolDiskUsage = "disk_usage"
	// ToolWeather reads the saved place's forecast from the one weather service (ADR-0092): the next hours and days, or why there is none. It
	// changes nothing and names neither the place nor its coordinates (the system category).
	ToolWeather = "weather"
	// ToolScheduleFollowUp makes a note to itself the assistant acts on later (ADR-0117): the core keeps the task and the Reminders stack keeps only a timer.
	ToolScheduleFollowUp = "schedule_followup"
	// ToolProposeGoal suggests a standing goal to the owner (an outcome the assistant works at over days). It saves a proposal the owner confirms
	// on the Reminders page and starts nothing itself. Attended chat only.
	ToolProposeGoal = "propose_goal"
	// ToolReportGoalProgress is how a goal's own run reports what it did and found. It is offered to a goal's run alone, never to a chat.
	ToolReportGoalProgress = "report_goal_progress"
	// ToolAuditStart starts one of the owner's network audits now, with the settings and ranges it already has. It is offered in attended chat
	// only (the netaudit category: it scans the local network).
	ToolAuditStart = "audit_start"

	// Security/Admin
	ToolApplyGuardrails = "security_guardrails"

	// Memory
	ToolMemorySearch = "memory_search"
	ToolMemoryUpdate = "memory_update"
	ToolMemoryForget = "memory_forget"
	// ToolSessionSearch searches the words of this workspace's past conversations (the operator's own chats only).
	ToolSessionSearch = "session_search"

	// Automation (unattended runs only)
	ToolAutomationJournal = "automation_journal"

	// System
	ToolSystemError = "system_error"
	// ToolCapabilities lists every tool with whether it is on and how to turn it on; it only reads (Feature Builder Tier A).
	ToolCapabilities = "capabilities"
	// ToolDraftSetup checks a proposed automation against what an unattended run may do and returns it as a draft. It saves nothing: only the
	// owner's own Save does (Feature Builder Tier A, A6).
	ToolDraftSetup = "draft_setup"
	// ToolAskOwner puts one question with a few choices to the owner and ends the turn; their next message is the answer (ADR-0176).
	ToolAskOwner = "ask_owner"

	// Delegation: hand questions to sub-agents that run on a cloud model and return a summary
	ToolDelegate = "delegate_task"
)

// Tool Categories
const (
	CategoryTerminal      = "terminal"
	CategorySearch        = "search"
	CategoryCommunication = "communication"
	CategoryFileSystem    = "filesystem"
	CategoryNetwork       = "network"
	CategoryNetaudit      = "netaudit"
	// CategoryNetFindings is reading what the network audit saved (and, for host_check, a quick read-only look at this computer). It is apart from CategoryNetaudit (scanning) so the
	// unattended auditor, whose job is to scan, is not handed the read tool and its schema.
	CategoryNetFindings = "netfindings"
	CategoryGlobal      = "security"
	CategoryMemory      = "memory"
	CategoryReminders   = "reminders"
	CategoryNewsroom    = "newsroom"
	CategoryPlaces      = "places"
	CategoryAutomation  = "automation"
	CategorySystem      = "system"
	// CategoryDelegation is governed by a profile's delegates list, not by its tools list.
	CategoryDelegation = "delegation"
	// CategoryGeneral labels a tool outside the built-in table (an MCP tool); it is not a category a profile can name.
	CategoryGeneral = "general"
)

// Tool error message format strings (use with ToolFileWrite / ToolFileAppend via fmt.Sprintf).
const (
	ToolMissingForAppendMsg = "file does not exist: use %s first, then %s to add more content"
	ToolMissingForEditMsg   = "file does not exist: use %s to create it, or verify the path"
	// ToolEscapedMarkupMsg is the refusal of markup whose tags are written as HTML entities (&lt;svg&gt;): such a file is not
	// markup. Use with the file name.
	ToolEscapedMarkupMsg = "%s was not written: its content has entity-escaped tags (&lt; and &gt;) and no < at all, so it is not valid markup; send the whole file again with raw < and > characters, no entities for tags"
)

// CategoryOf returns the category a tool belongs to, or CategoryGeneral for a tool outside the built-in table.
func CategoryOf(toolName string) string {
	if category, ok := index.categoryByTool[toolName]; ok {
		return category
	}
	return CategoryGeneral
}

// ToolCategories lists every built-in tool category, sorted.
func ToolCategories() []string {
	out := make([]string, 0, len(index.toolsByCategory))
	for category := range index.toolsByCategory {
		out = append(out, category)
	}
	sort.Strings(out)
	return out
}

// ToolsInCategory returns the tool names of a category (nil for an unknown one). The slice is a copy.
func ToolsInCategory(category string) []string {
	return append([]string(nil), index.toolsByCategory[category]...)
}

// IsToolCategory reports whether category names a built-in tool category.
func IsToolCategory(category string) bool {
	_, ok := index.toolsByCategory[category]
	return ok
}
