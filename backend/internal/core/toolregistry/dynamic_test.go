package toolregistry

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

type fakeSource struct {
	tools   []stacksdk.DynamicTool
	listErr error
	result  stacksdk.ToolResult
	callErr error
	called  []string
	args    []string
	chars   []int
}

func (f *fakeSource) ListTools(context.Context) ([]stacksdk.DynamicTool, error) {
	return f.tools, f.listErr
}
func (f *fakeSource) CallDynamic(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	f.chars = append(f.chars, stacksdk.ResultChars(ctx))
	f.called = append(f.called, name)
	f.args = append(f.args, string(args))
	return f.result, f.callErr
}

func dyn(name, schema string) stacksdk.DynamicTool {
	return stacksdk.DynamicTool{Name: name, Description: "d", Schema: json.RawMessage(schema), Source: "files", Ask: true}
}

func TestStackTools_WithNoStackItOffersNothingAndRefusesCalls(t *testing.T) {
	s := NewStackTools()
	if tools, err := s.ListTools(t.Context()); err != nil || len(tools) != 0 {
		t.Errorf("list: %v %v", tools, err)
	}
	if _, err := s.CallTool(t.Context(), "mcp__a__b", nil); !errors.Is(err, ErrDynamicToolsUnavailable) {
		t.Errorf("call: %v", err)
	}
	if managed, ask := s.Policy("mcp__a__b"); !managed || !ask {
		t.Error("with no stack a name that looks like a stack's still asks")
	}
}

func TestStackTools_ListsOnlyWhatPassesTheChecks(t *testing.T) {
	big := `{"type":"object","properties":{"x":{"description":"` + strings.Repeat("a", stacksdk.MaxDynamicToolSchema) + `"}}}`
	src := &fakeSource{tools: []stacksdk.DynamicTool{
		dyn("mcp__files__ok", `{"type":"object","properties":{"b":{"type":"string"},"a":{"type":"string"}},"required":["a"]}`),
		dyn("bad name", `{"type":"object"}`),
		dyn("mcp__files__ok", `{"type":"object"}`),
		dyn(models.ToolTerminalExecute, `{"type":"object"}`),
		dyn("mcp__files__huge", big),
		dyn("mcp__files__notjson", `[1]`),
		dyn("mcp__files__notype", `{"properties":{}}`),
	}}
	s := NewStackTools()
	s.Set(src)
	tools, err := s.ListTools(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, tl := range tools {
		names = append(names, tl.Function.Name)
		if tl.Type != "function" {
			t.Errorf("%s: type %q", tl.Function.Name, tl.Type)
		}
	}
	if strings.Join(names, ",") != "mcp__files__ok,mcp__files__notype" {
		t.Fatalf("offered %v: a bad name, a duplicate, a built-in's name, a schema that is too large or not an object are all left out", names)
	}
	if p, ok := tools[1].Function.Parameters.(map[string]any); !ok || p["type"] != "object" {
		t.Error("a schema with no type is an object")
	}
	raw, _ := json.Marshal(tools[0].Function.Parameters)
	if strings.Index(string(raw), `"a"`) > strings.Index(string(raw), `"b"`) {
		t.Errorf("the required argument comes first: %s", raw)
	}
}

func TestStackTools_TextFromAServerIsCutAndCleaned(t *testing.T) {
	d := dyn("mcp__files__t", `{"type":"object"}`)
	d.Description = "line\x1b[31m" + strings.Repeat("é", stacksdk.MaxDynamicToolDescription)
	s := NewStackTools()
	s.Set(&fakeSource{tools: []stacksdk.DynamicTool{d}})
	tools, _ := s.ListTools(t.Context())
	got := tools[0].Function.Description
	if len(got) > stacksdk.MaxDynamicToolDescription || strings.Contains(got, "\x1b") {
		t.Errorf("description: %d bytes, %q", len(got), got[:20])
	}
}

func TestStackTools_ThereIsAHardCountLimit(t *testing.T) {
	var many []stacksdk.DynamicTool
	for i := range stacksdk.MaxDynamicTools + 20 {
		many = append(many, dyn("mcp__s__t"+strings.Repeat("x", i%7)+string(rune('a'+i%26))+string(rune('a'+i/26)), `{"type":"object"}`))
	}
	s := NewStackTools()
	s.Set(&fakeSource{tools: many})
	tools, _ := s.ListTools(t.Context())
	if len(tools) > stacksdk.MaxDynamicTools {
		t.Errorf("%d tools", len(tools))
	}
}

func TestStackTools_PolicyAsksUnlessTheServerIsSetToAllowAndFailsClosed(t *testing.T) {
	allow := dyn("mcp__trusted__echo", `{"type":"object"}`)
	allow.Ask = false
	src := &fakeSource{tools: []stacksdk.DynamicTool{dyn("mcp__files__echo", `{"type":"object"}`), allow}}
	s := NewStackTools()
	s.Set(src)
	cases := []struct {
		name         string
		managed, ask bool
	}{
		{"mcp__files__echo", true, true},
		{"mcp__trusted__echo", true, false},
		{"mcp__removed__echo", true, true}, // looks like a stack's, nothing offers it now: ask
		{"read_file", false, false},
		{models.ToolTerminalExecute, false, false},
		{"someone_elses_tool", false, false},
	}
	for _, c := range cases {
		if managed, ask := s.Policy(c.name); managed != c.managed || ask != c.ask {
			t.Errorf("%s: managed=%v ask=%v, want %v %v", c.name, managed, ask, c.managed, c.ask)
		}
	}
	src.listErr = errors.New("the stack failed")
	if managed, ask := s.Policy("mcp__trusted__echo"); !managed || !ask {
		t.Error("when the stack cannot be asked, a call asks and never passes")
	}
}

func TestStackTools_CallsAndTheirResults(t *testing.T) {
	src := &fakeSource{result: stacksdk.ToolResult{Text: `{"a":1}`}}
	s := NewStackTools()
	s.Set(src)
	got, err := s.CallTool(t.Context(), "mcp__files__echo", map[string]any{"text": "hi"})
	if err != nil {
		t.Fatal(err)
	}
	if m, ok := got.(map[string]any); !ok || m["a"] != float64(1) {
		t.Errorf("JSON text is returned as the structure it is: %#v", got)
	}
	if src.args[0] != `{"text":"hi"}` {
		t.Errorf("args = %s", src.args[0])
	}
	// The chat's limit rides on the call, so a stack fits its own answer instead of being cut in the middle.
	_, _ = s.CallTool(models.WithResultCap(t.Context(), 3000), "mcp__files__echo", nil)
	if src.chars[0] != 0 || src.chars[1] != 3000 {
		t.Errorf("result chars seen by the stack = %v", src.chars)
	}
	src.result = stacksdk.ToolResult{Text: "plain words"}
	if got, _ := s.CallTool(t.Context(), "mcp__files__echo", nil); got != "plain words" {
		t.Errorf("text stays text: %#v", got)
	}
	src.result = stacksdk.ToolResult{Text: "it failed", IsError: true}
	if got, err := s.CallTool(t.Context(), "mcp__files__echo", nil); err == nil || got != "it failed" {
		t.Errorf("a tool that ran and failed is its own words and an error: %#v %v", got, err)
	}
	src.callErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "MCP servers are switched off")
	if _, err := s.CallTool(t.Context(), "mcp__files__echo", nil); err == nil || err.Error() != "MCP servers are switched off" {
		t.Errorf("a stack's refusal is its message, without the code: %v", err)
	}
}

// A stack tool that asks for a card hands the loop the card beside the text; the loop decides who sees it.
func TestStackTools_ACardComesBackBesideTheText(t *testing.T) {
	src := &fakeSource{tools: []stacksdk.DynamicTool{dyn("propose_panel", `{"type":"object"}`)},
		result: stacksdk.ToolResult{Text: "checked", Card: stacksdk.ToolCard{Kind: "panel_draft", Data: json.RawMessage(`{"id":"a"}`)}}}
	tools := NewStackTools()
	tools.Set(src)
	got, err := tools.CallTool(context.Background(), "propose_panel", map[string]any{})
	card, ok := got.(models.ToolCardResult)
	if err != nil || !ok || card.Text != "checked" || card.Kind != "panel_draft" || string(card.Data) != `{"id":"a"}` {
		t.Fatalf("got %#v %v", got, err)
	}
}

type serviceSource struct {
	fakeSource
	services []stacksdk.Service
}

func (f *serviceSource) Services(context.Context) ([]stacksdk.Service, error) { return f.services, nil }

// A source's read that the chat found too large keeps its flag through cleaning (ADR-0106); an MCP tool has no such flag.
func TestStackTools_ServicesKeepTheCutFlagOfASourcesRead(t *testing.T) {
	s := NewStackTools()
	s.Set(&serviceSource{services: []stacksdk.Service{
		{Kind: stacksdk.ServiceHTTP, Name: "jellyfin", Tool: "source__jellyfin", Status: stacksdk.ServiceReady, Parts: []stacksdk.ServicePart{{Name: "movies", Cut: true}, {Name: "items"}}},
		{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Parts: []stacksdk.ServicePart{{Name: "mcp__nh__q", Cut: true}}},
	}})
	got := s.Services(context.Background())
	if len(got) != 2 || !got[0].Parts[0].Cut || got[0].Parts[1].Cut || got[1].Parts[0].Cut {
		t.Fatalf("services = %+v", got)
	}
}

// The reads a script may be built over (ADR-0154) are the stack's word and cross the port cleaned: bounded, one line each, fields kept for either kind
// of service (an MCP server's saved reads pick values too), and a read name is not held to the rule for a tool name.
func TestStackTools_ServicesKeepAndCleanTheScriptReads(t *testing.T) {
	s := NewStackTools()
	reads := make([]stacksdk.ServicePart, stacksdk.MaxServiceParts+5)
	for i := range reads {
		reads[i] = stacksdk.ServicePart{Name: "r" + strings.Repeat("x", i), About: "every\ndevice", Fields: []string{"Name", "Sta\nte"}}
	}
	reads[0].Name = "devices"
	s.Set(&serviceSource{services: []stacksdk.Service{{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Panel: true, ScriptReads: reads}}})
	got := s.Services(t.Context())
	if len(got) != 1 || len(got[0].ScriptReads) != stacksdk.MaxServiceParts {
		t.Fatalf("bounded: %+v", got)
	}
	r := got[0].ScriptReads[0]
	if r.Name != "devices" || r.About != "every device" || len(r.Fields) != 2 || r.Fields[1] != "Sta te" {
		t.Errorf("cleaned to one line, fields kept for an MCP server: %+v", r)
	}
}

// The services a stack reports are cut to the bounds and cleaned, and a part whose name is not a valid tool name (for an MCP server) is left
// out. A stack that reports none, or no stack, gives none.
// The hosts of the owner's services reach the terminal guard, cleaned; a service with no host or a host that is not one is left out.
func TestStackTools_ServiceHosts(t *testing.T) {
	s := NewStackTools()
	s.Set(&serviceSource{services: []stacksdk.Service{
		{Kind: stacksdk.ServiceHTTP, Name: "jellyfin", Host: " 192.168.50.10 ", Tool: "source__jellyfin", Status: stacksdk.ServiceReady},
		{Kind: stacksdk.ServiceMCP, Name: "nh", Host: "NAS.lan", Status: stacksdk.ServiceOff},
		{Kind: stacksdk.ServiceMCP, Name: "bad", Host: "a b/c", Status: stacksdk.ServiceReady},
		{Kind: stacksdk.ServiceHTTP, Name: "none", Status: stacksdk.ServiceReady},
	}})
	got := s.ServiceHosts(t.Context())
	if len(got) != 2 || got[0].Host != "192.168.50.10" || got[0].Tool != "source__jellyfin" || got[1].Host != "nas.lan" || got[1].Name != "nh" {
		t.Errorf("hosts = %+v", got)
	}
}

func TestStackTools_ServicesAreBoundedAndCleaned(t *testing.T) {
	s := NewStackTools()
	if got := s.Services(t.Context()); len(got) != 0 {
		t.Fatalf("no stack: %v", got)
	}
	s.Set(&fakeSource{})
	if got := s.Services(t.Context()); len(got) != 0 {
		t.Fatalf("a stack without services: %v", got)
	}
	many := make([]stacksdk.ServicePart, stacksdk.MaxServiceParts+5)
	for i := range many {
		many[i] = stacksdk.ServicePart{Name: "mcp__nh__t" + strings.Repeat("x", i), About: "line\nbreak"}
	}
	many[0].Name = "bad name!"
	list := []stacksdk.Service{{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Parts: many}}
	for range stacksdk.MaxServices + 3 {
		list = append(list, stacksdk.Service{Kind: stacksdk.ServiceHTTP, Name: "src", Status: stacksdk.ServiceReady})
	}
	list = append(list, stacksdk.Service{Kind: "weird", Name: "x", Status: stacksdk.ServiceReady})
	s.Set(&serviceSource{services: list})
	got := s.Services(t.Context())
	if len(got) != stacksdk.MaxServices {
		t.Fatalf("bounded to %d: %d", stacksdk.MaxServices, len(got))
	}
	if n := len(got[0].Parts); n != stacksdk.MaxServiceParts || got[0].Parts[0].Name == "bad name!" {
		t.Errorf("parts bounded and the bad one dropped: %d %q", n, got[0].Parts[0].Name)
	}
	if strings.Contains(got[0].Parts[0].About, "\n") {
		t.Errorf("text is cleaned: %q", got[0].Parts[0].About)
	}
}

// A refusal that carries the answer a draft was checked against reaches the loop as a corrective refusal, not as a failure to count.
func TestStackTools_ACorrectiveRefusalIsAGuidanceNotAFailure(t *testing.T) {
	src := &fakeSource{result: stacksdk.ToolResult{Text: "no script was started", IsError: true, Corrective: true}}
	s := NewStackTools()
	s.Set(src)
	got, err := s.CallTool(t.Context(), "mcp__files__echo", nil)
	if !errors.Is(err, models.ErrCorrectiveRefusal) || got != "no script was started" || !strings.Contains(err.Error(), "no script was started") {
		t.Fatalf("%#v %v", got, err)
	}
	src.result = stacksdk.ToolResult{Text: "it failed", IsError: true}
	if _, err := s.CallTool(t.Context(), "mcp__files__echo", nil); errors.Is(err, models.ErrCorrectiveRefusal) {
		t.Error("a plain failure stays plain")
	}
}

// The class must survive the whole path the loop uses (composite engine, then the stack engine, then the stack tools): a layer that rebuilt the error
// would lose it without any unit test noticing.
func TestStackTools_ACorrectiveRefusalSurvivesTheEnginePath(t *testing.T) {
	src := &fakeSource{result: stacksdk.ToolResult{Text: "no script was started", IsError: true, Corrective: true}}
	dynamic := NewStackTools()
	dynamic.Set(src)
	engine := NewCompositeEngine(&MockEngine{Err: ErrToolNotInternal}, NewEngine(dynamic, logging.NewNopLogger()))
	_, err := engine.ExecuteTool(t.Context(), proxy.ToolCall{ID: "c", Function: proxy.FunctionCall{Name: "mcp__files__echo", Arguments: `{}`}})
	if !errors.Is(err, models.ErrCorrectiveRefusal) {
		t.Fatalf("the class is lost on the way to the loop: %v", err)
	}
}

// An automation can call the owner's sources and the servers set to Allow, so a drafted one may name them (draft_setup refused them all as unknown).
func TestStackTools_UnattendedOffersSayWhatAnAutomationMayUse(t *testing.T) {
	allowed, asks, draft := dyn("source__hollyar", `{}`), dyn("mcp__a__b", `{}`), dyn("propose_panel", `{}`)
	allowed.Ask, draft.Ask = false, false
	s := NewStackTools()
	s.Set(&fakeSource{tools: []stacksdk.DynamicTool{allowed, asks, draft}})
	offers := s.UnattendedOffers(t.Context())
	if len(offers) != 3 || !offers[0].Available || offers[1].Available || offers[1].Fix != fixAsksFirst || offers[2].Available || offers[2].Fix != fixChatOnly {
		t.Fatalf("%+v", offers)
	}
	ok := func(models.TriggerConfig) error { return nil }
	req := capabilities.DraftRequest{Name: "fuel", Task: "read it", TriggerType: "manual", Tools: []string{"source__hollyar"}}
	if _, err := capabilities.NewDraft(offers, ok, req); err != nil {
		t.Errorf("a source the owner saved: %v", err)
	}
	req.Tools = []string{"hollyar"}
	if _, err := capabilities.NewDraft(offers, ok, req); !errors.Is(err, capabilities.ErrUnknownTool) || !strings.Contains(err.Error(), "source__hollyar") {
		t.Errorf("a name without its prefix is answered with the whole one: %v", err)
	}
}

// The read-only mark reaches the agent loop only for a tool that may run without asking, and is never sent to a model.
func TestConvertDynamic_TheReadOnlyMark(t *testing.T) {
	for _, c := range []struct{ readOnly, ask, want bool }{{true, false, true}, {true, true, false}, {false, false, false}} {
		tool, reason := convertDynamic(stacksdk.DynamicTool{Name: "mcp__home__query", Schema: json.RawMessage(`{}`), ReadOnly: c.readOnly, Ask: c.ask}, nil)
		if reason != "" || tool.ReadOnly != c.want {
			t.Errorf("%+v: got %v %q", c, tool.ReadOnly, reason)
		}
		if raw, _ := json.Marshal(tool); strings.Contains(strings.ToLower(string(raw)), "readonly") {
			t.Errorf("the mark is for the loop only: %s", raw)
		}
	}
}
