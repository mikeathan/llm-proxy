package assistant

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"llm-proxy/models"
)

func setupAgent(channel EventChannel, events *[]AgentEvent) *Agent {
	return &Agent{
		config: AgentConfig{Channel: channel, WorkspaceID: "workspace-1", ConversationID: "conv-1"},
		deps:   AgentRuntimeDeps{Observer: func(ev AgentEvent) { *events = append(*events, ev) }},
	}
}

func refusal(target string) error {
	cause := &models.SetupNeeded{Kind: models.SetupScanRange, Target: target, Cause: errors.New("outside the declared scan ranges")}
	return fmt.Errorf("scan: %w", &models.ToolUnavailableError{Reason: "outside", Cause: cause})
}

// A refusal only the owner can fix becomes a card in the web chat, built from the tool's typed data.
func TestNoteSetupNeeded_AnAttendedWebChatIsOfferedTheCard(t *testing.T) {
	var events []AgentEvent
	setupAgent(ChannelAssistant, &events).noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	if len(events) != 1 || events[0].Type != EventSetupNeeded {
		t.Fatalf("events = %+v", events)
	}
	p, ok := events[0].Payload.(SetupNeededPayload)
	if !ok || p.Kind != string(models.SetupScanRange) || p.Target != "10.0.0.0/24" || p.WorkspaceID != "workspace-1" {
		t.Fatalf("payload = %+v", events[0].Payload)
	}
	if events[0].ConversationID != "conv-1" {
		t.Errorf("the card belongs to this conversation: %+v", events[0])
	}
}

// An automation (unattended) or a connector chat (Telegram) has nobody to click: it keeps the plain refusal text.
func TestNoteSetupNeeded_NobodyToClickNoCard(t *testing.T) {
	for name, ctx := range map[string]context.Context{
		"unattended": models.WithUnattendedRun(context.Background()),
		"connector":  models.WithOriginConnector(context.Background(), "telegram"),
	} {
		var events []AgentEvent
		setupAgent(ChannelAssistant, &events).noteSetupNeeded(ctx, refusal("10.0.0.0/24"))
		if len(events) != 0 {
			t.Errorf("%s: %+v", name, events)
		}
	}
	var events []AgentEvent
	setupAgent(ChannelAutomation, &events).noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	if len(events) != 0 {
		t.Errorf("the automation channel got a card: %+v", events)
	}
}

func TestNoteSetupNeeded_TheSameBlockIsOfferedOncePerRun(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	a.noteSetupNeeded(context.Background(), refusal("10.1.0.0/24"))
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
}

func TestNoteSetupNeeded_ANewRunOffersTheBlockAgain(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	a.resetSetupOffered()
	a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24"))
	if len(events) != 2 {
		t.Fatalf("events = %d, want 2", len(events))
	}
}

func TestNoteSetupNeeded_OrdinaryRefusalsAreNotCards(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	a.noteSetupNeeded(context.Background(), &models.ToolUnavailableError{Reason: "key rejected"})
	a.noteSetupNeeded(context.Background(), errors.New("bad"))
	if len(events) != 0 {
		t.Fatalf("events = %+v", events)
	}
}
