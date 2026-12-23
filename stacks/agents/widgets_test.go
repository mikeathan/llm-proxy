package agents

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

const (
	calcCode  = "<button>1</button>\n"
	calcCode2 = "<button>2</button>\n"
)

func startedWithWidget(t *testing.T) (*Stack, *mcpHost, *fakeScript) {
	t.Helper()
	s, h, fs := startedWithScript(t)
	fs.ready(calcCode)
	return s, h, fs
}

// ready makes the next build a finished widget with this code.
func (f *fakeScript) ready(code string) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.view, f.taken = &stacksdk.ScriptBuild{ID: "b1", Kind: stacksdk.BuildWidget, State: "ready", Code: code}, nil
}

func saveWidget(t *testing.T, s *Stack, body string) map[string]any {
	t.Helper()
	status, out := call(t, s, http.MethodPost, RouteWidgets, body)
	if status != http.StatusCreated && status != http.StatusOK {
		t.Fatalf("save: %d %v", status, out)
	}
	return out
}

func keptCodes(t *testing.T, s *Stack) int {
	t.Helper()
	doc, err := s.widgets.read()
	if err != nil {
		t.Fatal(err)
	}
	return len(doc.Codes)
}

func TestProposeWidget_StartsABuildFromTheRequestAloneAndSavesNothing(t *testing.T) {
	s, _, fs := startedWithScript(t)
	res, err := s.CallDynamic(t.Context(), ProposeWidgetTool, json.RawMessage(`{"title":"Calculator","request":"a calculator","code":"<b>x</b>"}`))
	if err != nil || res.IsError || res.Card.Kind != WidgetCardKind {
		t.Fatalf("%v %+v", err, res)
	}
	var card widgetCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.Build != "b1" || card.Title != "Calculator" || card.Request != "a calculator" {
		t.Errorf("card = %+v, %v", card, err)
	}
	if len(fs.started) != 1 || fs.started[0].Kind != stacksdk.BuildWidget || fs.started[0].Input != nil || fs.started[0].Previous != "" {
		t.Errorf("the builder gets the request and nothing of the owner's or the model's code: %+v", fs.started)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanels, ""); len(out["panels"].([]any)) != 0 {
		t.Errorf("a proposal saves nothing: %v", out)
	}
}

func TestWidgetSave_MakesAPanelWhoseCodeIsReadByItsId(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	p := saveWidget(t, s, `{"build":"b1","title":"Calculator","every":1}`)
	if p["every"] != float64(60) {
		t.Errorf("a period nobody checked was saved: %v", p)
	}
	if p["id"] != "calculator" || p["widget"] != widgetID(calcCode) || p["manual"] != true || len(p["pieces"].([]any)) != 0 {
		t.Fatalf("panel = %v", p)
	}
	if len(fs.taken) != 1 {
		t.Error("a saved build is forgotten")
	}
	if status, out := call(t, s, http.MethodGet, RouteWidgets+"?id="+p["widget"].(string), ""); status != http.StatusOK || out["code"] != calcCode {
		t.Errorf("code: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodGet, RoutePanelData+"?id=calculator", ""); status != http.StatusOK || out["widget"] != p["widget"] || out["code"] != nil {
		t.Errorf("the card's data names the widget and does not carry its code: %d %v", status, out)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanels, ""); strings.Contains(jsonText(out), "button") {
		t.Errorf("the panels list carries no code: %v", out)
	}
}

// The screens walk every panel's pieces, and a null there ends the page: a settings file may leave them out.
func TestPanelsList_AWidgetSavedWithoutPiecesListsNone(t *testing.T) {
	s, h, _ := startedWithWidget(t)
	saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)
	h.mu.Lock()
	changed := false
	for k, raw := range h.settings {
		next := bytes.ReplaceAll(raw, []byte(`"pieces":[]`), []byte(`"pieces":null`))
		changed = changed || !bytes.Equal(next, raw)
		h.settings[k] = next
	}
	h.mu.Unlock()
	if !changed {
		t.Fatal("the saved panel has no empty pieces to leave out")
	}
	_, out := call(t, s, http.MethodGet, RoutePanels, "")
	if pieces, ok := out["panels"].([]any)[0].(map[string]any)["pieces"].([]any); !ok || len(pieces) != 0 {
		t.Errorf("panels = %v, want pieces []", out["panels"])
	}
}

func TestWidgetSave_Refusals(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"no title":            {`{"build":"b1"}`, http.StatusBadRequest},
		"an unknown build":    {`{"build":"b9","title":"x"}`, http.StatusNotFound},
		"replacing one gone":  {`{"build":"b1","title":"x","replaces":"nope"}`, http.StatusNotFound},
		"code in the request": {`{"code":"<b>x</b>","title":"x"}`, http.StatusBadRequest},
	} {
		if status, out := call(t, s, http.MethodPost, RouteWidgets, c.body); status != c.want {
			t.Errorf("%s: %d %v, want %d", name, status, out, c.want)
		}
	}
	fs.view.State = "building"
	if status, _ := call(t, s, http.MethodPost, RouteWidgets, `{"build":"b1","title":"x"}`); status != http.StatusConflict {
		t.Errorf("a build still running: %d", status)
	}
	if len(fs.taken) != 0 || keptCodes(t, s) != 0 {
		t.Error("a refused save takes no build and keeps no code")
	}
}

// A script's code must never run in the browser and a widget's never in the jail, whichever route a client sends the build to.
func TestBuilds_AreSavedOnlyAsWhatTheyAre(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	if status, _ := saveScript(t, s); status != http.StatusBadRequest || len(fs.taken) != 0 {
		t.Errorf("a widget saved as a script: %d, taken %v", status, fs.taken)
	}
	fs.view.Kind = stacksdk.BuildScript
	if status, _ := call(t, s, http.MethodPost, RouteWidgets, `{"build":"b1","title":"x"}`); status != http.StatusBadRequest || len(fs.taken) != 0 {
		t.Errorf("a script saved as a widget: %d, taken %v", status, fs.taken)
	}
}

// The panels routes rename and copy a widget, and never take one the owner's builder did not write.
func TestPanelsRoutes_NeverBringNewWidgetCode(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	id := saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)["widget"].(string)
	if status, out := call(t, s, http.MethodPut, RoutePanels, `{"id":"calculator","title":"Sums","widget":"`+id+`"}`); status != http.StatusOK || out["title"] != "Sums" {
		t.Errorf("rename: %d %v", status, out)
	}
	if status, out := call(t, s, http.MethodPost, RoutePanels, `{"title":"Copy","widget":"`+id+`"}`); status != http.StatusCreated {
		t.Errorf("copy: %d %v", status, out)
	}
	for name, body := range map[string]string{
		"an id nobody saved": `{"title":"X","widget":"` + strings.Repeat("a", 32) + `"}`,
		"code for an id":     `{"title":"X","widget":"<script>1</script>"}`,
		"buttons as well":    `{"title":"X","widget":"` + id + `","actions":[{"label":"Go","tool":"source__router"}]}`,
		"two of one name":    `{"title":"X","widget":"` + id + `","pieces":[` + totalReading + `,` + totalReading + `]}`,
		"a tool not offered": `{"title":"X","widget":"` + id + `","pieces":[{"kind":"number","title":"n","tool":"nobody__x"}]}`,
	} {
		if status, out := call(t, s, http.MethodPost, RoutePanels, body); status != http.StatusBadRequest {
			t.Errorf("%s: %d %v", name, status, out)
		}
	}
}

func TestDraftTools_CannotNameOrReplaceAWidget(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	id := saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)["widget"].(string)
	piece := `"pieces":[{"kind":"number","title":"n","tool":"source__router","args":{"read":"summary"},"path":"values[0].value"}]`
	for name, c := range map[string]struct{ tool, args string }{
		"a panel naming one":    {ProposePanelTool, `{"title":"X","widget":"` + id + `",` + piece + `}`},
		"a panel replacing one": {ProposePanelTool, `{"title":"X","replaces":"calculator",` + piece + `}`},
		"a board naming one":    {ProposeBoardTool, boardArgs(section("", `{"title":"X","widget":"`+id+`",`+piece+`}`))},
	} {
		res, err := s.CallDynamic(t.Context(), c.tool, json.RawMessage(c.args))
		if err != nil || !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, ProposeWidgetTool) {
			t.Errorf("%s: %v %+v", name, err, res)
		}
	}
}

func TestWidget_ReplaceUndoAndSweep(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	first := saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)["widget"].(string)

	res, err := s.CallDynamic(t.Context(), ProposeWidgetTool, json.RawMessage(`{"title":"","request":"larger keys","replaces":"calculator"}`))
	if err != nil || res.IsError || fs.started[0].Previous != calcCode || !strings.Contains(string(res.Card.Data), `"replaces_title":"Calculator"`) {
		t.Fatalf("a change sends the builder the code as it is: %v %+v %+v", err, res, fs.started)
	}
	fs.ready(calcCode2)
	p := saveWidget(t, s, `{"build":"b1","replaces":"calculator"}`)
	if p["id"] != "calculator" || p["title"] != "Calculator" || p["widget"] == first {
		t.Fatalf("a replaced widget keeps its id and title: %v", p)
	}
	if keptCodes(t, s) != 2 {
		t.Error("the older code stays while the change can be undone")
	}

	_, out := call(t, s, http.MethodGet, RouteChanges, "")
	latest := out["changes"].([]any)[0].(map[string]any)
	if status, out := call(t, s, http.MethodPost, RouteUndo, `{"at":"`+latest["at"].(string)+`","kind":"panel","name":"calculator"}`); status != http.StatusOK {
		t.Fatalf("undo: %d %v", status, out)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanelData+"?id=calculator", ""); out["widget"] != first {
		t.Errorf("undo brings the older widget back: %v", out)
	}
	if status, _ := call(t, s, http.MethodGet, RouteWidgets+"?id="+first, ""); status != http.StatusOK {
		t.Errorf("and its code is still kept: %d", status)
	}

	// Once neither a panel nor the ledger names a code, the next save of a panel drops it.
	if status, _ := call(t, s, http.MethodDelete, RoutePanels+"?id=calculator", ""); status != http.StatusNoContent {
		t.Fatal("remove")
	}
	if keptCodes(t, s) != 1 {
		t.Errorf("a removed widget is kept for its Undo and the undone one is gone: %d", keptCodes(t, s))
	}
	if err := s.led.write(ledgerDoc{}); err != nil {
		t.Fatal(err)
	}
	s.sweepWidgets(nil)
	if keptCodes(t, s) != 0 {
		t.Error("code nothing names is dropped")
	}
}

func TestWidget_AnUnreadableLedgerSweepsNothing(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)
	if err := s.led.dir.Write(LedgerFile, []byte("{")); err != nil {
		t.Fatal(err)
	}
	s.sweepWidgets(nil)
	if keptCodes(t, s) != 1 {
		t.Error("the ledger may name it, so it stays")
	}
}

func TestProposeWidget_IsOfferedWithoutAnySourceAndOnlyWhereItCanBeBuilt(t *testing.T) {
	offered := func(s *Stack) bool {
		tools, err := s.ListTools(t.Context())
		if err != nil {
			t.Fatal(err)
		}
		return strings.Contains(strings.Join(toolNames(tools), " "), ProposeWidgetTool)
	}
	plain, _ := startedStack(t)
	if offered(plain) {
		t.Error("a host without a builder offers none")
	}
	h := newMCPHost()
	host := h.host()
	host.Script = &fakeScript{}
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	if !offered(s) {
		t.Error("a widget needs nothing connected")
	}
	if err := s.w.config.Save(t.Context(), json.RawMessage(`{"panels_off":true}`)); err != nil {
		t.Fatal(err)
	}
	if offered(s) {
		t.Error("panels off offers none")
	}
	if status, _ := call(t, s, http.MethodGet, RouteWidgets+"?id=x", ""); status != http.StatusServiceUnavailable {
		t.Errorf("panels off reads none: %d", status)
	}
}

func TestCheckSetup_AWidgetIsReadyAndNamesItsOwnFix(t *testing.T) {
	s, _, _ := startedWithWidget(t)
	saveWidget(t, s, `{"build":"b1","title":"Calculator"}`)
	res, err := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(`{"kind":"panel","name":"calculator"}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, `"status":"ready"`) || !strings.Contains(res.Text, "propose_widget with replaces") || strings.Contains(res.Text, "button>") {
		t.Errorf("%v %+v", err, res)
	}
}

func TestProposeWidget_WhatSmallModelsGetWrong(t *testing.T) {
	s, _, fs := startedWithScript(t)
	proposeWidgetWith(t, s, `{"title":"Day &amp; night","request":"a globe &amp; a clock"}`)
	if k, _ := s.draft("b1"); k.Title != "Day & night" || fs.started[0].Request != "a globe & a clock" {
		t.Errorf("draft = %+v, asked %q", k, fs.started[0].Request)
	}
	long, _ := json.Marshal(map[string]string{"title": "Globe", "request": strings.Repeat("a", 601)})
	if got := s.proposeWidget(t.Context(), s.tools, s.w.settings(t.Context()), long); !got.IsError || !strings.Contains(got.Text, "601 characters") || !strings.Contains(got.Text, "600") {
		t.Errorf("answer = %+v", got)
	}
	command := json.RawMessage(`{"title":"Token cost","request":"a cost calculator","readings":[{"kind":"text","title":"x","tool":"execute_terminal_command"}]}`)
	if got := s.proposeWidget(t.Context(), s.tools, s.w.settings(t.Context()), command); !got.IsError || !strings.Contains(got.Text, `"readings":[]`) {
		t.Errorf("answer = %+v", got)
	}
}

// A small model asked for the widget it had just started three times more, with other numbers beside the same request, and was told to wait or cancel, which
// it cannot do (conv_20261223111946): the turn ended in "too many failures" and held up the build.
func TestProposeWidget_TheWidgetBeingBuiltIsNotAFailure(t *testing.T) {
	s, _, fs := startedWithScript(t)
	propose := func(args string) stacksdk.ToolResult {
		t.Helper()
		res, err := s.CallDynamic(t.Context(), ProposeWidgetTool, json.RawMessage(args))
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	propose(`{"title":"Pipeline","request":"a flow diagram","every":60}`)
	fs.buildErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "something is already being built")
	again := propose(`{"title":"Pipeline","request":"a flow diagram","every":30}`)
	if again.IsError || again.Card.Kind != "" || !strings.Contains(again.Text, "already being built") {
		t.Errorf("the same widget again = %+v", again)
	}
	if other := propose(`{"title":"Clock","request":"a clock"}`); !other.IsError {
		t.Errorf("another widget was not started, and that is said: %+v", other)
	}
	fs.ready(calcCode)
	if done := propose(`{"title":"Pipeline","request":"a flow diagram"}`); !done.IsError {
		t.Errorf("a finished widget is not being built: %+v", done)
	}
}
