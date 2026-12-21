package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"llm-proxy-stacks/sdk"
)

const recordsAnswer = `{"items": [{"k": "a", "v": 1}, {"k": "b", "v": 2}]}`

// startRecordsServer is an MCP server whose one tool answers JSON, as nodeherder's do.
func startRecordsServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	s.AddTool(mcp.NewTool("records", mcp.WithDescription("Records.")),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(recordsAnswer), nil
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(s))
	t.Cleanup(ts.Close)
	return ts
}

// startedWithMCPRead starts the stack with the script port and a ready Allow server "files" holding the saved read "recs" (no fields) and "picked"
// (fields over the answer, one of which the answer lacks when lacking is set); it returns the server's address as the stack lists it.
func startedWithMCPRead(t *testing.T) (*Stack, *mcpHost, *fakeScript, string) {
	t.Helper()
	ts := startRecordsServer(t)
	h := newMCPHost()
	host := h.host()
	fs := &fakeScript{output: `{"total":3}`, draft: stacksdk.ScriptDraft{Request: "sum", Code: "print(1)", Paths: json.RawMessage(`["items[*].v"]`)}}
	host.Script = fs
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	addAllowed(t, s, ts.URL)
	url := ts.URL + "/mcp"
	body := `{"name":"files","url":"` + url + `","trust":"allow","reads":[` +
		`{"name":"recs","tool":"records","about":"Every record"},` +
		`{"name":"picked","tool":"records","fields":[{"label":"Key","path":"items[*].k"},{"label":"Owner","path":"items[*].owner"}]}]}`
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, body); status != http.StatusOK {
		t.Fatalf("reads: %d %v", status, out)
	}
	return s, h, fs, url
}

// startedWithMCPScript is startedWithMCPRead with a stored script "sum" over the read "recs".
func startedWithMCPScript(t *testing.T) (*Stack, *fakeScript) {
	t.Helper()
	s, h, fs, _ := startedWithMCPRead(t)
	h.set("scripts", `[{"id":"sum","title":"Sum","source":"files","source_kind":"mcp","read":"recs","code":"print(1)","paths":["items[*].v"]}]`)
	return s, fs
}

func putServer(t *testing.T, s *Stack, url, tail string) {
	t.Helper()
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`",`+tail+`}`); status != http.StatusOK {
		t.Fatalf("server: %d %v", status, out)
	}
}

func TestSavedScript_AStoredScriptWithoutAKindIsAnHTTPOne(t *testing.T) {
	var sc savedScript
	if err := json.Unmarshal([]byte(`{"id":"a","title":"A","request":"r","source":"router","read":"summary","code":"x","paths":[]}`), &sc); err != nil {
		t.Fatal(err)
	}
	if sc.fromMCP() {
		t.Fatalf("a script stored before sources had a kind reads an HTTP source: %+v", sc)
	}
	if !(savedScript{SourceKind: SourceMCP}).fromMCP() {
		t.Fatal("a script with the mcp kind reads an MCP read")
	}
}

func TestScript_AnMCPScriptRunsOnTheSavedReadsRawAnswer(t *testing.T) {
	s, fs := startedWithMCPScript(t)
	res, err := stackCaller{s: s, card: true}.Call(t.Context(), "script_sum", nil)
	if err != nil || res.IsError || res.Text != `{"total":3}` {
		t.Fatalf("%v %+v", err, res)
	}
	if len(fs.ran) != 1 || string(fs.ran[0].Input) != `{"items":[{"k":"a","v":1},{"k":"b","v":2}]}` {
		t.Fatalf("the script gets the tool's whole answer as JSON, compact and uncut: %+v", fs.ran)
	}
}

func TestScript_AnMCPScriptIsNotOfferedOnceItsReadIsGone(t *testing.T) {
	s, fs := startedWithMCPScript(t)
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 1 {
		t.Fatalf("a script over a saved read of an Allow server is offered: %+v", got)
	}
	_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
	url := list["servers"].([]any)[0].(map[string]any)["url"].(string)
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`","trust":"allow","reads":[]}`); status != http.StatusOK {
		t.Fatalf("remove reads: %d %v", status, out)
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Fatalf("with its read gone the script is not offered: %+v", got)
	}
	if _, err := (stackCaller{s: s, card: true}).Call(t.Context(), "script_sum", nil); err == nil {
		t.Error("a call of a script that is not offered must fail")
	}
	if len(fs.ran) != 0 {
		t.Errorf("it must not run: %+v", fs.ran)
	}
}

func TestProposeScript_OverASavedMCPReadStartsABuildOnItsRawAnswer(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","read":"recs","request":"sum the values"}`))
	if err != nil || res.IsError || res.Card.Kind != ScriptCardKind {
		t.Fatalf("%v %+v", err, res)
	}
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.Source != "files" || card.Read != "recs" || card.SourceKind != SourceMCP {
		t.Fatalf("the card says what kind of source it is over: %+v %v", card, err)
	}
	if len(fs.started) != 1 || string(fs.started[0].Input) != `{"items":[{"k":"a","v":1},{"k":"b","v":2}]}` || !strings.Contains(fs.started[0].Hint, "Every record") {
		t.Fatalf("the builder is given the whole answer and the read's own words: %+v", fs.started)
	}
	if strings.Contains(res.Text, `"k"`) {
		t.Errorf("the model is told nothing of the data: %q", res.Text)
	}
}

func TestProposeScript_OverAnMCPReadRefusesAtOnceWhenAFieldItNamesIsNotInTheAnswer(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","read":"picked","request":"rank"}`))
	if err != nil || !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, "Owner") || strings.Contains(res.Text, "Key") || len(fs.started) != 0 {
		t.Fatalf("a refusal naming only the empty field, no model run spent: %v %+v", err, res)
	}
}

func TestProposeScript_OverAnMCPServerNamesItsReadsWhenTheReadIsLeftOut(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","request":"rank"}`))
	if !res.IsError || !strings.Contains(res.Text, "recs") || !strings.Contains(res.Text, "Every record") || !strings.Contains(res.Text, "picked") || len(fs.started) != 0 {
		t.Fatalf("with two reads the model is told each one's name and words: %+v", res)
	}
}

func TestProposeScript_AnMCPServerNotOnAllowOrWithoutReadsIsNotASource(t *testing.T) {
	s, _, fs, url := startedWithMCPRead(t)
	putServer(t, s, url, `"trust":"ask"`)
	res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","read":"recs","request":"rank"}`))
	if !res.IsError || len(fs.started) != 0 || !strings.Contains(res.Text, "MCP server") {
		t.Fatalf("a server on Ask gives a script nothing to read: %+v", res)
	}
}

func TestScriptable_AnAllowMCPServerIsEnoughToOfferTheTool(t *testing.T) {
	s, _, _, url := startedWithMCPRead(t)
	offered := func() bool {
		tools, _ := s.ListTools(t.Context())
		for _, tl := range tools {
			if tl.Name == ProposeScriptTool {
				return true
			}
		}
		return false
	}
	if !offered() {
		t.Fatal("only an MCP read is listed and the tool is offered")
	}
	putServer(t, s, url, `"trust":"allow","reads":[]`)
	if !offered() {
		t.Fatal("an Allow server is enough: a script takes the calls the model finds, no saved read is needed (ADR-0156)")
	}
	putServer(t, s, url, `"trust":"ask"`)
	if offered() {
		t.Fatal("a server not on Allow is nothing to build over")
	}
}

func TestScriptsSave_OverAnMCPReadRecordsItsKindAndOffersItToPanels(t *testing.T) {
	s, h, _, _ := startedWithMCPRead(t)
	status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Sum","source":"files","read":"recs"}`)
	if status != http.StatusCreated || out["source_kind"] != "mcp" {
		t.Fatalf("%d %v", status, out)
	}
	if !strings.Contains(h.doc(), `"source_kind":"mcp"`) {
		t.Errorf("the kind is stored: %s", h.doc())
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 1 {
		t.Errorf("a panel may read it: %+v", got)
	}
	res, err := stackCaller{s: s, card: true}.Call(t.Context(), "script_sum", nil)
	if err != nil || res.IsError {
		t.Fatalf("it runs: %v %+v", err, res)
	}
}

func TestScriptsSave_OverAnMCPReadIsRefusedOnceTheServerIsNotOnAllow(t *testing.T) {
	s, _, _, url := startedWithMCPRead(t)
	putServer(t, s, url, `"trust":"ask"`)
	if status, _ := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Sum","source":"files","read":"recs"}`); status != http.StatusBadRequest {
		t.Fatalf("want 400, got %d", status)
	}
}

func TestScriptsList_AnMCPScriptIsGoneWhenItsServerLeavesAllowAndRestoreFollowsIt(t *testing.T) {
	s, h, _, url := startedWithMCPRead(t)
	h.set("scripts", `[{"id":"sum","title":"Sum","source":"files","source_kind":"mcp","read":"recs","code":"print(1)"}]`)
	gone := func() any {
		_, list := call(t, s, http.MethodGet, RouteScripts, "")
		return list["scripts"].([]any)[0].(map[string]any)["gone"]
	}
	if gone() == true {
		t.Fatal("not gone while the read is usable")
	}
	putServer(t, s, url, `"trust":"ask"`)
	if gone() != true {
		t.Fatal("gone once the server is not on Allow")
	}
	call(t, s, http.MethodDelete, RouteScripts+"?id=sum", "")
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum"}`); status != http.StatusBadRequest {
		t.Fatalf("a removed MCP script cannot be added back while its server is on Ask: %d", status)
	}
	putServer(t, s, url, `"trust":"allow"`)
	if status, out := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum"}`); status != http.StatusCreated || out["source_kind"] != "mcp" {
		t.Fatalf("back on Allow it is added back with its kind: %d %v", status, out)
	}
}

func TestProposeScript_AnHTTPSourceWinsAnAmbiguousName(t *testing.T) {
	s, _, _, _ := startedWithMCPRead(t)
	ts, _ := jsonServer(t, scriptBody)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"files","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","request":"sum"}`))
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.SourceKind != "" || card.Read != "summary" {
		t.Fatalf("the HTTP source with that name is the one built over, as before MCP reads: %+v %+v", card, res)
	}
}

func scriptReadNames(sv stacksdk.Service) []string {
	var out []string
	for _, p := range sv.ScriptReads {
		out = append(out, p.Name)
	}
	return out
}

func serviceNamed(t *testing.T, s *Stack, name string) stacksdk.Service {
	t.Helper()
	all, err := s.Services(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	for _, sv := range all {
		if sv.Name == name {
			return sv
		}
	}
	t.Fatalf("no service %q in %+v", name, all)
	return stacksdk.Service{}
}

// The stack, which owns the settings, says which reads a script may be built over; the core's menu offers nothing else, so a menu line cannot lead
// to a refusal from propose_script_source (2026-12-19).
func TestServices_ReportTheReadsAScriptMayBeBuiltOver(t *testing.T) {
	s, _, _, url := startedWithMCPRead(t)
	got := serviceNamed(t, s, "files")
	if names := scriptReadNames(got); len(names) != 2 || names[0] != "recs" || got.ScriptReads[0].About != "Every record" || len(got.ScriptReads[1].Fields) != 2 {
		t.Fatalf("an Allow server's saved reads, with their words and field labels: %+v", got.ScriptReads)
	}
	putServer(t, s, url, `"trust":"ask"`)
	if got := serviceNamed(t, s, "files"); len(got.ScriptReads) != 0 {
		t.Fatalf("a server on Ask offers a script nothing: %+v", got.ScriptReads)
	}
	putServer(t, s, url, `"trust":"allow","reads":[]`)
	if got := serviceNamed(t, s, "files"); len(got.ScriptReads) != 0 {
		t.Fatalf("no saved read, nothing to build over: %+v", got.ScriptReads)
	}
}

func TestServices_AnHTTPSourceReportsItsReadsAndASourceKeptForPanelsOnlyNone(t *testing.T) {
	s, _, _ := startedWithScript(t)
	got := serviceNamed(t, s, "router")
	if names := scriptReadNames(got); len(names) != 1 || names[0] != "summary" {
		t.Fatalf("an HTTP source's reads: %+v", got.ScriptReads)
	}
}

func TestServices_NoPanelsMeansNoScriptReads(t *testing.T) {
	s, h, _, _ := startedWithMCPRead(t)
	h.set("panels_off", "true")
	if got := serviceNamed(t, s, "files"); len(got.ScriptReads) != 0 {
		t.Fatalf("a script's answer is read by panels: with them off the menu offers none: %+v", got.ScriptReads)
	}
}

// A save is over the same source a proposal is: with HTTP sources off an HTTP source of the same name is not eligible, so a build over the MCP read of
// that name is saved as the MCP one, not refused as "sources off" and not recorded as HTTP.
func TestScriptsSave_AnNameBothKindsShareSavesTheKindTheProposalUsed(t *testing.T) {
	s, h, _, _ := startedWithMCPRead(t)
	ts, _ := jsonServer(t, scriptBody)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"files","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	h.set("sources_off", "true")
	status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Sum","source":"files","read":"recs"}`)
	if status != http.StatusCreated || out["source_kind"] != "mcp" {
		t.Fatalf("the MCP read is what the proposal was over: %d %v", status, out)
	}
}

// With HTTP sources off and no MCP read to fall back on, the owner still hears that sources are off.
func TestScriptsSave_WithSourcesOffAndNoMCPReadSaysSourcesAreOff(t *testing.T) {
	s, h, _ := startedWithScript(t)
	h.set("sources_off", "true")
	status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Again","source":"router","read":"summary"}`)
	if status != http.StatusConflict {
		t.Fatalf("%d %v", status, out)
	}
}

// Changing a saved script (switch off, rename, replace in place) keeps what it is over: an MCP script stays an MCP script, and says so in each answer.
func TestScriptsChange_AnMCPScriptKeepsItsKindThroughSwitchRenameAndReplace(t *testing.T) {
	s, fs := startedWithMCPScript(t)
	if status, out := call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum","off":true,"title":"Totals"}`); status != http.StatusOK || out["source_kind"] != "mcp" || out["off"] != true {
		t.Fatalf("switch and rename: %d %v", status, out)
	}
	readyBuild(fs, "print(2)", `{"total":9}`)
	status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"","source":"files","read":"recs","replaces":"sum"}`)
	if status != http.StatusOK || out["source_kind"] != "mcp" || out["id"] != "sum" || out["off"] != true || out["code"] != "print(2)" {
		t.Fatalf("replace keeps the id, the switch and the kind: %d %v", status, out)
	}
	if got := s.settingsNow(t.Context()).Scripts[0]; got.SourceKind != "mcp" || got.Source != "files" {
		t.Errorf("stored: %+v", got)
	}
}

// A full list can still take a build over a source a saved script already reads (the card offers only a replacement), MCP included, and refuses one over a
// source no script reads.
func TestProposeScript_WithAFullListOnlyAScriptOverTheSameMCPReadIsAccepted(t *testing.T) {
	s, h, _, _ := startedWithMCPRead(t)
	var list []string
	for i := range MaxScripts {
		src, kind := "other", ""
		if i == 0 {
			src, kind = "files", `,"source_kind":"mcp"`
		}
		list = append(list, `{"id":"s`+strings.Repeat("x", i)+`","title":"T","source":"`+src+`"`+kind+`,"read":"recs","code":"print(1)"}`)
	}
	h.set("scripts", "["+strings.Join(list, ",")+"]")
	res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","read":"recs","request":"sum"}`))
	if res.IsError || res.Card.Data == nil {
		t.Fatalf("a replacement of the script over files is possible: %+v", res)
	}
}
