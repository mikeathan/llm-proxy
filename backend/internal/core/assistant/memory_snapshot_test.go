package assistant

import (
	"context"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

// chatRun is one run of an operator chat whose model answers at once: the first request it saw, and the snapshot the agent
// used (a new one, or the one it was given).
func chatRun(t *testing.T, store *memory.Store, snap *models.MemorySnapshot, message string) ([]proxy.Message, *models.MemorySnapshot) {
	t.Helper()
	var first []proxy.Message
	client := &MockClient{StreamFunc: func(ctx context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
		if first == nil {
			first = append([]proxy.Message(nil), req.Messages...)
		}
		ch := make(chan *proxy.ChatResponse, 1)
		ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: "# Done\nAll set."}}}}
		close(ch)
		return ch, nil
	}}
	opts := operatorChat()
	opts.MemoryStore, opts.EnableHotMemory, opts.MaxSteps, opts.MemorySnapshot = store, true, 4, snap
	agent := NewAgent(client, &MockProvider{}, &MockEngine{Result: "ok"}, opts)
	history := []proxy.Message{{Role: proxy.SystemRole, Content: "test prompt"}, {Role: proxy.UserRole, Content: message}}
	if _, _, err := agent.Execute(context.Background(), history); err != nil {
		t.Fatalf("Execute: %v", err)
	}
	return first, agent.MemorySnapshot()
}

func saveHot(t *testing.T, store *memory.Store, title, content string) int64 {
	t.Helper()
	id, err := store.Insert(context.Background(), memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Title: title, Content: content, Tags: []string{memory.HotTag}, Source: "agent"})
	if err != nil {
		t.Fatalf("seed memory: %v", err)
	}
	return id
}

// A fact saved between two turns of one chat must not change the head of the next request: the head carries the memory block,
// a model server reads again everything after the first byte that differs, and ADR-0120 froze the block per run, not per chat.
// The model hears of the save at the end of the user's message instead, where the recall block already rides.
func TestMemorySnapshot_ASaveBetweenTurnsLeavesTheHeadAlone(t *testing.T) {
	store := newTestMemoryStore(t)
	saveHot(t, store, "build", "run go build ./... to verify")

	first, snap := chatRun(t, store, nil, "how should I build?")
	if snap == nil || !strings.Contains(snap.Block, "go build") {
		t.Fatalf("the first run must hand back the block it showed, got %+v", snap)
	}

	saveHot(t, store, "colour", "the owner likes teal")
	second, again := chatRun(t, store, snap, "and what about the next step?")

	if first[0].Content != second[0].Content {
		t.Fatalf("the head changed after a save:\nfirst:  %q\nsecond: %q", first[0].Content, second[0].Content)
	}
	if strings.Contains(second[0].Content, "teal") {
		t.Error("the new fact must not enter the head")
	}
	tail := second[len(second)-1].Content
	if !strings.Contains(tail, "teal") || !strings.Contains(tail, "since this chat began") {
		t.Errorf("the user's message must say what was saved since, got %q", tail)
	}
	if again == nil || again.Block != snap.Block {
		t.Error("a later run must keep handing back the same snapshot")
	}
}

// Nothing changed since the snapshot, so the model is told nothing: no note, and the same bytes as the first run.
func TestMemorySnapshot_NothingChangedAddsNoNote(t *testing.T) {
	store := newTestMemoryStore(t)
	saveHot(t, store, "build", "run go build ./... to verify")
	_, snap := chatRun(t, store, nil, "how should I build?")
	second, _ := chatRun(t, store, snap, "and next?")
	if tail := second[len(second)-1].Content; strings.Contains(tail, "since this chat began") {
		t.Errorf("no change, yet the message carries a note: %q", tail)
	}
}

// An edit or a delete reaches the model too: otherwise the frozen block keeps asserting a fact the owner corrected or removed.
func TestMemorySnapshot_AnEditAndARemovalAreToldToTheModel(t *testing.T) {
	store, db := newTestMemoryStoreAndDB(t)
	ctx := context.Background()
	edit := saveHot(t, store, "build", "run go build ./... to verify")
	gone := saveHot(t, store, "old habit", "uses tabs")
	// Stamps have one-second resolution: the edit must land in a later second than the facts it edits.
	if _, err := db.Exec(`UPDATE memories SET updated_at = datetime('now', '-1 hour'), created_at = datetime('now', '-1 hour')`); err != nil {
		t.Fatalf("backdate: %v", err)
	}
	_, snap := chatRun(t, store, nil, "how should I build?")

	if err := store.Update(ctx, "ws-1", edit, memory.Edit{Content: "run make instead of go build", Title: "build"}); err != nil {
		t.Fatalf("update: %v", err)
	}
	if err := store.Delete(ctx, "ws-1", gone); err != nil {
		t.Fatalf("delete: %v", err)
	}
	second, _ := chatRun(t, store, snap, "go on")
	tail := second[len(second)-1].Content
	if !strings.Contains(tail, "make instead") || !strings.Contains(tail, "old habit") {
		t.Errorf("the note must carry the edited fact and name the removed one, got %q", tail)
	}
}

// A chat that sees many changes starts over from a fresh snapshot (one read of the prompt) rather than carrying a long note.
func TestMemorySnapshot_ManyChangesTakeAFreshSnapshot(t *testing.T) {
	store := newTestMemoryStore(t)
	saveHot(t, store, "build", "run go build ./... to verify")
	_, snap := chatRun(t, store, nil, "how should I build?")
	for i := 0; i < 12; i++ {
		saveHot(t, store, "fact "+string(rune('a'+i)), "a thing worth knowing number "+string(rune('a'+i)))
	}
	second, fresh := chatRun(t, store, snap, "go on")
	if !strings.Contains(second[0].Content, "fact a") || fresh == nil || fresh.Block == snap.Block {
		t.Error("past the cap the run must take a fresh snapshot, which shows the new facts in the head")
	}
	if strings.Contains(second[len(second)-1].Content, "since this chat began") {
		t.Error("a fresh snapshot needs no note")
	}
}
