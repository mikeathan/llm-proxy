package assistant

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

const claimed = "I've created your Weather dashboard panel. The panel is now on your dashboard and will refresh every 5 minutes."

func draftSession(t *testing.T) *runSession {
	t.Helper()
	s := newTextTurnSession()
	s.agent.config.Channel = ChannelAssistant
	return s
}

var (
	errDraft  = errors.New("a panel has 1 to 8 pieces")
	draftCard = models.ToolCardResult{Text: "checked", Kind: "panel_draft"}
)

// conv_20261223201436: seven refused drafts, and the answer said that the panel was on the dashboard.
func TestHandleTextTurn_ARunThatDraftedNothingCannotEndOnAClaim(t *testing.T) {
	s := draftSession(t)
	s.agent.drafts.note(toolCallOf("c", "propose_panel", "{}"), nil, errDraft)
	turn := proxy.Message{Role: proxy.AssistantRole, Content: claimed}

	done, _, err := s.handleTextTurn(turn, nil, nil)
	if err != nil || done {
		t.Fatalf("the claim was taken as the answer: %v %v", done, err)
	}
	last := s.history[len(s.history)-1]
	if last.Content != prompts.NothingDraftedNudge("propose_panel") || !IsAgentControlMessage(last) {
		t.Fatalf("%+v", last)
	}

	done, reply, err := s.handleTextTurn(turn, nil, nil)
	if err != nil || !done || !strings.HasPrefix(reply, claimed) || !strings.HasSuffix(reply, prompts.NothingDraftedNotice("propose_panel")) {
		t.Fatalf("the second time it ends, with our line under it: %v %v %q", done, err, reply)
	}
	if saved := s.history[len(s.history)-1].Content; saved != reply {
		t.Errorf("the saved chat says it too: %q", saved)
	}
}

// A card is not the dashboard yet, whatever the model says of it.
func TestHandleTextTurn_ADraftThatWasMadeIsSaidToBeOnItsCard(t *testing.T) {
	for name, calls := range map[string]func(d *draftOutcome){
		"made at once": func(d *draftOutcome) { d.note(toolCallOf("c", "propose_panel", "{}"), draftCard, nil) },
		"made after a refusal": func(d *draftOutcome) {
			d.note(toolCallOf("c", "propose_panel", "{}"), nil, errDraft)
			d.note(toolCallOf("c", "propose_panel", "{}"), draftCard, nil)
		},
		"made by another tool": func(d *draftOutcome) {
			d.note(toolCallOf("c", "propose_panel", "{}"), nil, errDraft)
			d.note(toolCallOf("c", "propose_board", "{}"), draftCard, nil)
		},
		"no drafting tool called": func(d *draftOutcome) { d.note(toolCallOf("c", "weather", "{}"), nil, errDraft) },
	} {
		s := draftSession(t)
		calls(&s.agent.drafts)
		done, reply, err := s.handleTextTurn(proxy.Message{Role: proxy.AssistantRole, Content: claimed}, nil, nil)
		want := claimed + prompts.PanelOnCardNotice
		if name == "no drafting tool called" {
			want = claimed
		}
		if err != nil || !done || reply != want {
			t.Errorf("%s: %v %v %q", name, done, err, reply)
		}
	}
}

// The model cannot call a tool the run has stopped, and nobody sees a card outside the web chat.
func TestHandleTextTurn_NoNudgeWhereACallCannotHelp(t *testing.T) {
	s := draftSession(t)
	s.agent.drafts.note(toolCallOf("c", "propose_panel", "{}"), nil, errDraft)
	for range toolFailureStreakLimit {
		s.agent.toolFailure.noteFailure("propose_panel", s.agent.runFailureLimit())
	}
	if !s.agent.toolFailure.stopped("propose_panel") {
		t.Fatal("the tool is stopped")
	}
	if done, reply, _ := s.handleTextTurn(proxy.Message{Role: proxy.AssistantRole, Content: claimed}, nil, nil); !done || !strings.Contains(reply, "Nothing was drafted") {
		t.Errorf("%v %q", done, reply)
	}
	s = draftSession(t)
	s.ctx = models.WithUnattendedRun(context.Background())
	s.agent.drafts.note(toolCallOf("c", "propose_panel", "{}"), nil, errDraft)
	if done, reply, _ := s.handleTextTurn(proxy.Message{Role: proxy.AssistantRole, Content: claimed}, nil, nil); !done || reply != claimed {
		t.Errorf("%v %q", done, reply)
	}
}

// An answer to read first ("you have not seen this answer") is no error, and still no card.
func TestDraftOutcome_AnAnswerWithoutACardDraftedNothing(t *testing.T) {
	var d draftOutcome
	d.note(toolCallOf("c", "propose_panel", "{}"), "Nothing was drafted yet: read this first", nil)
	if d.missing() != "propose_panel" {
		t.Error("no card was made")
	}
	d.reset()
	if d.missing() != "" {
		t.Error("a later run starts clean")
	}
}

func TestSavesDraftAsFact(t *testing.T) {
	save := toolCallOf("m", models.ToolMemoryUpdate, `{"content":"Weather panel for 2026-12-23 shows only temperature"}`)
	s := draftSession(t)
	s.agent.runS = s
	if s.agent.savesDraftAsFact(save) {
		t.Error("no panel was drafted here")
	}
	s.agent.drafts.note(toolCallOf("c", "propose_panel", "{}"), draftCard, nil)
	if !s.agent.savesDraftAsFact(save) {
		t.Error("a draft is no fact")
	}
	if s.agent.savesDraftAsFact(toolCallOf("m", models.ToolMemoryUpdate, `{"content":"Lives in Athens"}`)) {
		t.Error("a fact about the owner is saved as ever")
	}
	s.request = "Make a weather panel and remember that I like it"
	if s.agent.savesDraftAsFact(save) {
		t.Error("the owner asked for it")
	}
}
