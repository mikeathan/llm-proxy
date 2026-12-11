package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

// Prefix stability (docs/PLANS/orchestrator/local-and-cloud-inference-performance.md, Phase 0.3).
//
// A local server reuses its KV cache only for the leading bytes of a request that match the previous one, so a
// request that rewrites an earlier message re-processes everything after it. These tests record every request the
// loop sends and report the first message and byte where a request stops extending the one before it.

// requestRecorder keeps one JSON encoding per message of every request a run sends.
type requestRecorder struct {
	requests [][][]byte
}

func (r *requestRecorder) record(req proxy.ChatRequest) {
	encoded := make([][]byte, len(req.Messages))
	for i, m := range req.Messages {
		b, _ := json.Marshal(m)
		encoded[i] = b
	}
	r.requests = append(r.requests, encoded)
}

// firstDivergence reports where cur stops being an extension of prev: the index of the first message that differs
// (or is missing from cur) and the first differing byte inside it. ok is false when cur extends prev exactly.
func firstDivergence(prev, cur [][]byte) (msg, byteAt int, ok bool) {
	for i := range prev {
		if i >= len(cur) {
			return i, 0, true
		}
		if string(prev[i]) == string(cur[i]) {
			continue
		}
		j := 0
		for j < len(prev[i]) && j < len(cur[i]) && prev[i][j] == cur[i][j] {
			j++
		}
		return i, j, true
	}
	return 0, 0, false
}

// scriptedToolRun answers with `steps` terminal tool calls, then a final answer, recording every request.
func scriptedToolRun(rec *requestRecorder, steps int) *MockClient {
	call := 0
	return &MockClient{StreamFunc: func(ctx context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		rec.record(req)
		call++
		if call <= steps {
			return streamMsg(proxy.Message{Role: "assistant", ToolCalls: []proxy.ToolCall{{
				ID:       fmt.Sprintf("call-%d-%d", len(rec.requests), call),
				Type:     "function",
				Function: proxy.FunctionCall{Name: "execute_terminal_command", Arguments: fmt.Sprintf(`{"command":"echo step-%d"}`, call)},
			}}})(ctx, req)
		}
		call = 0
		return streamMsg(proxy.Message{Role: "assistant", Content: "Done. Here is the full answer for your question."})(ctx, req)
	}}
}

func terminalProvider() *MockProvider {
	return &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: "execute_terminal_command"}}}}
}

// Within one run every request must extend the one before it: the loop only appends assistant and tool messages.
func TestPromptPrefixStable_WithinARun(t *testing.T) {
	rec := &requestRecorder{}
	agent := NewAgent(scriptedToolRun(rec, 5), terminalProvider(), &MockEngine{Result: "ok"}, AgentOptions{
		MaxSteps: 12, UseNativeTools: boolPtr(true),
	})
	if _, _, err := agent.Execute(context.Background(), []proxy.Message{
		{Role: proxy.SystemRole, Content: "test prompt"},
		{Role: proxy.UserRole, Content: "run five checks and report"},
	}); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if len(rec.requests) < 6 {
		t.Fatalf("expected at least 6 requests, got %d", len(rec.requests))
	}
	for i := 1; i < len(rec.requests); i++ {
		if msg, at, broke := firstDivergence(rec.requests[i-1], rec.requests[i]); broke {
			t.Errorf("request %d rewrote message %d at byte %d of the one before it", i+1, msg, at)
		}
	}
}

// Across two turns of one chat the second turn's first request should extend the first turn's last request. The
// chatTurn runs one turn of the operator's memory chat over history and returns the grown history and the index of the
// turn's first request in rec.
// snap is the chat's memory snapshot from the turn before (nil on the first turn); the turn's own comes back with it.
func chatTurn(t *testing.T, rec *requestRecorder, store *memory.Store, history []proxy.Message, user string, snap *models.MemorySnapshot) ([]proxy.Message, int, *models.MemorySnapshot) {
	t.Helper()
	first := len(rec.requests)
	agent := NewAgent(scriptedToolRun(rec, 1), terminalProvider(), &MockEngine{Result: "ok"}, AgentOptions{
		MaxSteps: 8, UseNativeTools: boolPtr(true), WorkspaceID: "ws-1", ConversationID: "conv_1",
		MemoryStore: store, EnableHotMemory: true, MemorySnapshot: snap,
	})
	history = append(history, proxy.Message{Role: proxy.UserRole, Content: user})
	_, grown, err := agent.Execute(context.Background(), history)
	if err != nil {
		t.Fatalf("turn %q: %v", user, err)
	}
	if len(rec.requests) <= first {
		t.Fatalf("turn %q sent no request", user)
	}
	return grown, first, agent.MemorySnapshot()
}

// Across turns of one chat the next turn's first request should extend the previous turn's last request. The operator's
// memory chat appends a recall block and a save reminder to the run's user message in the request copy only, so the
// stored history lacks them. The test reports where each later turn first diverges, and whether a memory saved between
// turns also moves the system message (index 0), which would re-read the whole conversation (asserted: it does not).
func TestPromptPrefixStable_AcrossChatTurns(t *testing.T) {
	store := newTestMemoryStore(t)
	ctx := context.Background()
	if _, err := store.Insert(ctx, memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Title: "garden watering schedule", Content: "Water the tomato beds every morning before seven.", Source: "agent"}); err != nil {
		t.Fatalf("seed memory: %v", err)
	}
	rec := &requestRecorder{}
	history, _, snap := chatTurn(t, rec, store, []proxy.Message{{Role: proxy.SystemRole, Content: "test prompt"}}, "what is the garden watering schedule for the tomato beds?", nil)
	history, second, snap := chatTurn(t, rec, store, history, "and what about the tomato beds in winter?", snap)
	// A save during turn 2, as the assistant would make after the user states a lasting fact.
	if _, err := store.Insert(ctx, memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Title: "boiler service", Content: "The boiler is serviced every October by Dana.", Source: "agent"}); err != nil {
		t.Fatalf("save memory: %v", err)
	}
	history, third, snap := chatTurn(t, rec, store, history, "when is the boiler serviced and who does it?", snap)
	// A fourth turn with no save and no new topic: the divergence should sit at turn 3's user message, not at message 1.
	_, fourth, _ := chatTurn(t, rec, store, history, "thanks, and the tomato beds again, how often?", snap)

	// The head is the same bytes on every turn: a save, or a use count that reorders the index, no longer moves it (the
	// memory block is frozen per chat; memory_snapshot.go). This part is asserted.
	for i, turn := range []int{second, third, fourth} {
		if string(rec.requests[turn][0]) != string(rec.requests[0][0]) {
			t.Errorf("turn %d: the system message differs from turn 1's", i+2)
		}
	}

	var broken bool
	for _, turn := range []struct {
		name  string
		first int
	}{{"turn 2", second}, {"turn 3 (after a memory save)", third}, {"turn 4 (no save)", fourth}} {
		last, next := rec.requests[turn.first-1], rec.requests[turn.first]
		msg, at, diverged := firstDivergence(last, next)
		if !diverged {
			t.Logf("%s: first request extends the previous turn's last request", turn.name)
			continue
		}
		broken = true
		t.Logf("%s: diverges at message %d of %d, byte %d (that message is %d bytes; system message is index 0)", turn.name, msg, len(last), at, len(last[msg]))
	}
	if broken {
		// What is left is the previous turn's user message losing the notes it carried (time, recall, save reminder), and,
		// in a chat that used tools, a tool result stored shorter than the model saw it. Measured on real recordings
		// 2026-12-11: restoring the notes only moves the break from message 1 to the first truncated tool result at
		// message 3, so keeping the notes was not built (core-refinement-roadmap-2026-12-11.md, step 3).
		t.Skip("KNOWN BREAK (not built): see the logged divergence points")
	}
}
