package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// D3 of docs/PLANS/cross-cutting/job-run-tool-room-fit.md: a chat on a window that may stub schemas, whose model has been measured, is refused with
// the plain reason when the sieve could not keep the newest tool result readable, instead of sending the model fragments of every answer it asked for.
func blindAgent(t *testing.T, measured bool) (*Agent, *MockClient) {
	t.Helper()
	client := &MockClient{StreamFunc: func(context.Context, proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		return answerStream("ok"), nil
	}}
	// Tools that alone take 44k of the 45k the request may carry, so the conversation is left about 1k: the case a stub pass that is still over leaves.
	a := overflowAgent(client, []proxy.Tool{fatTool(models.ToolFileRead, "path"), sizedTool("mcp__big__tool", 44000, "a", "b")})
	a.deps.Orchestrator = &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
	if measured {
		a.deps.Orchestrator.Ratios.Observe(a.config.ModelName, 36700, 10000)
	}
	return a, client
}

// blindHistory is a conversation whose newest tool result is bigger than what the tools leave of the request limit.
func blindHistory() []proxy.Message {
	return []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", 4000)},
		{Role: proxy.UserRole, Content: "build me a script"},
		{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{ID: "1", Type: "function", Function: proxy.FunctionCall{Name: "read_file", Arguments: "{}"}}}},
		{Role: proxy.ToolRole, ToolCallID: "1", Content: strings.Repeat("r", 60000)},
	}
}

func TestExecuteTurn_RefusesWhenTheNewestResultCannotBeKeptReadable(t *testing.T) {
	a, client := blindAgent(t, true)
	a.config.UseNativeTools = true
	history := blindHistory()
	_, _, _, err := a.executeTurn(t.Context(), &history)
	if !errors.Is(err, models.ErrPromptTooLarge) {
		t.Fatalf("a measured chat that cannot keep its newest result readable is refused, got %v", err)
	}
	if !strings.Contains(err.Error(), "fresh chat") {
		t.Errorf("the refusal says what to do: %v", err)
	}
	if client.Calls != 0 {
		t.Errorf("a refused turn is never sent: %d calls", client.Calls)
	}
}

func TestExecuteTurn_DoesNotRefuseWhatItCannotBeSureOf(t *testing.T) {
	for name, set := range map[string]func(*Agent){
		"a model never measured":  func(a *Agent) { a.deps.Orchestrator.Ratios = orchestrator.NewTokenRatios() },
		"an automation":           func(a *Agent) { a.config.Channel = ChannelAutomation },
		"a cloud model":           func(a *Agent) { a.config.WorkloadClass = models.WorkloadCloud },
		"a chat that stays on 8k": func(a *Agent) { a.smallWindow = true },
	} {
		a, _ := blindAgent(t, true)
		set(a)
		history := blindHistory()
		_, _, _, err := a.executeTurn(t.Context(), &history)
		if errors.Is(err, models.ErrPromptTooLarge) && strings.Contains(err.Error(), "fresh chat") {
			t.Errorf("%s must not be refused by the blind-turn guard: %v", name, err)
		}
	}
}
