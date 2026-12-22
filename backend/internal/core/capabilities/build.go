package capabilities

import (
	"fmt"
	"regexp"
	"strings"

	"llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// The Build area (Feature Builder discoverability plan, D1): what the assistant can draft for the owner to check before anything is saved, an
// automation, a dashboard panel or a source. It comes first, so the Feature Builder is the first thing the owner sees. Each line is ready only
// when the chat is shown the draft tool behind it, and every sentence is fixed wording in code around the owner's own service names.

// AreaBuild is the Build area's id.
const AreaBuild = "build"

// maxPanelExamples caps the services named in the panel line's examples.
const maxPanelExamples = 2

// buildExample is a sentence worth trying on the automation line. It is offered only when an unattended run of the workspace is offered the
// tool it needs (Facts.Unattended), which is what draft_setup checks: a chat-only tool such as host_check would be refused every time.
type buildExample struct {
	tool, text string
}

var automationExamples = []buildExample{
	{models.ToolNetworkScan, "Scan my network every night at 2"},
	{models.ToolNetworkFindings, "Every morning at 8, tell me what the last network audit found"},
}

func buildArea(f Facts) Area {
	items := []Item{automationItem(f), panelItem(f), boardItem(f), widgetItem(f), watchItem(f), scriptItem(f), sourceItem(f)}
	return Area{ID: AreaBuild, Title: "Build with the assistant", Summary: "drafts you check before anything is saved", Items: items}
}

func automationItem(f Facts) Item {
	it := Item{Label: "Set up an automation", Tool: models.ToolDraftSetup}
	if !f.Visible[models.ToolDraftSetup] {
		it.Status, it.Fix, it.FixTo = hiddenStatus(itemDef{tools: []string{models.ToolDraftSetup}}, f)
		return it
	}
	it.Status, it.Try = StatusReady, "Set up an automation that "
	for _, ex := range automationExamples {
		if f.Unattended[ex.tool] {
			it.More = append(it.More, Hint{Say: ex.text})
		}
	}
	return it
}

func panelItem(f Facts) Item {
	it := Item{Label: "Make a dashboard panel", Tool: stacksdk.ProposePanelTool}
	if !f.Visible[stacksdk.ProposePanelTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Connect a service a panel may read (an HTTP source, or an MCP server set to Allow) under Agents, Tools.", FixToAgentTools
		if f.Visible[models.ToolWeather] {
			it.Fix += " The weather already has its own Weather card on the dashboard; a panel can add it beside a service once one is connected."
		}
		return it
	}
	it.Status, it.Try = StatusReady, "Make a dashboard panel that shows "
	if f.Visible[models.ToolWeather] {
		it.More = append(it.More, Hint{Say: weatherPanelSay})
	}
	for _, sv := range f.Services {
		if len(it.More) == maxPanelExamples {
			break
		}
		if sv.Status == ServiceReady && sv.Panel && shown(sv, f) {
			it.More = append(it.More, Hint{Say: "Make a dashboard panel from " + sv.Name})
		}
	}
	return it
}

// boardItem is "Make a dashboard board": several panels laid out in sections, drafted at once (propose_board).
func boardItem(f Facts) Item {
	it := Item{Label: "Make a dashboard board", Tool: stacksdk.ProposeBoardTool}
	if !f.Visible[stacksdk.ProposeBoardTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Connect a service a panel may read under Agents, Tools. A board is several panels laid out together.", FixToAgentTools
		return it
	}
	it.Status, it.Try = StatusReady, "Make a board with "
	it.More = []Hint{{Say: "Make a board for my home network with its numbers in two columns"}}
	return it
}

// widgetItem is "Make a widget": something to use on the dashboard, a calculator or a game, built by the core and tried on its card (propose_widget,
// ADR-0159).
func widgetItem(f Facts) Item {
	it := Item{Label: "Make a widget", Tool: stacksdk.ProposeWidgetTool}
	if !f.Visible[stacksdk.ProposeWidgetTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Switch panels on under Agents, Tools, Panels. The assistant model builds widgets, so one must be set under Models.", FixToAgentTools
		return it
	}
	it.Status, it.Try, it.Note = StatusReady, "Build a widget: ", "Runs in a closed frame: no internet, and only the readings you approve. Takes a few minutes; try it on its card before you add it."
	it.More = []Hint{{Say: "Build a widget: a calculator with a history of the last sums"}, {Say: "Build a widget: a unit converter for length, weight and temperature"},
		{Say: "Build a widget: a focus timer with work and break rounds"}, {Say: "Build a widget: a rotating 3D globe drawn on a canvas"}}
	return it
}

// watchItem is "Watch a number": a message when a number of a connected service, or of this computer, crosses a line (propose_watch).
func watchItem(f Facts) Item {
	it := Item{Label: "Watch a number", Tool: stacksdk.ProposeWatchTool}
	if !f.Visible[stacksdk.ProposeWatchTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Connect a service with a number to watch under Agents, Tools, or switch the Agents stack on.", FixToAgentTools
		return it
	}
	it.Status, it.Try = StatusReady, "Tell me when "
	it.More = []Hint{{Say: "Tell me when the disk is over 80%"}, {Say: "Tell me when memory is over 90%"}}
	return it
}

func sourceItem(f Facts) Item {
	it := Item{Label: "Connect a service (HTTP source)", Tool: stacksdk.ProposeSourceTool}
	if !f.Visible[stacksdk.ProposeSourceTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Switch HTTP sources on under Agents, Tools.", FixToAgentTools
		return it
	}
	it.Status, it.Try = StatusReady, "Set up a source for my "
	return it
}

// scriptFallbacks are the sentences offered when none of the owner's reads suggests a better one. They are fixed wording, sent as they stand when the owner
// picks one, so each asks for a script by name: without the word the model reads the data and ranks it itself. A script sees one answer of one saved
// read, never an earlier one, so nothing here asks for a change over time ("the last two readings"), a form, a unit converter with typed fields, or this
// computer's own use. %s is the owner's own HTTP source.
var scriptFallbacks = []string{
	"Build a script that adds up the amounts by category in %s and shows them as a table",
	"Build a script that ranks the 5 largest items in %s and shows them as a list",
	"Build a script that joins the two lists in %s on their id and shows the matches",
}

// scriptIdea is a kind of request a read's own saved description (its name and "about" line) suggests, and the sentence for it. The first %s is the read, the
// second the source. Every one is answerable from one answer of the read, which is what a script has.
type scriptIdea struct {
	// words are the beginnings of the words that suggest it: "size" matches "sizes" but "plays" does not match "displays".
	words *regexp.Regexp
	say   string
}

func idea(say string, words ...string) scriptIdea {
	return scriptIdea{words: regexp.MustCompile(`(?i)\b(?:` + strings.Join(words, "|") + `)`), say: say}
}

// scriptIdeas are in order of how much they are worth offering first. A read gives at most one example, and an idea is used once per source, so the list
// does not repeat itself.
var scriptIdeas = []scriptIdea{
	idea("Build a script that ranks the 5 largest by size in the %s read of %s and shows them as a list", "size", "bytes", "storage", "space"),
	idea("Build a script that ranks the 5 most played in the %s read of %s and shows them as a list", "play count", "plays", "most played", "last played"),
	idea("Build a script that counts the episodes of each show in the %s read of %s and shows the top 5 as a table", "season", "episode"),
	idea("Build a script that lists the 5 highest rated in the %s read of %s with their ratings", "rating", "score"),
	idea("Build a script that counts the entries by level or type in the %s read of %s and shows them as a table", "logs", "log lines", "events", "alerts"),
	idea("Build a script that shows the average, the best and the worst day in the %s read of %s as a table", "last 7", "week", "daily", "nights"),
	idea("Build a script that lists the %s read of %s with just the name and the state of each, as a table", "device", "client", "downloader", "container", "stack"),
	idea("Build a script that counts how many there are per year in the %s read of %s and shows the busiest 5 years", "movie", "film"),
}

// The script line offers at least minScriptExamples sentences (fixed ones fill what the owner's reads do not suggest) and at most maxScriptExamples; the
// screen shows the first few and folds the rest behind a Show more.
const (
	minScriptExamples = 4
	maxScriptExamples = 6
	maxScriptSources  = 8
)

// scriptSayings are the sentences for the owner's HTTP sources: one idea per read, taken in turns across the sources so each one's best idea shows before any
// one source's second. A read with no saved description says nothing about what it holds, so it suggests nothing.
func scriptSayings(f Facts) []string {
	var perSource [][]string
	for _, sv := range f.Services {
		// Only what the stack says a script may be built over now (an HTTP source's reads, an MCP server's saved reads on Allow): the menu then
		// cannot offer a line that propose_script_source refuses (ADR-0154).
		if scriptable(sv) {
			perSource = append(perSource, sourceSayings(sv))
		}
	}
	var out []string
	for round := 0; len(out) < maxScriptExamples; round++ {
		added := false
		for _, says := range perSource {
			if round < len(says) && len(out) < maxScriptExamples {
				out = append(out, says[round])
				added = true
			}
		}
		if !added {
			break
		}
	}
	return out
}

// scriptSources are the sources a script can be built over, each with its kind and a sentence to finish from its first read, so the screen can
// name them as chips. Only what the stack marked scriptable; at most maxScriptSources.
func scriptSources(f Facts) []SourceChip {
	var out []SourceChip
	for _, sv := range f.Services {
		if len(out) == maxScriptSources {
			break
		}
		if scriptable(sv) {
			say := fmt.Sprintf("Build a script over %s that ", sv.Name) // an MCP server with no saved read: the script takes the calls the assistant finds (ADR-0156)
			if len(sv.ScriptReads) > 0 {
				say = fmt.Sprintf("Build a script over the %s read of %s that ", sv.ScriptReads[0].Name, sv.Name)
			}
			out = append(out, SourceChip{Name: sv.Name, Kind: sv.Kind, Say: say})
		}
	}
	return out
}

// scriptable says a script may be built over the service: it is ready and readable by panels, and the stack reported a read of it or it is an MCP
// server (set to Allow, as Panel says), whose calls the assistant finds itself, so no saved read is needed (ADR-0156).
func scriptable(sv Service) bool {
	return sv.Status == ServiceReady && sv.Panel && (len(sv.ScriptReads) > 0 || sv.Kind == ServiceMCP)
}

// sourceSayings are the sentences one source's reads suggest, best first, each idea once.
func sourceSayings(sv Service) []string {
	found := map[int]string{}
	for _, rd := range sv.ScriptReads {
		text := rd.Name + " " + rd.About
		if len(rd.Fields) > 0 {
			text = rd.Name + " " + strings.Join(rd.Fields, " ") // what the read picks, not what its About line hopes for
		}
		for i, id := range scriptIdeas {
			if _, taken := found[i]; !taken && id.words.MatchString(text) {
				found[i] = fmt.Sprintf(id.say, rd.Name, sv.Name)
				break
			}
		}
	}
	var says []string
	for i := range scriptIdeas {
		if say, ok := found[i]; ok {
			says = append(says, say)
		}
	}
	return says
}

// scriptLimit is the one fixed line about what a script cannot do, shown beside the examples.
const scriptLimit = "Reshapes one source's current answer only: no history, internet, files or secrets. Takes a few minutes; add it from its card."

// scriptItem is "Reshape or compute with a script": the model's request is built into a jailed transform by the core, shown on a card with its
// result before the owner adds it (propose_script_source, ADR-0152).
func scriptItem(f Facts) Item {
	it := Item{Label: "Reshape or compute with a script", Tool: stacksdk.ProposeScriptTool}
	if !f.Visible[stacksdk.ProposeScriptTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Connect a source to reshape under Agents, Tools, and make sure the assistant model is set under Models: a script is built by it.", FixToAgentTools
		if gap := scriptGaps(f); gap != "" {
			it.Fix = gap + " Also make sure the assistant model is set under Models: a script is built by it."
		}
		return it
	}
	it.Status, it.Try = StatusReady, "Build a script that "
	says := scriptSayings(f)
	name := "my source"
	for _, sv := range f.Services {
		// A server with no saved read is scriptable but gives no example: a fixed sentence naming it ("rank the largest items in nodeherder") sent the
		// model to query the server itself, so only a source that reported reads is named.
		if scriptable(sv) && len(sv.ScriptReads) > 0 {
			name = sv.Name
			break
		}
	}
	// Fixed sentences fill what the owner's reads did not suggest, so the line always has a few to try.
	for _, ex := range scriptFallbacks {
		if len(says) >= minScriptExamples {
			break
		}
		says = append(says, fmt.Sprintf(ex, name))
	}
	it.Sources = scriptSources(f)
	it.Note = scriptLimit
	if it.Notice = scriptGaps(f); it.Notice != "" {
		it.FixTo = FixToAgentTools
	}
	for _, say := range says {
		it.More = append(it.More, Hint{Say: say})
	}
	return it
}

// scriptGaps says which MCP servers a script is not offered over yet and the step that changes it: ready servers waiting on Allow, at most
// maxScriptGapNames named. Empty when there is none, so a line with nothing to set up says nothing. A server on Allow needs no saved read any more.
func scriptGaps(f Facts) string {
	var allow []string
	for _, sv := range f.Services {
		if sv.Kind == ServiceMCP && sv.Status == ServiceReady && sv.Ask {
			allow = append(allow, sv.Name)
		}
	}
	if len(allow) == 0 {
		return ""
	}
	return nameList(allow) + " (MCP) is built over only when set to Allow: set it under Agents, Tools."
}

// maxScriptGapNames caps the servers one notice names; the rest are counted.
const maxScriptGapNames = 2

func nameList(names []string) string {
	if len(names) <= maxScriptGapNames {
		return strings.Join(names, ", ")
	}
	return fmt.Sprintf("%s and %d more", strings.Join(names[:maxScriptGapNames], ", "), len(names)-maxScriptGapNames)
}
