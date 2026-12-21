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

// roomAgent is a local assistant on a 16,384-token window (budget 49,152 characters, output cap 4,096) whose client records every
// request and answers with a short reply.
func roomAgent(t *testing.T) (*Agent, *[]proxy.ChatRequest) {
	t.Helper()
	var sent []proxy.ChatRequest
	client := &MockClient{ChatFunc: func(_ context.Context, req proxy.ChatRequest) (*proxy.ChatResponse, error) {
		sent = append(sent, req)
		return &proxy.ChatResponse{Choices: []proxy.Choice{{FinishReason: "stop", Message: proxy.Message{Role: proxy.AssistantRole, Content: "done"}}}}, nil
	}}
	native := true
	tools := []proxy.Tool{fatTool(models.ToolFileRead, "path")}
	agent := NewAgent(client, &MockProvider{UseNative: &native, Tools: tools}, &MockEngine{}, AgentOptions{
		WorkloadClass: models.WorkloadLocal, ContextBudget: 49152, MaxResponseTokens: 4096, MaxSteps: 3, UseNativeTools: &native,
		Orchestrator: &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()},
	})
	return agent, &sent
}

func roomHistory(headChars int) []proxy.Message {
	return []proxy.Message{
		{Role: proxy.SystemRole, Content: strings.Repeat("s", headChars)},
		{Role: proxy.UserRole, Content: "hello"},
	}
}

// 2026-12-21: a chat whose system prompt and tools were 52k characters on a 16k window was sent anyway, and the model was cut by the
// window five turns later. A request that cannot leave the answer its minimum room is refused before it is sent.
func TestExecute_RefusesATurnThatCannotFitItsAnswer(t *testing.T) {
	agent, sent := roomAgent(t)
	_, _, err := agent.Execute(context.Background(), roomHistory(70000)) // ~17.5k tokens at the nominal 4 chars a token: over a 16,384 window
	if !errors.Is(err, models.ErrPromptTooLarge) {
		t.Fatalf("want ErrPromptTooLarge, got %v", err)
	}
	if len(*sent) != 0 {
		t.Fatalf("nothing may be sent when the answer cannot fit, sent %d", len(*sent))
	}
}

// When the room is under the output cap but enough for an answer, this turn's max_tokens and think budget are lowered to it, and the
// agent's own settings stay as they were for the next turn.
func TestExecute_LowersTheOutputCapToTheRoomLeft(t *testing.T) {
	agent, sent := roomAgent(t)
	capBefore, budgetBefore := agent.config.MaxTokens, agent.config.ReasoningBudget
	if _, _, err := agent.Execute(context.Background(), roomHistory(54000)); err != nil { // ~13.5k tokens: about 2.8k left of 16,384
		t.Fatalf("Execute: %v", err)
	}
	if len(*sent) == 0 {
		t.Fatal("no request sent")
	}
	req := (*sent)[0]
	if req.MaxTokens >= capBefore || req.MaxTokens < minTurnOutputTokens {
		t.Fatalf("max_tokens = %d, want between %d and %d", req.MaxTokens, minTurnOutputTokens, capBefore)
	}
	if req.ThinkingBudgetTokens <= 0 || req.ThinkingBudgetTokens >= budgetBefore {
		t.Fatalf("think budget = %d, want lowered below %d", req.ThinkingBudgetTokens, budgetBefore)
	}
	if agent.config.MaxTokens != capBefore || agent.config.ReasoningBudget != budgetBefore {
		t.Fatal("the lowered cap is for this request only: the agent's own settings must not change")
	}
}

func TestExecute_LeavesARequestThatFitsAlone(t *testing.T) {
	agent, sent := roomAgent(t)
	if _, _, err := agent.Execute(context.Background(), roomHistory(20000)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if got := (*sent)[0].MaxTokens; got != agent.config.MaxTokens {
		t.Fatalf("max_tokens = %d, want the configured %d", got, agent.config.MaxTokens)
	}
}

// A cloud budget is a cost allowance, not a window: no guard applies.
func TestExecute_CloudRunIsNotGuarded(t *testing.T) {
	agent, sent := roomAgent(t)
	agent.config.WorkloadClass = models.WorkloadCloud
	if _, _, err := agent.Execute(context.Background(), roomHistory(70000)); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(*sent) == 0 || (*sent)[0].MaxTokens != agent.config.MaxTokens {
		t.Fatal("a cloud request must go out unchanged")
	}
}

// The ratio the server taught is used once there is one: dense output (2.8 characters a token) leaves less room than the nominal 4.
func TestEstimatePromptTokens_UsesTheLearnedRatioElseTheNominal(t *testing.T) {
	agent, _ := roomAgent(t)
	if got := agent.estimatePromptTokens(4000); got != 1000 {
		t.Fatalf("unlearned: %d tokens, want 1000 (nominal 4.0)", got)
	}
	agent.deps.Orchestrator.Ratios.Observe(agent.config.ModelName, 2800, 1000)
	if got := agent.estimatePromptTokens(4000); got != 1429 {
		t.Fatalf("learned 2.8: %d tokens, want 1429", got)
	}
}

// The recorded turn: 1,365 tokens asked, 6,046 reasoning characters (about 1,400 tokens) is the server enforcing the budget, not ignoring it.
func TestReasoningBudgetExceeded_RecordedTurnIsNotAnOverrun(t *testing.T) {
	if ReasoningBudgetExceeded(6046, 1365) {
		t.Fatal("6,046 characters for a 1,365-token budget is within the budget")
	}
	if !ReasoningBudgetExceeded(20000, 1365) {
		t.Fatal("20,000 characters for a 1,365-token budget is an overrun")
	}
}
