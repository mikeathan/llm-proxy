package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A service that takes its key only in the address is read with the key the owner typed once: sealed like every key, added to the request
// and never part of what is saved, shown or answered (ADR-0114).
func TestSources_KeyInTheQuery(t *testing.T) {
	const key = "k3y-in-url"
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("X-Plex-Token") != key {
			http.Error(w, "no", http.StatusUnauthorized)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ads_blocked_today":1234}`))
	}))
	t.Cleanup(ts.Close)
	s, h := startedStack(t)
	body := func(secret string) string {
		return `{"name":"plex","url":"` + ts.URL + `","auth_kind":"query","auth_header":"X-Plex-Token","secret":"` + secret + `","reads":[` + summaryRead + `]}`
	}
	_, out := call(t, s, http.MethodPost, RouteSourcesTest, body(key))
	if out["ok"] != true || !strings.Contains(out["sample"].(string), "1234") {
		t.Fatalf("test with the right key: %v", out)
	}
	_, wrong := call(t, s, http.MethodPost, RouteSourcesTest, body("not-it"))
	raw, _ := json.Marshal(wrong)
	if wrong["ok"] == true || strings.Contains(string(raw), "not-it") {
		t.Fatalf("a wrong key must fail, and never be echoed: %s", raw)
	}
	if status, _ := call(t, s, http.MethodPost, RouteSources, `{"name":"plex","url":"`+ts.URL+`","auth_kind":"query","secret":"x","reads":[`+summaryRead+`]}`); status != http.StatusBadRequest {
		t.Errorf("a key in the query needs the parameter's name: %d", status)
	}
	if status, out := call(t, s, http.MethodPost, RouteSources, body(key)); status != http.StatusCreated || out["has_secret"] != true {
		t.Fatalf("add: %d %v", status, out)
	}
	doc := h.doc()
	if !strings.Contains(doc, "sealed[sources]:"+key) || strings.Contains(doc, "X-Plex-Token="+key) {
		t.Error("the key is sealed under the sources' purpose and never saved inside an address")
	}
	_, list := call(t, s, http.MethodGet, RouteSources, "")
	if listed, _ := json.Marshal(list); strings.Contains(string(listed), key) {
		t.Errorf("the list shows the key: %s", listed)
	}
	res, err := s.CallDynamic(t.Context(), "source__plex", json.RawMessage(`{"read":"summary"}`))
	if err != nil || res.IsError || !strings.Contains(res.Text, "1234") || strings.Contains(res.Text, key) {
		t.Fatalf("read: %v %+v", err, res)
	}
}

// An MCP server's key goes in a header: its address is shown in more places than a source's.
func TestMCP_RefusesAKeyInTheQuery(t *testing.T) {
	ts := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)
	status, _ := call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","auth_kind":"query","auth_header":"key","secret":"x"}`)
	if status != http.StatusBadRequest {
		t.Fatalf("status = %d, want 400", status)
	}
}
