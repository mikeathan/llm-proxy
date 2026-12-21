package mcpclient

import (
	"context"
	"encoding/json"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/mark3labs/mcp-go/mcp"
)

func TestRawJSON_TheOrderOfWhatAScriptIsGiven(t *testing.T) {
	text := func(s string) *mcp.CallToolResult {
		return &mcp.CallToolResult{Content: []mcp.Content{mcp.NewTextContent(s)}}
	}
	cases := []struct {
		name string
		res  *mcp.CallToolResult
		want string // "" means refused
	}{
		{"one text block of JSON", text(`{"a": [1, 2]}`), `{"a":[1,2]}`},
		{"structured content wins over text", &mcp.CallToolResult{Content: []mcp.Content{mcp.NewTextContent("summary")}, StructuredContent: map[string]any{"n": 3}}, `{"n":3}`},
		{"structured content without text", &mcp.CallToolResult{StructuredContent: []any{1, 2}}, `[1,2]`},
		{"an error result", &mcp.CallToolResult{IsError: true, Content: []mcp.Content{mcp.NewTextContent(`{"a":1}`)}}, ""},
		{"text that is not JSON", text("all good"), ""},
		{"two text blocks", &mcp.CallToolResult{Content: []mcp.Content{mcp.NewTextContent(`{"a":1}`), mcp.NewTextContent(`{"b":2}`)}}, ""},
		{"an image block", &mcp.CallToolResult{Content: []mcp.Content{mcp.NewImageContent("AAAA", "image/png")}}, ""},
		{"no content", &mcp.CallToolResult{}, ""},
		{"nil", nil, ""},
		{"a bare JSON string is not a record", text(`"hello"`), ""},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, why := RawJSON(c.res)
			if c.want == "" {
				if why == "" || got != nil {
					t.Fatalf("want a refusal, got %s / %q", got, why)
				}
				return
			}
			if why != "" || string(got) != c.want {
				t.Fatalf("want %s, got %s / %q", c.want, got, why)
			}
		})
	}
}

func TestRawJSON_AnErrorResultCarriesTheServersReason(t *testing.T) {
	msg := `{"status":"error","error":{"code":"resolution_error","message":"device not found: \"x\""}}`
	_, why := RawJSON(&mcp.CallToolResult{IsError: true, Content: []mcp.Content{mcp.NewTextContent(msg)}})
	if !strings.HasPrefix(why, "the tool reported an error") || !strings.Contains(why, "device not found") {
		t.Fatalf("the reason hides the server's words: %q", why)
	}
	long := strings.Repeat("y", 5000)
	_, why = RawJSON(&mcp.CallToolResult{IsError: true, Content: []mcp.Content{mcp.NewTextContent(long)}})
	if len(why) > 600 {
		t.Fatalf("the server's words are not bounded: %d bytes", len(why))
	}
	_, why = RawJSON(&mcp.CallToolResult{IsError: true})
	if why != "the tool reported an error" {
		t.Fatalf("an error with no words: %q", why)
	}
}

func TestRawJSON_AnAnswerOverTheCapIsRefusedNotCut(t *testing.T) {
	big := `{"a":"` + strings.Repeat("x", MaxReadBytes) + `"}`
	got, why := RawJSON(&mcp.CallToolResult{Content: []mcp.Content{mcp.NewTextContent(big)}})
	if got != nil || !strings.Contains(why, "too large") {
		t.Fatalf("got %d bytes, %q", len(got), why)
	}
}

func TestPool_CallReadGivesTheJSONOfAnAllowServerOnly(t *testing.T) {
	f := startStreamable(t, nil)
	f.mcp.AddTool(mcp.NewTool("records", mcp.WithDescription("A JSON answer.")),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			return mcp.NewToolResultText(`{"items": [{"n": 1}, {"n": 2}]}`), nil
		})
	p := newTestPool(t, testHTTP{})
	allow := entry("files", f.URL)
	allow.Trust = TrustAllow
	p.Reconcile([]Server{allow, {Name: "asky", URL: f.URL, Enabled: true}}, true)
	settled(t, p)

	got, why := p.CallRead(t.Context(), "files", "records", nil)
	if why != "" || string(got) != `{"items":[{"n":1},{"n":2}]}` {
		t.Fatalf("an Allow server's read: %s / %q", got, why)
	}
	if got, why := p.CallRead(t.Context(), "asky", "records", nil); got != nil || why == "" {
		t.Fatalf("a server on Ask must not be called for a script: %s / %q", got, why)
	}
	if got, why := p.CallRead(t.Context(), "nowhere", "records", nil); got != nil || why == "" {
		t.Fatalf("an unknown server: %s / %q", got, why)
	}
	if got, why := p.CallRead(t.Context(), "files", "fail", nil); got != nil || why == "" {
		t.Fatalf("a tool error: %s / %q", got, why)
	}
	if got, why := p.CallRead(t.Context(), "files", "echo", json.RawMessage(`[1]`)); got != nil || why == "" {
		t.Fatalf("arguments that are not an object: %s / %q", got, why)
	}
}

func TestPool_CallReadSharesOneCallBetweenTwoAskersOfTheSameRead(t *testing.T) {
	f := startStreamable(t, nil)
	var n atomic.Int32
	f.mcp.AddTool(mcp.NewTool("counted", mcp.WithDescription("Counts its calls.")),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			n.Add(1)
			time.Sleep(150 * time.Millisecond)
			return mcp.NewToolResultText(`{"a":1}`), nil
		})
	p := newTestPool(t, testHTTP{})
	allow := entry("files", f.URL)
	allow.Trust = TrustAllow
	p.Reconcile([]Server{allow}, true)
	settled(t, p)

	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if got, why := p.CallRead(t.Context(), "files", "counted", json.RawMessage(`{ }`)); why != "" || string(got) != `{"a":1}` {
				t.Errorf("%s / %q", got, why)
			}
		}()
	}
	wg.Wait()
	if got := n.Load(); got != 1 {
		t.Fatalf("four askers of the same call (arguments differ only in spacing) must cost one call, got %d", got)
	}
	if _, why := p.CallRead(t.Context(), "files", "counted", nil); why != "" || n.Load() != 2 {
		t.Fatalf("a later ask is a new call: %q %d", why, n.Load())
	}
}

// A model that drafts a script may leave out the arguments a tool requires (a small model reads "args" as optional). The pool knows each tool's
// schema, so the refusal names the missing keys and the tool is never called; every caller of CallRead gets it.
func TestPool_CallReadNamesTheRequiredArgumentsAMissingOneLeavesOut(t *testing.T) {
	f := startStreamable(t, nil)
	var calls atomic.Int32
	f.mcp.AddTool(mcp.NewTool("query_device", mcp.WithDescription("Query device metrics."),
		mcp.WithString("target_name", mcp.Required(), mcp.Description("Natural language name for the device")),
		mcp.WithArray("metrics", mcp.Required()), mcp.WithString("aggregation")),
		func(context.Context, mcp.CallToolRequest) (*mcp.CallToolResult, error) {
			calls.Add(1)
			return mcp.NewToolResultText(`{"data":[]}`), nil
		})
	p := newTestPool(t, testHTTP{})
	allow := entry("hub", f.URL)
	allow.Trust = TrustAllow
	p.Reconcile([]Server{allow}, true)
	settled(t, p)

	for _, args := range []json.RawMessage{nil, json.RawMessage(`{}`), json.RawMessage(`{"aggregation":"last"}`), json.RawMessage(`{"target_name":null,"metrics":["a"]}`)} {
		got, why := p.CallRead(t.Context(), "hub", "query_device", args)
		if got != nil || !strings.Contains(why, "target_name") || !strings.Contains(why, "query_device") {
			t.Fatalf("args %s: want a refusal naming target_name and the tool, got %s / %q", args, got, why)
		}
	}
	if _, why := p.CallRead(t.Context(), "hub", "query_device", json.RawMessage(`{"aggregation":"last"}`)); !strings.Contains(why, "metrics") {
		t.Fatalf("both missing keys must be named: %q", why)
	}
	if n := calls.Load(); n != 0 {
		t.Fatalf("the tool was called %d times with arguments it requires", n)
	}
	if got, why := p.CallRead(t.Context(), "hub", "query_device", json.RawMessage(`{"target_name":"x","metrics":["a"]}`)); why != "" || got == nil {
		t.Fatalf("complete arguments must go through: %s / %q", got, why)
	}
}
