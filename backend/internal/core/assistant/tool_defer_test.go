package assistant

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

func fatTool(name string, props ...string) proxy.Tool {
	p := map[string]any{}
	for _, k := range props {
		p[k] = map[string]any{"type": "string", "description": strings.Repeat("d", 300)}
	}
	return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{
		Name:        name,
		Description: "Does the thing. " + strings.Repeat("More detail. ", 40),
		Parameters:  map[string]any{"type": "object", "properties": p, "required": []any{props[0]}},
	}}
}

func TestStubTool_KeepsNamesAndRequiredDropsTheRest(t *testing.T) {
	full := fatTool("mcp__nodeherder__query_device", "device_id", "fields")
	stub := stubTool(full)

	if stub.Function.Name != full.Function.Name {
		t.Fatalf("name changed: %q", stub.Function.Name)
	}
	if len(stub.Function.Description) >= len(full.Function.Description) || !strings.HasPrefix(stub.Function.Description, "Does the thing.") {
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
	if _, ok := full.Function.Parameters.(map[string]any)["properties"].(map[string]any)["device_id"].(map[string]any)["description"]; !ok {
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
	if err := validateToolArgs(proxy.ToolCall{Function: proxy.FunctionCall{Name: "mcp__a__one", Arguments: `{}`}}, []proxy.Tool{full}); err == nil {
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
	if _, ok := tools[1].Function.Parameters.(map[string]any)["properties"].(map[string]any)["x"].(map[string]any)["description"]; !ok {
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
		props := tool.Function.Parameters.(map[string]any)["properties"].(map[string]any)
		if len(props) != 2 || len(props["needed"].(map[string]any)) != 1 {
			t.Fatalf("the wire tool should be a names-only stub, got %v", props)
		}
		return
	}
	t.Fatal("the deferred tool is missing from the request: every tool must stay on the wire")
}

func TestStubProperty_KeepsTheTypeAndNothingElse(t *testing.T) {
	cases := map[string]any{"object": map[string]any{"type": "object", "properties": map[string]any{"a": 1}, "description": "x"}, "array": map[string]any{"type": "array", "items": map[string]any{"type": "string"}}}
	for typ, in := range cases {
		got := stubProperty(in)
		if len(got) != 1 || got["type"] != typ {
			t.Errorf("%s: got %v", typ, got)
		}
	}
	if got := stubProperty(map[string]any{"description": "untyped"}); len(got) != 0 {
		t.Errorf("an untyped property stays an empty schema, got %v", got)
	}
}

func TestStubProperty_KeepsEnumAndReadsListAndAnyOfTypes(t *testing.T) {
	enum := stubProperty(map[string]any{"type": "string", "enum": []any{"user", "workspace"}, "description": "x"})
	if got, _ := enum["enum"].([]any); len(got) != 2 || enum["type"] != "string" {
		t.Fatalf("enum and type must stay, got %v", enum)
	}
	if got := stubProperty(map[string]any{"type": []any{"null", "integer"}}); got["type"] != "integer" {
		t.Fatalf("a type list reads as its first non-null member, got %v", got)
	}
	if got := stubProperty(map[string]any{"anyOf": []any{map[string]any{"type": "null"}, map[string]any{"type": "object"}}}); got["type"] != "object" {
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
	headChars := limit - toolSchemaChars(tools) - hotMemoryMinChars - int(float64(limit)*hotMemoryConversationShare) + over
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
