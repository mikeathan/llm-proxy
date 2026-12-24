package capabilities

import (
	"fmt"
	"strings"
	"time"

	"llm-proxy/models"
)

// The panel is what the owner reads on the assistant screen: the same facts the capabilities tool gives the model, grouped into areas
// a person recognises, each line ready, waiting on the owner, or off. It reads and grants nothing: a line that waits on the owner says what
// to do and where, and only the owner's own click, with the passphrase, widens anything (Feature Builder Tier A, G2).

// Status is where one line of the panel stands.
type Status string

const (
	StatusReady    Status = "ready"
	StatusNeedsYou Status = "needs_you"
	StatusOff      Status = "off"
)

// maxFoldersShown caps the granted folders named on the one line that lists them.
const maxFoldersShown = 2

// offFix is said when a tool is hidden for no reason this package knows.
const offFix = "Not available in this chat."

// Where the fix for a line lives, for the screen to link to. The names are the screen's own routes, never a path.
const (
	FixToGrants     = "workspace_grants"
	FixToScanRanges = "scan_ranges"
	FixToProfiles   = "scan_profiles"
	FixToGuardrails = "guardrails"
	FixToSearch     = "search"   // Settings, Search: the provider
	FixToSecurity   = "security" // Settings, Sandboxing: the agent network switch
	// FixToWorkspaceGuardrails is the workspace's own guardrail override (Workspace, Settings), not the app-wide page.
	FixToWorkspaceGuardrails = "workspace_guardrails"
)

// Item is one thing the assistant can do, in words for a person. Tool is the id of the tool behind it, for the small line under the label.
type Item struct {
	Label  string `json:"label"`
	Tool   string `json:"tool,omitempty"`
	Status Status `json:"status"`
	Detail string `json:"detail,omitempty"`
	Fix    string `json:"fix,omitempty"`
	// Try is a sentence the owner can send as it stands (or finish: it ends in a space when it wants more), fixed wording in code and never
	// model text. Only a ready line has one.
	Try string `json:"try,omitempty"`
	// More are other sentences worth trying on a ready line, worded like Try: fixed ones, the services area's, and ones built from the
	// owner's own data (ADR-0101).
	More []Hint `json:"more,omitempty"`
	// Sources are the services the line works on, for a line that is about the owner's sources (the script line), each with its kind.
	Sources []SourceChip `json:"sources,omitempty"`
	// Note is one fixed line under the ideas, outside their fold (what the line cannot do). Notice is a short sentence on a ready line about
	// something the owner can still set up (an MCP server with no saved read); FixTo then says where.
	Note   string `json:"note,omitempty"`
	Notice string `json:"notice,omitempty"`
	// FixTo says where the fix is made (one of the FixTo constants), so the screen can offer a link; empty when there is nowhere to go.
	FixTo string `json:"fix_to,omitempty"`
}

// SourceChip is one source named on a line: its name and kind (an HTTP source or an MCP server), and a sentence to finish about it. Fixed wording around
// the owner's own names.
type SourceChip struct {
	Name string `json:"name"`
	Kind string `json:"kind"`
	Say  string `json:"say"`
}

// Area is one group of items.
type Area struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Items   []Item `json:"items"`
}

// Panel is the areas (the first is what the assistant can build, then those of the tool catalog that have something to offer, the last the
// owner's services) and how many lines stand where.
type Panel struct {
	Areas    []Area `json:"areas"`
	Ready    int    `json:"ready"`
	NeedsYou int    `json:"needs_you"`
	Off      int    `json:"off"`
	// Look is what is worth a look now, from the owner's own data: a failed run, new findings, new devices (ADR-0101).
	Look []Look `json:"look,omitempty"`
	// Ideas are examples to start from, by what they are for: titles on sentences the areas offer.
	Ideas []IdeaGroup `json:"ideas,omitempty"`
	// Asked is what the owner asked the assistant to set up that it could not, most often first: the request log in plain words.
	Asked []Asked `json:"asked,omitempty"`
}

// Asked is one line of the request log.
type Asked struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
	// FixTo is where a refused tool is turned on, when the panel's own line for it names a place (the same names as Item.FixTo); empty otherwise.
	FixTo string `json:"fix_to,omitempty"`
}

// maxAsked is how many lines of the request log the panel carries.
const maxAsked = 5

// askedLine is a refusal in words for a person. The tool name is shaped like one (RefusalOf), never the request's own text.
func askedLine(r models.DraftRefusal) (string, bool) {
	switch r.Kind {
	case RefusedToolOff:
		return fmt.Sprintf("Needed %s, which is off or only works in your own chat", r.Tool), true
	case RefusedToolUnknown:
		return fmt.Sprintf("Needed %s, which does not exist", r.Tool), true
	case RefusedSchedule:
		return "Needed a schedule it could not read: only cron, interval and manual exist", true
	case RefusedName, RefusedIncomplete:
		return "A setup was left without a usable name, task or tool", true
	}
	return "", false
}

func askedOf(f Facts) []Asked {
	var out []Asked
	for _, r := range f.Refusals {
		if text, ok := askedLine(r); ok && len(out) < maxAsked {
			a := Asked{Text: text, Count: r.Count}
			if r.Kind == RefusedToolOff && f.Fixes[r.Tool] != "" {
				a.FixTo = f.FixTos[r.Tool]
			}
			out = append(out, a)
		}
	}
	return out
}

// Facts is everything the panel is built from. Visible is the set of tools this workspace's chat is actually shown (after every gate and
// guardrail), so a line can never say ready while the model cannot use the tool. Fixes says how to turn on a tool that is hidden.
type Facts struct {
	Workspace      string
	Visible        map[string]bool
	Fixes          map[string]string
	FixTos         map[string]string // where each fix in Fixes is made, when it has a place
	GrantedFolders []string
	DeclaredRanges []string
	Profiles       []Profile
	// Refusals is the request log, most refused first.
	Refusals []models.DraftRefusal
	// Services are the owner's MCP servers and HTTP sources, as the Agents stack reports them (ADR-0099).
	Services []Service
	// Now and the three below are the owner's own data the panel suggests from (ADR-0101): devices first seen lately and not approved
	// (newest first), the latest audit's new findings, and the automations whose latest run failed lately.
	Now        time.Time
	NewDevices []Device
	Findings   *Findings
	FailedRuns []Run
	// Unattended is the tools an unattended run of the workspace is offered: what draft_setup accepts, so the Build area's automation
	// examples never suggest a draft it would refuse.
	Unattended map[string]bool
}

// itemDef is one row of the table. A row with tools is ready when any of them is visible; scope, when set, is the owner's own part (a
// folder granted, a range declared) and returns the detail to show, or the fix when it is missing. The row's area comes from its first
// tool's catalog category (areaOf). more, when set, adds sentences built from the owner's own data to a ready line (ADR-0101).
type itemDef struct {
	label string
	tools []string
	scope func(Facts) (detail, fix string)
	fixTo string // where the owner makes what scope asks for
	try   string // what to say to use it; ends in a space when the owner finishes it
	more  func(Facts) []Hint
}

const (
	areaFiles     = "files"
	areaNetwork   = "network"
	areaComputer  = "computer"
	areaReminders = "reminders"
	areaMemory    = "memory"
	areaNewsroom  = "newsroom"
	areaWeb       = "web"
	areaMessages  = "messages"
	areaTerminal  = "terminal"
)

// panelTable is every line of the catalog areas, in the order they are shown within an area. Words are fixed in code: a tool's
// description is written for the model and is never a line.
var panelTable = []itemDef{
	{label: "Read and change files in the workspace", tools: []string{models.ToolFileRead, models.ToolFileWrite, models.ToolFileEditBlock, models.ToolFileAppend, models.ToolDirectoryList}, try: "List the files in my workspace"},
	{label: "Look in a folder you granted", tools: []string{models.ToolFileRead}, scope: foldersScope, fixTo: FixToGrants, try: "What files are in my granted folders?", more: folderHints},
	{label: "Scan a device or address", tools: []string{models.ToolNetworkScan}, scope: rangesScope, fixTo: FixToScanRanges, try: "Scan my network for devices", more: deviceHints},
	{label: "Read what the last audit found", tools: []string{models.ToolNetworkFindings}, try: "What did the last network audit find?", more: findingHints},
	{label: "Start my network audit now", tools: []string{models.ToolAuditStart}, try: "Start my network audit now"},
	{label: "Show this computer's network", tools: []string{models.ToolNetworkInfo}, try: "What is my network setup?"},
	{label: "Hear what the radio picked up", tools: []string{models.ToolRadioDigest}, try: "What has the radio heard lately?", more: radioHints},
	{label: "Check this computer for changes", tools: []string{models.ToolHostCheck}, try: "Check this computer for changes", more: hostCheckHints},
	{label: "Look for secrets in agent files", tools: []string{models.ToolAgentSecrets}, try: "Look for secrets in agent files"},
	{label: "See what uses CPU and memory", tools: []string{models.ToolTopProcesses}, try: "What is using my memory?", more: processHints},
	{label: "See how full my disks are", tools: []string{models.ToolDiskUsage}, try: "Is my disk getting full?"},
	{label: "Weather at my place", tools: []string{models.ToolWeather}, try: "Will it rain today?", more: weatherHints},
	{label: "Remind me at a time", tools: []string{models.ToolScheduleReminder}, try: "Remind me in 10 minutes to ", more: fixedHints("Remind me tomorrow at 9 to ", "Remind me every Monday at 9 to ")},
	{label: "Come back to it later", tools: []string{models.ToolScheduleFollowUp}, try: "Check again tomorrow morning and tell me what you find: "},
	{label: "Work at a goal over days", tools: []string{models.ToolProposeGoal}, try: "I want you to work on this over the next few days and tell me what you find: "},
	{label: "List my reminders", tools: []string{models.ToolListReminders}, try: "List my reminders", more: weeklyReviewHints},
	{label: "Cancel a reminder", tools: []string{models.ToolCancelReminder}, try: "Cancel my reminder about "},
	{label: "Recall what I remember", tools: []string{models.ToolMemorySearch}, try: "What do you remember about ", more: recallHints},
	{label: "Find an earlier chat", tools: []string{models.ToolSessionSearch}, try: "Find the chat where we talked about "},
	{label: "Forget something", tools: []string{models.ToolMemoryForget}, try: "Forget that "},
	{label: "List the news you follow", tools: []string{models.ToolNewsroomWatches}, try: "What news am I following?"},
	{label: "Follow news about a topic", tools: []string{models.ToolNewsroomFollow}, try: "Follow the news about "},
	{label: "Find what is around me", tools: []string{models.ToolPlacesNearby}, try: "What is interesting around me?"},
	{label: "Look up a place", tools: []string{models.ToolPlaceDetails}, try: "When does this place open, and what is it known for: "},
	{label: "Search the web", tools: []string{models.ToolInternetSearch}, try: "Search the web for ", more: searchHints},
	{label: "Read a web page", tools: []string{models.ToolNetworkFetch}, try: "Read the page at ", more: fetchHints},
	{label: "Send me a message", tools: []string{models.ToolNotifyUser}, try: "Send me a message saying "},
	{label: "Run a command on this computer", tools: []string{models.ToolTerminalExecute}, try: "Run the command "},
}

// notOnPanel are the built-in tools no line names, each with why. A test fails for a catalog tool that is neither on a line nor here.
var notOnPanel = map[string]string{
	models.ToolApplyGuardrails:    "it only narrows what the assistant may do; the owner's own guardrails are in Settings",
	models.ToolAutomationJournal:  "an automation's own bookkeeping",
	models.ToolReportGoalProgress: "a goal's own check reports with it; a chat is never offered it",
	models.ToolSystemError:        "the assistant reporting a fault, never something to ask for",
	models.ToolCapabilities:       "this panel is its view for the owner",
	models.ToolDraftSetup:         "the Build area's automation line",
	models.ToolAskOwner:           "the assistant asking you something, never something to ask for",
	models.ToolDelegate:           "a helper agent the assistant hands work to, set by an agent profile",
	models.ToolMemoryUpdate:       "the assistant saving what it learned; Recall and Forget are the owner's side",
}

// categoryArea is the area of each catalog category the panel shows; toolArea overrides it for a tool whose category spans two areas.
var categoryArea = map[string]string{
	models.CategoryFileSystem:    areaFiles,
	models.CategoryNetwork:       areaNetwork,
	models.CategoryNetaudit:      areaNetwork,
	models.CategoryNetFindings:   areaNetwork,
	models.CategoryReminders:     areaReminders,
	models.CategoryMemory:        areaMemory,
	models.CategoryNewsroom:      areaNewsroom,
	models.CategorySearch:        areaWeb,
	models.CategoryPlaces:        areaWeb,
	models.CategoryCommunication: areaMessages,
	models.CategoryTerminal:      areaTerminal,
}

var toolArea = map[string]string{
	models.ToolHostCheck:    areaComputer,
	models.ToolAgentSecrets: areaComputer,
	models.ToolTopProcesses: areaComputer,
	models.ToolDiskUsage:    areaComputer,
	models.ToolNetworkFetch: areaWeb,
	models.ToolWeather:      areaWeb,
}

// areaOf is where a row is shown: its first tool's override, else its category's area.
func (d itemDef) areaOf() string {
	if a, ok := toolArea[d.tools[0]]; ok {
		return a
	}
	return categoryArea[models.CategoryOf(d.tools[0])]
}

var areaTitles = []struct{ id, title string }{
	{areaNetwork, "Network"},
	{areaFiles, "Files"},
	{areaComputer, "This computer"},
	{areaReminders, "Reminders"},
	{areaMemory, "Memory"},
	{areaNewsroom, "Newsroom"},
	{areaWeb, "The web"},
	{areaMessages, "Messages"},
	{areaTerminal, "Terminal"},
}

func foldersScope(f Facts) (string, string) {
	if len(f.GrantedFolders) == 0 {
		return "", "Grant a folder under Workspace, Settings, Granted folders."
	}
	shown := f.GrantedFolders
	more := 0
	if len(shown) > maxFoldersShown {
		shown, more = shown[:maxFoldersShown], len(shown)-maxFoldersShown
	}
	detail := strings.Join(shown, ", ")
	if more > 0 {
		detail += fmt.Sprintf(" and %d more", more)
	}
	return detail, ""
}

func rangesScope(f Facts) (string, string) {
	if len(f.DeclaredRanges) == 0 {
		return "", "Add a scan range in Network settings. Until then nothing is scanned."
	}
	return "ranges: " + strings.Join(f.DeclaredRanges, ", "), ""
}

// BuildPanel groups the facts into the areas. It is pure: the same facts give the same panel.
func BuildPanel(f Facts) Panel {
	items := map[string][]Item{}
	for _, d := range panelTable {
		area := d.areaOf()
		items[area] = append(items[area], d.item(f))
	}
	for _, p := range f.Profiles {
		if !p.On {
			items[areaNetwork] = append(items[areaNetwork], Item{Label: p.Label, Status: StatusOff, Fix: p.Fix, FixTo: FixToProfiles})
		}
	}
	panel := Panel{Asked: askedOf(f), Areas: []Area{buildArea(f)}, Look: lookOf(f)}
	for _, a := range areaTitles {
		if worthShowing(items[a.id]) {
			panel.Areas = append(panel.Areas, Area{ID: a.id, Title: a.title, Summary: summaryOf(a.id, f), Items: items[a.id]})
		}
	}
	panel.Areas = append(panel.Areas, servicesArea(f))
	panel.Ideas = ideasOf(panel.Areas)
	for _, a := range panel.Areas {
		for _, it := range a.Items {
			panel.count(it.Status)
		}
	}
	return panel
}

// statusWords is how a line's status reads in plain text, for a chat that cannot show the panel.
var statusWords = map[Status]string{StatusReady: "Ready", StatusNeedsYou: "Needs you", StatusOff: "Not available"}

// RenderPanel is the panel as text for a connector chat: one block per area, one line per item, the fix after a line that has one. A
// connector's message goes out of the house, so brief leaves each area's summary off: it names the workspace, the scan ranges and the
// number of granted folders.
func RenderPanel(p Panel, brief bool) string {
	var b strings.Builder
	if !brief {
		renderLook(&b, p.Look)
	}
	for _, a := range p.Areas {
		if brief {
			fmt.Fprintf(&b, "%s\n", a.Title)
		} else {
			fmt.Fprintf(&b, "%s (%s)\n", a.Title, a.Summary)
		}
		for _, it := range a.Items {
			fmt.Fprintf(&b, "- %s: %s", statusWords[it.Status], it.Label)
			if it.Fix != "" {
				b.WriteString(". " + it.Fix)
			}
			if it.Try != "" {
				fmt.Fprintf(&b, ". Say: %q", strings.TrimSpace(it.Try))
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

func (p *Panel) count(s Status) {
	switch s {
	case StatusReady:
		p.Ready++
	case StatusNeedsYou:
		p.NeedsYou++
	default:
		p.Off++
	}
}

func (d itemDef) item(f Facts) Item {
	it := Item{Label: d.label, Tool: d.tools[0], Status: StatusReady}
	if !d.anyVisible(f) {
		it.Status, it.Fix, it.FixTo = hiddenStatus(d, f)
		return it
	}
	if d.scope != nil {
		detail, fix := d.scope(f)
		if fix != "" {
			it.Status, it.Fix, it.FixTo = StatusNeedsYou, fix, d.fixTo
			return it
		}
		it.Detail = detail
	}
	it.Try = d.try
	if d.more != nil {
		it.More = d.more(f)
	}
	return it
}

// worthShowing is false for an area whose every line is off with nowhere to fix it (ADR-0101): it would only say "not available".
func worthShowing(items []Item) bool {
	for _, it := range items {
		if it.Status != StatusOff || it.FixTo != "" {
			return true
		}
	}
	return false
}

func (d itemDef) anyVisible(f Facts) bool {
	for _, t := range d.tools {
		if f.Visible[t] {
			return true
		}
	}
	return false
}

// hiddenStatus is a tool the chat is not shown: waiting on the owner when something can be done about it, off otherwise.
func hiddenStatus(d itemDef, f Facts) (Status, string, string) {
	for _, t := range d.tools {
		if fix := f.Fixes[t]; fix != "" {
			return StatusNeedsYou, fix, f.FixTos[t]
		}
	}
	return StatusOff, offFix, ""
}

func summaryOf(area string, f Facts) string {
	switch area {
	case areaFiles:
		if n := len(f.GrantedFolders); n > 0 {
			return fmt.Sprintf("%s and %d granted %s", f.Workspace, n, plural(n, "folder", "folders"))
		}
		return f.Workspace + " only"
	case areaNetwork:
		if len(f.DeclaredRanges) == 0 {
			return "no scan ranges yet"
		}
		return "ranges: " + strings.Join(f.DeclaredRanges, ", ")
	case areaComputer:
		return "checks only, never changes"
	case areaMemory:
		return "what you asked it to keep, and earlier chats"
	case areaNewsroom:
		return "the news you follow"
	case areaWeb:
		return "searches and pages"
	case areaMessages:
		return "to you, through your connectors"
	case areaTerminal:
		return "commands on this computer, each one checked"
	default:
		return "in plain words"
	}
}

func plural(n int, one, many string) string {
	if n == 1 {
		return one
	}
	return many
}
