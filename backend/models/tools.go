package models

import (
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
	if e.Cause != nil {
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

// DraftResult is what draft_setup returns: the text the model reads and the draft the owner is offered as a card. The loop sends the
// card (an attended web chat only) and gives the model only the text.
type DraftResult struct {
	Text  string
	Draft SetupDraft
}

// NextStep is one follow-up the owner is offered under the answer after a tool ran. Label is what the chip says; Prompt is what a tap
// puts in the message box (never sent by itself). Both are the tool's own fixed sentences filled with typed values only (an address,
// a port number, a scan mode), never text a device, a page or the model wrote.
type NextStep struct {
	Label  string `json:"label"`
	Prompt string `json:"prompt"`
}

// StepsResult is a tool result with next steps: the text the model reads and the steps the owner is offered as chips. The loop sends
// the chips (an attended web chat only) and gives the model only the text. Any tool may return it.
type StepsResult struct {
	Text  string
	Steps []NextStep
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
