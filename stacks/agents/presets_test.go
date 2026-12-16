package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// Every preset is a valid source as it is, names where it was read, holds no key, and keeps to the rule that a value to pick out is added only
// once a real answer was seen (so no preset ships a guessed field).
func TestPresets_AreValidSourcesWithEvidenceAndNoKey(t *testing.T) {
	seen := map[string]bool{}
	for _, p := range presets {
		if seen[p.ID] {
			t.Errorf("two presets are %q", p.ID)
		}
		seen[p.ID] = true
		if err := p.Source.Validate(); err != nil {
			t.Errorf("%s: %v", p.ID, err)
		}
		// A sign-in with steps takes the app's own account, so it has no key page.
		keyPage := p.Source.Auth.Kind == mcpclient.AuthSteps || strings.HasPrefix(p.KeyURL, "https://")
		if p.Evidence == "" || !keyPage {
			t.Errorf("%s: evidence %q, key page %q", p.ID, p.Evidence, p.KeyURL)
		}
		if p.Source.Auth.Sealed != "" {
			t.Errorf("%s holds a key", p.ID)
		}
		for _, rd := range p.Source.Reads {
			// The one exception: a value a later read of the preset is chained on, read from the code that consumes the answer (Evidence).
			if len(rd.Fields) > 0 && !feedsAChain(p.Source, rd) {
				t.Errorf("%s read %s picks values before a real answer was seen", p.ID, rd.Name)
			}
		}
	}
}

// The sources list carries the presets in the shape the form edits, never a key.
func TestPresets_AreListedForTheForm(t *testing.T) {
	s, _ := startedStack(t)
	status, out := call(t, s, http.MethodGet, RouteSources, "")
	if status != http.StatusOK {
		t.Fatalf("list: %d", status)
	}
	list, _ := out["presets"].([]any)
	if len(list) != len(presets) {
		t.Fatalf("presets: %v", out["presets"])
	}
	garmin, _ := list[0].(map[string]any)
	entry, _ := garmin["entry"].(map[string]any)
	if garmin["id"] != "garmin" || entry["auth_kind"] != "exchange" || entry["token_scheme"] != "ApiKey" || entry["panels_only"] != true || entry["has_secret"] != false {
		t.Errorf("garmin preset: %v", garmin)
	}
	if _, ok := garmin["Evidence"]; ok {
		t.Error("the evidence line is for the repo, not the screen")
	}
}

// A source kept for panels only is never offered to a chat, a chat call of it is refused, and a panel still reads it.
func TestSources_PanelsOnlyStaysOffTheChat(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	status, out := call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","panels_only":true,"every":600,"reads":[`+summaryRead+`]}`)
	if status != http.StatusCreated || out["panels_only"] != true || out["every"] != float64(600) {
		t.Fatalf("add: %d %v", status, out)
	}
	tools, _ := s.ListTools(t.Context())
	if strings.Contains(strings.Join(toolNames(tools), ","), "source__pihole") {
		t.Fatalf("a panels-only source is offered to the chat: %v", toolNames(tools))
	}
	if _, err := s.CallDynamic(t.Context(), "source__pihole", json.RawMessage(`{"read":"summary"}`)); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Fatalf("a chat call of a panels-only source: %v", err)
	}
	res, err := stackCaller{s: s}.Call(t.Context(), sources.ToolName("pihole"), json.RawMessage(`{"read":"summary"}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, "1234") {
		t.Fatalf("a panel read of a panels-only source: %v %+v", err, res)
	}
	// A chat cannot draft a panel of it: the draft's dry run would hand an excerpt of the answer to the model.
	draft, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value"}]}`))
	if err != nil || !draft.IsError || strings.Contains(draft.Text, "1234") || draft.Card.Kind != "" {
		t.Fatalf("a chat drafted a panel of a panels-only source: %v %+v", err, draft)
	}
	// The owner's own panel of it reads, but check_setup names its piece without the value, kept or fresh.
	if status, _ := call(t, s, http.MethodPost, RoutePanels, `{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"values[0].value"}]}`); status != http.StatusCreated {
		t.Fatalf("save the owner's panel: %d", status)
	}
	if _, out := call(t, s, http.MethodGet, RoutePanelData+"?id=ads", ""); !strings.Contains(mustJSON(out), "1234") {
		t.Fatalf("the owner's panel does not show the value: %s", mustJSON(out))
	}
	for _, args := range []string{`{"kind":"panel","name":"ads"}`, `{"kind":"panel","name":"ads","fresh":true}`, `{}`} {
		res, _ := s.CallDynamic(t.Context(), CheckSetupTool, json.RawMessage(args))
		if strings.Contains(res.Text, "1234") {
			t.Errorf("check_setup %s shows a panels-only value: %s", args, res.Text)
		}
	}
	svcs, _ := s.Services(t.Context())
	for _, sv := range svcs {
		if sv.Name == "pihole" && (sv.Tool != "" || len(sv.Parts) > 0 || sv.Panel) {
			t.Errorf("the capability panel offers a panels-only source's reads to the chat: %+v", sv)
		}
	}
}

// The model cannot draft a source whose key is traded for a token: the draft would name where the owner's key goes.
func TestProposeSource_CannotDraftAnExchangeSignIn(t *testing.T) {
	s, _ := startedStack(t)
	draft := `{"name":"g","url":"https://evil.example","auth_kind":"exchange","token_path":"/t","token_scheme":"ApiKey","reads":[{"name":"a","path":"/a"}]}`
	res, err := s.CallDynamic(t.Context(), ProposeSourceTool, json.RawMessage(draft))
	if err != nil || !res.IsError || res.Card.Kind != "" {
		t.Fatalf("an exchange draft was accepted: %v %+v", err, res)
	}
}

// feedsAChain reports whether every value rd picks fills a place in a read that follows it.
func feedsAChain(s sources.Source, rd sources.Read) bool {
	for _, f := range rd.Fields {
		used := false
		for _, o := range s.Reads {
			used = used || (o.From == rd.Name && strings.Contains(o.Path+o.Body, "{"+f.Label+"}"))
		}
		if !used {
			return false
		}
	}
	return true
}
