package assistant

import (
	"context"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
)

func indexFact(id int64, text string) memory.MemoryEntry {
	return memory.MemoryEntry{ID: id, WorkspaceID: "ws-1", Content: text}
}

func creditedIDs(got []memory.MemoryEntry) map[int64]bool {
	out := map[int64]bool{}
	for _, e := range got {
		out[e.ID] = true
	}
	return out
}

// A fact answered from its index line was never counted as used, so the stale sweep proposed it. The answer carrying a word
// that only that line has (and the question did not) is the evidence that the model read the line.
func TestAnsweredIndexFacts_CreditsAFactWhoseDistinctiveWordIsInTheAnswer(t *testing.T) {
	index := []memory.MemoryEntry{
		indexFact(1, "The VPN gateway is called harbor."),
		indexFact(2, "The mobile app is built with Ionic."),
		indexFact(3, "Log retention is 30 days."),
	}
	got := creditedIDs(answeredIndexFacts(index, "What is the gateway's name?", "The gateway is called harbor."))
	if !got[1] || len(got) != 1 {
		t.Fatalf("want only fact 1 credited, got %v", got)
	}
}

func TestAnsweredIndexFacts_DoesNotCreditWhatTheQuestionAlreadySaid(t *testing.T) {
	index := []memory.MemoryEntry{indexFact(1, "The VPN gateway is called harbor.")}
	if got := answeredIndexFacts(index, "Tell me about the VPN gateway", "The gateway needs a VPN client."); len(got) != 0 {
		t.Fatalf("an answer that only repeats the question's words proves nothing: %v", got)
	}
}

func TestAnsweredIndexFacts_IgnoresWordsSharedByTwoLines(t *testing.T) {
	index := []memory.MemoryEntry{
		indexFact(1, "Releases are cut on the first Tuesday."),
		indexFact(2, "Reviews happen on the second Tuesday."),
	}
	if got := answeredIndexFacts(index, "when do things happen?", "On a Tuesday."); len(got) != 0 {
		t.Fatalf("a word in two lines cannot say which fact was read: %v", got)
	}
}

func TestAnsweredIndexFacts_NumbersCountAndShortWordsDoNot(t *testing.T) {
	index := []memory.MemoryEntry{indexFact(1, "Log retention is 30 days."), indexFact(2, "We use Go and Vue.")}
	got := creditedIDs(answeredIndexFacts(index, "how long are logs kept?", "30 days. And we use go."))
	if !got[1] || got[2] {
		t.Fatalf("the two-digit number credits fact 1; the three-letter word must not credit fact 2: %v", got)
	}
}

func TestAnsweredIndexFacts_NothingToMatchGivesNothing(t *testing.T) {
	if got := answeredIndexFacts(nil, "q", "a"); len(got) != 0 {
		t.Fatal("no index, no credit")
	}
	if got := answeredIndexFacts([]memory.MemoryEntry{indexFact(1, "The VPN gateway is called harbor.")}, "q", ""); len(got) != 0 {
		t.Fatal("an empty answer credits nothing")
	}
}

// The credit reaches the store's usage counters, so the sweep and the index order see it.
func TestCreditIndexAnswer_RecordsUseForTheFactsTheAnswerRead(t *testing.T) {
	store := newTestMemoryStore(t)
	ctx := context.Background()
	if _, err := store.Insert(ctx, memory.NewEntry{WorkspaceID: "ws-1", MemoryType: memory.LongTerm, Content: "The VPN gateway is called harbor.", Source: "agent"}); err != nil {
		t.Fatal(err)
	}
	agent := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, AgentOptions{MaxSteps: 5, WorkspaceID: "ws-1", MemoryStore: store, EnableHotMemory: true})
	history := []proxy.Message{{Role: proxy.SystemRole, Content: "sys"}, {Role: proxy.UserRole, Content: "what is the gateway's name?"}}
	agent.runS = newRunSession(agent, ctx, history)
	agent.snapshotHotMemory(ctx)
	agent.runS.prompt.recallAnchor = "what is the gateway's name?"
	agent.creditIndexAnswer("It is called harbor.")
	if err := store.FlushUsage(ctx); err != nil {
		t.Fatal(err)
	}
	stale, _ := store.ListUnused(ctx, "ws-1", 10, 0)
	if len(stale) != 0 {
		t.Fatalf("the fact was answered from the index, so it is used: %+v", stale)
	}
}
