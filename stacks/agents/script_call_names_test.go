package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

func builtFrom(t *testing.T, s *Stack, fs *fakeScript, args string) (scriptCard, stacksdk.ScriptBuildRequest) {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(args))
	if err != nil || res.IsError || res.Card.Kind != ScriptCardKind {
		t.Fatalf("%s: %v %s", args, err, res.Text)
	}
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	fs.mu.Lock()
	defer fs.mu.Unlock()
	return card, fs.started[len(fs.started)-1]
}

// ADR-0175: a script names its tools as the chat does, and nothing of the answer. The builder sees the shape of every answer under the call's name.
func TestProposeScript_NamesOnlyItsTools(t *testing.T) {
	s, fs := scriptEvalStack(t)
	card, build := builtFrom(t, s, fs, `{"request":"free space of each folder as a share of its disk","calls":[{"tool":"mcp__home__list_folders"},{"tool":"mcp__home__list_disks","args":{}}]}`)
	if len(card.Calls) != 2 || card.Calls[0].Server != "home" || card.Calls[0].Tool != "list_folders" || card.Calls[0].Name != "list-folders" || card.Calls[1].Name != "list-disks" {
		t.Errorf("the card shows the exact calls: %+v", card.Calls)
	}
	var in map[string]map[string]any
	if err := json.Unmarshal(build.Input, &in); err != nil || in["list-folders"]["folders"] == nil || in["list-disks"]["disks"] == nil {
		t.Errorf("%v %s", err, build.Input)
	}
	if len(build.Fields) != 0 || !strings.Contains(build.Hint, `["list-folders"]`) || !strings.Contains(build.Hint, `["list-disks"]`) || strings.Contains(build.Hint, "needs these values") {
		t.Errorf("fields %v, hint %q", build.Fields, build.Hint)
	}
	if strings.Contains(mustJSON(card), `"fields"`) {
		t.Error("a call without fields has none on the card")
	}
}

func TestProposeScript_ACallIsNamedByWhatItAsks(t *testing.T) {
	s, fs := scriptEvalStack(t)
	for _, device := range []string{"rain-sensor", "garden-thermometer", "weather-alert"} {
		if _, err := s.CallDynamic(t.Context(), "mcp__home__query_device", json.RawMessage(`{"device":"`+device+`"}`)); err != nil {
			t.Fatal(err)
		}
	}
	card, _ := builtFrom(t, s, fs, `{"request":"x","calls":[{"tool":"mcp__home__query_device","args":{"device":"rain-sensor"}},{"tool":"mcp__home__query_device","args":{"device":"garden-thermometer"}},{"tool":"mcp__home__query_device","args":{"device":"rain-sensor"}},{"name":"The Alert!","server":"home","tool":"query_device","args":{"device":"weather-alert"}}]}`)
	var names []string
	for _, c := range card.Calls {
		names = append(names, c.Name)
	}
	if got := strings.Join(names, " "); got != "rain-sensor garden-thermometer rain-sensor-2 the-alert" {
		t.Errorf("%s", got)
	}
}

// One read of one saved source needs no passphrase and is stored as it always was, so a script of that kind can still be restored and replaced.
func TestProposeScript_OneSourceReadIsTheOrdinaryKind(t *testing.T) {
	s, fs := scriptEvalStack(t)
	for _, call := range []string{
		`{"tool":"source__jellyfin","args":{"read":"films"}}`,
		`{"tool":"jellyfin","args":{"read":"films"}}`,
		`{"name":"jellyfin","server":"jellyfin","tool":"source__jellyfin","args":{"read":"films"}}`,
	} {
		card, build := builtFrom(t, s, fs, `{"request":"x","calls":[`+call+`]}`)
		if card.SourceKind != "" || card.Source != "jellyfin" || card.Read != "films" || len(card.Calls) != 0 || !strings.Contains(string(build.Input), evalFilm(0)) {
			t.Errorf("%s: %+v", call, card)
		}
	}
}

func TestProposeScript_JoinsASourceAndAServer(t *testing.T) {
	s, fs := scriptEvalStack(t)
	card, build := builtFrom(t, s, fs, `{"request":"library size as a share of the disks","calls":[{"tool":"source__jellyfin","args":{"read":"libraries"}},{"tool":"mcp__home__list_disks"}]}`)
	if card.SourceKind != SourceMCPCalls || card.Source != "home, jellyfin" || card.Calls[0].Name != "libraries" {
		t.Errorf("%+v", card)
	}
	if !strings.Contains(string(build.Input), `"libraries":{"libraries":`) || !strings.Contains(string(build.Input), `"list-disks":{"disks":`) {
		t.Errorf("%s", build.Input)
	}
	// It is saved with the passphrase, runs on fresh answers of both, and is gone when either is.
	fs.output, fs.draft = `{"share":1}`, stacksdk.ScriptDraft{Request: "x", Code: "print(1)", Paths: json.RawMessage(`[]`)}
	if status, _ := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Share"}`); status != http.StatusForbidden {
		t.Errorf("the ordinary save must refuse it: %d", status)
	}
	if status, out := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Share"}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	res, err := s.callTool(t.Context(), "script_share", nil, callHow{})
	if err != nil || res.IsError || !strings.Contains(string(fs.ran[len(fs.ran)-1].Input), `"Films"`) {
		t.Fatalf("%v %s", err, res.Text)
	}
	if status, out := call(t, s, http.MethodDelete, RouteSources+"?name=jellyfin", ""); status != http.StatusOK && status != http.StatusNoContent {
		t.Fatalf("%d %v", status, out)
	}
	if res, err := s.callTool(t.Context(), "script_share", nil, callHow{}); err == nil && !res.IsError {
		t.Errorf("it must not run without its source: %s", res.Text)
	}
}

func TestProposeScript_ToolsItCannotReadAreRefusedBeforeTheBuild(t *testing.T) {
	s, fs := scriptEvalStack(t)
	for name, c := range map[string]struct{ calls, want string }{
		"a name nobody has":            {`{"tool":"list_disks"}`, "mcp__home__list_disks"},
		"another name nobody has":      {`{"tool":"mcp__home__disks"}`, "mcp__home__list_disks"},
		"a server and another's tool":  {`{"server":"home","tool":"source__jellyfin","args":{"read":"films"}}`, "source__jellyfin"},
		"a source without its read":    {`{"tool":"source__jellyfin"}`, `{"read":"films"}`},
		"a read it does not have":      {`{"tool":"source__jellyfin","args":{"read":"actors"}},{"tool":"mcp__home__list_disks"}`, "films"},
		"a tool without its argument":  {`{"tool":"mcp__home__query_device"}`, "device"},
		"no tool at all":               {`{"args":{}}`, "mcp__home__list_disks"},
		"a tool that reads no outside": {`{"tool":"weather"}`, "mcp__home__list_disks"},
	} {
		res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"request":"x","calls":[`+c.calls+`]}`))
		if err != nil || !res.IsError || !strings.Contains(res.Text, c.want) {
			t.Errorf("%s: %v %s", name, err, res.Text)
		}
	}
	if len(fs.started) != 0 {
		t.Errorf("no build: %d", len(fs.started))
	}
}

func TestHoldsNothing(t *testing.T) {
	for body, want := range map[string]bool{
		`{}`: true, `[]`: true, `null`: true, `""`: true, `{"items":[]}`: true, `{"a":{"b":[null,{}]}}`: true,
		`0`: false, `false`: false, `{"items":[],"count":0}`: false, `[{"a":"x"}]`: false,
	} {
		var v any
		if err := json.Unmarshal([]byte(body), &v); err != nil {
			t.Fatal(err)
		}
		if holdsNothing(v) != want {
			t.Errorf("%s: want %v", body, want)
		}
	}
}

// A source kept for panels only is not read for a chat (ADR-0146): a refused draft would show the start of its answer to the model.
func TestProposeScript_ASourceKeptForPanelsOnlyIsNotReadForAChat(t *testing.T) {
	s, fs := scriptEvalStack(t)
	asked := false
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		asked = true
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"weight":"private-value"}`))
	}))
	defer ts.Close()
	if status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"health","url":"`+ts.URL+`","panels_only":true,"reads":[{"name":"body","path":"/","fields":[{"label":"Weight","path":"weight"}]}]}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	asked = false
	builds := len(fs.started)
	for _, args := range []string{
		`{"request":"x","source":"health","read":"body"}`,
		`{"request":"x","calls":[{"tool":"source__health","args":{"read":"body"}}]}`,
		`{"request":"x","calls":[{"tool":"health","args":{"read":"body"},"fields":[{"label":"a","path":"nowhere"}]},{"tool":"mcp__home__list_disks"}]}`,
	} {
		res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(args))
		if err != nil || !res.IsError || !strings.Contains(res.Text, "panels only") || strings.Contains(res.Text, "private-value") {
			t.Errorf("%s: %v %s", args, err, res.Text)
		}
	}
	if asked || len(fs.started) != builds {
		t.Errorf("read %v, builds %d of %d", asked, len(fs.started), builds)
	}
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"request":"x"}`))
	if err != nil || strings.Contains(res.Text, "source__health") || !strings.Contains(res.Text, "source__jellyfin") {
		t.Errorf("a refusal does not offer it: %v %s", err, res.Text)
	}
}
