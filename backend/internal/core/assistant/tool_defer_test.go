package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

func fatTool(name string, props ...string) proxy.Tool {
	p := map[string]any{}
	for _, k := range props {
		p[k] = map[string]any{"type": "string", "description": strings.Repeat("d", 300)}
	}
	// Built through the type production uses (manifest and dynamic loaders both produce models.OrderedProperties): a literal map here is how
	// the 2026-12-21 stub bug shipped. plainFatTool keeps the plain-map shape covered.
	return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{
		Name:        name,
		Description: "Does the thing. " + strings.Repeat("More detail. ", 40),
		Parameters:  map[string]any{"type": "object", "properties": models.OrderedByRequired(p, props[:1]), "required": []any{props[0]}},
	}}
}

// schemaProp is one property of a tool's schema, whether it is held as a plain map or as models.OrderedProperties.
func schemaProp(t proxy.Tool, name string) map[string]any {
	props, _ := models.SchemaProperties(t.Function.Parameters.(map[string]any))
	m, _ := props[name].(map[string]any)
	return m
}

func plainFatTool(name string, props ...string) proxy.Tool {
	t := fatTool(name, props...)
	params := t.Function.Parameters.(map[string]any)
	props0, _ := models.SchemaProperties(params)
	params["properties"] = props0
	return t
}

func TestStubTool_KeepsNamesAndRequiredDropsTheRest(t *testing.T) {
	full := fatTool("mcp__nodeherder__query_device", "device_id", "fields")
	stub := stubTool(full)

	if stub.Function.Name != full.Function.Name {
		t.Fatalf("name changed: %q", stub.Function.Name)
	}
	if len(stub.Function.Description) >= len(full.Function.Description) || stub.Function.Description != "Does the thing." {
		t.Fatalf("description should be the first sentence only, got %q", stub.Function.Description)
	}
	b, _ := json.Marshal(stub.Function.Parameters)
	var got struct {
		Type       string         `json:"type"`
		Properties map[string]any `json:"properties"`
		Required   []string       `json:"required"`
	}
	if err := json.Unmarshal(b, &got); err != nil {
		t.Fatal(err)
	}
	if got.Type != "object" || len(got.Properties) != 2 || len(got.Required) != 1 || got.Required[0] != "device_id" {
		t.Fatalf("stub schema lost the property names or required list: %s", b)
	}
	for k, v := range got.Properties {
		if m, ok := v.(map[string]any); !ok || len(m) != 1 || m["type"] != "string" {
			t.Fatalf("property %q should keep its type only, got %v", k, v)
		}
	}
	// The full tool is not modified: validation reads it.
	if _, ok := schemaProp(full, "device_id")["description"]; !ok {
		t.Fatal("the full schema was mutated")
	}
}

func TestStubTool_NoParametersStaysAsItIs(t *testing.T) {
	full := proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: "list_integrations", Description: "List them.", Parameters: map[string]any{"type": "object"}}}
	if got := stubTool(full); got.Function.Parameters == nil {
		t.Fatalf("a tool without properties keeps its schema")
	}
}

func deferAgent(budget int, extra ...proxy.Tool) (*Agent, []proxy.Tool) {
	native := true
	tools := append([]proxy.Tool{fatTool(models.ToolFileRead, "path")}, extra...)
	agent := NewAgent(&MockClient{}, &MockProvider{Tools: tools}, &MockEngine{}, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: budget, MaxResponseTokens: 4096, UseNativeTools: &native,
	})
	return agent, tools
}

func TestFitSchemasToWindow_DefersOnlyWhenTheFixedPartDoesNotFit(t *testing.T) {
	mcp := []proxy.Tool{fatTool("mcp__a__one", "x"), fatTool("mcp__a__two", "y"), fatTool("mcp__a__three", "z")}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}

	big, tools := deferAgent(400000, mcp...)
	big.fitSchemasToWindow(head, tools)
	if len(big.deferred) != 0 {
		t.Fatalf("a window the tools fit in must change nothing, deferred %v", big.deferred)
	}
	if got := big.wireTools(tools); &got[0] != &tools[0] {
		t.Fatalf("below the trigger the wire list must be the very list, not a copy")
	}

	small, tools := deferAgent(49152, mcp...)
	small.fitSchemasToWindow(head, tools)
	if !small.deferred["mcp__a__one"] || !small.deferred["mcp__a__three"] {
		t.Fatalf("non-core tools should be deferred, got %v", small.deferred)
	}
	if small.deferred[models.ToolFileRead] {
		t.Fatalf("a core tool must stay whole")
	}
	wire := small.wireTools(tools)
	if len(wire) != len(tools) {
		t.Fatalf("every tool stays reachable: %d of %d", len(wire), len(tools))
	}
	if toolSchemaChars(wire) >= toolSchemaChars(tools) {
		t.Fatalf("the wire list must be smaller than the full one")
	}
	// Decided once and byte-stable: asking again gives the same list.
	again := small.wireTools(tools)
	a, _ := json.Marshal(wire)
	b, _ := json.Marshal(again)
	if string(a) != string(b) {
		t.Fatalf("the wire list changed between turns")
	}
}

func TestFitSchemasToWindow_LeavesOtherRunsAlone(t *testing.T) {
	mcp := []proxy.Tool{fatTool("mcp__a__one", "x")}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}
	cases := map[string]func(*Agent){
		"cloud":      func(a *Agent) { a.config.WorkloadClass = models.WorkloadCloud },
		"automation": func(a *Agent) { a.config.Channel = ChannelAutomation },
		"xml tools":  func(a *Agent) { a.config.UseNativeTools = false },
		"small":      func(a *Agent) { a.smallWindow = true },
	}
	for name, set := range cases {
		a, tools := deferAgent(49152, mcp...)
		set(a)
		a.fitSchemasToWindow(head, tools)
		if len(a.deferred) != 0 {
			t.Errorf("%s: must not defer, got %v", name, a.deferred)
		}
	}
}

// The request that is sent carries stubs; validation reads the full list and still rejects a call with a required argument missing.
func TestDeferredTool_ValidationUsesTheFullSchema(t *testing.T) {
	full := fatTool("mcp__a__one", "needed")
	if _, _, err := validateToolArgs(proxy.ToolCall{Function: proxy.FunctionCall{Name: "mcp__a__one", Arguments: `{}`}}, []proxy.Tool{full}); err == nil {
		t.Fatal("the full schema must reject the missing argument")
	}
}

func TestMeasureRequest_CountsTheWireList(t *testing.T) {
	mcp := []proxy.Tool{fatTool("mcp__a__one", "x"), fatTool("mcp__a__two", "y")}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}
	a, tools := deferAgent(49152, mcp...)
	before := a.measureRequest(head, tools).chars
	a.fitSchemasToWindow(head, tools)
	if after := a.measureRequest(head, tools).chars; after >= before {
		t.Fatalf("measurement must follow what is sent: %d then %d", before, after)
	}
}

func TestPrepareTurnRequest_SendsStubsAndKeepsTheFullList(t *testing.T) {
	mcp := []proxy.Tool{fatTool("mcp__a__one", "x")}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}
	a, tools := deferAgent(49152, mcp...)
	a.fitSchemasToWindow(head, tools)
	_, _, req, _ := a.prepareTurnRequest(append(head, proxy.Message{Role: proxy.UserRole, Content: "hi"}), tools, "")
	if len(req.Tools) != len(tools) {
		t.Fatalf("all tools must be on the wire")
	}
	if toolSchemaChars(req.Tools) >= toolSchemaChars(tools) {
		t.Fatalf("wire tools should be stubbed")
	}
	if _, ok := schemaProp(tools[1], "x")["description"]; !ok {
		t.Fatalf("the caller's list was mutated")
	}
}

// Through a whole run: the request carries the stub, the model's call with a required argument missing is still refused by
// the full schema, and nothing runs.
func TestExecute_DeferredSchemasOnTheWireFullSchemasForValidation(t *testing.T) {
	var sent []proxy.ChatRequest
	client := &MockClient{ChatFunc: func(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
		sent = append(sent, req)
		if len(sent) == 1 {
			return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "tool_calls", Message: proxy.Message{
				Role:      proxy.AssistantRole,
				ToolCalls: []proxy.ToolCall{{ID: "c1", Type: "function", Function: proxy.FunctionCall{Name: "mcp__a__one", Arguments: `{}`}}},
			}}}}, nil
		}
		return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "stop", Message: proxy.Message{Role: proxy.AssistantRole, Content: "I could not run it."}}}}, nil
	}}
	native := true
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path"), fatTool("mcp__a__one", "needed", "other")}
	engine := &MockEngine{Result: "should not execute"}
	agent := NewAgent(client, &MockProvider{UseNative: &native, Tools: tools}, engine, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: 49152, MaxResponseTokens: 4096, MaxSteps: 4, UseNativeTools: &native,
	})
	history := []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)},
		{Role: proxy.UserRole, Content: "use the tool"},
	}
	if _, _, err := agent.Execute(context.Background(), history); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if engine.Calls != 0 {
		t.Fatalf("a call missing its required argument must not run, calls=%d", engine.Calls)
	}
	if len(sent) == 0 {
		t.Fatal("no request sent")
	}
	for _, tool := range sent[0].Tools {
		if tool.Function.Name != "mcp__a__one" {
			continue
		}
		props, _ := models.SchemaProperties(tool.Function.Parameters.(map[string]any))
		if len(props) != 2 || len(props["needed"].(map[string]any)) != 1 {
			t.Fatalf("the wire tool should be a names-only stub, got %v", props)
		}
		return
	}
	t.Fatal("the deferred tool is missing from the request: every tool must stay on the wire")
}

func TestStubProperty_KeepsTheTypeAndTheShapeButNotTheProse(t *testing.T) {
	in := map[string]any{"type": "object", "description": "x", "properties": map[string]any{"a": map[string]any{"type": "string", "description": "long", "format": "uri"}}, "required": []any{"a"}}
	got := stubProperty(in, nil, 0)
	b, _ := json.Marshal(got)
	if string(b) != `{"properties":{"a":{"type":"string"}},"required":["a"],"type":"object"}` {
		t.Errorf("object: got %s", b)
	}
	arr := stubProperty(map[string]any{"type": "array", "items": map[string]any{"type": "object", "properties": map[string]any{"kind": map[string]any{"type": "string", "enum": []any{"feed", "page"}}}}}, nil, 0)
	b, _ = json.Marshal(arr)
	if string(b) != `{"items":{"properties":{"kind":{"enum":["feed","page"],"type":"string"}},"type":"object"},"type":"array"}` {
		t.Errorf("array of objects must keep its item shape, got %s", b)
	}
	if got := stubProperty(map[string]any{"description": "untyped"}, nil, 0); len(got) != 0 {
		t.Errorf("an untyped property stays an empty schema, got %v", got)
	}
}

func TestStubProperty_StopsAtTheDepthCap(t *testing.T) {
	deep := map[string]any{"type": "string"}
	for range 6 {
		deep = map[string]any{"type": "array", "items": deep}
	}
	b, _ := json.Marshal(stubProperty(deep, nil, 0))
	if strings.Count(string(b), `"items"`) != maxStubDepth {
		t.Errorf("a stub keeps %d levels of items, got %s", maxStubDepth, b)
	}
}

func TestStubProperty_ReadsARefAsItsDefinitionAndAnUnresolvedOneAsAnObject(t *testing.T) {
	defs := map[string]any{"Device": map[string]any{"type": "object", "properties": map[string]any{"id": map[string]any{"type": "string"}}}}
	if got := stubProperty(map[string]any{"$ref": "#/$defs/Device"}, defs, 0); got["type"] != "object" || got["properties"] == nil {
		t.Errorf("$ref must read as the definition, got %v", got)
	}
	opt := map[string]any{"anyOf": []any{map[string]any{"$ref": "#/$defs/Device"}, map[string]any{"type": "null"}}}
	if got := stubProperty(opt, defs, 0); got["type"] != "object" {
		t.Errorf("an optional $ref reads as the definition, got %v", got)
	}
	if got := stubProperty(map[string]any{"$ref": "#/$defs/Missing"}, defs, 0); got["type"] != "object" {
		t.Errorf("an unresolved $ref must not stub to an empty schema (the template would hand an object back as text), got %v", got)
	}
}

func TestStubProperty_KeepsEnumAndReadsListAndAnyOfTypes(t *testing.T) {
	enum := stubProperty(map[string]any{"type": "string", "enum": []any{"user", "workspace"}, "description": "x"}, nil, 0)
	if got, _ := enum["enum"].([]any); len(got) != 2 || enum["type"] != "string" {
		t.Fatalf("enum and type must stay, got %v", enum)
	}
	if got := stubProperty(map[string]any{"type": []any{"null", "integer"}}, nil, 0); got["type"] != "integer" {
		t.Fatalf("a type list reads as its first non-null member, got %v", got)
	}
	if got := stubProperty(map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"type": "object"}}}, nil, 0); got["type"] != "object" {
		t.Fatalf("anyOf reads as its first non-null member, got %v", got)
	}
}

// Only as many tools are stubbed as it takes: with one large and one small non-core tool, and a window that needs the large one alone
// stubbed, the small one stays whole. The choice is the same on every call.
func TestFitSchemasToWindow_StubsOnlyAsMuchAsItTakes(t *testing.T) {
	large := fatTool("mcp__a__large", "p1", "p2", "p3", "p4", "p5", "p6")
	small := fatTool("mcp__a__small", "q")
	a, tools := deferAgent(49152, large, small)
	limit := a.requestLimit()
	// A head that leaves the full list just over, and the list without the large tool's saving just inside.
	over := 300
	headChars := limit - toolSchemaChars(tools) - hotMemoryMinChars - a.conversationRoom(limit) + over
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", headChars)}}
	a.fitSchemasToWindow(head, tools)
	if !a.deferred["mcp__a__large"] {
		t.Fatalf("the largest saving is stubbed first, got %v", a.deferred)
	}
	if a.deferred["mcp__a__small"] {
		t.Fatalf("the small tool must stay whole once the rest fits, got %v", a.deferred)
	}
	first := a.deferred
	a.fitSchemasToWindow(head, tools)
	if len(a.deferred) != len(first) || !a.deferred["mcp__a__large"] {
		t.Fatalf("the choice must not change between calls")
	}
}

func TestFitSchemasToWindow_KeepsTheHintedToolWhole(t *testing.T) {
	hinted := fatTool("mcp__a__hinted", "p1", "p2", "p3", "p4")
	other := fatTool("mcp__a__other", "q1", "q2", "q3", "q4")
	a, tools := deferAgent(49152, hinted, other)
	a.KeepSchemaWhole("mcp__a__hinted")
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}
	a.fitSchemasToWindow(head, tools)
	if a.deferred["mcp__a__hinted"] || !a.deferred["mcp__a__other"] {
		t.Fatalf("the hinted tool stays whole and the others are stubbed, got %v", a.deferred)
	}
}

// roomWorkspace is a chat shaped like the recorded 16k failure (conv_20261220212749): a head system message, core tools that stay
// whole, and a larger set of non-core tools with long descriptions. Sizes are scaled to the default 3.0 characters a token.
func roomWorkspace(budget int) (*Agent, []proxy.Tool, []proxy.Message) {
	var extra []proxy.Tool
	for _, name := range []string{"mcp__n__one", "mcp__n__two", "mcp__n__three", "mcp__n__four", "mcp__n__five", "mcp__n__six", "mcp__n__seven", "mcp__n__eight"} {
		extra = append(extra, fatTool(name, "a", "b", "c", "d", "e"))
	}
	a, tools := deferAgent(budget, append([]proxy.Tool{fatTool(models.ToolTerminalExecute, "command", "cwd", "timeout")}, extra...)...)
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7000)}}
	return a, tools, head
}

// On a window the schemas crowd, the stubs leave the conversation room for one tool result at its ceiling, not 4% of the limit:
// with 4% the sieve cut every result of the recorded run to about 300 characters and the model thought until the window ran out.
func TestFitSchemasToWindow_LeavesRoomForOneToolResult(t *testing.T) {
	a, tools, head := roomWorkspace(49152)
	if a.requestLimit()-a.fixedRequestChars(head, tools)-hotMemoryMinChars >= resultCapCeiling {
		t.Fatal("test setup: the full schemas must crowd the window")
	}
	a.fitSchemasToWindow(head, tools)
	room := a.requestLimit() - a.fixedRequestChars(head, tools) - hotMemoryMinChars
	if room < resultCapCeiling {
		t.Fatalf("the conversation keeps %d characters, less than one result at its ceiling (%d); deferred %v", room, resultCapCeiling, a.deferred)
	}
	if a.deferred[models.ToolTerminalExecute] || a.deferred[models.ToolFileRead] {
		t.Fatalf("core tools stay whole, deferred %v", a.deferred)
	}
}

// Memory is sized after the stubs, from the list they leave: it must not take back the room the stubs made.
func TestFirstRequest_MemoryLeavesTheRoomTheStubsMade(t *testing.T) {
	ctx := context.Background()
	a, tools, head := roomWorkspace(49152)
	a.runS = newRunSession(a, ctx, append(head, proxy.Message{Role: proxy.UserRole, Content: "build the script"}))
	a.deferToolSchemas(ctx)
	memory := strings.Repeat("m", a.elasticMemoryCap(ctx))
	withMemory := []proxy.Message{{Role: proxy.SystemRole, Content: head[0].Content + memory}}
	if room := a.requestLimit() - a.fixedRequestChars(withMemory, tools); room < resultCapCeiling {
		t.Fatalf("with memory at its cap (%d) the conversation keeps %d characters, less than %d", len(memory), room, resultCapCeiling)
	}
}

// Golden: the same workspace on a 32k window, and every run that may not stub (cloud, automation, the XML path, the 8k core list),
// keeps the request it had before: nothing deferred, the very tool list, and memory at the 4% conversation share.
func TestConversationRoom_OtherWindowsAndRunsAreUnchanged(t *testing.T) {
	big, tools, head := roomWorkspace(87384) // what a 32,768-token window derives
	big.fitSchemasToWindow(head, tools)
	if len(big.deferred) != 0 {
		t.Fatalf("a 32k window must defer nothing, got %v", big.deferred)
	}
	if got := big.wireTools(tools); &got[0] != &tools[0] {
		t.Fatal("a 32k window must send the very list")
	}
	limit := big.requestLimit()
	plain := hotMemoryCharBudget(87384, models.WorkloadLocal)
	if got := elasticMemoryChars(plain, limit, big.fixedRequestChars(head, tools), big.conversationRoom(limit)); got != plain {
		t.Fatalf("a 32k window keeps the memory cap %d, got %d", plain, got)
	}
	share := func(limit int) int { return int(float64(limit) * hotMemoryConversationShare) }
	cases := map[string]func(*Agent){
		"cloud":      func(a *Agent) { a.config.WorkloadClass = models.WorkloadCloud },
		"automation": func(a *Agent) { a.config.Channel = ChannelAutomation },
		"xml tools":  func(a *Agent) { a.config.UseNativeTools = false },
		"small":      func(a *Agent) { a.smallWindow = true },
	}
	for name, set := range cases {
		a, _, _ := roomWorkspace(49152)
		set(a)
		if got, want := a.conversationRoom(36864), share(36864); got != want {
			t.Errorf("%s: the conversation room must stay the share %d, got %d", name, want, got)
		}
	}
}

// Golden at the recorded sizes: a 32k window at the default ratio with ~45k characters of schemas and a 6.5k head keeps the 4% room,
// so neither the stubs nor the memory cap move (the 12,000-character floor would have cut memory from its cap to about 2.5k).
func TestConversationRoom_A32kWindowAtTheRecordedSizesIsUnchanged(t *testing.T) {
	var extra []proxy.Tool
	for i := range 20 {
		extra = append(extra, fatTool("mcp__n__t"+string(rune('a'+i)), "a", "b", "c", "d", "e"))
	}
	a, tools := deferAgent(87384, extra...) // what a 32,768-token window derives
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 6500)}}
	limit := a.requestLimit()
	fixed := a.fixedRequestChars(head, tools)
	if fixed < 40000 || limit-fixed < hotMemoryMinChars+minConversationRoomChars-5000 {
		t.Fatalf("test setup: fixed %d of limit %d should be the recorded workspace's size", fixed, limit)
	}
	share := int(float64(limit) * hotMemoryConversationShare)
	a.fitSchemasToWindow(head, tools)
	if len(a.deferred) != 0 {
		t.Fatalf("a 32k window must defer nothing, got %v", a.deferred)
	}
	plain := hotMemoryCharBudget(87384, models.WorkloadLocal)
	if got, want := elasticMemoryChars(plain, limit, fixed, a.conversationRoom(limit)), elasticMemoryChars(plain, limit, fixed, share); got != want {
		t.Fatalf("a 32k window's memory cap must stay %d, got %d", want, got)
	}
}

// The floor follows the serving window, not one budget: a 16k window with a smaller output cap (max_tokens 3000 derives a budget of
// 53,536) keeps one result of room too.
func TestConversationRoom_A16kWindowWithAnotherOutputCapKeepsTheFloor(t *testing.T) {
	native := true
	a := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: (16384 - 3000) * 4, MaxResponseTokens: 3000, UseNativeTools: &native,
	})
	if got := a.conversationRoom(a.requestLimit()); got < minConversationRoomChars {
		t.Fatalf("a 16k window keeps one result of room whatever its output cap, got %d", got)
	}
}

// Every early exit of the schema decision names itself in the journal (Phase 0 of mcp-script-builds-and-tool-room): the 2026-12-21
// chat on a 16k window sent all 46 schemas whole and nothing said why.
func TestFitSchemasToWindow_LogsTheDecisionItReached(t *testing.T) {
	mcp := []proxy.Tool{fatTool("mcp__a__one", "x"), fatTool("mcp__a__two", "y")}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}
	cases := []struct {
		decision string
		budget   int
		set      func(*Agent)
	}{
		{"deferred", 49152, func(*Agent) {}},
		{"fits", 400000, func(*Agent) {}},
		{"no_window", 49152, func(a *Agent) { a.config.WorkloadClass = models.WorkloadCloud }},
		{"not_chat", 49152, func(a *Agent) { a.config.Channel = ChannelAutomation }},
		{"small_window", 49152, func(a *Agent) { a.smallWindow = true }},
		{"not_native", 49152, func(a *Agent) { a.config.UseNativeTools = false }},
		{"no_budget", 49152, func(a *Agent) { a.config.ContextBudget = 0 }},
	}
	for _, tc := range cases {
		a, tools := deferAgent(tc.budget, mcp...)
		logger := newCaptureLogger(1 << 14)
		a.deps.Logger = logger
		tc.set(a)
		a.fitSchemasToWindow(head, tools)
		if got := logger.String(); !strings.Contains(got, "decision "+tc.decision+" ") {
			t.Errorf("%s: the journal must name the decision, got %q", tc.decision, got)
		}
	}
}

func TestDeferToolSchemas_LogsAListErrorAndAMissingRun(t *testing.T) {
	a, _ := deferAgent(49152)
	logger := newCaptureLogger(1 << 14)
	a.deps.Logger = logger
	a.deps.Provider = &MockProvider{Tools: []proxy.Tool{fatTool(models.ToolFileRead, "path")}}
	a.deferToolSchemas(context.Background()) // no run in progress
	if got := logger.String(); !strings.Contains(got, "no_run") {
		t.Fatalf("a call outside a run must log no_run, got %q", got)
	}
}

// ADR-0157: a run with a job sends the tools outside the job's set as stubs on any provider and any window, fixed for the run; the job's own tools
// stay whole, and with no job the request is the list as it is.
func jobAgent(workload models.WorkloadClass, job toolpolicy.Job, message string) (*Agent, []proxy.Tool) {
	tools := []proxy.Tool{
		fatTool(models.ToolFileRead, "path"),
		fatTool("propose_script_source", "request", "calls"),
		fatTool("mcp__nodeherder__query_device", "target_name"),
		fatTool("mcp_guide__nodeherder", "topic"),
		fatTool("mcp__other__thing", "x", "y"),
		fatTool("network_scan", "range", "ports"),
		fatTool("schedule_reminder", "when", "text"),
		fatTool(models.ToolNewsroomFollow, "name", "sources"),
		fatTool(models.ToolMemoryUpdate, "fact"),
	}
	native := true
	a := NewAgent(&MockClient{}, &MockProvider{Tools: tools}, &MockEngine{}, AgentOptions{
		WorkloadClass: workload, ContextBudget: 400000, MaxResponseTokens: 4096, UseNativeTools: &native,
	})
	a.SetJob(job, message)
	return a, tools
}

func TestJob_StubsEverythingOutsideItsSetOnLocalAndCloudAlike(t *testing.T) {
	for _, workload := range []models.WorkloadClass{models.WorkloadLocal, models.WorkloadCloud} {
		a, tools := jobAgent(workload, toolpolicy.JobScript, "build a script over nodeherder")
		a.fitSchemasToWindow(nil, tools)
		for _, whole := range []string{models.ToolFileRead, "propose_script_source", "mcp__nodeherder__query_device", "mcp_guide__nodeherder"} {
			if a.deferred[whole] {
				t.Errorf("%s: %s must travel whole", workload, whole)
			}
		}
		for _, stub := range []string{"network_scan", models.ToolNewsroomFollow, "mcp__other__thing", models.ToolMemoryUpdate} {
			if !a.deferred[stub] {
				t.Errorf("%s: %s is outside the job's set and must be a stub, deferred %v", workload, stub, a.deferred)
			}
		}
		// schedule_reminder carries a consent rule: here its description has no rule to keep (a test double), so it stays whole; with a real
		// description it is a stub that keeps the rule (tool_defer_manifest_test.go).
		if a.deferred["schedule_reminder"] {
			t.Errorf("%s: a consent-gated tool whose rule cannot be found must stay whole", workload)
		}
		if len(a.wireTools(tools)) != len(tools) {
			t.Errorf("%s: every tool stays on the wire", workload)
		}
	}
}

func TestJob_NoJobLeavesTheRequestAlone(t *testing.T) {
	a, tools := jobAgent(models.WorkloadLocal, "", "build a script")
	a.fitSchemasToWindow(nil, tools)
	if len(a.deferred) != 0 {
		t.Fatalf("no job, no stubs on a window that fits: %v", a.deferred)
	}
}

func TestJob_DoesNotApplyToAnAutomationOrTheXMLPath(t *testing.T) {
	for name, set := range map[string]func(*Agent){
		"automation": func(a *Agent) { a.config.Channel = ChannelAutomation },
		"xml":        func(a *Agent) { a.config.UseNativeTools = false },
	} {
		a, tools := jobAgent(models.WorkloadLocal, toolpolicy.JobScript, "x")
		set(a)
		a.fitSchemasToWindow(nil, tools)
		if len(a.deferred) != 0 {
			t.Errorf("%s: a job trims a chat that takes native tools only: %v", name, a.deferred)
		}
	}
}

// The measured deferral still runs after the job's, over what is left whole, so a window the job's tools still do not fit in stubs more (tier 1
// first). It must never take tier 0: stubbing propose_script_source or the named server's tools would remove the argument shape the run exists to
// fill in (2026-12-21 review; before the stub fix nothing built-in or dynamic could be stubbed, so no test saw it).
func TestJob_MeasuredDeferralLeavesTheJobsOwnToolsWhole(t *testing.T) {
	a, tools := jobAgent(models.WorkloadLocal, toolpolicy.JobScript, "build a script over nodeherder")
	a.config.ContextBudget = 3000
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 2000)}}
	a.fitSchemasToWindow(head, tools)
	if !a.deferred["network_scan"] {
		t.Fatalf("the window stubs what is outside the job: %v", a.deferred)
	}
	for _, whole := range []string{"propose_script_source", "mcp__nodeherder__query_device", "mcp_guide__nodeherder", models.ToolFileRead} {
		if a.deferred[whole] {
			t.Errorf("%s is tier 0 and must stay whole under window pressure: %v", whole, a.deferred)
		}
	}
}

func TestJob_LogsItsDecisionEvenWhenItStubsNothing(t *testing.T) {
	a, tools := jobAgent(models.WorkloadLocal, toolpolicy.JobScript, "x")
	a.deps.Logger = newCaptureLogger(1 << 14)
	a.fitSchemasToWindow(nil, tools[:2]) // only whole tools: nothing to stub
	if got := a.deps.Logger.(interface{ String() string }).String(); !strings.Contains(got, "decision job") {
		t.Fatalf("a job run must log its decision so the journal tells a job that stubbed nothing from one that never arrived, got %q", got)
	}
}
