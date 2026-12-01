package assistant

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"strings"
	"testing"

	"llm-proxy/models"
)

func setupAgent(channel EventChannel, events *[]AgentEvent) *Agent {
	return &Agent{
		config: AgentConfig{Channel: channel, WorkspaceID: "workspace-1", ConversationID: "conv-1"},
		deps:   AgentRuntimeDeps{Observer: func(ev AgentEvent) { *events = append(*events, ev) }},
	}
}

func refusal(targets ...string) error {
	cause := &models.SetupNeeded{Kind: models.SetupScanRange, Targets: targets, Cause: errors.New("outside the declared scan ranges")}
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
// A refusal that names several blocks is a card for each; one that names none is one card with nothing filled in.
func TestNoteSetupNeeded_EachBlockIsACardAndNoneIsOneEmptyCard(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24", "10.1.0.0/24"))
	a.noteSetupNeeded(context.Background(), refusal())
	var got []string
	for _, ev := range events {
		got = append(got, ev.Payload.(SetupNeededPayload).Target)
	}
	if !slices.Equal(got, []string{"10.0.0.0/24", "10.1.0.0/24", ""}) {
		t.Fatalf("targets offered = %q", got)
	}
}

// A checked draft becomes a card in an attended web chat, carrying the tool's draft and nothing else; nobody else gets one.
func TestNoteDraft_OnlyAnAttendedWebChatGetsTheCard(t *testing.T) {
	d := models.SetupDraft{Name: "nightly", Task: "Scan.", Trigger: models.TriggerConfig{Type: models.TriggerCron, Value: "0 2 * * *"}, Tools: []string{"network_scan"}}
	var events []AgentEvent
	setupAgent(ChannelAssistant, &events).noteDraft(context.Background(), d)
	if len(events) != 1 || events[0].Type != EventDraftReady {
		t.Fatalf("events = %+v", events)
	}
	if p, ok := events[0].Payload.(DraftReadyPayload); !ok || p.Name != "nightly" || p.WorkspaceID != "workspace-1" || p.Trigger.Value != "0 2 * * *" {
		t.Fatalf("payload = %+v", events[0].Payload)
	}
	for name, ctx := range map[string]context.Context{
		"unattended": models.WithUnattendedRun(context.Background()),
		"connector":  models.WithOriginConnector(context.Background(), "telegram"),
	} {
		var got []AgentEvent
		setupAgent(ChannelAssistant, &got).noteDraft(ctx, d)
		if len(got) != 0 {
			t.Errorf("%s: %+v", name, got)
		}
	}
	var got []AgentEvent
	setupAgent(ChannelAutomation, &got).noteDraft(context.Background(), d)
	if len(got) != 0 {
		t.Errorf("the automation channel got a card: %+v", got)
	}
}

// The model reads only the draft's text, never the structure; a failed call and any other result pass through untouched.
func TestOfferDraft_TheModelGetsTheTextOnly(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	got := a.offerDraft(context.Background(), models.DraftResult{Text: "Draft (not saved)", Draft: models.SetupDraft{Name: "nightly"}}, nil)
	if s, _ := got.(string); !strings.HasPrefix(s, "Draft (not saved)") || !strings.Contains(s, "Save button") || len(events) != 1 {
		t.Errorf("got %#v with %d events, want the text, a line about the Save button and one card", got, len(events))
	}
	if quiet := setupAgent(ChannelAssistant, new([]AgentEvent)).offerDraft(models.WithUnattendedRun(context.Background()), models.DraftResult{Text: "Draft"}, nil); quiet != "Draft" {
		t.Errorf("with nobody to click, the model reads the text alone: %#v", quiet)
	}
	if other := a.offerDraft(context.Background(), "plain", nil); other != "plain" || len(events) != 1 {
		t.Errorf("another result must pass through: %#v", other)
	}
	failed := models.DraftResult{Text: "x"}
	if got := a.offerDraft(context.Background(), failed, errors.New("boom")); !reflect.DeepEqual(got, failed) || len(events) != 1 {
		t.Errorf("a failed call offers no card: %#v", got)
	}
}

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

func folderRefusal(mode models.GrantMode, folder string) error {
	return fmt.Errorf("guardrail: %w", &models.SetupNeeded{Kind: models.SetupFolder, Targets: []string{folder}, Mode: mode, Cause: errors.New("path access denied")})
}

// A refused file call becomes a folder card that says what it needs (read or write); read and write of one folder are two cards.
// noteSetupNeeded says whether the owner has a card, even for a block already offered this run, so the model's refusal can say so.
func TestNoteSetupNeeded_ReportsWhetherThereIsACard(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	if !a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24")) || !a.noteSetupNeeded(context.Background(), refusal("10.0.0.0/24")) {
		t.Error("an attended chat has a card, offered now or before")
	}
	if a.noteSetupNeeded(context.Background(), errors.New("bad")) || a.noteSetupNeeded(models.WithUnattendedRun(context.Background()), refusal("10.0.0.0/24")) {
		t.Error("no card was shown")
	}
}

// The refusal the model reads says the owner has a button, once a card was shown, and keeps its guardrail text.
func TestWithSetupNote(t *testing.T) {
	if got := withSetupNote("Guardrail violation: path access denied", true); !strings.Contains(got.(string), "press it") || !strings.HasPrefix(got.(string), "Guardrail violation") {
		t.Errorf("got %q", got)
	}
	if got := withSetupNote("plain", false); got != "plain" {
		t.Errorf("no card, changed: %q", got)
	}
	m := map[string]string{"x": "y"}
	if got := withSetupNote(m, true); !reflect.DeepEqual(got, m) {
		t.Errorf("a non-text result must not change: %v", got)
	}
}

func TestNoteSetupNeeded_AFolderCardCarriesTheMode(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	a.noteSetupNeeded(context.Background(), folderRefusal(models.GrantRead, "/data/a"))
	a.noteSetupNeeded(context.Background(), folderRefusal(models.GrantRead, "/data/a"))
	a.noteSetupNeeded(context.Background(), folderRefusal(models.GrantWrite, "/data/a"))
	if len(events) != 2 {
		t.Fatalf("events = %+v", events)
	}
	p := events[0].Payload.(SetupNeededPayload)
	if p.Kind != "folder" || p.Target != "/data/a" || p.Mode != "read" {
		t.Errorf("payload = %+v", p)
	}
	if events[1].Payload.(SetupNeededPayload).Mode != "write" {
		t.Errorf("second = %+v", events[1].Payload)
	}
}
