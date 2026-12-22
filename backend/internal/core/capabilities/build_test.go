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
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "Pi-hole", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__pihole"}}, ScriptReads: []Part{{Name: "summary"}}}}}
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
	if !strings.Contains(it.Note, "no history, internet") {
		t.Errorf("the limit is said once, in a fixed line under the list: %+v", it)
	}
	for _, h := range it.More {
		if h.Note != "" {
			t.Errorf("no idea carries the limit: %+v", h)
		}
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

// A script is offered only over what the stack says it may be built over (ADR-0154), so an example never names an MCP server a panel may also read
// but that has no saved read: the owner's 2026-12-19 runs sent "Rank the 5 largest items in nodeherder" and the model correctly queried the server instead.
func TestBuildArea_ScriptExampleNamesAnHTTPSourceNotAServer(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__pihole"], v["mcp__nodeherder__query_device"] = true, true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "mcp__nodeherder__query_device"}}},
		{Kind: ServiceHTTP, Name: "Pi-hole", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__pihole"}}, ScriptReads: []Part{{Name: "summary"}}},
	}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	joined := strings.Join(says(it.More), "|")
	if strings.Contains(joined, "nodeherder") || !strings.Contains(joined, "Pi-hole") {
		t.Errorf("only the HTTP source is named: %v", it.More)
	}
}

func jellyfinReads() []Part {
	return []Part{
		{Name: "items", About: "Gets items based on a query."},
		{Name: "system-info", About: "Gets information about the server."},
		{Name: "movies", About: "All movies, one line each"},
		{Name: "playcounts", About: "Every movie with the signed-in user's play count and last played date"},
		{Name: "series", About: "All TV series, one line each; answers Title, Year, Rating, Episodes, Total"},
		{Name: "episodes", About: "Every episode on the server with its show, season and episode number"},
		{Name: "sizes", About: "Every movie with its file size in bytes (MediaSources[].Size) and its name, for ranking by size"},
	}
}

// The examples come from what the owner's own reads say they hold, name both the read and the source, and are tried best-first: the owner's jellyfin has a
// sizes read, so the first example ranks by size in it. None asks for a change over time, which a script (one answer, no history) cannot give.
func TestBuildArea_ScriptExamplesFollowTheOwnersReads(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__jellyfin"] = true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "jellyfin", Status: ServiceReady, Panel: true,
		Tools: []Part{{Name: "source__jellyfin"}}, ScriptReads: jellyfinReads()}}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	got := says(it.More)
	if len(got) < minScriptExamples || len(got) > maxScriptExamples {
		t.Fatalf("examples = %d: %v", len(got), got)
	}
	if got[0] != "Build a script that ranks the 5 largest by size in the sizes read of jellyfin and shows them as a list" {
		t.Errorf("the size read should lead: %q", got[0])
	}
	joined := strings.Join(got, "|")
	// The series read gives the episodes idea; the episodes read then adds nothing, because an idea is used once per source.
	for _, want := range []string{"the playcounts read of jellyfin", "the series read of jellyfin"} {
		if !strings.Contains(joined, want) {
			t.Errorf("no example for %q in %v", want, got)
		}
	}
	for _, say := range got {
		if !strings.HasPrefix(say, "Build a script that ") || strings.Contains(say, "readings") || strings.Contains(say, "percent change") {
			t.Errorf("an example a script cannot answer, or not asking for a script: %q", say)
		}
	}
	if !strings.Contains(it.Note, "no history, internet, files or secrets") {
		t.Errorf("the limit is one footer on the line, outside the fold: %+v", it)
	}
}

// With no read worth reading from, the fixed sentences fill the line and name the owner's source; and "the last two readings" is never offered.
func TestBuildArea_ScriptExamplesFallBackToFixedOnes(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__pihole"] = true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "Pi-hole", Status: ServiceReady, Panel: true,
		Tools: []Part{{Name: "source__pihole"}}, ScriptReads: []Part{{Name: "summary"}, {Name: "top", About: "Gets stuff"}}}}}
	got := says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More)
	if len(got) != len(scriptFallbacks) {
		t.Fatalf("examples = %v", got)
	}
	for _, say := range got {
		if !strings.Contains(say, "Pi-hole") || strings.Contains(say, "readings") {
			t.Errorf("%q", say)
		}
	}
}

// Each source's best idea shows before any source's second, and an idea is never matched inside another word ("displays" is not "plays").
func TestBuildArea_ScriptExamplesTakeTurnsAcrossSourcesAndMatchWords(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__a"], v["source__b"] = true, true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceHTTP, Name: "a", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__a"}}, ScriptReads: []Part{
			{Name: "disk", About: "free space on each disk"}, {Name: "ui", About: "what the page displays"}, {Name: "weekly", About: "totals of the week"}}},
		{Kind: ServiceHTTP, Name: "b", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__b"}}, ScriptReads: []Part{
			{Name: "sleep", About: "the last 7 nights"}}},
	}}
	got := says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More)
	if !strings.Contains(got[0], "disk read of a") || !strings.Contains(got[1], "sleep read of b") || !strings.Contains(got[2], "weekly read of a") {
		t.Fatalf("not taking turns: %v", got)
	}
	for _, say := range got[:3] {
		if strings.Contains(say, "most played") {
			t.Errorf("'displays' matched 'plays': %q", say)
		}
	}
}

// A read that names the values it picks is judged by them: its About line may promise play counts the read never picks, and no example is offered for that.
func TestBuildArea_ScriptExamplesFollowTheFieldsAReadPicks(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__jellyfin"] = true, true
	reads := []Part{{Name: "watched", About: "Every movie with its play count", Fields: []string{"Title", "Year"}}}
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "jellyfin", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__jellyfin"}}, ScriptReads: reads}}}
	for _, say := range says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More) {
		if strings.Contains(say, "most played") {
			t.Errorf("offered an example the read's fields cannot answer: %q", say)
		}
	}
	reads[0].Fields = []string{"Title", "Plays"}
	if joined := strings.Join(says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More), "|"); !strings.Contains(joined, "most played in the watched read") {
		t.Errorf("a read that picks Plays should offer it: %s", joined)
	}
}

// A saved read of an MCP server is a source a script can be built over once the stack says so (ScriptReads), whatever tools the chat is shown.
func TestBuildArea_ScriptExamplesIncludeAnMCPServersSavedReads(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool] = true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true, ScriptReads: []Part{{Name: "devices", About: "each device and its state"}}},
	}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	joined := strings.Join(says(it.More), "|")
	if !strings.Contains(joined, "devices read of nodeherder") {
		t.Fatalf("an MCP server's saved read is a source for a script line: %s", joined)
	}
	for _, say := range says(it.More) {
		if strings.Contains(say, "my source") {
			t.Errorf("the fallback sentences name a real source, an MCP server included: %q", say)
		}
	}
}

// Without the stack's say-so a service gives a script line nothing, so the menu never offers what propose_script_source would refuse.
func TestBuildArea_AServiceWithNoScriptReadsGivesNoScriptLine(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__a"] = true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceHTTP, Name: "a", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "source__a"}}, Reads: []Part{{Name: "disk", About: "free space on each disk"}}},
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true, Tools: []Part{{Name: "mcp__nodeherder__query"}}},
	}}
	for _, say := range says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More) {
		if strings.Contains(say, "disk read of a") {
			t.Errorf("a service the stack did not mark scriptable gave a line: %q", say)
		}
	}
}

// The line names the sources a script can be built over, as chips the owner can tap: each says its kind and a sentence to finish, built from its
// first read. An HTTP service the stack did not mark scriptable gives none.
func TestBuildArea_ScriptLineNamesTheSourcesWithTheirKind(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool] = true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceHTTP, Name: "pihole", Status: ServiceReady, Panel: true, ScriptReads: []Part{{Name: "summary"}, {Name: "top"}}},
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true, ScriptReads: []Part{{Name: "devices", About: "each device and its state"}}},
		{Kind: ServiceMCP, Name: "nolist", Status: ServiceReady, Panel: true},
	}}
	chips := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").Sources
	if len(chips) != 3 || chips[0].Name != "pihole" || chips[0].Kind != ServiceHTTP || chips[1].Name != "nodeherder" || chips[1].Kind != ServiceMCP || chips[2].Name != "nolist" {
		t.Fatalf("the scriptable sources, in order, with their kind (an MCP server needs no saved read, ADR-0156): %+v", chips)
	}
	if chips[2].Say != "Build a script over nolist that " {
		t.Errorf("a server with no saved read gets a sentence over the server: %q", chips[2].Say)
	}
	if chips[1].Say != "Build a script over the devices read of nodeherder that " {
		t.Errorf("a sentence to finish, from the first read: %q", chips[1].Say)
	}
}

func TestBuildArea_ScriptLineHasNoChipsWithoutASource(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool] = true
	if chips := item(t, BuildPanel(Facts{Workspace: "ws", Visible: v}), AreaBuild, "Reshape or compute with a script").Sources; len(chips) != 0 {
		t.Fatalf("%+v", chips)
	}
}

// A source with many reads gives more ideas than the line's few; the screen shows the first three and folds the rest behind a Show more.
func TestBuildArea_ScriptLineMayOfferMoreThanFourWhenTheReadsSuggestThem(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool] = true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "media", Status: ServiceReady, Panel: true, ScriptReads: []Part{
		{Name: "sizes", About: "file size in bytes"}, {Name: "plays", About: "most played movies"}, {Name: "shows", About: "every episode of each show"},
		{Name: "ratings", About: "rating of each"}, {Name: "logs", About: "log lines"}, {Name: "week", About: "the last 7 days"}}}}}
	got := says(item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script").More)
	if len(got) != 6 {
		t.Fatalf("six reads, six ideas: %v", got)
	}
}

// An MCP server waiting on Allow gets one short notice on the line, so the owner learns why it is not offered and where to fix it. A server on Allow
// needs no saved read (ADR-0156), an HTTP source and a server that is off give none.
func TestBuildArea_ScriptLineSaysWhichMCPServersNeedAllow(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool], v["source__pihole"] = true, true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{
		{Kind: ServiceHTTP, Name: "pihole", Status: ServiceReady, Panel: true, ScriptReads: []Part{{Name: "summary"}}},
		{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Panel: true},
		{Kind: ServiceMCP, Name: "cautious", Status: ServiceReady, Ask: true, Panel: true},
		{Kind: ServiceMCP, Name: "gone", Status: ServiceOff},
	}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	if it.Status != StatusReady || it.FixTo != FixToAgentTools {
		t.Fatalf("still ready, with the place to go: %+v", it)
	}
	if !strings.Contains(it.Notice, "cautious") || !strings.Contains(it.Notice, "Allow") || strings.Contains(it.Notice, "saved read") {
		t.Errorf("names the server and what it needs: %q", it.Notice)
	}
	for _, not := range []string{"pihole", "nodeherder", "gone"} {
		if strings.Contains(it.Notice, not) {
			t.Errorf("%s needs nothing: %q", not, it.Notice)
		}
	}
}

func TestBuildArea_ScriptLineHasNoNoticeWhenEveryServerIsScriptable(t *testing.T) {
	v := visibleAll()
	v[stacksdk.ProposeScriptTool] = true
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceHTTP, Name: "pihole", Status: ServiceReady, Panel: true, ScriptReads: []Part{{Name: "summary"}}}}}
	if it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script"); it.Notice != "" || it.FixTo != "" {
		t.Errorf("%+v", it)
	}
}

// With only an MCP server on Ask the script tool is hidden, so the line waits on the owner and its fix names the server and the step.
func TestBuildArea_ScriptFixNamesAnMCPServerThatNeedsAllow(t *testing.T) {
	v := visibleAll()
	delete(v, stacksdk.ProposeScriptTool)
	f := Facts{Workspace: "ws", Visible: v, Services: []Service{{Kind: ServiceMCP, Name: "nodeherder", Status: ServiceReady, Ask: true, Panel: true}}}
	it := item(t, BuildPanel(f), AreaBuild, "Reshape or compute with a script")
	if it.Status != StatusNeedsYou || !strings.Contains(it.Fix, "nodeherder") || !strings.Contains(it.Fix, "Allow") || it.FixTo != FixToAgentTools {
		t.Errorf("%+v", it)
	}
}

// "Make a widget" needs nothing connected, so it is ready whenever the chat is shown propose_widget, and says up front what a widget cannot have.
func TestBuildArea_Widget(t *testing.T) {
	it := widgetItem(Facts{Visible: map[string]bool{stacksdk.ProposeWidgetTool: true}})
	if it.Status != StatusReady || it.Try == "" || len(it.More) == 0 || !strings.Contains(it.Note, "only the readings you approve") {
		t.Errorf("%+v", it)
	}
	if it := widgetItem(Facts{}); it.Status != StatusNeedsYou || it.Fix == "" || it.Try != "" {
		t.Errorf("%+v", it)
	}
}
