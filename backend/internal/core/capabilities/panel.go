package capabilities

import (
	"fmt"
	"strings"

	"llm-proxy/models"
)

// The panel is what the owner reads on the assistant screen: the same facts the capabilities tool gives the model, grouped into five areas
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
	// More are other sentences worth trying on a ready line, worded like Try (the services area offers them).
	More []string `json:"more,omitempty"`
	// FixTo says where the fix is made (one of the FixTo constants), so the screen can offer a link; empty when there is nowhere to go.
	FixTo string `json:"fix_to,omitempty"`
}

// Area is one group of items.
type Area struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Summary string `json:"summary"`
	Items   []Item `json:"items"`
}

// Panel is the five areas (the fifth is the owner's services) and how many lines stand where.
type Panel struct {
	Areas    []Area `json:"areas"`
	Ready    int    `json:"ready"`
	NeedsYou int    `json:"needs_you"`
	Off      int    `json:"off"`
	// Asked is what the owner asked the assistant to set up that it could not, most often first: the request log in plain words.
	Asked []Asked `json:"asked,omitempty"`
}

// Asked is one line of the request log.
type Asked struct {
	Text  string `json:"text"`
	Count int    `json:"count"`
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

func askedOf(refusals []models.DraftRefusal) []Asked {
	var out []Asked
	for _, r := range refusals {
		if text, ok := askedLine(r); ok && len(out) < maxAsked {
			out = append(out, Asked{Text: text, Count: r.Count})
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
}

// itemDef is one row of the table. A row with tools is ready when any of them is visible; scope, when set, is the owner's own part (a
// folder granted, a range declared) and returns the detail to show, or the fix when it is missing.
type itemDef struct {
	area, label string
	tools       []string
	scope       func(Facts) (detail, fix string)
	fixTo       string // where the owner makes what scope asks for
	try         string // what to say to use it; ends in a space when the owner finishes it
}

const (
	areaFiles     = "files"
	areaNetwork   = "network"
	areaComputer  = "computer"
	areaReminders = "reminders"
)

var panelTable = []itemDef{
	{area: areaFiles, label: "Read and change files in the workspace", tools: []string{models.ToolFileRead, models.ToolFileWrite, models.ToolFileEditBlock}, try: "List the files in my workspace"},
	{area: areaFiles, label: "Look in a folder you granted", tools: []string{models.ToolFileRead}, scope: foldersScope, fixTo: FixToGrants, try: "What files are in my granted folders?"},
	{area: areaNetwork, label: "Scan a device or address", tools: []string{models.ToolNetworkScan}, scope: rangesScope, fixTo: FixToScanRanges, try: "Scan my network for devices"},
	{area: areaNetwork, label: "Read what the last audit found", tools: []string{models.ToolNetworkFindings}, try: "What did the last network audit find?"},
	{area: areaNetwork, label: "Start my network audit now", tools: []string{models.ToolAuditStart}, try: "Start my network audit now"},
	{area: areaComputer, label: "Check this computer for changes", tools: []string{models.ToolHostCheck}, try: "Check this computer for changes"},
	{area: areaComputer, label: "Look for secrets in agent files", tools: []string{models.ToolAgentSecrets}, try: "Look for secrets in agent files"},
	{area: areaReminders, label: "Remind me at a time", tools: []string{models.ToolScheduleReminder}, try: "Remind me in 10 minutes to "},
}

var areaTitles = []struct{ id, title string }{
	{areaFiles, "Files"},
	{areaNetwork, "Network"},
	{areaComputer, "This computer"},
	{areaReminders, "Reminders"},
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

// BuildPanel groups the facts into the five areas. It is pure: the same facts give the same panel.
func BuildPanel(f Facts) Panel {
	items := map[string][]Item{}
	for _, d := range panelTable {
		items[d.area] = append(items[d.area], d.item(f))
	}
	for _, p := range f.Profiles {
		if !p.On {
			items[areaNetwork] = append(items[areaNetwork], Item{Label: p.Label, Status: StatusOff, Fix: p.Fix, FixTo: FixToProfiles})
		}
	}
	panel := Panel{Asked: askedOf(f.Refusals)}
	for _, a := range areaTitles {
		panel.Areas = append(panel.Areas, Area{ID: a.id, Title: a.title, Summary: summaryOf(a.id, f), Items: items[a.id]})
	}
	panel.Areas = append(panel.Areas, servicesArea(f))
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
	return it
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
