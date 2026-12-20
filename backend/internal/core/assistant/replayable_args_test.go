package assistant

import (
	"context"
	"encoding/json"
	"llm-proxy/models"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
)

// A tool call cut off by the context/output cap carries arguments that are not JSON. llama.cpp re-parses every
// assistant tool call in the replayed history and answers HTTP 500 "Failed to parse tool call arguments", so one
// stored truncated call poisoned every later request of conversation conv_20261220172612.
func TestReplayableMessages_RepairsStoredTruncatedCall(t *testing.T) {
	history := []proxy.Message{
		{Role: proxy.UserRole, Content: "build it"},
		{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{
			{ID: "a", Function: proxy.FunctionCall{Name: "script_create", Arguments: `{"name":"leak","last`}},
			{ID: "b", Function: proxy.FunctionCall{Name: "ok", Arguments: `{"k":"v"}`}},
			{ID: "c", Function: proxy.FunctionCall{Name: "empty", Arguments: ``}},
		}},
	}
	got := replayableMessages(history)
	for _, tc := range got[1].ToolCalls {
		if !json.Valid([]byte(tc.Function.Arguments)) {
			t.Fatalf("call %s still not JSON: %q", tc.ID, tc.Function.Arguments)
		}
	}
	if got[1].ToolCalls[1].Function.Arguments != `{"k":"v"}` {
		t.Fatalf("valid arguments must be untouched")
	}
	if !strings.Contains(got[1].ToolCalls[0].Function.Arguments, "cut off") {
		t.Fatalf("placeholder should say the call was cut off")
	}
	if history[1].ToolCalls[0].Function.Arguments != `{"name":"leak","last` {
		t.Fatalf("the stored history must not be changed")
	}
	clean := []proxy.Message{{Role: proxy.UserRole, Content: "x"}}
	if &replayableMessages(clean)[0] != &clean[0] {
		t.Fatalf("a history needing no repair should be returned as it is")
	}
}

func TestSendChat_NeverSendsUnparseableToolArguments(t *testing.T) {
	var sent proxy.ChatRequest
	client := &MockClient{ChatFunc: func(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
		sent = req
		return &proxy.ChatResponse{}, nil
	}}
	agent := NewAgent(client, &MockProvider{}, &MockEngine{}, AgentOptions{})
	_, _ = agent.sendChat(context.Background(), proxy.ChatRequest{Messages: []proxy.Message{
		{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{ID: "a", Function: proxy.FunctionCall{Name: "t", Arguments: `{"x":"y`}}}},
	}})
	if len(sent.Messages) != 1 || !json.Valid([]byte(sent.Messages[0].ToolCalls[0].Function.Arguments)) {
		t.Fatalf("sent unparseable arguments: %+v", sent.Messages)
	}
}

func TestCutOffToolCall(t *testing.T) {
	call := func(args string) []proxy.ToolCall {
		return []proxy.ToolCall{{Function: proxy.FunctionCall{Name: "t", Arguments: args}}}
	}
	cases := []struct {
		name string
		turn proxy.Message
		want bool
	}{
		{"length with a cut call", proxy.Message{FinishReason: "length", ToolCalls: call(`{"a":"b`)}, true},
		{"length with a whole call", proxy.Message{FinishReason: "length", ToolCalls: call(`{"a":"b"}`)}, false},
		{"stop with bad JSON is a syntax error, not an overflow", proxy.Message{FinishReason: "tool_calls", ToolCalls: call(`{"a":"b`)}, false},
		{"length with no-argument call", proxy.Message{FinishReason: "length", ToolCalls: call(``)}, false},
	}
	for _, c := range cases {
		if got := cutOffToolCall(c.turn); got != c.want {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

// The turn that ran out of room inside a call is dropped: the tool does not run, and the next request carries no trace
// of the broken call.
func TestAgent_Execute_CutOffToolCallIsDroppedNotReplayed(t *testing.T) {
	var requests []proxy.ChatRequest
	client := &MockClient{ChatFunc: func(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
		requests = append(requests, req)
		if len(requests) == 1 {
			return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length", Message: proxy.Message{
				Role: proxy.AssistantRole,
				ToolCalls: []proxy.ToolCall{{ID: "c1", Type: "function", Function: proxy.FunctionCall{
					Name: "read_file", Arguments: `{"path":"/etc/last`,
				}}},
			}}}}, nil
		}
		return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "stop", Message: proxy.Message{
			Role: proxy.AssistantRole, Content: "Here is the answer, written in full after the retry.",
		}}}}, nil
	}}
	native := true
	provider := &MockProvider{UseNative: &native, Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "read_file", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}},
	}}}}
	engine := &MockEngine{Result: "should not execute"}
	agent := NewAgent(client, provider, engine, AgentOptions{MaxSteps: 5, UseNativeTools: &native})

	if _, _, err := agent.Execute(context.Background(), []proxy.Message{{Role: proxy.UserRole, Content: "read it"}}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if engine.Calls != 0 {
		t.Fatalf("a cut-off call must not run, calls=%d", engine.Calls)
	}
	if len(requests) < 2 {
		t.Fatalf("expected a retry request, got %d", len(requests))
	}
	for _, m := range requests[1].Messages {
		if len(m.ToolCalls) > 0 {
			t.Fatalf("the cut-off call was kept in the history: %+v", m.ToolCalls)
		}
	}
}

// A write cut off by the output cap that carries enough content is salvaged as the report, as before: it is not dropped.
func TestAgent_Execute_CutOffWriteWithContentIsStillSalvaged(t *testing.T) {
	reportBody := strings.Repeat("n", salvageMinContentLen) + "\n# Network Report\nfindings tail"
	client := &MockClient{ChatFunc: func(_ context.Context, _ proxy.ChatRequest) (*proxy.ChatResponse, error) {
		return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length", Message: proxy.Message{
			Role: proxy.AssistantRole, Content: "Compiling the report.",
			ToolCalls: []proxy.ToolCall{{ID: "w", Type: "function", Function: proxy.FunctionCall{Name: models.ToolFileWrite, Arguments: `{"content":"` + reportBody}}},
		}}}}, nil
	}}
	native := true
	provider := &MockProvider{UseNative: &native, Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: models.ToolFileWrite, Parameters: map[string]any{"type": "object", "required": []any{"path", "content"}, "properties": map[string]any{"path": map[string]any{"type": "string"}, "content": map[string]any{"type": "string"}}},
	}}}}
	agent := NewAgent(client, provider, &MockEngine{Result: "should not execute"}, AgentOptions{MaxSteps: 5, UseNativeTools: &native})
	reply, _, err := agent.Execute(context.Background(), []proxy.Message{{Role: proxy.UserRole, Content: "Write the report."}})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !strings.Contains(reply, "Network Report") || !strings.Contains(reply, "findings tail") {
		t.Fatalf("the cut-off write should be salvaged as the report, got %q", reply[:min(120, len(reply))])
	}
}

// A model that is cut off in a tool call again and again ends the run with a message that says why, not a loop to the step cap.
func TestAgent_Execute_RepeatedCutOffsEndTheRun(t *testing.T) {
	calls := 0
	client := &MockClient{ChatFunc: func(_ context.Context, _ proxy.ChatRequest) (*proxy.ChatResponse, error) {
		calls++
		return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "length", Message: proxy.Message{
			Role:      proxy.AssistantRole,
			ToolCalls: []proxy.ToolCall{{ID: "c", Type: "function", Function: proxy.FunctionCall{Name: "read_file", Arguments: `{"path":"/etc/la`}}},
		}}}}, nil
	}}
	native := true
	provider := &MockProvider{UseNative: &native, Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "read_file", Parameters: map[string]any{"type": "object", "properties": map[string]any{"path": map[string]any{"type": "string"}}},
	}}}}
	agent := NewAgent(client, provider, &MockEngine{}, AgentOptions{MaxSteps: 20, UseNativeTools: &native})
	_, _, err := agent.Execute(context.Background(), []proxy.Message{{Role: proxy.UserRole, Content: "read it"}})
	if err == nil || !strings.Contains(err.Error(), "cut off by the context window") {
		t.Fatalf("repeated cut-offs must end the run with a clear error, got %v", err)
	}
	if calls > sessionMaxSieveRetries+1 {
		t.Fatalf("the run looped %d times before stopping", calls)
	}
}
