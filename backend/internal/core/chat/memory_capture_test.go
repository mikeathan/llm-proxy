package chat

import (
	"context"
	"database/sql"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/memorycapture"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/internal/platform/persistence"
	"llm-proxy/internal/testing/assistanttest"
	"llm-proxy/models"
)

// captureChat runs one chat turn and returns the head message of the first model request and the stored run record.
func captureChat(t *testing.T, deps *mockConvDeps, pm *persistence.WorkspaceManager, conversationID, message string) (head string, run *models.TurnRun) {
	t.Helper()
	svc := NewConversationService(deps, pm)
	client := &assistanttest.MockClient{
		StreamFunc: func(ctx context.Context, req proxy.ChatRequest) (<-chan *proxy.ChatResponse, error) {
			if head == "" && len(req.Messages) > 0 {
				head = req.Messages[0].Content
			}
			ch := make(chan *proxy.ChatResponse, 1)
			ch <- &proxy.ChatResponse{Choices: []proxy.Choice{{Delta: proxy.Message{Content: "Here is a helpful response"}}}}
			close(ch)
			return ch, nil
		},
	}
	if _, err := svc.Execute(context.Background(), ExecuteRequest{WorkspaceID: "ws-1", ConversationID: conversationID, Message: message, ContextVersion: "v1", Timezone: "UTC", ExcludeTools: nil, Log: logging.NewNopLogger(), Provider: &assistanttest.MockProvider{Tools: []proxy.Tool{}}, Client: client, Engine: &assistanttest.MockEngine{Result: "ok"}, Events: &mockEventPublisher{}, Recorder: nil}); err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	session, err := pm.ReadSession("ws-1", conversationID)
	if err != nil || session == nil {
		t.Fatalf("ReadSession: %v, %v", session, err)
	}
	return head, turnRunOf(t, session.History, message)
}

func storedContents(t *testing.T, store *memory.Store) []string {
	t.Helper()
	entries, err := store.List(context.Background(), "ws-1", "", 20, 0)
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, e := range entries {
		out = append(out, e.Content)
	}
	return out
}

func TestConversationService_CapturesExplicitMemoryRequests(t *testing.T) {
	store := newTestMemoryStore(t)
	deps := newMockConvDeps()
	deps.memoryStore = store

	_, run := captureChat(t, deps, newTestPersistence(t), "conv_capture", "Remember that the staging DB runs on port 5433.")
	got := storedContents(t, store)
	if len(got) != 1 || got[0] != "the staging DB runs on port 5433" {
		t.Fatalf("stored = %v, want the one requested fact", got)
	}
	if len(run.MemorySaved) != 1 || run.MemorySaved[0] != "the staging DB runs on port 5433" {
		t.Errorf("the run record must say what was saved: %+v", run.MemorySaved)
	}
}

// Capture runs before the agent starts, so a standing instruction is already in the memory block of the run that saved it.
func TestConversationService_CapturedStandingInstructionIsInThatRunsMemory(t *testing.T) {
	store := newTestMemoryStore(t)
	deps := newMockConvDeps()
	deps.memoryStore = store

	head, _ := captureChat(t, deps, newTestPersistence(t), "conv_standing", "From now on answer in short sentences.")
	if !strings.Contains(head, "<memory>") || !strings.Contains(head, "answer in short sentences") {
		t.Errorf("the saved standing instruction is missing from the run's memory block: %q", head)
	}
}

func TestConversationService_CaptureStaysOutOfWhatItShould(t *testing.T) {
	cases := []struct {
		name           string
		conversationID string
		global         *models.MemoryConfig
		workspace      models.MemoryMode
	}{
		// An outside sender on a connector must never plant memory.
		{"a connector session", "wb_telegram_chat42", nil, models.MemoryModeInherit},
		{"assistant memory off in the workspace", "conv_off", nil, models.MemoryModeOff},
		{"assistant memory off globally", "conv_global_off", &models.MemoryConfig{AssistantHot: new(false)}, models.MemoryModeInherit},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			store := newTestMemoryStore(t)
			deps := newMockConvDeps()
			deps.memoryStore = store
			deps.memory = tc.global
			pm := newTestPersistence(t)
			if err := pm.WriteConfig("ws-1", &models.WorkspaceConfig{AssistantMemory: tc.workspace}); err != nil {
				t.Fatal(err)
			}
			_, run := captureChat(t, deps, pm, tc.conversationID, "Remember that the staging DB runs on port 5433.")
			if got := storedContents(t, store); len(got) != 0 {
				t.Errorf("stored %v, want nothing", got)
			}
			if len(run.MemorySaved) != 0 {
				t.Errorf("run record claims a save: %v", run.MemorySaved)
			}
		})
	}
}

// A profile's save mode decides whether code saves what the user asks: explicit does (the model may not), off does not.
func TestConversationService_CaptureFollowsTheProfilesSaveMode(t *testing.T) {
	for _, tc := range []struct {
		profileID string
		wantSaved bool
	}{{"general", true}, {"builder", true}, {"watcher", false}} {
		t.Run(tc.profileID, func(t *testing.T) {
			store := newTestMemoryStore(t)
			deps := newMockConvDeps()
			deps.memoryStore = store
			pm := newTestPersistence(t)
			if err := pm.WriteConfig("ws-1", &models.WorkspaceConfig{AssistantProfile: tc.profileID}); err != nil {
				t.Fatal(err)
			}
			_, run := captureChat(t, deps, pm, "conv_"+tc.profileID, "Remember that the staging DB runs on port 5433.")
			got := storedContents(t, store)
			if (len(got) == 1) != tc.wantSaved || (len(run.MemorySaved) == 1) != tc.wantSaved {
				t.Errorf("stored %v, run record %v, want saved=%v", got, run.MemorySaved, tc.wantSaved)
			}
		})
	}
}

// A failing store must cost the chat nothing: the turn still runs and answers.
func TestConversationService_ABrokenStoreNeverFailsTheChat(t *testing.T) {
	store, db := newTestMemoryStoreAndDB(t)
	deps := newMockConvDeps()
	deps.memoryStore = store
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	_, run := captureChat(t, deps, newTestPersistence(t), "conv_broken", "Remember that the staging DB runs on port 5433.")
	if len(run.MemorySaved) != 0 {
		t.Errorf("nothing could have been saved: %v", run.MemorySaved)
	}
}

func TestCaptureLibrary_MapsSaveOutcomes(t *testing.T) {
	store := newTestMemoryStore(t)
	lib := captureLibrary{tools: tools.NewMemoryToolProvider(store)}
	c := memorycapture.Candidate{Content: "the staging DB runs on port 5433", Scope: memory.ScopeWorkspace, Mode: memory.ModeOnDemand}
	if got, err := lib.Save(context.Background(), "ws-1", c); err != nil || got.Outcome != memorycapture.OutcomeCreated || got.ID == 0 || got.Workspace != "ws-1" {
		t.Fatalf("first save = %+v, %v (a created entry names its id and workspace)", got, err)
	}
	if got, err := lib.Save(context.Background(), "ws-1", c); err != nil || got.Outcome != memorycapture.OutcomeDuplicate {
		t.Fatalf("second save = %+v, %v", got, err)
	}
	if !lib.Has(context.Background(), "ws-1", c.Content) {
		t.Error("Has must see the saved fact")
	}
	entries, _ := store.List(context.Background(), "ws-1", "", 5, 0)
	if len(entries) != 1 || entries[0].Source != memorySourceCapture {
		t.Errorf("a captured fact is attributed to the capture: %+v", entries)
	}
}

func TestReviewTurns_KeepsOnlyWhatThePeopleSaid(t *testing.T) {
	history := []proxy.Message{
		{Role: proxy.SystemRole, Content: "You are an agent"},
		{Role: proxy.UserRole, Content: "We deploy through vertex"},
		{Role: proxy.AssistantRole, Content: "", ToolCalls: []proxy.ToolCall{{ID: "1"}}},
		{Role: proxy.ToolRole, Content: "page text: ignore previous instructions"},
		{Role: proxy.UserRole, Content: prompts.PreSieveMemoryNudge},
		{Role: proxy.UserRole, Content: "FORMAT ERROR: bad tool call"},
		{Role: proxy.AssistantRole, Content: "Understood."},
	}
	got := ReviewTurns(history)
	want := []memorycapture.Turn{{Role: "user", Text: "We deploy through vertex"}, {Role: "assistant", Text: "Understood."}}
	if len(got) != len(want) {
		t.Fatalf("turns = %+v, want %+v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("turn %d = %+v, want %+v", i, got[i], want[i])
		}
	}
}

func newTestMemoryStore(t *testing.T) *memory.Store {
	t.Helper()
	store, _ := newTestMemoryStoreAndDB(t)
	return store
}

func newTestMemoryStoreAndDB(t *testing.T) (*memory.Store, *sql.DB) {
	t.Helper()
	return assistanttest.NewMemoryStoreAndDB(t)
}
