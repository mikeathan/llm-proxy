package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

func jsonServer(t *testing.T, body string) (*httptest.Server, *atomic.Int32) {
	t.Helper()
	var hits atomic.Int32
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hits.Add(1)
		if r.Header.Get("X-Api-Key") != "" && r.Header.Get("X-Api-Key") != "k1" {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(body))
	}))
	t.Cleanup(ts.Close)
	return ts, &hits
}

func toolNames(tools []stacksdk.DynamicTool) []string {
	out := make([]string, 0, len(tools))
	for _, tl := range tools {
		out = append(out, tl.Name)
	}
	return out
}

func TestSources_AddTestReadRemove(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, h := startedStack(t)

	status, out := call(t, s, http.MethodPost, RouteSourcesTest, `{"url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"k1","fields":[{"label":"Blocked","path":"ads_blocked_today"}]}`)
	if status != http.StatusOK || out["ok"] != true || !strings.Contains(out["sample"].(string), "1234") {
		t.Fatalf("test: %d %v", status, out)
	}
	if strings.Contains(h.doc(), "http_sources") {
		t.Error("a test saves nothing")
	}
	status, out = call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","about":"Ad blocking","url":"`+ts.URL+`","auth_kind":"header","auth_header":"X-Api-Key","secret":"k1","fields":[{"label":"Blocked","path":"ads_blocked_today"}]}`)
	if status != http.StatusCreated || out["has_secret"] != true || out["tool"] != "source__pihole" {
		t.Fatalf("add: %d %v", status, out)
	}
	if !strings.Contains(h.doc(), "sealed[sources]:k1") {
		t.Error("the key is stored sealed under the sources' own purpose, never in the clear")
	}
	tools, _ := s.ListTools(t.Context())
	if !strings.Contains(strings.Join(toolNames(tools), ","), "source__pihole") {
		t.Fatalf("the source is offered: %v", toolNames(tools))
	}
	res, err := s.CallDynamic(t.Context(), "source__pihole", nil)
	if err != nil || res.IsError || !strings.Contains(res.Text, "1234") {
		t.Fatalf("read: %v %+v", err, res)
	}
	status, _ = call(t, s, http.MethodPost, RouteSources, `{"name":"bad","url":"`+ts.URL+`?apikey=x"}`)
	if status != http.StatusBadRequest {
		t.Errorf("a key in the address is refused: %d", status)
	}
	status, _ = call(t, s, http.MethodDelete, RouteSources+"?name=pihole", "")
	if status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	if _, err := s.CallDynamic(t.Context(), "source__pihole", nil); stacksdk.CodeOf(err) != stacksdk.CodeNotFound {
		t.Errorf("a removed source is not offered: %v", err)
	}
}

func TestSources_ChangeKeepsTheKeyOnlyForTheSameHost(t *testing.T) {
	ts, _ := jsonServer(t, `{}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","auth_kind":"bearer","secret":"k1"}`)
	status, out := call(t, s, http.MethodPut, RouteSources, `{"name":"a","url":"`+ts.URL+`/other","auth_kind":"bearer"}`)
	if status != http.StatusOK || out["has_secret"] != true {
		t.Errorf("same host keeps the key: %d %v", status, out)
	}
	status, _ = call(t, s, http.MethodPut, RouteSources, `{"name":"a","url":"http://elsewhere.example","auth_kind":"bearer"}`)
	if status != http.StatusBadRequest {
		t.Errorf("another host needs the key again: %d", status)
	}
}

func TestSources_SwitchedOff(t *testing.T) {
	ts, _ := jsonServer(t, `{}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`"}`)
	h.set("sources_off", "true")
	tools, _ := s.ListTools(t.Context())
	for _, n := range toolNames(tools) {
		if strings.HasPrefix(n, "source__") || n == ProposePanelTool {
			t.Errorf("nothing is offered from a switched-off module: %v", n)
		}
	}
	if _, err := s.CallDynamic(t.Context(), "source__a", nil); stacksdk.CodeOf(err) != stacksdk.CodeUnavailable {
		t.Errorf("a call is refused: %v", err)
	}
}

const panelBody = `{"title":"Ads","pieces":[{"kind":"number","title":"Blocked","tool":"source__pihole","path":"values[0].value"}]}`

func TestPanels_ProposeAddDataRemove(t *testing.T) {
	ts, hits := jsonServer(t, `{"ads_blocked_today":1234}`)
	s, _ := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","url":"`+ts.URL+`","fields":[{"label":"Blocked","path":"ads_blocked_today"}]}`)

	tools, _ := s.ListTools(t.Context())
	if !strings.Contains(strings.Join(toolNames(tools), ","), ProposePanelTool) {
		t.Fatalf("propose_panel is offered when something can be read: %v", toolNames(tools))
	}
	res, err := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(panelBody))
	if err != nil || res.IsError || res.Card.Kind != PanelCardKind || !strings.Contains(string(res.Card.Data), `"id":"ads"`) {
		t.Fatalf("propose: %v %+v", err, res)
	}
	bad, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(`{"title":"x","pieces":[{"kind":"number","title":"t","tool":"execute_terminal_command"}]}`))
	if !bad.IsError || bad.Card.Kind != "" {
		t.Errorf("a panel naming another tool is refused with words and no card: %+v", bad)
	}

	status, out := call(t, s, http.MethodPost, RoutePanelPreview, panelBody)
	if status != http.StatusOK || !strings.Contains(mustJSON(out), "1234") {
		t.Fatalf("preview: %d %v", status, out)
	}
	status, _ = call(t, s, http.MethodPost, RoutePanels, panelBody)
	if status != http.StatusCreated {
		t.Fatalf("add: %d", status)
	}
	before := hits.Load()
	for range 3 {
		status, out = call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	}
	if status != http.StatusOK || !strings.Contains(mustJSON(out), "1234") {
		t.Fatalf("data: %d %v", status, out)
	}
	if hits.Load()-before > 1 {
		t.Errorf("three screens share one refresh: %d requests", hits.Load()-before)
	}
	if res, _ := s.CallDynamic(t.Context(), ProposePanelTool, json.RawMessage(panelBody)); !strings.Contains(string(res.Card.Data), `"id":"ads-2"`) {
		t.Errorf("a draft never takes a saved panel's id: %s", res.Card.Data)
	}
	status, _ = call(t, s, http.MethodDelete, RoutePanels+"?id=ads", "")
	if status != http.StatusNoContent {
		t.Fatalf("remove: %d", status)
	}
	status, _ = call(t, s, http.MethodGet, RoutePanelData+"?id=ads", "")
	if status != http.StatusNotFound {
		t.Errorf("a removed panel has no data: %d", status)
	}
}

func TestPanels_WritesAreStepUp(t *testing.T) {
	m := New().Manifest()
	want := map[string]bool{
		"POST " + RouteSources: true, "PUT " + RouteSources: true, "DELETE " + RouteSources: true, "POST " + RouteSourcesTest: true,
		"POST " + RoutePanels: true, "PUT " + RoutePanels: true, "DELETE " + RoutePanels: true, "POST " + RoutePanelPreview: true,
		"GET " + RouteSources: false, "GET " + RoutePanels: false, "GET " + RoutePanelData: false,
	}
	for _, r := range m.Routes {
		if stepUp, ok := want[r.Method+" "+r.Path]; ok && stepUp != (r.Access == stacksdk.AccessStepUp) {
			t.Errorf("%s %s: step-up %v", r.Method, r.Path, r.Access)
		}
	}
}

func mustJSON(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

// A panel calls its tools without asking, so it may read only tools that never ask: an HTTP source, or a tool of a server set to Allow. A guide
// is words for the model, not data.
func TestReadable_OnlyToolsThatNeverAsk(t *testing.T) {
	got := readable([]stacksdk.DynamicTool{
		{Name: "mcp__files__read", Ask: true},
		{Name: "mcp__home__query"},
		{Name: "source__pihole"},
		{Name: mcpclient.GuideToolName("home")},
	})
	if len(got) != 2 || !got["mcp__home__query"] || !got["source__pihole"] {
		t.Fatalf("readable = %v", got)
	}
}

// A panel that names a tool of a server that asks first is refused with the way to allow it, not as a tool that does not exist.
func TestPanelProblem_AnAskToolSaysHowToAllowIt(t *testing.T) {
	data := []stacksdk.DynamicTool{{Name: "mcp__files__read", Ask: true, Source: "files"}, {Name: "source__pihole"}}
	p := panels.Panel{Title: "Files", Pieces: []panels.Piece{{Kind: panels.KindText, Title: "Read", Tool: "mcp__files__read"}}}.Normalize()
	msg := panelProblem(p, data)
	if !strings.Contains(msg, "mcp__files__read") || !strings.Contains(msg, "Allow") {
		t.Fatalf("message = %q", msg)
	}
	p.Pieces[0].Tool = "source__pihole"
	if msg := panelProblem(p, data); msg != "" {
		t.Fatalf("a source is readable: %q", msg)
	}
}
