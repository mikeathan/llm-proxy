package assistant

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
)

// Execute returns the caller's history followed by what the run produced, whatever the sieves did to the run's working copy:
// the chat service saves updated[len(input):], so a sieve that compacted the working copy used to make that slice drop the
// whole turn (vertex 2026-12-04 and 05: seven "updatedHistory shorter than llmHistory", each leaving a question with no answer
// in the saved conversation) or, when the compacted copy was still longer, save the wrong messages with no warning.
func TestExecute_ReturnsInputThenTheRunsOwnMessages_AfterTheSieveCompacted(t *testing.T) {
	const turns = 7
	result := strings.Repeat("r", 3000)
	sawSieve := false
	call := 0
	client := &MockClient{ChatFunc: func(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
		for _, m := range req.Messages {
			if strings.Contains(m.Content, prompts.SieveSystemNote) {
				sawSieve = true
			}
		}
		call++
		if call > turns {
			return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: proxy.Message{Role: proxy.AssistantRole, Content: "# Summary\nAll seven reads are done and the results are in."}}}}, nil
		}
		return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: proxy.Message{
			Role: proxy.AssistantRole,
			ToolCalls: []proxy.ToolCall{{ID: fmt.Sprintf("call_%d", call), Type: "function",
				Function: proxy.FunctionCall{Name: "probe", Arguments: fmt.Sprintf(`{"n":%d}`, call)}}},
		}}}}, nil
	}}
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "probe", Description: "probe", Parameters: map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}},
	}}}}
	agent := NewAgent(client, provider, &MockEngine{Result: result}, AgentOptions{MaxSteps: 20, ContextBudget: 9000})

	input := []proxy.Message{
		{Role: proxy.SystemRole, Content: "System: You are an assistant."},
		{Role: proxy.UserRole, Content: "an earlier question"},
		{Role: proxy.AssistantRole, Content: "an earlier answer"},
		{Role: proxy.UserRole, Content: "Read the probe seven times and summarise."},
	}
	want := append([]proxy.Message{}, input...)

	_, updated, err := agent.Execute(context.Background(), input)
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if !sawSieve {
		t.Fatal("the run never sieved: the test no longer reaches the case it guards")
	}
	if len(updated) <= len(want) || !reflect.DeepEqual(updated[:len(want)], want) {
		t.Fatalf("the returned history must start with the caller's history unchanged; got %d messages", len(updated))
	}
	produced := updated[len(want):]
	var calls, results int
	for i, m := range produced {
		switch {
		case m.Role == proxy.ToolRole:
			results++
			if len(m.Content) < len(result) || strings.Contains(m.Content, sieveTruncationMarker) {
				t.Errorf("produced[%d]: a tool result of this run was saved cut (%d chars, the result is %d)", i, len(m.Content), len(result))
			}
		case m.Role == proxy.AssistantRole && len(m.ToolCalls) > 0:
			calls++
		}
		if strings.Contains(m.Content, prompts.SieveSystemNote) || strings.HasPrefix(m.Content, prompts.SieveLedgerHeader) ||
			strings.HasPrefix(m.Content, prompts.ContextSieveWarningPrefix) {
			t.Errorf("produced[%d]: a sieve note, ledger or warning was saved with the conversation", i)
		}
	}
	if calls != turns || results != turns {
		t.Errorf("saved %d tool-call turns and %d results, want %d of each", calls, results, turns)
	}
	if last := produced[len(produced)-1]; last.Role != proxy.AssistantRole || !strings.Contains(last.Content, "All seven reads") {
		t.Errorf("the last saved message must be the final answer, got %s %q", last.Role, last.Content)
	}
}

// A run that fails after the sieve compacted its working copy still hands back the caller's messages unchanged, then what it
// produced before it failed: the chat service saves that tail so the person sees how far the run got.
func TestExecute_OnError_ReturnsInputThenWhatTheRunProduced(t *testing.T) {
	result := strings.Repeat("r", 3000)
	call := 0
	client := &MockClient{ChatFunc: func(_ context.Context, _ proxy.ChatRequest) (*proxy.ChatResponse, error) {
		call++
		if call > 5 {
			return nil, fmt.Errorf("model server went away")
		}
		return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: proxy.Message{
			Role: proxy.AssistantRole,
			ToolCalls: []proxy.ToolCall{{ID: fmt.Sprintf("call_%d", call), Type: "function",
				Function: proxy.FunctionCall{Name: "probe", Arguments: fmt.Sprintf(`{"n":%d}`, call)}}},
		}}}}, nil
	}}
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "probe", Description: "probe", Parameters: map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}},
	}}}}
	agent := NewAgent(client, provider, &MockEngine{Result: result}, AgentOptions{MaxSteps: 20, ContextBudget: 9000})
	input := []proxy.Message{
		{Role: proxy.SystemRole, Content: "System: You are an assistant."},
		{Role: proxy.UserRole, Content: "Read the probe and summarise."},
	}
	want := append([]proxy.Message{}, input...)

	_, updated, err := agent.Execute(context.Background(), input)
	if err == nil {
		t.Fatal("expected the run to fail")
	}
	if len(updated) <= len(want) || !reflect.DeepEqual(updated[:len(want)], want) {
		t.Fatalf("the returned history must start with the caller's history unchanged; got %d messages", len(updated))
	}
	for i, m := range updated[len(want):] {
		if strings.Contains(m.Content, prompts.SieveSystemNote) || strings.HasPrefix(m.Content, prompts.SieveLedgerHeader) {
			t.Errorf("produced[%d]: a sieve note or ledger was saved with the conversation", i)
		}
	}
}

// A turn the person cancels after the sieve fired is saved the same way: the caller's messages unchanged, then what the run
// produced before the cancel, with none of the sieve's own messages (one of the seven vertex warnings was the cancel variant).
func TestExecute_OnCancel_ReturnsInputThenWhatTheRunProduced(t *testing.T) {
	result := strings.Repeat("r", 3000)
	ctx, cancel := context.WithCancel(context.Background())
	call := 0
	client := &MockClient{ChatFunc: func(c context.Context, _ proxy.ChatRequest) (*proxy.ChatResponse, error) {
		call++
		if call > 5 {
			cancel()
			return nil, c.Err()
		}
		return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: proxy.Message{
			Role: proxy.AssistantRole,
			ToolCalls: []proxy.ToolCall{{ID: fmt.Sprintf("call_%d", call), Type: "function",
				Function: proxy.FunctionCall{Name: "probe", Arguments: fmt.Sprintf(`{"n":%d}`, call)}}},
		}}}}, nil
	}}
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{
		Name: "probe", Description: "probe", Parameters: map[string]any{"type": "object", "properties": map[string]any{"n": map[string]any{"type": "integer"}}},
	}}}}
	agent := NewAgent(client, provider, &MockEngine{Result: result}, AgentOptions{MaxSteps: 20, ContextBudget: 9000})
	input := []proxy.Message{
		{Role: proxy.SystemRole, Content: "System: You are an assistant."},
		{Role: proxy.UserRole, Content: "Read the probe and summarise."},
	}
	want := append([]proxy.Message{}, input...)

	_, updated, _ := agent.Execute(ctx, input)
	if len(updated) <= len(want) || !reflect.DeepEqual(updated[:len(want)], want) {
		t.Fatalf("the returned history must start with the caller's history unchanged; got %d messages", len(updated))
	}
	var results int
	for i, m := range updated[len(want):] {
		if m.Role == proxy.ToolRole {
			results++
			if len(m.Content) < len(result) || strings.Contains(m.Content, sieveTruncationMarker) {
				t.Errorf("produced[%d]: a result of this run was saved cut", i)
			}
		}
		if strings.Contains(m.Content, prompts.SieveSystemNote) || strings.HasPrefix(m.Content, prompts.SieveLedgerHeader) {
			t.Errorf("produced[%d]: a sieve note or ledger was saved with the conversation", i)
		}
	}
	if results < 4 {
		t.Errorf("only %d results saved; the run made 5 tool turns before the cancel", results)
	}
}
