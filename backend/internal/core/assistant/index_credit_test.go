package assistant

import (
	"context"
	"strings"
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

// Live case 2026-12-06 (vertex): one incidental word ("sensor", "minutes") shared with a long line credited facts the answer
// never drew on. A line needs two distinctive words of its own in the answer (or all of them when it has fewer than two).
func TestAnsweredIndexFacts_OneIncidentalWordIsNotEnough(t *testing.T) {
	index := []memory.MemoryEntry{
		indexFact(1, "Attic sensor quirk: the smoke alarm resolves to the hallway device instead."),
		indexFact(2, "Garden panel refreshes every fifteen minutes."),
	}
	if got := answeredIndexFacts(index, "where is my garden temperature?", "The sensor reports every few minutes."); len(got) != 0 {
		t.Fatalf("one shared common word proves nothing: %v", got)
	}
}

func TestAnsweredIndexFacts_ALineWithOneDistinctiveWordNeedsOnlyThat(t *testing.T) {
	index := []memory.MemoryEntry{indexFact(1, "Ask for Zephyr."), indexFact(2, "Log retention is 30 days.")}
	got := creditedIDs(answeredIndexFacts(index, "who do I ask?", "Ask for zephyr."))
	if !got[1] || got[2] {
		t.Fatalf("a one-word line is credited by its one word: %v", got)
	}
}

// The model sees a clipped line (clipIndexLine), so a word past the clip cannot be evidence that it read the line.
func TestAnsweredIndexFacts_WordsPastTheClipDoNotCount(t *testing.T) {
	long := "Deploy notes " + strings.Repeat("alpha ", 40) + "kestrel gateway"
	index := []memory.MemoryEntry{indexFact(1, long)}
	if got := answeredIndexFacts(index, "q", "The kestrel gateway is up."); len(got) != 0 {
		t.Fatalf("words the index line was clipped before are not seen: %v", got)
	}
}

// A word that came back in a tool result or the recalled block may have come from there, not from the index line.
func TestAnsweredIndexFacts_WordsFromToolResultsAndRecallAreExcluded(t *testing.T) {
	index := []memory.MemoryEntry{indexFact(1, "The VPN gateway is called harbor.")}
	seen := evidenceText("what is the gateway's name?", "", "", []proxy.Message{{Role: proxy.ToolRole, Content: "name: harbor, status called"}})
	if got := answeredIndexFacts(index, seen, "It is called harbor."); len(got) != 0 {
		t.Fatalf("the tool result already held those words: %v", got)
	}
	seen = evidenceText("what is the gateway's name?", "<recalled_memory>- The VPN gateway is called harbor.</recalled_memory>", "", nil)
	if got := answeredIndexFacts(index, seen, "It is called harbor."); len(got) != 0 {
		t.Fatalf("the recall block already counted the fact: %v", got)
	}
}

// The live case of 2026-12-06 (vertex, wording kept, addresses left out): the answer to "Where do I see my garden temperature?"
// credited an unrelated alarm-quirk line and a source line on one common word each, and credited the two facts recall had
// already counted.
func TestAnsweredIndexFacts_LiveGardenCase(t *testing.T) {
	garden := "Garden temperature/humidity is shown on the owner's Home dashboard as the \"garden\" panel (NodeHerder query_device), which refreshes on screen rather than being asked for in chat."
	sparse := "NodeHerder readings are sparse (reported in batches/on change), so a day scope often comes back empty for slow sensors."
	index := []memory.MemoryEntry{
		indexFact(46, garden),
		indexFact(45, sparse),
		indexFact(44, "NodeHerder quirk: \"Attic smoke alarm\" in query_device resolves to the Attic alarm device instead (retry with the device id)."),
		indexFact(38, "Workspace has an HTTP source named \"jellyfin\" with reads that refresh every few minutes."),
	}
	question := "Where do I see my garden temperature?"
	recall := "<recalled_memory>\n- " + garden + "\n- " + sparse + "\n</recalled_memory>"
	answer := "On your Home dashboard, the card titled Garden. It refreshes itself every 15 minutes. The sensor only reports in occasional batches, so it is often blank early in the day."
	if got := answeredIndexFacts(index, evidenceText(question, recall, "", nil), answer); len(got) != 0 {
		t.Fatalf("nothing in the answer came only from an index line: %v", creditedIDs(got))
	}
}

// Live case on vertex v0.182.0, 2026-12-06: a fuel answer said "dashboard panel" and credited the garden line (words
// dashboard + panel), but those words were in the model's own tool descriptions (propose_panel, check_setup) and system
// prompt. What the request carried besides the index lines is evidence too.
func TestEvidenceText_HoldsTheSystemPromptAndToolDescriptions(t *testing.T) {
	index := []memory.MemoryEntry{
		indexFact(46, "Garden temperature/humidity is shown on the owner's Home dashboard as the \"garden\" panel (query_device)."),
		indexFact(38, "Workspace has an HTTP source named \"jellyfin\" with reads that refresh every few minutes."),
	}
	answer := "The cheapest fuel near you is on a dashboard panel that reads the same integration."
	history := []proxy.Message{{Role: proxy.SystemRole, Content: "You are the operator's assistant."}}
	without := evidenceText("Where do the fuel prices come from?", "", "", history)
	if got := answeredIndexFacts(index, without, answer); len(got) != 1 {
		t.Fatalf("setup: without the request text the generic words credit the line: %v", creditedIDs(got))
	}
	with := evidenceText("Where do the fuel prices come from?", "", "propose_panel: Draft a dashboard panel from the owner's tools", history)
	if got := answeredIndexFacts(index, with, answer); len(got) != 0 {
		t.Fatalf("words from the tool descriptions are not evidence the line was read: %v", creditedIDs(got))
	}
	head := []proxy.Message{{Role: proxy.SystemRole, Content: "Show the dashboard panel."}}
	if got := answeredIndexFacts(index, evidenceText("q", "", "", head), answer); len(got) != 0 {
		t.Fatalf("words from the system prompt are not evidence either: %v", creditedIDs(got))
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

// The tool list grows mid-run (a guide tool opens a server's tools); the words of a tool added later count as evidence too.
func TestNoteToolText_AccumulatesToolsAddedMidRun(t *testing.T) {
	agent := NewAgent(&MockClient{}, &MockProvider{}, &MockEngine{}, AgentOptions{MaxSteps: 5})
	agent.runS = newRunSession(agent, context.Background(), nil)
	agent.noteToolText([]proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: "guide", Description: "opens a server"}}})
	agent.noteToolText([]proxy.Tool{
		{Type: "function", Function: proxy.FunctionSchema{Name: "guide", Description: "opens a server"}},
		{Type: "function", Function: proxy.FunctionSchema{Name: "list_integrations", Description: "lists fuel integrations"}},
	})
	text := agent.runS.prompt.toolText
	if strings.Count(text, "guide opens a server") != 1 || !strings.Contains(text, "lists fuel integrations") {
		t.Fatalf("tool text = %q", text)
	}
}
