package agents

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

// A button calls one MCP tool with its saved arguments, only when the owner presses it, at most once every few seconds; each press is kept in
// the agent record. A button may call a tool of a server that asks first, because the press (a step-up route) is the owner's approval.
func TestPanels_AButtonCallsItsToolOnlyWhenPressed(t *testing.T) {
	mcpTS := startMCPServer(t, "")
	src, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+mcpTS.URL+`/mcp"}`)
	waitFor(t, "the tool to be offered", func() bool { tools, _ := s.ListTools(t.Context()); return countMCP(tools) == 1 })
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+src.URL+`","reads":[`+summaryRead+`]}`)

	piece := `{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"ads_blocked_today"}`
	status, out := call(t, s, http.MethodPost, RoutePanels, `{"title":"Ads","pieces":[`+piece+`],"actions":[{"label":"Say hi","tool":"mcp__files__echo","args":{"text":"hi"}}]}`)
	if status != http.StatusCreated {
		t.Fatalf("a button may call a tool of an Ask server: %d %v", status, out)
	}
	_, view := call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	if !strings.Contains(mustJSON(view["actions"]), `"tool":"mcp__files__echo"`) || !strings.Contains(mustJSON(view["actions"]), `"text":"hi"`) {
		t.Fatalf("the card gets each button with its exact call: %v", view["actions"])
	}
	if strings.Contains(string(h.files[File]), "panel_action") {
		t.Fatal("nothing runs until a press")
	}

	status, out = call(t, s, http.MethodPost, RoutePanelAction, `{"id":"ads","action":0}`)
	if status != http.StatusOK || out["ok"] != true || out["text"] != "echo: hi" {
		t.Fatalf("press: %d %v", status, out)
	}
	if status, _ := call(t, s, http.MethodPost, RoutePanelAction, `{"id":"ads","action":0}`); status != http.StatusTooManyRequests {
		t.Errorf("a second press at once waits: %d", status)
	}
	waitFor(t, "the press to be recorded", func() bool { return strings.Contains(string(h.files[File]), `"panel_action"`) })
	if !strings.Contains(string(h.files[File]), "mcp__files__echo") || strings.Contains(string(h.files[File]), "hi\"") {
		t.Errorf("the record names the tool and never the arguments: %s", h.files[File])
	}
	for _, body := range []string{`{"id":"ads","action":3}`, `{"id":"nope","action":0}`} {
		if status, _ := call(t, s, http.MethodPost, RoutePanelAction, body); status != http.StatusNotFound {
			t.Errorf("%s: %d", body, status)
		}
	}
	status, _ = call(t, s, http.MethodPost, RoutePanels, `{"title":"Bad","pieces":[`+piece+`],"actions":[{"label":"Read","tool":"source__pihole","args":{"read":"summary"}}]}`)
	if status != http.StatusBadRequest {
		t.Errorf("a button calls an MCP tool, never a source read: %d", status)
	}
}

// A button may ask for a value when it is pressed (I1, I2): the input is checked against the tool's own schema when the panel is saved, and the
// value at the press. A refused value does not use up the press, and the record still never holds what was typed.
func TestPanels_AButtonAsksForAValueAtThePress(t *testing.T) {
	mcpTS := startMCPServer(t, "")
	src, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+mcpTS.URL+`/mcp"}`)
	waitFor(t, "the tool to be offered", func() bool { tools, _ := s.ListTools(t.Context()); return countMCP(tools) == 1 })
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+src.URL+`","reads":[`+summaryRead+`]}`)
	piece := `{"kind":"number","title":"Blocked","tool":"source__pihole","args":{"read":"summary"},"path":"ads_blocked_today"}`
	panel := func(inputs string) string {
		return `{"title":"Ads","pieces":[` + piece + `],"actions":[{"label":"Say","tool":"mcp__files__echo","inputs":` + inputs + `}]}`
	}
	for what, inputs := range map[string]string{
		"not in the schema": `[{"name":"nope","label":"Nope","kind":"text"}]`,
		"the wrong kind":    `[{"name":"text","label":"Text","kind":"number"}]`,
	} {
		if status, out := call(t, s, http.MethodPost, RoutePanels, panel(inputs)); status != http.StatusBadRequest {
			t.Errorf("%s: %d %v", what, status, out)
		}
	}
	if status, out := call(t, s, http.MethodPost, RoutePanels, panel(`[{"name":"text","label":"What to say","kind":"text"}]`)); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	for _, body := range []string{`{"id":"ads","action":0}`, `{"id":"ads","action":0,"values":{"text":"hi","other":"x"}}`, `{"id":"ads","action":0,"values":{"text":5}}`} {
		if status, out := call(t, s, http.MethodPost, RoutePanelAction, body); status != http.StatusBadRequest {
			t.Errorf("%s: %d %v", body, status, out)
		}
	}
	status, out := call(t, s, http.MethodPost, RoutePanelAction, `{"id":"ads","action":0,"values":{"text":"typed-hello"}}`)
	if status != http.StatusOK || out["text"] != "echo: typed-hello" {
		t.Fatalf("a refused value does not use up the press; the typed value is sent: %d %v", status, out)
	}
	waitFor(t, "the press to be recorded", func() bool { return strings.Contains(string(h.files[File]), `"panel_action"`) })
	if strings.Contains(string(h.files[File]), "typed-hello") {
		t.Errorf("the record never holds a typed value: %s", h.files[File])
	}
}

// Adding the buttons must keep propose_panel's schema within what the core accepts, or the core would drop the tool and only log it.
func TestProposePanelTool_SchemaFitsTheCoreBound(t *testing.T) {
	if n := len(proposePanelTool(nil, nil).Schema); n > stacksdk.MaxDynamicToolSchema {
		t.Fatalf("schema is %d bytes, the bound is %d", n, stacksdk.MaxDynamicToolSchema)
	}
	var schema map[string]any
	if err := json.Unmarshal([]byte(proposePanelSchema), &schema); err != nil || !strings.Contains(proposePanelSchema, `"actions"`) {
		t.Fatalf("the schema is JSON and offers buttons: %v", err)
	}
}

// The discover route reads the description of an entry that has no read yet, with the key typed in the form, and saves nothing.
func TestSources_DiscoverListsReadsAndSavesNothing(t *testing.T) {
	ts, _ := jsonServer(t, `{"openapi":"3.0.0","info":{"title":"Thing"},"paths":{"/stats":{"get":{"summary":"Stats."}}}}`)
	s, h := startedStack(t)
	status, out := call(t, s, http.MethodPost, RouteSourcesDiscover, `{"name":"thing","url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"k1"}`)
	if status != http.StatusOK || out["ok"] != true || !strings.Contains(mustJSON(out["found"]), `"path":"/stats"`) {
		t.Fatalf("discover: %d %v", status, out)
	}
	if strings.Contains(h.doc(), "http_sources") {
		t.Error("discover saves nothing")
	}
	_, out = call(t, s, http.MethodPost, RouteSourcesDiscover, `{"name":"thing","url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"wrong"}`)
	if out["ok"] != false || !strings.Contains(mustJSON(out["problem"]), "401") {
		t.Errorf("a refused key stops the search and says so: %v", out)
	}
}
