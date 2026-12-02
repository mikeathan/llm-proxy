package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"llm-proxy/models"
)

// A stack tool's card reaches the owner of an attended web chat as it came (kind and data), and the model reads only the text with a note
// that the owner has the card. Nobody else gets the card, and a failed call is passed on untouched.
func TestOfferCard_OnlyAnAttendedWebChatGetsTheCard(t *testing.T) {
	res := models.ToolCardResult{Text: "The panel is checked.", Kind: "panel_draft", Data: json.RawMessage(`{"id":"garden"}`)}
	var events []AgentEvent
	got := setupAgent(ChannelAssistant, &events).offerCard(context.Background(), res, nil)
	if len(events) != 1 || events[0].Type != EventToolCard {
		t.Fatalf("events = %+v", events)
	}
	p, ok := events[0].Payload.(ToolCardPayload)
	if !ok || p.Kind != "panel_draft" || string(p.Data) != `{"id":"garden"}` || p.WorkspaceID != "workspace-1" {
		t.Fatalf("payload = %+v", events[0].Payload)
	}
	text, ok := got.(string)
	if !ok || !strings.HasPrefix(text, "The panel is checked.") || !strings.Contains(text, "card") || strings.Contains(text, "garden") {
		t.Fatalf("the model reads the text and the note, never the card's data: %#v", got)
	}
	for name, ctx := range map[string]context.Context{
		"unattended": models.WithUnattendedRun(context.Background()),
		"connector":  models.WithOriginConnector(context.Background(), "telegram"),
	} {
		var none []AgentEvent
		if out := setupAgent(ChannelAssistant, &none).offerCard(ctx, res, nil); len(none) != 0 || out != "The panel is checked." {
			t.Errorf("%s: events %+v, text %#v", name, none, out)
		}
	}
	failed := errors.New("boom")
	if out := setupAgent(ChannelAssistant, &events).offerCard(context.Background(), "x", failed); out != "x" {
		t.Errorf("other results pass through: %#v", out)
	}
}
