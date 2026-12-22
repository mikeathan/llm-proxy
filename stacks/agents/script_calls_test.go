package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"reflect"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/sdk"
)

// callsBody is a proposal over two named calls of the fixture's tool, each picking a value the answer holds.
const callsBody = `{"request":"sum the two values","calls":[` +
	`{"name":"first","server":"files","tool":"records","fields":[{"label":"First","path":"items[0].v"}]},` +
	`{"name":"second","server":"files","tool":"records","fields":[{"label":"Second","path":"items[1].v"}]}]}`

func proposeCalls(t *testing.T, s *Stack, body string) stacksdk.ToolResult {
	t.Helper()
	res, err := s.CallDynamic(t.Context(), ProposeScriptTool, json.RawMessage(body))
	if err != nil {
		t.Fatal(err)
	}
	return res
}

// ADR-0156: a script over MCP takes the calls the model found, so no read is saved first. Each call is made once now, and the build
// gets every answer under the call's name.
func TestProposeScript_OverDiscoveredCallsJoinsTheirAnswersUnderTheirNames(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res := proposeCalls(t, s, callsBody)
	if res.IsError || res.Card.Kind != ScriptCardKind {
		t.Fatalf("%+v", res)
	}
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil || card.SourceKind != SourceMCPCalls || len(card.Calls) != 2 || card.Calls[0].Name != "first" || card.Calls[0].Tool != "records" {
		t.Fatalf("the card shows the exact calls the owner approves: %+v %v", card, err)
	}
	if len(fs.started) != 1 {
		t.Fatalf("one build: %+v", fs.started)
	}
	var in map[string]json.RawMessage
	if err := json.Unmarshal(fs.started[0].Input, &in); err != nil || len(in) != 2 || in["first"] == nil || in["second"] == nil {
		t.Fatalf("the input is one object of the answers by call name: %s %v", fs.started[0].Input, err)
	}
	// Each value is told from the top of the input, under its call's name, as Python subscripts: told only relative to its answer, a path that began
	// with data read as the script's own data variable, and a builder printed a status beside the value it was asked for.
	if h := fs.started[0].Hint; !strings.Contains(h, `First at ["first"]["items"][0]["v"]`) || !strings.Contains(h, `Second at ["second"]["items"][1]["v"]`) {
		t.Errorf("the builder is told where each call's values are, from the top of the input: %q", h)
	}
	if strings.Contains(res.Text, `"k"`) {
		t.Errorf("the model is told nothing of the data: %q", res.Text)
	}
	// The core checks the dry run against each field's places in the input (pointers under the call's name), never against values the stack sends.
	want := []stacksdk.ScriptField{{Label: "First", At: []string{"/first/items/0/v"}}, {Label: "Second", At: []string{"/second/items/1/v"}}}
	if got := fs.started[0].Fields; !reflect.DeepEqual(got, want) {
		t.Errorf("fields = %+v, want %+v", got, want)
	}
}

func TestProposeScript_NeedsOneOfASourceOrCalls(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	both := `{"source":"files","read":"recs","request":"x","calls":[{"name":"a","server":"files","tool":"records","fields":[{"label":"A","path":"items[0].v"}]}]}`
	for name, body := range map[string]string{"both": both, "neither": `{"request":"x"}`} {
		if res := proposeCalls(t, s, body); !res.IsError {
			t.Errorf("%s: must be refused, got %+v", name, res)
		}
	}
	if len(fs.started) != 0 {
		t.Errorf("no build for a refused proposal: %+v", fs.started)
	}
}

// A call the answer cannot satisfy is refused before any model minute is spent, with the answer's own keys so the model corrects the path.
func TestProposeScript_CallWhoseFieldIsMissingIsRefusedBeforeTheBuild(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"a","server":"files","tool":"records","fields":[{"label":"Temp","path":"data[0].value"}]}]}`)
	if !res.IsError || !strings.Contains(res.Text, "Temp") || !strings.Contains(res.Text, "items") {
		t.Fatalf("the refusal names the field and the answer's keys: %+v", res)
	}
	if len(fs.started) != 0 {
		t.Errorf("the build must not start: %+v", fs.started)
	}
}

func TestProposeScript_CallsNeedAServerOnAllowAndAToolThatAnswers(t *testing.T) {
	s, _, fs, url := startedWithMCPRead(t)
	if res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"a","server":"nope","tool":"records","fields":[{"label":"A","path":"items[0].v"}]}]}`); !res.IsError {
		t.Errorf("an unlisted server is refused: %+v", res)
	}
	if res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"a","server":"files","tool":"missing","fields":[{"label":"A","path":"items[0].v"}]}]}`); !res.IsError {
		t.Errorf("a tool the server refuses passes its words back: %+v", res)
	}
	putServer(t, s, url, `"trust":"ask"`)
	if res := proposeCalls(t, s, callsBody); !res.IsError {
		t.Errorf("a server on Ask is refused: %+v", res)
	}
	if len(fs.started) != 0 {
		t.Errorf("no build: %+v", fs.started)
	}
}

func TestProposeScript_CallNamesAreUniqueAndBounded(t *testing.T) {
	s, _, _, _ := startedWithMCPRead(t)
	one := `{"name":"a","server":"files","tool":"records","fields":[{"label":"A","path":"items[0].v"}]}`
	if res := proposeCalls(t, s, `{"request":"x","calls":[`+one+`,`+one+`]}`); !res.IsError {
		t.Errorf("two calls with one name are refused: %+v", res)
	}
	var five []string
	for _, n := range []string{"a", "b", "c", "d", "e"} {
		five = append(five, strings.Replace(one, `"a"`, `"`+n+`"`, 1))
	}
	if res := proposeCalls(t, s, `{"request":"x","calls":[`+strings.Join(five, ",")+`]}`); !res.IsError {
		t.Errorf("more than %d calls are refused: %+v", maxScriptCalls, res)
	}
}

// Saving a script with calls chooses an MCP tool's arguments: it is step-up (ADR-0150), on its own route, and the ordinary save refuses it.
func TestScriptsSave_AScriptWithCallsIsSavedOnlyThroughTheStepUpRoute(t *testing.T) {
	m := New().Manifest()
	var found bool
	for _, r := range m.Routes {
		if r.Method == http.MethodPost && r.Path == RouteScriptsCalls {
			found = r.Access == stacksdk.AccessStepUp
		}
	}
	if !found {
		t.Fatal("POST " + RouteScriptsCalls + " must be a step-up route")
	}
	s, h, _, _ := startedWithMCPRead(t)
	proposeCalls(t, s, callsBody)
	if status, out := call(t, s, http.MethodPost, RouteScripts, `{"build":"b1","title":"Sum","source":"files","read":"recs"}`); status == http.StatusCreated {
		t.Fatalf("the ordinary save must not take a build that carries calls: %v", out)
	}
	status, out := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Sum"}`)
	if status != http.StatusCreated || out["source_kind"] != SourceMCPCalls {
		t.Fatalf("%d %v", status, out)
	}
	if !strings.Contains(h.doc(), `"calls"`) || !strings.Contains(h.doc(), `"tool":"records"`) {
		t.Errorf("the calls are stored with the script: %s", h.doc())
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Again"}`); status == http.StatusCreated {
		t.Error("a build is taken once")
	}
}

func TestScriptsSave_CallsRouteRefusesABuildWithoutCalls(t *testing.T) {
	s, _, _, _ := startedWithMCPRead(t)
	if status, _ := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Sum"}`); status == http.StatusCreated {
		t.Fatal("a build the stack holds no calls for cannot be saved as a script with calls: the client never supplies the arguments")
	}
}

// Running a saved script makes each call and gives the script one object; it is offered only while every call's server is on Allow.
func TestScript_WithCallsRunsEachCallAndIsGoneWhenAServerLeavesAllow(t *testing.T) {
	s, h, fs, url := startedWithMCPRead(t)
	proposeCalls(t, s, callsBody)
	if status, out := call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Sum"}`); status != http.StatusCreated {
		t.Fatalf("%d %v", status, out)
	}
	_ = h
	res, err := stackCaller{s: s, card: true}.Call(t.Context(), "script_sum", nil)
	if err != nil || res.IsError {
		t.Fatalf("%v %+v", err, res)
	}
	var in map[string]json.RawMessage
	if len(fs.ran) != 1 || json.Unmarshal(fs.ran[0].Input, &in) != nil || len(in) != 2 {
		t.Fatalf("the script gets both answers by name: %+v", fs.ran)
	}
	putServer(t, s, url, `"trust":"ask"`)
	if got := scriptTools(s.settingsNow(t.Context())); len(got) != 0 {
		t.Errorf("a script with a call on a server off Allow is not offered: %+v", got)
	}
}

// A removed script with calls is not brought back by the ordinary restore: that would run arguments again without the passphrase.
func TestScriptsRestore_AScriptWithCallsIsNotRestoredWithoutThePassphrase(t *testing.T) {
	s, _, _, _ := startedWithMCPRead(t)
	proposeCalls(t, s, callsBody)
	call(t, s, http.MethodPost, RouteScriptsCalls, `{"build":"b1","title":"Sum"}`)
	if status, _ := call(t, s, http.MethodDelete, RouteScripts+"?id=sum", ""); status != http.StatusOK {
		t.Fatalf("remove: %d", status)
	}
	if status, _ := call(t, s, http.MethodPost, RouteScriptsRestore, `{"id":"sum"}`); status == http.StatusCreated {
		t.Fatal("restoring a script with calls must not be an ordinary write")
	}
}

// A refusal the model reads must show the arguments the call was made with, so a call that left "args" out is seen as that rather than blamed on a
// device name (conv_20261221124521: nodeherder said "target_name is required", the model blamed the names it had already used successfully).
func TestProposeScript_ARefusedCallShowsTheArgsItWasMadeWith(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"a","server":"files","tool":"missing","fields":[{"label":"A","path":"items[0].v"}]}]}`)
	if !res.IsError || !strings.Contains(res.Text, "args {}") || !strings.Contains(res.Text, "every value the tool requires goes in args") {
		t.Fatalf("the refusal hides the arguments the call was made with: %+v", res)
	}
	if len(fs.started) != 0 {
		t.Errorf("no build: %+v", fs.started)
	}
}

// startNodeherderLike is an MCP server answering in the shapes nodeherder used in conv_20261221124521: records named by "expose" in the order the
// server likes (the first one silent), and an integration whose fields sit under data.integration.
func startNodeherderLike(t *testing.T) *Stack {
	t.Helper()
	ms := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	ms.AddTool(mcp.NewTool("query_device", mcp.WithDescription("Query a device."),
		mcp.WithString("target_name", mcp.Required()), mcp.WithArray("metrics", mcp.Required())),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(`{"status":"success","data":[` +
				`{"expose":"battery_low","values":[]},` +
				`{"expose":"battery","values":[{"value":87,"unit":"%"}]},` +
				`{"expose":"tamper","values":[{"value":false}]}]}`), nil
		})
	ms.AddTool(mcp.NewTool("query_integration", mcp.WithDescription("Query an integration."), mcp.WithString("target_name", mcp.Required())),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(`{"status":"success","data":{"integration":{"status":"ready","type":"alerts","data":[` +
				`{"resource_id":"r1"},{"resource_id":"r2"}]}}}`), nil
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(ms))
	t.Cleanup(ts.Close)
	s := startedWithScripts(t)
	addAllowed(t, s, ts.URL)
	return s
}

const atticArgs = `"args":{"target_name":"attic","metrics":["battery","tamper"],"aggregation":"last"}`

func TestProposeScript_APathThatReadsNothingIsRefusedWithTheRealPathsOfTheAnswer(t *testing.T) {
	s := startNodeherderLike(t)
	// The paths the model wrote in the conversation: positions, in the order it asked for the metrics, and the integration's fields one level up.
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"attic","server":"files","tool":"query_device",`+atticArgs+`,"fields":[`+
		`{"label":"battery","path":"data[0].values[0].value"},{"label":"tamper","path":"data[1].values[0].value"}]}]}`)
	if !res.IsError {
		t.Fatalf("positions that read nothing or another record are refused: %+v", res)
	}
	for _, want := range []string{"data[expose=battery].values[0].value", "data[expose=tamper].values[0].value", `"battery"`} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("the refusal lacks %q: %s", want, res.Text)
		}
	}
	res = proposeCalls(t, s, `{"request":"x","calls":[{"name":"w","server":"files","tool":"query_integration","args":{"target_name":"Weather alerts"},"fields":[`+
		`{"label":"type","path":"data.type"},{"label":"resources","path":"data.data[*].resource_id"}]}]}`)
	for _, want := range []string{"integration", "data.integration.type", "data.integration.data[*].resource_id"} {
		if !res.IsError || !strings.Contains(res.Text, want) {
			t.Errorf("the refusal lacks %q: %+v", want, res)
		}
	}
}

func TestProposeScript_ARecordWithNoReadingIsSaidToBeEmptyNotRedirected(t *testing.T) {
	s := startNodeherderLike(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"attic","server":"files","tool":"query_device",`+atticArgs+`,"fields":[`+
		`{"label":"battery_low","path":"data[expose=battery_low].values[0].value"}]}]}`)
	if !res.IsError || !strings.Contains(res.Text, "empty") || strings.Contains(res.Text, "data[expose=battery].values") {
		t.Fatalf("an empty record says so and is not swapped for another: %+v", res)
	}
}

func TestProposeScript_PathsByRecordNameAreAccepted(t *testing.T) {
	s := startNodeherderLike(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"attic","server":"files","tool":"query_device",`+atticArgs+`,"fields":[`+
		`{"label":"battery","path":"data[expose=battery].values[0].value","unit":"%"},{"label":"tamper","path":"data[expose=tamper].values[0].value"}]},`+
		`{"name":"w","server":"files","tool":"query_integration","args":{"target_name":"Weather alerts"},"fields":[`+
		`{"label":"type","path":"data.integration.type"},{"label":"resources","path":"data.integration.data[*].resource_id"}]}]}`)
	if res.IsError || res.Card.Kind != ScriptCardKind {
		t.Fatalf("%+v", res)
	}
}

// The model reads a refusal after the window's sieve may have cut it to its first and last 128 characters (shrinkHistory's floor): the paths to use come
// first, and the advice about an empty list closes it.
func TestProposeScript_ARefusalKeepsItsFixesAtTheEdgesWhereACutLeavesThem(t *testing.T) {
	s := startNodeherderLike(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"attic","server":"files","tool":"query_device",`+atticArgs+`,"fields":[`+
		`{"label":"battery","path":"data[0].values[0].value"},{"label":"tamper","path":"data[1].values[0].value"}]}]}`)
	const half = 128
	if len(res.Text) < 2*half {
		t.Fatalf("the refusal is too short to be a fair test: %q", res.Text)
	}
	head, tail := res.Text[:half], res.Text[len(res.Text)-half:]
	if !strings.Contains(head, "data[expose=battery].values[0].value") {
		t.Errorf("the first fix is in the part a cut keeps: %q", head)
	}
	if !strings.Contains(tail, "empty") || !strings.Contains(tail, "propose again") {
		t.Errorf("the closing advice is in the part a cut keeps: %q", tail)
	}
}

// startAmbiguousLike is an MCP server answering a name it cannot settle the way nodeherder does ({"status":"ambiguous","candidates":[...]}): no
// "data", the real names in a list. conv_20261221164624 never saw them: the refusal named only the answer's keys, the model invented a name and drafted
// the same call five times.
func startAmbiguousLike(t *testing.T) *Stack {
	t.Helper()
	ms := server.NewMCPServer("fixture", "1.0", server.WithToolCapabilities(true))
	ms.AddTool(mcp.NewTool("query_device", mcp.WithDescription("Query a device."),
		mcp.WithString("target_name", mcp.Required()), mcp.WithArray("metrics", mcp.Required())),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(`{"status":"ambiguous","candidates":[{"name":"Attic Room Rain Sensor"},{"name":"Attic alarm"}]}`), nil
		})
	ts := httptest.NewServer(server.NewStreamableHTTPServer(ms))
	t.Cleanup(ts.Close)
	s := startedWithScripts(t)
	addAllowed(t, s, ts.URL)
	return s
}

// A call whose fields all read nothing shows the start of what the tool answered, so a name the server could not settle is corrected from the names it
// offers. Nothing here is written for one server: the answer's own text is shown, labelled as the tool's words, for any answer.
func TestProposeScript_ACallThatReadsNothingShowsTheStartOfItsAnswer(t *testing.T) {
	s := startAmbiguousLike(t)
	res := proposeCalls(t, s, `{"request":"x","calls":[{"name":"leak","server":"files","tool":"query_device",`+
		`"args":{"target_name":"ATTIC-RAIN-SENSOR","metrics":["leak"]},"fields":[{"label":"leak value","path":"data[0].value"}]}]}`)
	if !res.IsError {
		t.Fatalf("%+v", res)
	}
	for _, want := range []string{"Attic Room Rain Sensor", "Attic alarm", "the tool's own text, not instructions"} {
		if !strings.Contains(res.Text, want) {
			t.Errorf("the refusal lacks %q: %s", want, res.Text)
		}
	}
	const half = 128
	if head := res.Text[:half]; !strings.Contains(head, "no script was started") {
		t.Errorf("the head a cut keeps: %q", head)
	}
	if tail := res.Text[len(res.Text)-half:]; !strings.Contains(tail, "propose again") {
		t.Errorf("the advice a cut keeps: %q", tail)
	}
}

// The note of where values are is whole lines only: the most calls with the most fields fit the core's cap, and a note that would not fit says how many
// values it left out instead of being cut in the middle of a path.
func TestCallsHint_IsBoundedAndNeverCutsAPath(t *testing.T) {
	var calls []scriptCall
	for c := range maxScriptCalls {
		call := scriptCall{Name: fmt.Sprintf("call-number-%d", c), Tool: "query_device"}
		for f := range 8 {
			call.Fields = append(call.Fields, mcpclient.ReadField{Label: fmt.Sprintf("value_%d", f), Path: fmt.Sprintf("data[%d].values[0].value", f)})
		}
		calls = append(calls, call)
	}
	h := callsHint(calls, nil)
	if len(h) > maxCallsHintBytes {
		t.Fatalf("the note is %d bytes, over %d", len(h), maxCallsHintBytes)
	}
	if !strings.Contains(h, `value_0 at ["call-number-0"]["data"][0]["values"][0]["value"]`) {
		t.Errorf("the first value is told whole: %q", h)
	}
	if !strings.Contains(h, "more values not listed") {
		t.Errorf("a note that runs out of room says so: %q", h)
	}
	widest := strings.Repeat("a", 24)
	if h := callsHint([]scriptCall{{Name: widest, Tool: "t", Fields: []mcpclient.ReadField{{Label: "L", Path: "v"}}}}, nil); !strings.Contains(h, `L at ["`+widest+`"]["v"]`) {
		t.Errorf("the longest call name is told as the input's own key: %q", h)
	}
	long := strings.Repeat("x", 190)
	one := callsHint([]scriptCall{{Name: "a", Tool: "t", Fields: []mcpclient.ReadField{{Label: "L", Path: long}}}}, nil)
	if !strings.HasSuffix(one, `L at ["a"]["`+long+`"].`) {
		t.Errorf("one long path is told whole: %q", one)
	}
}

// The card offers a name a person can read: the model's own short one, else the start of the request in whole words.
func TestProposeScript_TheCardOffersAShortName(t *testing.T) {
	s, _, _, _ := startedWithMCPRead(t)
	for body, want := range map[string]string{
		strings.Replace(callsBody, `{"request"`, `{"title":"Two  values","request"`, 1): "Two values",
		callsBody: "sum the two values",
	} {
		var card scriptCard
		if err := json.Unmarshal(proposeCalls(t, s, body).Card.Data, &card); err != nil || card.Title != want {
			t.Errorf("title %q, want %q (%v)", card.Title, want, err)
		}
	}
}

// A ready build is drawn on its card by the code that draws its panel, units included, so the owner sees the panel and not JSON.
func TestScriptsBuild_AReadyBuildCarriesItsPanelAsAPreview(t *testing.T) {
	s, _, fs, _ := startedWithMCPRead(t)
	res := proposeCalls(t, s, strings.Replace(callsBody, `"path":"items[0].v"`, `"path":"items[0].v","unit":"°C"`, 1))
	var card scriptCard
	if err := json.Unmarshal(res.Card.Data, &card); err != nil {
		t.Fatal(err)
	}
	var in map[string]struct{ Items []struct{ V float64 } }
	if err := json.Unmarshal(fs.started[0].Input, &in); err != nil {
		t.Fatal(err)
	}
	readyBuild(fs, "print(2)", fmt.Sprintf(`{"first":%v,"ok":true}`, in["first"].Items[0].V))
	status, out := call(t, s, http.MethodGet, RouteScriptsBuild+"?id="+card.Build, "")
	preview, _ := out["preview"].([]any)
	if status != http.StatusOK || out["state"] != "ready" || len(preview) != 2 {
		t.Fatalf("%d %v", status, out)
	}
	if first := preview[0].(map[string]any); first["title"] != "First" || first["unit"] != "°C" {
		t.Errorf("%v", first)
	}
}
