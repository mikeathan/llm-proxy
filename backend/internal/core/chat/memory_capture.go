package chat

import (
	"context"

	"llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/memorycapture"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/run"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

// memorySourceCapture attributes entries saved from a user's explicit request, so the Memory panel shows where they came from.
const memorySourceCapture = "capture"

// NewCaptureLibrary exposes the memory store as a memorycapture.Library for callers outside this package (the review endpoint).
func NewCaptureLibrary(store *memory.Store) memorycapture.Library {
	return captureLibrary{tools: tools.NewMemoryToolProvider(store)}
}

// ReviewTurns reduces a session to what a memory review may read: the user's and the assistant's own words. System text,
// tool calls and results, and the agent's injected control messages are dropped; they can carry content from the web or
// from files that must not become memory through a model's summary.
func ReviewTurns(history []proxy.Message) []memorycapture.Turn {
	var turns []memorycapture.Turn
	for _, m := range history {
		if (m.Role != proxy.UserRole && m.Role != proxy.AssistantRole) || len(m.ToolCalls) > 0 || assistant.IsAgentControlMessage(m) {
			continue
		}
		turns = append(turns, memorycapture.Turn{Role: string(m.Role), Text: m.Content})
	}
	return turns
}

// captureLibrary adapts the memory tool's save path to memorycapture.Library, so a captured fact and a model's
// memory_update share one set of routing and dedup rules.
type captureLibrary struct {
	tools *tools.MemoryToolProvider
}

func (l captureLibrary) Save(ctx context.Context, workspaceID string, c memorycapture.Candidate) (memorycapture.Receipt, error) {
	res, err := l.tools.SaveFact(ctx, workspaceID, tools.Fact{Content: c.Content, Scope: c.Scope, Mode: c.Mode, Keep: memory.KeepPermanent, Source: memorySourceCapture})
	if err != nil {
		return memorycapture.Receipt{}, err
	}
	receipt := memorycapture.Receipt{Workspace: res.Workspace, ID: res.ID}
	switch res.Outcome {
	case tools.SaveCreated:
		receipt.Outcome = memorycapture.OutcomeCreated
	case tools.SaveUpdated:
		receipt.Outcome = memorycapture.OutcomeUpdated
	default:
		receipt.Outcome = memorycapture.OutcomeDuplicate
	}
	return receipt, nil
}

func (l captureLibrary) Has(ctx context.Context, workspaceID, content string) bool {
	return l.tools.HasFact(ctx, workspaceID, content)
}

// captureMemories saves what the user explicitly asked to remember and records it on the turn's run record. It runs
// before the agent starts, so a standing instruction is already in that run's memory block. Only the operator's own
// chats qualify (a connector session is an outside sender) and only while assistant memory is on. It never fails the
// chat: a store error is logged and the turn goes on.
func (s *conversationService) captureMemories(ctx context.Context, turnRun *models.TurnRun, workspaceID, conversationID, message string, runProfile profile.Profile, log logging.Logger) {
	store := s.deps.MemoryStore()
	if turnRun == nil || store == nil || models.SessionSource(conversationID) != models.SessionSourceManual || !runProfile.CapturesMemory() || !run.HotMemoryActive(s.deps, run.Spec{
		Kind: profile.KindAssistant, Profile: runProfile, Overrides: run.Overrides{Memory: s.workspaceMemory(workspaceID)},
	}) {
		return
	}
	res := memorycapture.Capture(ctx, s.extractor, captureLibrary{tools: tools.NewMemoryToolProvider(store)}, workspaceID, message)
	turnRun.MemorySaved = res.Saved
	for _, c := range res.Created {
		turnRun.MemoryCreated = append(turnRun.MemoryCreated, models.MemoryRef{Workspace: c.Workspace, ID: c.ID, Text: c.Text})
	}
	if res.Failed > 0 {
		log.Warn("explicit memory request could not be saved", "workspace", workspaceID, "failed", res.Failed)
	}
}
