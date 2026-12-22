package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// fakeScript is the core's Script port with the build and the run decided by the test.
type fakeScript struct {
	mu      sync.Mutex
	started []stacksdk.ScriptBuildRequest
	ran     []stacksdk.ScriptRequest
	taken   []string
	// cancelled is every build that was asked to stop.
	cancelled []string
	runErr    error
	output    string
	buildErr  error
	draft     stacksdk.ScriptDraft
	// view, when set, is what Build answers for "b1"; otherwise the build is still running.
	view *stacksdk.ScriptBuild
	// viewErr, when set, is what Build answers instead.
	viewErr error
}

func (f *fakeScript) Run(_ context.Context, r stacksdk.ScriptRequest) (stacksdk.ScriptResult, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.ran = append(f.ran, r)
	if f.runErr != nil {
		return stacksdk.ScriptResult{}, f.runErr
	}
	return stacksdk.ScriptResult{Output: json.RawMessage(f.output)}, nil
}

func (f *fakeScript) StartBuild(_ context.Context, r stacksdk.ScriptBuildRequest) (string, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.buildErr != nil {
		return "", f.buildErr
	}
	f.started = append(f.started, r)
	return "b1", nil
}

func (f *fakeScript) Build(_ context.Context, id string) (stacksdk.ScriptBuild, error) {
	if id != "b1" {
		return stacksdk.ScriptBuild{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no build")
	}
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.viewErr != nil {
		return stacksdk.ScriptBuild{}, f.viewErr
	}
	if f.view != nil {
		return *f.view, nil
	}
	return stacksdk.ScriptBuild{ID: id, State: "building", Request: "r"}, nil
}

func (f *fakeScript) CancelBuild(_ context.Context, id string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.cancelled = append(f.cancelled, id)
	if id != "b1" {
		return stacksdk.Errorf(stacksdk.CodeNotFound, "no build")
	}
	return nil
}

func (f *fakeScript) TakeBuild(_ context.Context, id string) (stacksdk.ScriptDraft, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if id != "b1" || len(f.taken) > 0 {
		return stacksdk.ScriptDraft{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no build")
	}
	f.taken = append(f.taken, id)
	return f.draft, nil
}

const scriptBody = `{"items":[{"k":"a","v":1},{"k":"a","v":2}],"ads_blocked_today":7}`

// startedWithScript starts the stack with the port, a saved source "router" with one read "summary" that answers scriptBody.
func startedWithScript(t *testing.T) (*Stack, *mcpHost, *fakeScript) {
	t.Helper()
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(scriptBody))
	}))
	t.Cleanup(ts.Close)
	h := newMCPHost()
	host := h.host()
	fs := &fakeScript{output: `{"total":3}`, draft: stacksdk.ScriptDraft{Request: "sum v", Code: "print(1)", Paths: json.RawMessage(`["items[*].v"]`)}}
	host.Script = fs
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"router","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	return s, h, fs
}

func saveScript(t *testing.T, s *Stack) (int, map[string]any) {
	t.Helper()
	return call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Sum of values","source":"router","read":"summary"}`)
}

func TestProposeScript_StartsABuildFromTheWholeAnswerAndHandsTheChatOnlyACard(t *testing.T) {
	s, _, fs := startedWithScript(t)
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"router","request":"sum the values"}`))
	if err != nil || res.IsError || res.Card.Kind != ScriptCardKind {
		t.Fatalf("%v %+v", err, res)
	}
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.Build != "b1" || card.Source != "router" || card.Read != "summary" {
		t.Fatalf("the card follows the build and says what it was asked: %+v %v", card, err)
	}
	if len(fs.started) != 1 || fs.started[0].Request != "sum the values" {
		t.Fatalf("started: %+v", fs.started)
	}
	var got map[string]any
	if err := json.Unmarshal(fs.started[0].Input, &got); err != nil || got["ads_blocked_today"] != float64(7) || len(got["items"].([]any)) != 2 {
		t.Errorf("the core is given the whole answer, not the fitted text: %s", fs.started[0].Input)
	}
	if strings.Contains(res.Text, "7") && strings.Contains(res.Text, "ads_blocked") {
		t.Errorf("the model is told a build started and nothing of the data: %q", res.Text)
	}
	if _, saved := call(t, s, http.MethodGet, RouteScripts, ""); len(saved["scripts"].([]any)) != 0 {
		t.Errorf("a proposal saves nothing: %v", saved)
	}
	if !strings.Contains(res.Text, "still being built") || !strings.Contains(res.Text, "may fail") || !strings.Contains(res.Text, `never say it is ready`) {
		t.Errorf("the model is told the build is running, may fail, and must not call it ready: %q", res.Text)
	}
}

func TestProposeScript_RefusesInWordsTheModelCanActOn(t *testing.T) {
	s, _, fs := startedWithScript(t)
	for name, c := range map[string]struct{ args, want string }{
		"unknown source":   {`{"source":"nope","request":"x"}`, "no saved HTTP source"},
		"unknown read":     {`{"source":"router","read":"zzz","request":"x"}`, "its reads are: "},
		"not an object":    {`[1]`, "arguments"},
		"a busy builder":   {`{"source":"router","request":"x"}`, "another build"},
		"a refused answer": {`{"source":"router","request":"x"}`, "too large"},
	} {
		fs.mu.Lock()
		fs.buildErr = nil
		switch name {
		case "a busy builder":
			fs.buildErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "another build is running: wait for it or stop it")
		case "a refused answer":
			fs.buildErr = stacksdk.Errorf(stacksdk.CodeInvalid, "the answer is too large to build from")
		}
		fs.mu.Unlock()
		res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(c.args))
		if err != nil || !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: want a refusal mentioning %q, got %v %+v", name, c.want, err, res)
		}
	}
}

func TestProposeScript_IsOfferedOnlyWhenThereIsASourceAndTheHostRunsScripts(t *testing.T) {
	s, _ := startedStack(t) // a host with no Script port
	tools, _ := s.ListTools(t.Context())
	for _, tl := range tools {
		if tl.Name == ProposeScriptTool {
			t.Fatal("without the port there is no script tool")
		}
	}
	s2, _, _ := startedWithScript(t)
	tools, _ = s2.ListTools(t.Context())
	offered := false
	for _, tl := range tools {
		offered = offered || tl.Name == ProposeScriptTool
	}
	if !offered {
		t.Error("a source and the port: the tool is offered")
	}
}

func TestScriptsSave_StoresAReadyBuildAndOffersItToPanelsNeverToAChat(t *testing.T) {
	s, h, _ := startedWithScript(t)
	status, out := saveScript(t, s)
	if status != http.StatusCreated || out["tool"] != "script_sum_of_values" {
		t.Fatalf("%d %v", status, out)
	}
	if !strings.Contains(h.doc(), `"scripts"`) || !strings.Contains(h.doc(), "print(1)") {
		t.Errorf("the script is kept in the settings: %s", h.doc())
	}
	tools, _ := s.ListTools(t.Context())
	for _, tl := range tools {
		if strings.HasPrefix(tl.Name, ScriptToolPrefix) {
			t.Errorf("a chat is never offered a saved script: %s", tl.Name)
		}
	}
	if _, err := s.CallDynamic(t.Context(), "script_sum_of_values", nil); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Errorf("a chat cannot call it even by name: %v", err)
	}
	tl := s.toolsNow()
	if !readable(panelData(tl, s.settingsNow(t.Context())), nil)["script_sum_of_values"] {
		t.Error("a panel may read it")
	}
}

func TestScriptsSave_FailsLoudlyWhenTheCoreDropsTheScripts(t *testing.T) {
	s, h, _ := startedWithScript(t)
	h.mu.Lock()
	h.dropScripts = true
	h.mu.Unlock()
	status, out := saveScript(t, s)
	if status != http.StatusInternalServerError {
		t.Fatalf("a save the core did not keep must not say it worked: %d %v", status, out)
	}
}

func TestScriptsSave_ChecksEverythingBeforeItTakesTheBuild(t *testing.T) {
	s, _, fs := startedWithScript(t)
	for name, body := range map[string]string{
		"no title":       `{"build":"b1","title":" ","source":"router","read":"summary"}`,
		"unknown source": `{"build":"b1","title":"x","source":"nope","read":"summary"}`,
		"unknown read":   `{"build":"b1","title":"x","source":"router","read":"zzz"}`,
		"no build id":    `{"title":"x","source":"router","read":"summary"}`,
	} {
		if status, _ := call(t, s, http.MethodPost, RouteScripts, body); status != http.StatusBadRequest {
			t.Errorf("%s: %d", name, status)
		}
	}
	if len(fs.taken) != 0 {
		t.Fatalf("a refused save leaves the build to be saved again: %v", fs.taken)
	}
	if status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"gone","title":"x","source":"router","read":"summary"}`); status != http.StatusNotFound || !strings.Contains(out["error"].(string), "ask again") {
		t.Errorf("a forgotten build says to ask again: %d %v", status, out)
	}
}

func TestScript_RunsOnTheWholeAnswerAndAFailureIsTheCoresFixedSentence(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	caller := stackCaller{s: s, card: true}
	res, err := caller.Call(t.Context(), "script_sum_of_values", nil)
	if err != nil || res.IsError || res.Text != `{"total":3}` {
		t.Fatalf("%v %+v", err, res)
	}
	if len(fs.ran) != 1 || fs.ran[0].Code != "print(1)" || string(fs.ran[0].Paths) != `["items[*].v"]` || !strings.Contains(string(fs.ran[0].Input), `"ads_blocked_today":7`) {
		t.Errorf("the run is the saved script with its recorded shape on the raw answer: %+v", fs.ran)
	}

	fs.mu.Lock()
	fs.runErr = stacksdk.Errorf(stacksdk.CodeInvalid, "the data no longer has the shape the script was written for")
	fs.mu.Unlock()
	res, err = caller.Call(t.Context(), "script_sum_of_values", nil)
	if err != nil || !res.IsError || !strings.Contains(res.Text, "shape") || !strings.Contains(res.Text, "rebuild") {
		t.Errorf("a changed shape is named with the way out: %v %+v", err, res)
	}
	_, list := call(t, s, http.MethodGet, RouteScripts, "")
	row := list["scripts"].([]any)[0].(map[string]any)
	if row["problem"] == nil || row["last_run"] == nil {
		t.Errorf("the page shows the last run's problem: %v", row)
	}

	fs.mu.Lock()
	fs.runErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "scripts are busy: try again shortly")
	fs.mu.Unlock()
	_, err = caller.Call(t.Context(), "script_sum_of_values", nil)
	var tr panels.TransientError
	if !errors.As(err, &tr) {
		t.Errorf("a busy host is transient so a panel keeps its last good reading: %v", err)
	}
}

func TestScript_StopsWithItsSourceAndWithSourcesOff(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	call(t, s, http.MethodDelete, RouteSources+"?name=router", "")
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Errorf("a script of a source that is gone is not offered: %+v", got)
	}
	if _, list := call(t, s, http.MethodGet, RouteScripts, ""); list["scripts"].([]any)[0].(map[string]any)["gone"] != true {
		t.Errorf("the page says its source is gone: %v", list)
	}
}

func TestScriptsRemove_DeletesAndForgets(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	if status, _ := call(t, s, http.MethodDelete, RouteScripts+"?id=script_zzz", ""); status != http.StatusNotFound {
		t.Errorf("unknown id: %d", status)
	}
	if status, _ := call(t, s, http.MethodDelete, RouteScripts+"?id=sum_of_values", ""); status != http.StatusOK {
		t.Fatalf("delete: %d", status)
	}
	if _, list := call(t, s, http.MethodGet, RouteScripts, ""); len(list["scripts"].([]any)) != 0 {
		t.Errorf("%v", list)
	}
}

func TestScriptsRemove_TakesDownThePanelsThatOnlyReadThatScript(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	tool := ScriptToolPrefix + "sum_of_values"
	// A mixed panel keeps its other piece: the removed script's piece shows its own problem.
	only := `{"id":"only","title":"Only","pieces":[{"kind":"number","title":"T","tool":"` + tool + `","path":"total"}]}`
	mixed := `{"id":"mixed","title":"Mixed","pieces":[{"kind":"number","title":"T","tool":"` + tool + `","path":"total"},{"kind":"number","title":"U","tool":"source__router","path":"ads_blocked_today"}]}`
	for _, body := range []string{only, mixed} {
		if status, out := call(t, s, http.MethodPost, RoutePanels, body); status != http.StatusCreated {
			t.Fatalf("panel: %d %v", status, out)
		}
	}
	if status, _ := call(t, s, http.MethodDelete, RouteScripts+"?id=sum_of_values", ""); status != http.StatusOK {
		t.Fatalf("delete: %d", status)
	}
	var ids []string
	for _, p := range s.settingsNow(t.Context()).Panels {
		ids = append(ids, p.ID)
	}
	if len(ids) != 1 || ids[0] != "mixed" {
		t.Errorf("only the panel that read nothing else goes with the script: %v", ids)
	}
}

func TestScriptsBuild_ReadsAndCancelsByIdAndSaysWhenItIsForgotten(t *testing.T) {
	s, _, _ := startedWithScript(t)
	if status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=b1", ""); status != http.StatusOK || out["state"] != "building" {
		t.Errorf("%d %v", status, out)
	}
	if status, _ := call(t, s, http.MethodGet, RouteScriptsBuild+"?id=zz", ""); status != http.StatusNotFound {
		t.Errorf("forgotten: %d", status)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsBuildCancel, `{"id":"b1"}`); status != http.StatusNoContent {
		t.Errorf("cancel: %d", status)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsBuildCancel, `{"id":"zz"}`); status != http.StatusNotFound {
		t.Errorf("cancel forgotten: %d", status)
	}
}

func TestFreeScriptID_IsAToolNameAndNeverRepeats(t *testing.T) {
	have := []savedScript{{ID: "sum_of_values"}}
	for title, want := range map[string]string{"Sum of values": "sum_of_values_2", "  ": "script", "Über — ÇA!": "ber_a", "A": "a"} {
		if got := freeScriptID(title, have); got != want {
			t.Errorf("%q: %q, want %q", title, got, want)
		}
	}
}

// A script reads a saved HTTP source only. A request naming anything else (an MCP server such as nodeherder was the 2026-12-19 case) is refused with
// the names that do work, so the model can say so or pick one instead of going back to the server.
func TestProposeScript_ARefusalNamesTheSourcesThatWorkAndSaysItIsNotAnMCPServer(t *testing.T) {
	s, _, fs := startedWithScript(t)
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"nodeherder","request":"rank the largest"}`))
	if err != nil || !res.IsError || len(fs.started) != 0 {
		t.Fatalf("refused, nothing started: %v %+v", err, res)
	}
	for _, want := range []string{"HTTP source", "MCP server", "router"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("the refusal should say %q: %q", want, res.Text)
		}
	}
}

// A model that leaves the read out of a source with several reads (the 2026-12-19 lfm run, which tried four times) is told the read names, the way an
// ordinary read's refusal does, so it can name one.
func TestProposeScript_ARefusedMissingReadNamesTheReads(t *testing.T) {
	s, _, fs := startedWithScript(t)
	ts, _ := jsonServer(t, scriptBody)
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"media","url":"`+ts.URL+`","reads":[`+summaryRead+`,{"name":"more","path":"/more"}]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"media","request":"rank the largest"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "its reads are: summary; more") {
		t.Fatalf("want a refusal naming the reads, got %v %+v", err, res)
	}
	if len(fs.started) != 0 {
		t.Errorf("a refused call starts no build: %+v", fs.started)
	}
}

// A removed script is kept on a shelf, so the assistant's card can add it back without a new build (the build is forgotten once it is saved).
func TestScriptsRestore_AddsARemovedScriptBackWithItsCode(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum_of_values"}`); status != http.StatusNotFound {
		t.Errorf("a script that is still saved is not on the shelf: %d", status)
	}
	call(t, s, http.MethodDelete, RouteScripts+"?id=sum_of_values", "")
	status, out := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum_of_values"}`)
	if status != http.StatusCreated || out["id"] != "sum_of_values" || out["code"] != "print(1)" || out["title"] != "Sum of values" {
		t.Fatalf("restore: %d %v", status, out)
	}
	if _, list := call(t, s, http.MethodGet, RouteScripts, ""); len(list["scripts"].([]any)) != 1 {
		t.Errorf("the script is saved again: %v", list)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum_of_values"}`); status != http.StatusNotFound {
		t.Errorf("a restored script leaves the shelf: %d", status)
	}
}

func TestScriptsRestore_RefusesWhenItsSourceIsGone(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	call(t, s, http.MethodDelete, RouteScripts+"?id=sum_of_values", "")
	call(t, s, http.MethodDelete, RouteSources+"?name=router", "")
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum_of_values"}`); status != http.StatusBadRequest {
		t.Errorf("a script over a source that is gone cannot come back: %d", status)
	}
}

// The chat model is told a script sees one answer only: a "last two readings" request was drafted for a source that holds no history, and the build could
// only say it cannot. The description is cut at a cap, so the closing rule must still be there.
func TestProposeScriptDescriptionSaysOneAnswerAndSurvivesTheCap(t *testing.T) {
	d := proposeScriptTool().Description
	for _, want := range []string{"never an earlier answer", "last two readings", "not a draft"} {
		if !strings.Contains(d, want) {
			t.Errorf("the description lacks %q: %s", want, d)
		}
	}
}

// A read that names a field the answer does not hold (a Jellyfin read without a user returns movies with no play counts) used to cost the owner a
// model run that ended in "the data does not hold what this needs". The check is on the data, so it refuses at once, in the owner's words.
func TestProposeScript_RefusesAtOnceWhenAFieldTheReadNamesIsNotInTheAnswer(t *testing.T) {
	s, _, fs := startedWithScript(t)
	ts, _ := jsonServer(t, scriptBody)
	read := `{"name":"plays","path":"/api","fields":[{"label":"Key","path":"items[*].k"},{"label":"Plays","path":"items[*].user.plays"}]}`
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"media","url":"`+ts.URL+`","reads":[`+read+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"media","read":"plays","request":"rank the most played"}`))
	if err != nil || !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, "Plays") || !strings.Contains(res.Text, "items[*].user.plays") || strings.Contains(res.Text, "Key") {
		t.Fatalf("want a refusal naming only the empty field and its path, got %v %+v", err, res)
	}
	if len(fs.started) != 0 {
		t.Errorf("no model run is spent on data that cannot answer: %+v", fs.started)
	}
}

// After one real read, a field the service left empty is no longer offered to the menu, though the read still declares it.
func TestMarkCut_DropsTheFieldsTheLastAnswerLeftEmpty(t *testing.T) {
	sv := stacksdk.Service{Parts: []stacksdk.ServicePart{{Name: "playcounts", Fields: []string{"Title", "Plays"}}, {Name: "movies", Fields: []string{"Title"}}}}
	markCut(&sv, []sources.ReadState{{Name: "playcounts", State: sources.StateOK, Dry: []string{"Plays"}}, {Name: "movies", State: sources.StateOK}})
	if got := sv.Parts[0].Fields; len(got) != 1 || got[0] != "Title" {
		t.Errorf("playcounts fields = %v", got)
	}
	if got := sv.Parts[1].Fields; len(got) != 1 {
		t.Errorf("movies keeps its fields: %v", got)
	}
}

func TestProposeScript_TellsTheCoreWhatTheReadSaysItHolds(t *testing.T) {
	s, _, fs := startedWithScript(t)
	ts, _ := jsonServer(t, scriptBody)
	read := `{"name":"sizes","about":"Every item with its size","path":"/api","fields":[{"label":"Key","path":"items[*].k"},{"label":"Size","path":"items[*].v"}]}`
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"media","url":"`+ts.URL+`","reads":[`+read+`]}`); status != http.StatusCreated {
		t.Fatalf("source: %d %v", status, out)
	}
	if res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"media","read":"sizes","request":"rank"}`)); err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	if h := fs.started[0].Hint; !strings.Contains(h, "Every item with its size") || !strings.Contains(h, `Size at ["items"][every item]["v"]`) {
		t.Errorf("hint = %q", h)
	}
}

func TestScriptsUpdate_SwitchesAScriptOffAndOnAndRenamesIt(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	caller := stackCaller{s: s, card: true}
	if status, out := call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","off":true}`); status != http.StatusOK || out["off"] != true {
		t.Fatalf("off: %d %v", status, out)
	}
	// A panel's read of an off script says it is switched off (not that a source is gone), and nothing runs.
	if res, err := caller.Call(t.Context(), "script_sum_of_values", nil); err != nil || !res.IsError || !strings.Contains(res.Text, "switched off") || len(fs.ran) != 0 {
		t.Errorf("an off script runs nothing and says why: %v %+v ran=%d", err, res, len(fs.ran))
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Errorf("a panel is not offered an off script: %+v", got)
	}
	if status, out := call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","off":false,"title":"  Total of values "}`); status != http.StatusOK || out["off"] == true || out["title"] != "Total of values" {
		t.Fatalf("on and renamed: %d %v", status, out)
	}
	if res, err := caller.Call(t.Context(), "script_sum_of_values", nil); err != nil || res.IsError || len(fs.ran) != 1 {
		t.Errorf("a script that is on again runs: %v %+v", err, res)
	}
	if got := s.settingsNow(t.Context()).Scripts[0].ID; got != "sum_of_values" {
		t.Errorf("a rename never changes the id a panel reads by: %q", got)
	}
}

func TestScriptsUpdate_RefusesWhatItCannotDo(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	for body, want := range map[string]int{
		`{"id":"nope","off":true}`:           http.StatusNotFound,
		`{"off":true}`:                       http.StatusBadRequest,
		`{"id":"sum_of_values"}`:             http.StatusBadRequest,
		`{"id":"sum_of_values","title":" "}`: http.StatusBadRequest,
		`not json`:                           http.StatusBadRequest,
	} {
		if status, _ := call(t, s, http.MethodPost, RouteScriptsUpdate, body); status != want {
			t.Errorf("%s: %d, want %d", body, status, want)
		}
	}
}

func TestScriptsLedger_SavesRemovalsAndSwitchesAreUndoable(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	if got := changeNames(t, s); len(got) == 0 || got[0]["kind"] != "script" || got[0]["action"] != "added" || got[0]["name"] != "sum_of_values" {
		t.Fatalf("a saved script is noted: %v", got)
	}
	call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","off":true}`)
	if got := changeNames(t, s); got[0]["action"] != "changed" {
		t.Fatalf("a switch is noted: %v", got)
	}
	if status, out := undoAt(t, s, 0); status != http.StatusOK {
		t.Fatalf("undo the switch: %d %v", status, out)
	}
	if s.settingsNow(t.Context()).Scripts[0].Off {
		t.Error("the script is on again")
	}
	call(t, s, http.MethodDelete, RouteScripts+"?id=sum_of_values", "")
	if got := changeNames(t, s); got[0]["action"] != "removed" || got[0]["undoable"] != true {
		t.Fatalf("a removal is noted: %v", got)
	}
	if status, out := undoAt(t, s, 0); status != http.StatusOK {
		t.Fatalf("undo the removal: %d %v", status, out)
	}
	set := s.settingsNow(t.Context())
	if len(set.Scripts) != 1 || set.Scripts[0].Code != "print(1)" || len(set.RemovedScripts) != 0 {
		t.Errorf("the script is back with its code and off the shelf: %+v", set)
	}
	// The save itself is now the latest change of the item: undoing it removes the script, and its code goes on the shelf like any removal.
	if status, _ := undoAt(t, s, 0); status != http.StatusOK || len(s.settingsNow(t.Context()).Scripts) != 0 {
		t.Errorf("undo of an added script removes it: %d", status)
	}
	if shelf := s.settingsNow(t.Context()).RemovedScripts; len(shelf) != 1 || shelf[0].Code != "print(1)" {
		t.Errorf("an undone save keeps its code on the shelf: %+v", shelf)
	}
}

func TestScriptsLedger_AnOlderCopyNeverOverwritesNewerWork(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","off":true}`)
	got := changeNames(t, s)
	// Another change since: the first entry (added) is no longer the latest of its item.
	if status, _ := undoAt(t, s, 1); status != http.StatusConflict {
		t.Errorf("only the latest change of an item undoes: %d %v", status, got)
	}
}

// readyBuild makes the fake's build b1 ready with this code and dry-run result, as the core would after a good build.
func readyBuild(fs *fakeScript, code, result string) {
	fs.mu.Lock()
	defer fs.mu.Unlock()
	fs.taken = nil
	fs.draft = stacksdk.ScriptDraft{Request: "sum v again", Code: code, Paths: json.RawMessage(`["items[*].v"]`)}
	fs.view = &stacksdk.ScriptBuild{ID: "b1", State: "ready", Request: "sum v again", Code: code, Result: json.RawMessage(result)}
}

const replaceBody = `{"build":"b1","title":"","source":"router","read":"summary","replaces":"sum_of_values"`

func TestScriptsReplace_KeepsTheIdItsSwitchAndItsNameAndSwapsTheCode(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","off":true}`)
	readyBuild(fs, "print(2)", `{"total":9}`)
	status, out := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`)
	if status != http.StatusOK || out["id"] != "sum_of_values" || out["code"] != "print(2)" || out["title"] != "Sum of values" || out["off"] != true {
		t.Fatalf("replace: %d %v", status, out)
	}
	set := s.settingsNow(t.Context())
	if len(set.Scripts) != 1 || set.Scripts[0].Request != "sum v again" || len(set.RemovedScripts) != 0 {
		t.Errorf("one script, the new request, nothing shelved: %+v", set)
	}
	if got := changeNames(t, s); got[0]["action"] != "changed" || got[0]["kind"] != "script" {
		t.Fatalf("the swap is a change in the ledger: %v", got)
	}
	if status, _ := undoAt(t, s, 0); status != http.StatusOK || s.settingsNow(t.Context()).Scripts[0].Code != "print(1)" {
		t.Errorf("undo puts the old code back under the same id: %d", status)
	}
}

func TestScriptsReplace_ARenameInTheSameSaveIsKept(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	readyBuild(fs, "print(2)", `{"total":9}`)
	status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Total","source":"router","read":"summary","replaces":"sum_of_values"}`)
	if status != http.StatusOK || out["title"] != "Total" || out["id"] != "sum_of_values" {
		t.Errorf("%d %v", status, out)
	}
}

func TestScriptsReplace_ATargetThatIsGoneLeavesTheBuildUntaken(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	readyBuild(fs, "print(2)", `{"total":9}`)
	fs.mu.Lock()
	fs.taken = nil
	fs.mu.Unlock()
	body := `{"build":"b1","title":"","source":"router","read":"summary","replaces":"nope"}`
	if status, _ := call(t, s, http.MethodPost, RouteScripts, body); status != http.StatusNotFound {
		t.Errorf("a script that is gone: %d", status)
	}
	if len(fs.taken) != 0 {
		t.Error("the build is kept so the owner can add it as a new script")
	}
}

func TestScriptsReplace_WorksWhenTheListIsFullAndAddingIsRefused(t *testing.T) {
	s, _, fs := startedWithScript(t)
	full := make([]savedScript, MaxScripts)
	for i := range full {
		full[i] = savedScript{ID: fmt.Sprintf("s%d", i), Title: "S", Request: "r", Source: "router", Read: "summary", Code: "print(1)", Paths: json.RawMessage(`[]`)}
	}
	if err := s.persistScripts(t.Context(), full, nil); err != nil {
		t.Fatal(err)
	}
	readyBuild(fs, "print(2)", `{"total":9}`)
	if status, _ := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"New","source":"router","read":"summary"}`); status != http.StatusConflict {
		t.Errorf("a new script past the limit is refused: %d", status)
	}
	if status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"","source":"router","read":"summary","replaces":"s3"}`); status != http.StatusOK {
		t.Errorf("a replace adds nothing, so a full list may do it: %d %v", status, out)
	}
}

func TestScriptsReplace_NamesThePanelsThatWouldGoBlankAndForceOverridesIt(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	panel := `{"id":"tot","title":"Total panel","pieces":[{"kind":"number","title":"T","tool":"script_sum_of_values","path":"total"}]}`
	if status, out := call(t, s, http.MethodPost, RoutePanels, panel); status != http.StatusCreated {
		t.Fatalf("panel: %d %v", status, out)
	}
	readyBuild(fs, "print(2)", `{"other":1}`)
	fs.mu.Lock()
	fs.taken = nil
	fs.mu.Unlock()
	status, out := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`)
	if status != http.StatusConflict || !strings.Contains(fmt.Sprint(out["panels"]), "Total panel") || out["code"] != CodePanelsBlank || out["detail"] != "Total panel" || len(fs.taken) != 0 {
		t.Fatalf("a panel that would show nothing is named and nothing is taken: %d %v taken=%v", status, out, fs.taken)
	}
	if got := s.settingsNow(t.Context()).Scripts[0].Code; got != "print(1)" {
		t.Errorf("nothing changed: %q", got)
	}
	if status, out := call(t, s, http.MethodPost, RouteScripts, replaceBody+`,"force":true}`); status != http.StatusOK {
		t.Errorf("force replaces anyway: %d %v", status, out)
	}
}

func TestScriptsReplace_APanelThatStillShowsItsValueIsNotInTheWay(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	panel := `{"id":"tot","title":"Total panel","pieces":[{"kind":"number","title":"T","tool":"script_sum_of_values","path":"total"}]}`
	call(t, s, http.MethodPost, RoutePanels, panel)
	readyBuild(fs, "print(2)", `{"total":12}`)
	if status, out := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`); status != http.StatusOK {
		t.Errorf("%d %v", status, out)
	}
}

func TestScriptsReplace_RefusesABuildThatIsNotReady(t *testing.T) {
	s, _, _ := startedWithScript(t)
	saveScript(t, s)
	if status, _ := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`); status != http.StatusConflict {
		t.Errorf("a build still running cannot replace: %d", status)
	}
}

func TestProposeScript_RefusesAtOnceWhenTheListIsFullAndNoScriptReadsThatSource(t *testing.T) {
	s, _, fs := startedWithScript(t)
	full := make([]savedScript, MaxScripts)
	for i := range full {
		full[i] = savedScript{ID: fmt.Sprintf("s%d", i), Title: "S", Source: "plex", Read: "series"}
	}
	if err := s.persistScripts(t.Context(), full, nil); err != nil {
		t.Fatal(err)
	}
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"router","read":"summary","request":"sum v"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Text, "removes one") || len(fs.started) != 0 {
		t.Errorf("no minutes of the model for a script that cannot be saved: %v %+v started=%d", err, res, len(fs.started))
	}
}

func TestScriptsReplace_ABlipReadingTheBuildDoesNotCloseTheCard(t *testing.T) {
	s, _, fs := startedWithScript(t)
	saveScript(t, s)
	readyBuild(fs, "print(2)", `{"total":9}`)
	fs.mu.Lock()
	fs.buildErr = nil
	fs.viewErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "core busy")
	fs.mu.Unlock()
	if status, _ := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`); status != http.StatusServiceUnavailable {
		t.Errorf("a transient failure is not a closed build (404): %d", status)
	}
	fs.mu.Lock()
	fs.viewErr = nil
	fs.mu.Unlock()
	if status, _ := call(t, s, http.MethodPost, RouteScripts, replaceBody+`}`); status != http.StatusOK {
		t.Errorf("pressing again works: %d", status)
	}
}

func TestProposeScript_StillBuildsWhenTheListIsFullAndSaysTheCardWillOnlyReplace(t *testing.T) {
	s, _, _ := startedWithScript(t)
	full := make([]savedScript, MaxScripts)
	for i := range full {
		full[i] = savedScript{ID: fmt.Sprintf("s%d", i), Title: "S", Source: "router", Read: "summary"}
	}
	if err := s.persistScripts(t.Context(), full, nil); err != nil {
		t.Fatal(err)
	}
	if !scriptable(s.toolsNow(), s.settingsNow(t.Context())) {
		t.Error("a full list still offers the build tool: changing a script must stay possible")
	}
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"router","read":"summary","request":"sum v"}`))
	if err != nil || res.IsError || res.Card.Kind != ScriptCardKind || !strings.Contains(res.Text, "replace one") {
		t.Errorf("%v %+v", err, res)
	}
}

// Every script ever added is kept, on a panel or not. The list says which panels read each, and a build started on a full list says how many are on none.
func TestScriptsList_SaysWhichPanelsReadEachScript(t *testing.T) {
	s, _, _ := startedWithScript(t)
	full := make([]savedScript, MaxScripts)
	for i := range full {
		full[i] = savedScript{ID: fmt.Sprintf("s%d", i), Title: "S", Request: "r", Source: "router", Read: "summary", Code: "print(1)", Paths: json.RawMessage(`[]`)}
	}
	if err := s.persistScripts(t.Context(), full, nil); err != nil {
		t.Fatal(err)
	}
	if status, out := call(t, s, http.MethodPost, RoutePanels, `{"id":"tot","title":"Total panel","pieces":[{"kind":"number","title":"T","tool":"script_s1","path":"total"}]}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	_, out := call(t, s, http.MethodGet, RouteScripts, "")
	list := out["scripts"].([]any)
	if got := fmt.Sprint(list[1].(map[string]any)["panels"]); got != "[Total panel]" {
		t.Errorf("read by a panel: %s", got)
	}
	if got := list[0].(map[string]any)["panels"]; got != nil {
		t.Errorf("read by none: %v", got)
	}
	if text := buildStartedText(s.settingsNow(t.Context())); !strings.Contains(text, "12 saved scripts") || !strings.Contains(text, "11 of them on no panel") {
		t.Errorf("%s", text)
	}
}

func savedAtOf(t *testing.T, s *Stack, id string) string {
	t.Helper()
	for _, sc := range s.settingsNow(t.Context()).Scripts {
		if sc.ID == id {
			return sc.SavedAt
		}
	}
	t.Fatalf("no script %q", id)
	return ""
}

func TestScripts_ASaveAndAReplaceDateTheCodeAndNothingElseDoes(t *testing.T) {
	s, _, fs := startedWithScript(t)
	at := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return at }
	saveScript(t, s)
	if got := savedAtOf(t, s, "sum_of_values"); got != "2026-12-22T09:00:00Z" {
		t.Fatalf("saved at %q", got)
	}
	_, list := call(t, s, http.MethodGet, RouteScripts, "")
	if got := list["scripts"].([]any)[0].(map[string]any)["saved_at"]; got != "2026-12-22T09:00:00Z" {
		t.Errorf("the page is told when: %v", got)
	}
	at = at.Add(time.Hour)
	call(t, s, http.MethodPost, RouteScriptsUpdate, `{"id":"sum_of_values","title":"Other name","off":true}`)
	if got := savedAtOf(t, s, "sum_of_values"); got != "2026-12-22T09:00:00Z" {
		t.Errorf("a rename and a switch are not new code: %q", got)
	}
	fs.mu.Lock()
	fs.taken, fs.view = nil, &stacksdk.ScriptBuild{ID: "b1", State: "ready", Result: json.RawMessage(`{"total":3}`)}
	fs.mu.Unlock()
	if status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","source":"router","read":"summary","replaces":"sum_of_values"}`); status != http.StatusOK {
		t.Fatalf("replace: %d %v", status, out)
	}
	if got := savedAtOf(t, s, "sum_of_values"); got != "2026-12-22T10:00:00Z" {
		t.Errorf("a replace is new code: %q", got)
	}
}

func TestScriptsRemove_TakesSeveralInOneSaveAndSaysWhatWent(t *testing.T) {
	s, h, _ := startedWithScript(t)
	one := func(id string) string {
		return `{"id":"` + id + `","title":"` + id + `","request":"r","source":"router","read":"summary","code":"print(1)","paths":["items[*].v"]}`
	}
	h.set("scripts", "["+one("a")+","+one("b")+","+one("c")+"]")
	// This panel reads two of the scripts and nothing else: it goes only when both do.
	both := `{"id":"both","title":"Both","pieces":[{"kind":"number","title":"A","tool":"script_a","path":"total"},{"kind":"number","title":"B","tool":"script_b","path":"total"}]}`
	if status, out := call(t, s, http.MethodPost, RoutePanels, both); status != http.StatusCreated {
		t.Fatalf("panel: %d %v", status, out)
	}
	if status, _ := call(t, s, http.MethodDelete, RouteScripts+"?id=a&id=gone", ""); status != http.StatusNotFound {
		t.Errorf("a list naming one that is gone: %d", status)
	}
	if n := len(s.settingsNow(t.Context()).Scripts); n != 3 {
		t.Fatalf("a refused removal removes nothing: %d left", n)
	}
	status, out := call(t, s, http.MethodDelete, RouteScripts+"?id=a&id=b", "")
	if status != http.StatusOK || fmt.Sprint(out["scripts"], out["panels"]) != "[a b] [both]" {
		t.Fatalf("remove: %d %v", status, out)
	}
	set := s.settingsNow(t.Context())
	if len(set.Scripts) != 1 || set.Scripts[0].ID != "c" || len(set.RemovedScripts) != 2 || len(set.Panels) != 0 {
		t.Errorf("left %v, shelf %d, panels %d", set.Scripts, len(set.RemovedScripts), len(set.Panels))
	}
	var noted []string
	for _, c := range changeNames(t, s) {
		if c["action"] == actionRemoved && c["undoable"] == true {
			noted = append(noted, c["name"].(string))
		}
	}
	if slices.Sort(noted); fmt.Sprint(noted) != "[a b both]" {
		t.Errorf("each has its own entry to undo: %v", noted)
	}
}
