package capabilities

import (
	"fmt"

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
	items := []Item{automationItem(f), panelItem(f), boardItem(f), watchItem(f), scriptItem(f), sourceItem(f)}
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

// scriptExamples are sentences a script over one source's JSON answer can do. They are fixed wording and are sent as they stand when the owner picks
// one, so each asks for a script by name: without the word the model reads the data and ranks it itself. scriptItem puts the owner's own HTTP source in
// the first when one is connected. A script cannot reach the internet or files, takes no input and draws nothing, so nothing here asks for a form, a
// unit converter with typed fields, or this computer's own use (a script reads a source's answer only).
var scriptExamples = []string{
	"Build a script that adds up the amounts by category in %s and shows them as a table",
	"Build a script that shows the percent change between the last two readings from %s",
	"Build a script that joins the two lists in %s on their id and shows the matches",
	"Build a script that ranks the 5 largest items in %s and shows them as a list",
}

// scriptLimit is the one fixed line about what a script cannot do, shown beside the examples.
const scriptLimit = "A script only reshapes what one saved source answers: no internet, no files, no secrets, no typed inputs, and it draws nothing itself. It takes a few minutes to build and you add it from its card."

// scriptItem is "Reshape or compute with a script": the model's request is built into a jailed transform by the core, shown on a card with its
// result before the owner adds it (propose_script_source, ADR-0152).
func scriptItem(f Facts) Item {
	it := Item{Label: "Reshape or compute with a script", Tool: stacksdk.ProposeScriptTool}
	if !f.Visible[stacksdk.ProposeScriptTool] {
		it.Status, it.Fix, it.FixTo = StatusNeedsYou, "Connect a source to reshape under Agents, Tools, and make sure the assistant model is set under Models: a script is built by it.", FixToAgentTools
		return it
	}
	it.Status, it.Try = StatusReady, "Build a script that "
	name := "my source"
	for _, sv := range f.Services {
		// Only an HTTP source: propose_script_source refuses an MCP server's name, though a panel may read one.
		if sv.Kind == ServiceHTTP && sv.Status == ServiceReady && sv.Panel && shown(sv, f) {
			name = sv.Name
			break
		}
	}
	for i, ex := range scriptExamples {
		h := Hint{Say: fmt.Sprintf(ex, name)}
		if i == len(scriptExamples)-1 {
			h.Note = scriptLimit
		}
		it.More = append(it.More, h)
	}
	return it
}
