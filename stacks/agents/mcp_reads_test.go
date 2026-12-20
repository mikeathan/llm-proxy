package agents

import (
	"net/http"
	"strings"
	"testing"
)

const readsBody = `"reads":[{"name":"say","tool":"echo","args":{"text":"hi"},"about":"Says hi"}]`

func addAllowed(t *testing.T, s *Stack, url string) {
	t.Helper()
	if status, out := call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+url+`/mcp","trust":"allow"}`); status != http.StatusCreated {
		t.Fatalf("add: %d %v", status, out)
	}
	waitFor(t, "the server to be ready", func() bool {
		_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
		srv, _ := list["servers"].([]any)
		return len(srv) == 1 && srv[0].(map[string]any)["status"] == "ready"
	})
}

func readsOf(t *testing.T, s *Stack) []any {
	t.Helper()
	_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
	srv, _ := list["servers"].([]any)
	if len(srv) != 1 {
		t.Fatalf("servers: %v", list)
	}
	r, _ := srv[0].(map[string]any)["reads"].([]any)
	return r
}

func TestMCPReads_AnAllowServerKeepsASavedReadAndTheListShowsIt(t *testing.T) {
	ts := startMCPServer(t, "")
	s, _ := startedStack(t)
	addAllowed(t, s, ts.URL)
	status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","trust":"allow",`+readsBody+`}`)
	if status != http.StatusOK {
		t.Fatalf("save: %d %v", status, out)
	}
	if r := readsOf(t, s); len(r) != 1 || r[0].(map[string]any)["name"] != "say" {
		t.Fatalf("reads: %v", r)
	}
}

func TestMCPReads_ASaveWithoutReadsKeepsTheStoredOnes(t *testing.T) {
	ts := startMCPServer(t, "")
	s, _ := startedStack(t)
	addAllowed(t, s, ts.URL)
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","trust":"allow",`+readsBody+`}`)
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","trust":"allow","enabled":true}`); status != http.StatusOK {
		t.Fatalf("plain save: %d %v", status, out)
	}
	if r := readsOf(t, s); len(r) != 1 {
		t.Fatalf("a save that names no reads must keep them: %v", r)
	}
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","trust":"allow","reads":[]}`)
	if r := readsOf(t, s); len(r) != 0 {
		t.Fatalf("an empty list removes them: %v", r)
	}
}

func TestMCPReads_ARefusedSaveChangesNothing(t *testing.T) {
	ts := startMCPServer(t, "")
	s, _ := startedStack(t)
	addAllowed(t, s, ts.URL)
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp","trust":"allow",`+readsBody+`}`)
	cases := map[string]string{
		"a tool the server does not have":  `"trust":"allow","reads":[{"name":"x","tool":"no_such_tool"}]`,
		"arguments that are not an object": `"trust":"allow","reads":[{"name":"x","tool":"echo","args":[1]}]`,
	}
	for name, tail := range cases {
		t.Run(name, func(t *testing.T) {
			status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+ts.URL+`/mcp",`+tail+`}`)
			if status != http.StatusBadRequest {
				t.Fatalf("want 400, got %d %v", status, out)
			}
			if msg, _ := out["error"].(string); !strings.Contains(strings.ToLower(msg), "read") && !strings.Contains(strings.ToLower(msg), "tool") {
				t.Errorf("the refusal should name the read or the tool: %q", msg)
			}
			if r := readsOf(t, s); len(r) != 1 || r[0].(map[string]any)["name"] != "say" {
				t.Fatalf("stored reads changed: %v", r)
			}
		})
	}
}

func TestMCPReads_TurningTheServerToAskIsAllowedAndTheScriptsDropOut(t *testing.T) {
	s, _ := startedWithMCPScript(t)
	_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
	url := list["servers"].([]any)[0].(map[string]any)["url"].(string)
	// The form sends no reads: the stored ones stay, but are inert.
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`","trust":"ask"}`); status != http.StatusOK {
		t.Fatalf("to Ask: %d %v", status, out)
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Fatalf("a script over a server on Ask is not offered: %+v", got)
	}
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`","trust":"allow"}`); status != http.StatusOK {
		t.Fatalf("back to Allow: %d %v", status, out)
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 1 {
		t.Fatalf("its read was kept, so the script is offered again: %+v", got)
	}
}

func TestMCPReads_SwitchingTheServerOffDropsItsScripts(t *testing.T) {
	s, _ := startedWithMCPScript(t)
	_, list := call(t, s, http.MethodGet, RouteMCPServers, "")
	url := list["servers"].([]any)[0].(map[string]any)["url"].(string)
	if status, out := call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`","trust":"allow","enabled":false}`); status != http.StatusOK {
		t.Fatalf("off: %d %v", status, out)
	}
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Fatalf("a script over a server that is off is not offered: %+v", got)
	}
}
