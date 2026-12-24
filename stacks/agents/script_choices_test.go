package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// startedWithRooms is the stack with a tool that answers a room's own reading, and nothing for a room it does not know.
func startedWithRooms(t *testing.T) (*Stack, *mcpHost, *fakeScript) {
	t.Helper()
	ms := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	ms.AddTool(mcp.NewTool("query", mcp.WithDescription("Query."), mcp.WithString("room", mcp.Required())),
		func(ctx context.Context, r mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			if r.GetString("room", "") == "slow-1" {
				select {
				case <-ctx.Done():
				case <-time.After(2 * time.Second):
				}
			}
			if v, ok := map[string]int{"bath-1": 61, "kitchen-1": 47, "garden-1": 80}[r.GetString("room", "")]; ok {
				return mcp.NewToolResultText(fmt.Sprintf(`{"v":%d}`, v)), nil
			}
			return mcp.NewToolResultText(`{"status":"unknown"}`), nil
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(ms))
	t.Cleanup(ts.Close)
	h := newMCPHost()
	host := h.host()
	fs := &fakeScript{output: `{"dew_point":12}`, draft: stacksdk.ScriptDraft{Request: "dew point", Code: "print(1)", Paths: json.RawMessage(`["room.v"]`)}}
	host.Script = fs
	s := New()
	if err := s.Start(t.Context(), host); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = s.Stop(context.Background()) })
	addAllowed(t, s, ts.URL)
	return s, h, fs
}

const dewPoint = `{"request":"dew point of a room","title":"Dew point","calls":[` +
	`{"name":"room","server":"files","tool":"query","args":{"room":"bath-1"},"fields":[{"label":"Humidity","path":"v"}]},` +
	`{"name":"outside","server":"files","tool":"query","args":{"room":"garden-1"},"fields":[{"label":"Outside","path":"v"}]}],` +
	`"choices":[{"name":"room","label":"Room","options":[{"label":"Bathroom","value":"bath-1"},{"label":"Kitchen","value":"kitchen-1"}]}]}`

// The whole way: proposed, saved with the passphrase, put on a panel, and read with another room picked.
func TestScriptChoices_FromTheDraftToTheCard(t *testing.T) {
	s, h, fs := startedWithRooms(t)
	res := proposeCalls(t, s, dewPoint)
	if res.IsError || !strings.Contains(string(res.Card.Data), `"value":"kitchen-1"`) {
		t.Fatalf("the card shows every value the save approves: %+v", res)
	}
	if hint := fs.started[0].Hint; !strings.Contains(hint, "from a list (Room)") || strings.Contains(hint, "itchen") {
		t.Errorf("the builder is told of the list and none of its options: %q", hint)
	}
	if status, out := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Dew point","choices":[{"name":"room","label":"X","options":[{"label":"a"},{"label":"b"}]}]}`); status != http.StatusCreated {
		t.Fatalf("save: %d %v", status, out)
	}
	if doc := h.doc(); !strings.Contains(doc, `"kitchen-1"`) || strings.Contains(doc, `"label":"X"`) {
		t.Errorf("the lists kept are the drafted ones, never the request's: %s", doc)
	}
	status, draft := call(t, s, http.MethodPost, RouteScriptsPanel, `{"id":"dew_point"}`)
	if status != http.StatusOK || strings.Contains(mustJSON(draft), "kitchen-1") {
		t.Fatalf("the panel offers the words, and the script keeps the values: %d %v", status, draft)
	}
	if status, out := call(t, s, http.MethodPost, RoutePanels, mustJSON(draft)); status != http.StatusCreated {
		t.Fatalf("the draft saves as it is: %d %v", status, out)
	}
	for pick, want := range map[string]string{"0": `"v":61`, "1": `"v":47`} {
		status, view := call(t, s, http.MethodGet, RoutePanelData+"?id=dew-point&pick="+pick, "")
		if status != http.StatusOK || strings.Contains(mustJSON(view), "problem") {
			t.Fatalf("pick %s: %d %v", pick, status, view)
		}
		in := string(fs.ran[len(fs.ran)-1].Input)
		if !strings.Contains(in, want) || !strings.Contains(in, `"v":80`) {
			t.Errorf("pick %s ran on %s: the picked room, and the garden as it was fixed", pick, in)
		}
	}
}

func TestScriptChoices_ADraftIsRefusedInWordsTheModelCanActOn(t *testing.T) {
	s, _, fs := startedWithRooms(t)
	for name, tc := range map[string]struct{ body, want string }{
		"an option that answers nothing": {strings.Replace(dewPoint, "kitchen-1", "attic-1", 1), `Room = "Kitchen"`},
		"a list that changes no call":    {strings.Replace(dewPoint, `"choices":[{"name":"room"`, `"choices":[{"name":"period"`, 1), "changes no call"},
		"one option":                     {strings.Replace(dewPoint, `,{"label":"Kitchen","value":"kitchen-1"}`, ``, 1), "2 to 10 options"},
		"over a saved source":            {`{"request":"x","source":"a","read":"b","choices":[{"name":"a","label":"b","options":[{"label":"c"},{"label":"d"}]}]}`, "choices set an argument of a call"},
	} {
		if res := proposeCalls(t, s, tc.body); !res.IsError || !strings.Contains(res.Text, tc.want) {
			t.Errorf("%s: %q", name, res.Text)
		}
	}
	if len(fs.started) != 0 {
		t.Errorf("no build is spent: %d", len(fs.started))
	}
}

// A server too slow for every option to be tried is not a wrong value: the model would "correct" one that is right.
func TestChoices_RunningOutOfTimeBlamesNoOption(t *testing.T) {
	s, _, _ := startedWithRooms(t)
	list := []panels.Choice{{Name: "room", Label: "Room", Options: []panels.Option{{Label: "Bathroom", Value: json.RawMessage(`"bath-1"`)}, {Label: "Slow", Value: json.RawMessage(`"slow-1"`)}}}}
	args := json.RawMessage(`{"room":"bath-1"}`)
	short := func() context.Context {
		ctx, cancel := context.WithTimeout(t.Context(), 500*time.Millisecond)
		t.Cleanup(cancel)
		return ctx
	}
	refused := s.tryCallOptions(short(), s.toolsNow(), s.w.settings(t.Context()), list, []scriptCall{{Name: "room", Server: "files", Tool: "query", Args: args, Fields: []mcpclient.ReadField{{Label: "Humidity", Path: "v"}}}})
	if refused == nil || !strings.Contains(refused.Text, "ran out") || strings.Contains(refused.Text, "correct") {
		t.Errorf("script: %+v", refused)
	}
	p := panels.Panel{Title: "Room", Choices: list, Pieces: []panels.Piece{{Kind: panels.KindNumber, Title: "Humidity", Tool: "mcp__files__query", Path: "v", Args: args}}}
	if msg, corrective, _ := s.dryRun(short(), p); !strings.Contains(msg, "ran out") || strings.Contains(msg, "Correct") || corrective {
		t.Errorf("panel: %q %v", msg, corrective)
	}
}

func TestPickedOptions_RefusesWhatTheScriptDoesNotHave(t *testing.T) {
	list := []panels.Choice{{Name: "room", Label: "Room", Options: []panels.Option{{Label: "Bath"}, {Label: "Hall"}}}}
	if at, why := pickedOptions(list, json.RawMessage(`{"room":"Hall"}`)); why != "" || at[0] != 1 {
		t.Errorf("%v %q", at, why)
	}
	if at, why := pickedOptions(list, nil); why != "" || at[0] != 0 {
		t.Errorf("none named is the first: %v %q", at, why)
	}
	for _, args := range []string{`{"room":"Attic"}`, `{"room":1}`, `{"period":"x"}`, `[]`} {
		if _, why := pickedOptions(list, json.RawMessage(args)); why == "" {
			t.Errorf("%s must be refused", args)
		}
	}
	if _, why := pickedOptions(nil, json.RawMessage(`{"room":"Hall"}`)); why == "" {
		t.Error("a script with no list must not answer a panel's pick with the one thing it reads")
	}
}

// A panel that offers what the new script does not take is named before the script is replaced.
func TestScriptsReplace_NamesAPanelWhoseListTheNewScriptLacks(t *testing.T) {
	offered := []panels.Choice{{Name: "room", Label: "Room", Options: []panels.Option{{Label: "Bath"}, {Label: "Hall"}}}}
	p := panels.Panel{Title: "Dew", Choices: panelChoices(offered), Pieces: []panels.Piece{{Kind: panels.KindNumber, Title: "N", Tool: "script_x", Path: "n", Args: json.RawMessage(`{"room":"Bath"}`)}}}
	s := New()
	fewer := []panels.Choice{{Name: "room", Label: "Room", Options: []panels.Option{{Label: "Bath"}, {Label: "Attic"}}}}
	for name, tc := range map[string]struct {
		now  []panels.Choice
		want int
	}{"the same": {offered, 0}, "none": {nil, 1}, "an option gone": {fewer, 1}} {
		if got := s.panelsLeftBlank(t.Context(), []panels.Panel{p}, "script_x", json.RawMessage(`{"n":1}`), tc.now); len(got) != tc.want {
			t.Errorf("%s: %v", name, got)
		}
	}
}
