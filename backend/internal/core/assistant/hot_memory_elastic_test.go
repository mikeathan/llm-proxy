package assistant

import (
	"context"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// The run's memory cap is decided from the head system message and the tools alone, once per run (ADR-0126).
func TestSnapshotHotMemory_CapIsElasticOnASmallLocalWindowAndIgnoresTheConversation(t *testing.T) {
	const budget = 21848 // what an 8192-token window derives
	ctx := context.Background()
	newAgent := func(system string) (*Agent, []proxy.Message) {
		agent := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, AgentOptions{
			MaxSteps: 5, WorkspaceID: "ws-1", MemoryStore: newTestMemoryStore(t), EnableHotMemory: true,
			WorkloadClass: models.WorkloadLocal, ContextBudget: budget,
		})
		return agent, []proxy.Message{{Role: proxy.SystemRole, Content: system}, {Role: proxy.UserRole, Content: "Hello"}}
	}
	capOf := func(agent *Agent, history []proxy.Message) int {
		agent.runS = newRunSession(agent, ctx, history)
		agent.snapshotHotMemory(ctx)
		return agent.runS.prompt.memoryCap
	}
	plain := hotMemoryCharBudget(budget, models.WorkloadLocal)

	small, history := newAgent("short head")
	if got := capOf(small, history); got != plain {
		t.Errorf("a head that leaves room must keep the cap %d, got %d", plain, got)
	}

	crowded, history := newAgent(strings.Repeat("s", 15000))
	got := capOf(crowded, history)
	if got >= plain || got < hotMemoryMinChars {
		t.Errorf("a crowded head must squeeze memory to between the floor %d and the cap %d, got %d", hotMemoryMinChars, plain, got)
	}
	long := append(append([]proxy.Message{}, history...), proxy.Message{Role: proxy.AssistantRole, Content: strings.Repeat("a", 9000)}, proxy.Message{Role: proxy.UserRole, Content: "and again"})
	if again := capOf(crowded, long); again != got {
		t.Errorf("the cap is decided by the head and the tools, not the conversation: %d with a long chat, %d without", again, got)
	}
}
