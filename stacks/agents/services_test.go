package agents

import (
	"net/http"
	"testing"

	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// The stack reports each saved service for the assistant's capability panel: the MCP servers with their offered tools, the sources with their
// reads, and how each stands. A source left without reads (saved before reads existed) is failing, with what to do.
func TestServices_ListsServersAndSources(t *testing.T) {
	mcpTS := startMCPServer(t, "")
	src, _ := jsonServer(t, `{"ads_blocked_today":1}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteMCPServers, `{"name":"files","url":"`+mcpTS.URL+`/mcp"}`)
	waitFor(t, "the tool to be offered", func() bool { tools, _ := s.ListTools(t.Context()); return countMCP(tools) == 1 })
	call(t, s, http.MethodPost, RouteSources, `{"name":"pihole","about":"Ad blocking","url":"`+src.URL+`","reads":[`+summaryRead+`]}`)

	got, err := s.Services(t.Context())
	if err != nil || len(got) != 2 {
		t.Fatalf("services: %+v %v", got, err)
	}
	mcp, httpSrc := got[0], got[1]
	if mcp.Kind != stacksdk.ServiceMCP || mcp.Name != "files" || mcp.Status != stacksdk.ServiceReady || !mcp.Ask || len(mcp.Parts) != 1 ||
		mcp.Parts[0].Name != "mcp__files__echo" || mcp.Parts[0].About != "echo" || mcp.Panel {
		t.Errorf("mcp: %+v", mcp)
	}
	if mcp.Host != "127.0.0.1" || httpSrc.Host != "127.0.0.1" {
		t.Errorf("each service says its host, with no port, for the terminal guard: %q %q", mcp.Host, httpSrc.Host)
	}
	if httpSrc.Kind != stacksdk.ServiceHTTP || httpSrc.Name != "pihole" || httpSrc.Status != stacksdk.ServiceReady || len(httpSrc.Parts) != 1 ||
		httpSrc.Parts[0].Name != "summary" || httpSrc.Parts[0].About != "" || !httpSrc.Panel || httpSrc.Tool != "source__pihole" {
		t.Errorf("http: %+v", httpSrc)
	}

	h.set("http_sources", `[{"name":"old","url":"http://192.168.50.2","enabled":true}]`)
	h.set("mcp_off", "true")
	got, _ = s.Services(t.Context())
	for _, sv := range got {
		switch sv.Name {
		case "files":
			if sv.Status != stacksdk.ServiceOff {
				t.Errorf("with the module off a server is off: %+v", sv)
			}
		case "old":
			if sv.Status != stacksdk.ServiceFailing || sv.Problem == "" {
				t.Errorf("a source without reads says what to do: %+v", sv)
			}
		}
	}
}

func TestMarkCut_FlagsOnlyTheReadsTheChatFoundTooLarge(t *testing.T) {
	sv := stacksdk.Service{Parts: []stacksdk.ServicePart{{Name: "movies"}, {Name: "items"}, {Name: "counts"}, {Name: "gone"}}}
	markCut(&sv, []sources.ReadState{
		{Name: "movies", State: sources.StateNeedsPicks}, {Name: "items", State: sources.StateTooBig},
		{Name: "counts", State: sources.StateOK}, {Name: "gone", State: sources.StateError},
	})
	got := []bool{sv.Parts[0].Cut, sv.Parts[1].Cut, sv.Parts[2].Cut, sv.Parts[3].Cut}
	if got[0] != true || got[1] != true || got[2] || got[3] {
		t.Errorf("cut flags = %v", got)
	}
}
