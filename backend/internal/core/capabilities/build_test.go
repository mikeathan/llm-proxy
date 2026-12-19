package capabilities

import (
	"slices"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// The Build area comes first and lists what the assistant can draft for the owner to check: an automation, a dashboard panel, a source.
// Each line is ready only when the chat is shown the tool behind it.
func TestBuildArea_FirstAndFollowsTheDraftTools(t *testing.T) {
	v := visibleAll()
	v[models.ToolDraftSetup] = true
	v[stacksdk.ProposePanelTool] = true
	v[stacksdk.ProposeSourceTool] = true
	unattended := map[string]bool{models.ToolNetworkScan: true, models.ToolNetworkFindings: true}
	p := BuildPanel(Facts{Workspace: "ws", Visible: v, DeclaredRanges: []string{"10.0.0.0/24"}, Unattended: unattended})
	if p.Areas[0].ID != AreaBuild {
		t.Fatalf("the Build area comes first: %s", p.Areas[0].ID)
	}
	for _, label := range []string{"Set up an automation", "Make a dashboard panel", "Connect a service"} {
		if it := item(t, p, AreaBuild, label); it.Status != StatusReady || it.Try == "" {
			t.Errorf("%s: %+v", label, it)
		}
	}
	auto := item(t, p, AreaBuild, "Set up an automation")
	if !slices.Contains(says(auto.More), "Scan my network every night at 2") || len(auto.More) != 2 {
		t.Errorf("examples follow what an unattended run is offered: %v", auto.More)
	}

	delete(v, stacksdk.ProposePanelTool)
	delete(v, stacksdk.ProposeSourceTool)
	delete(unattended, models.ToolNetworkScan)
	p = BuildPanel(Facts{Workspace: "ws", Visible: v, Unattended: unattended})
	panel := item(t, p, AreaBuild, "Make a dashboard panel")
	if panel.Status != StatusNeedsYou || panel.FixTo != FixToAgentTools || panel.Try != "" || !strings.Contains(panel.Fix, "Agents, Tools") {
		t.Errorf("no panel tool: say where a service is connected: %+v", panel)
	}
	if src := item(t, p, AreaBuild, "Connect a service"); src.Status != StatusNeedsYou || src.FixTo != FixToAgentTools {
		t.Errorf("no source tool: %+v", src)
	}
	if auto := item(t, p, AreaBuild, "Set up an automation"); slices.Contains(says(auto.More), "Scan my network every night at 2") {
		t.Errorf("no scan example when an unattended run cannot scan: %v", auto.More)
	}
}

// "Watch a number" follows propose_watch: ready with an example when the tool is offered, otherwise it says where something to watch is connected.
func TestBuildArea_WatchANumberFollowsTheWatchTool(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeWatchTool] = true
	it := item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Watch a number")
	if it.Status != StatusReady || it.Tool != stacksdk.ProposeWatchTool || !strings.Contains(it.Try, "Tell me when") {
		t.Errorf("ready, with a sentence to say: %+v", it)
	}
	delete(v, stacksdk.ProposeWatchTool)
	it = item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Watch a number")
	if it.Status != StatusNeedsYou || it.FixTo != FixToAgentTools || it.Try != "" {
		t.Errorf("no watch tool: say where a number comes from: %+v", it)
	}
}

// "Make a dashboard board" follows propose_board: ready with a sentence when offered, otherwise it says where something to show is connected.
func TestBuildArea_BoardFollowsTheBoardTool(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeBoardTool] = true
	it := item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Make a dashboard board")
	if it.Status != StatusReady || it.Tool != stacksdk.ProposeBoardTool || !strings.Contains(it.Try, "board") {
		t.Errorf("ready, with a sentence to say: %+v", it)
	}
	delete(v, stacksdk.ProposeBoardTool)
	it = item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Make a dashboard board")
	if it.Status != StatusNeedsYou || it.FixTo != FixToAgentTools || it.Try != "" {
		t.Errorf("no board tool: say where something to show comes from: %+v", it)
	}
}

// Every example names a tool, and none names a tool that only works in the owner's own chat: draft_setup would refuse it every time.
func TestBuildArea_ExamplesNeverNameAChatOnlyTool(t *testing.T) {
	for _, ex := range automationExamples {
		if ex.tool == models.ToolHostCheck || ex.tool == models.ToolAuditStart || ex.tool == models.ToolScheduleReminder {
			t.Errorf("%q needs %s, which an unattended run is never offered", ex.text, ex.tool)
		}
	}
}

// A panel example names each ready service a panel may read, never more than two.
func TestBuildArea_PanelExamplesNameTheOwnersServices(t *testing.T) {
	v := map[string]bool{stacksdk.ProposePanelTool: true, "source__pihole": true, "mcp__nh__query": true, "source__off": true}
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceHTTP, Name: "pihole", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__pihole"}}},
		{Kind: ServiceHTTP, Name: "off", Status: ServiceOff, Panel: false, Tools: []Part{{Name: "source__off"}}},
		{Kind: ServiceMCP, Name: "nh", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "mcp__nh__query"}}},
		{Kind: ServiceMCP, Name: "third", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "mcp__third__x"}}},
	}}
	got := item(t, BuildPanel(f), AreaBuild, "Make a dashboard panel").More
	if strings.Join(says(got), "|") != "Make a dashboard panel from pihole|Make a dashboard panel from nh" {
		t.Errorf("more = %v", got)
	}
}

// The weather the owner set up is found where the owner's services are listed, and a panel can be asked for from it: the assistant should not need
// to probe five tools to learn that (ADR-0118).
func TestServicesArea_ListsTheBuiltInWeatherAndOffersAPanelFromIt(t *testing.T) {
	v := visibleAll()
	v[models.ToolWeather] = true
	v[stacksdk.ProposePanelTool] = true
	p := BuildPanel(Facts{Workspace: "ws", Visible: v})
	w := item(t, p, areaServices, "Read the weather")
	if w.Status != StatusReady || w.Tool != models.ToolWeather || w.Try == "" || !strings.Contains(w.Detail, "panels") {
		t.Errorf("the weather line: %+v", w)
	}
	if !slices.Contains(says(w.More), "Make a dashboard panel with today's weather") {
		t.Errorf("a panel is offered from it: %v", says(w.More))
	}
	if panel := item(t, p, AreaBuild, "Make a dashboard panel"); !slices.Contains(says(panel.More), "Make a dashboard panel with today's weather") {
		t.Errorf("the Build line offers it first: %v", says(panel.More))
	}

	// No panel tool (nothing a panel may read is connected): the weather line says where the weather is shown, and the Build line says what to connect.
	delete(v, stacksdk.ProposePanelTool)
	p = BuildPanel(Facts{Workspace: "ws", Visible: v})
	w = item(t, p, areaServices, "Read the weather")
	if len(w.More) != 0 || !strings.Contains(w.Detail, "Weather card") || strings.Contains(w.Detail, "dashboard panels can read") {
		t.Errorf("without a panel tool the weather line promises no panel: %+v", w)
	}
	if panel := item(t, p, AreaBuild, "Make a dashboard panel"); panel.Status != StatusNeedsYou || !strings.Contains(panel.Fix, "Weather card") || len(panel.More) != 0 {
		t.Errorf("the Build line points at the weather's own card: %+v", panel)
	}

	delete(v, models.ToolWeather)
	p = BuildPanel(Facts{Workspace: "ws", Visible: v})
	for _, a := range p.Areas {
		for _, it := range a.Items {
			if a.ID == areaServices && strings.Contains(it.Label, "weather") {
				t.Errorf("a chat that is not shown the weather tool is not told of it: %+v", it)
			}
		}
	}
}

// "Reshape or compute with a script" follows propose_script_source: ready with examples (the owner's own service named when there is one) and one
// fixed line on what a script cannot do; otherwise it says where a source is connected. The examples are all things a script over a source's JSON can do.
func TestBuildArea_ScriptFollowsTheScriptTool(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__pihole"] = true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "Pi-hole", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__pihole"}}}}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	if it.Status != StatusReady || it.Tool != stacksdk.ProposeScriptTool || it.Try == "" {
		t.Fatalf("ready, with a sentence to say: %+v", it)
	}
	if len(it.More) < 3 {
		t.Errorf("examples to copy: %+v", it.More)
	}
	joined := strings.Join(says(it.More), "|")
	if !strings.Contains(joined, "Pi-hole") {
		t.Errorf("the owner's own service is named: %v", it.More)
	}
	var note string
	for _, h := range it.More {
		note += h.Note
	}
	if !strings.Contains(note, "no internet") {
		t.Errorf("the limit is said in a fixed line: %+v", it.More)
	}
	for _, say := range says(it.More) {
		if !strings.HasPrefix(say, "Build a script") {
			t.Errorf("an example is sent as it stands, so it must ask for a script or the model reads the data instead: %q", say)
		}
	}
	delete(v, stacksdk.ProposeScriptTool)
	it = item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Reshape or compute with a script")
	if it.Status != StatusNeedsYou || it.FixTo != FixToAgentTools || it.Try != "" || !strings.Contains(it.Fix, "source") {
		t.Errorf("no script tool: say where a source is connected: %+v", it)
	}
}

// A script reshapes an HTTP source's answer only (propose_script_source refuses any other name), so the example never names an MCP server a panel may
// also read: the owner's 2026-12-19 runs sent "Rank the 5 largest items in nodeherder" and the model correctly queried the server instead.
func TestBuildArea_ScriptExampleNamesAnHTTPSourceNotAServer(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__pihole"], v["mcp__nodeherder__query_device"] = true, true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "mcp__nodeherder__query_device"}}},
		{Kind: ServiceHTTP, Name: "Pi-hole", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__pihole"}}},
	}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	joined := strings.Join(says(it.More), "|")
	if strings.Contains(joined, "nodeherder") || !strings.Contains(joined, "Pi-hole") {
		t.Errorf("only the HTTP source is named: %v", it.More)
	}
}
