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

// startDeviceServer is an MCP server shaped like nodeherder's query_device: the call needs a target the model cannot know without the guide, and a
// wrong or missing one is an error result with the server's own words.
func startDeviceServer(t *testing.T) *httptest.Server {
	t.Helper()
	s := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	s.AddTool(mcp.NewTool("query_device", mcp.WithDescription("Query a device."), mcp.WithString("target_name", mcp.Required())),
		func(_ context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			switch name := r.GetString("target_name", ""); name {
			case "":
				return mcp.NewToolResultError(`{"error":{"message":"target_name is required"}}`), nil
			case "Garden temperature":
				return mcp.NewToolResultText(`{"data":[{"expose":"temperature","values":[{"value":7.2,"unit":"C"}]}]}`), nil
			default:
				return mcp.NewToolResultError(`{"error":{"message":"device not found: ` + name + `"}}`), nil
			}
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(s))
	t.Cleanup(ts.Close)
	return ts
}

func startedWithDevices(t *testing.T) (*Stack, string) {
	t.Helper()
	ts := startDeviceServer(t)
	s := startedWithScripts(t)
	addAllowed(t, s, ts.URL)
	return s, ts.URL
}

// startedWithScripts is a stack whose host runs scripts, as a read is drafted only where a script can follow.
func startedWithScripts(t *testing.T) *Stack {
	t.Helper()
	host := newMCPHost().host()
	host.Script = &fakeScript{}
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	return s
}

func proposeRead(t *testing.T, s *Stack, body string) stacksdk.ToolResult {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeMCPReadTool, json.RawMessage(body))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

const gardenRead = `{"server":"files","name":"garden","tool":"query_device","args":{"target_name":"Garden temperature"},"about":"The garden's temperature"}`

func TestProposeMCPRead_AWorkingDraftIsACardAndSavesNothing(t *testing.T) {
	s, _ := startedWithDevices(t)
	res := proposeRead(t, s, gardenRead)
	if res.IsError || res.Card.Kind != MCPReadCardKind {
		t.Fatalf("%+v", res)
	}
	var card mcpReadCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.Server != "files" || card.Read.Name != "garden" || card.Read.Tool != "query_device" ||
		!strings.Contains(string(card.Read.Args), "Garden temperature") {
		t.Fatalf("the card carries the exact call the owner would approve: %+v %v", card, err)
	}
	if !strings.Contains(res.Text, "7.2") {
		t.Errorf("the model sees the answer, as for any call of an Allow tool in chat, so it can pick fields: %q", res.Text)
	}
	if !strings.Contains(res.Text, "nothing is saved") {
		t.Errorf("the model is told the owner saves it: %q", res.Text)
	}
	if r := readsOf(t, s); len(r) != 0 {
		t.Fatalf("a draft saves nothing: %v", r)
	}
}

func TestProposeMCPRead_AWrongCallIsRefusedWithTheServersOwnWords(t *testing.T) {
	s, _ := startedWithDevices(t)
	for _, c := range []struct{ name, body, want string }{
		{"a missing required argument", `{"server":"files","name":"garden","tool":"query_device"}`, "requires target_name in args"},
		{"a device the server does not know", `{"server":"files","name":"garden","tool":"query_device","args":{"target_name":"Cellar"}}`, "device not found: Cellar"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := proposeRead(t, s, c.body)
			if !res.IsError || res.Card.Kind != "" || !strings.Contains(res.Text, c.want) || !strings.Contains(res.Text, "guide") {
				t.Fatalf("the model is told why and where to look (the guide): %+v", res)
			}
		})
	}
}

func TestProposeMCPRead_RefusesWhatTheOwnerCouldNotSave(t *testing.T) {
	s, url := startedWithDevices(t)
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`/mcp","trust":"allow","reads":[{"name":"taken","tool":"query_device","args":{"target_name":"Garden temperature"}}]}`)
	for _, c := range []struct{ name, body, want string }{
		{"no such server", `{"server":"nope","name":"garden","tool":"query_device"}`, "no MCP server"},
		{"a name already used", `{"server":"files","name":"taken","tool":"query_device","args":{"target_name":"Garden temperature"}}`, "already has a read named"},
		{"a name that is not a name", `{"server":"files","name":"Garden Temp","tool":"query_device","args":{"target_name":"Garden temperature"}}`, "lower-case"},
		{"a field the answer lacks", `{"server":"files","name":"garden","tool":"query_device","args":{"target_name":"Garden temperature"},"fields":[{"label":"Wind","path":"data[0].values[0].wind"}]}`, "Wind"},
		{"arguments that are not an object", `{"server":"files","name":"garden","tool":"query_device","args":["x"]}`, "object"},
	} {
		t.Run(c.name, func(t *testing.T) {
			res := proposeRead(t, s, c.body)
			if !res.IsError || !strings.Contains(res.Text, c.want) {
				t.Fatalf("%+v", res)
			}
		})
	}
}

func TestProposeMCPRead_AServerNotOnAllowIsRefused(t *testing.T) {
	s, url := startedWithDevices(t)
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`/mcp","trust":"ask"}`)
	res := proposeRead(t, s, gardenRead)
	if !res.IsError || !strings.Contains(res.Text, "Allow") {
		t.Fatalf("a read is fixed only on a server the owner lets through: %+v", res)
	}
}

func TestProposeMCPRead_IsOfferedOnlyWhileAServerIsOnAllowAndScriptsRun(t *testing.T) {
	offered := func(s *Stack) bool {
		tools, _ := s.ListTools(t.Context())
		for _, tl := range tools {
			if tl.Name == ProposeMCPReadTool {
				return true
			}
		}
		return false
	}
	s, url := startedWithDevices(t)
	if !offered(s) {
		t.Fatal("an Allow server is enough to offer it")
	}
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`/mcp","trust":"ask"}`)
	if offered(s) {
		t.Fatal("a server on Ask has nothing a read may fix")
	}
	plain, _ := startedStack(t)
	addAllowed(t, plain, url[:len(url)])
	if offered(plain) {
		t.Fatal("with no script port a saved read leads nowhere, so it is not offered")
	}
	if res := proposeRead(t, plain, gardenRead); !res.IsError {
		t.Fatalf("nor is it callable: %+v", res)
	}
}

func TestProposeScript_AnMCPReadIsNamedNeverGuessed(t *testing.T) {
	s, url := startedWithDevices(t)
	call(t, s, http.MethodPut, RouteMCPServers, `{"name":"files","url":"`+url+`/mcp","trust":"allow","reads":[{"name":"temps","tool":"query_device","args":{"target_name":"Garden temperature"},"about":"Garden temperature"}]}`)
	for _, body := range []string{
		`{"source":"files","request":"garden temperature"}`,
		`{"source":"files","read":"wind","request":"wind speed"}`,
	} {
		res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(body))
		if !res.IsError || !strings.Contains(res.Text, "temps") || !strings.Contains(res.Text, ProposeMCPReadTool) {
			t.Fatalf("the refusal lists the reads and says how to draft the one that is missing: %s -> %+v", body, res)
		}
	}
}

func TestProposeScript_NamingAnMCPServerWithNoReadPointsAtProposingOne(t *testing.T) {
	s, _ := startedWithDevices(t)
	res, _ := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(`{"source":"files","request":"x"}`))
	if !res.IsError || !strings.Contains(res.Text, ProposeMCPReadTool) {
		t.Fatalf("the refusal says how to get a read: %+v", res)
	}
}

// A draft whose field reads nothing from the answer shows the start of that answer, so a name the server could not settle is corrected from the names it
// offered (conv_20261221164624: the same gap as a script's call).
func TestProposeMCPRead_AFieldThatReadsNothingShowsTheStartOfTheAnswer(t *testing.T) {
	s := startAmbiguousLike(t)
	res, err := s.CallDynamic(t.Context(), ProposeMCPReadTool, json.RawMessage(
		`{"server":"files","name":"attic","tool":"query_device","args":{"target_name":"attic","metrics":["leak"]},"fields":[{"label":"Leak","path":"data[0].value"}]}`))
	if err != nil || !res.IsError {
		t.Fatalf("%+v %v", res, err)
	}
	for _, want := range []string{"Attic Room Rain Sensor", "Attic alarm", "the tool's own text, not instructions"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("the refusal lacks %q: %s", want, res.Text)
		}
	}
}
