package assistant

import (
	"context"
	"errors"
	"reflect"
	"testing"

	"llm-proxy/models"
)

// A tool's next steps become chips in an attended web chat, carrying the tool's own steps; the model reads the text alone, and nobody
// else (an automation, a connector chat, another channel) gets chips.
func TestOfferNextSteps_TheOwnerGetsTheChipsAndTheModelTheText(t *testing.T) {
	res := models.StepsResult{Text: "scan text", Steps: []models.NextStep{{Label: "Look closer at 10.0.0.5", Prompt: "Scan 10.0.0.5 for services and versions."}}}
	var events []AgentEvent
	got := setupAgent(ChannelAssistant, &events).offerNextSteps(context.Background(), "network_scan", res, nil)
	if got != "scan text" {
		t.Errorf("the model reads %#v, want the text alone", got)
	}
	if len(events) != 1 || events[0].Type != EventNextSteps {
		t.Fatalf("events = %+v", events)
	}
	p, ok := events[0].Payload.(NextStepsPayload)
	if !ok || p.Tool != "network_scan" || p.WorkspaceID != "workspace-1" || !reflect.DeepEqual(p.Steps, res.Steps) {
		t.Fatalf("payload = %+v", events[0].Payload)
	}
	for name, ctx := range map[string]context.Context{
		"unattended": models.WithUnattendedRun(context.Background()),
		"connector":  models.WithOriginConnector(context.Background(), "telegram"),
	} {
		var quiet []AgentEvent
		if got := setupAgent(ChannelAssistant, &quiet).offerNextSteps(ctx, "network_scan", res, nil); got != "scan text" || len(quiet) != 0 {
			t.Errorf("%s: got %#v with %d events", name, got, len(quiet))
		}
	}
	var auto []AgentEvent
	setupAgent(ChannelAutomation, &auto).offerNextSteps(context.Background(), "network_scan", res, nil)
	if len(auto) != 0 {
		t.Errorf("the automation channel got chips: %+v", auto)
	}
}

func TestOfferNextSteps_OtherResultsAndFailuresPassThrough(t *testing.T) {
	var events []AgentEvent
	a := setupAgent(ChannelAssistant, &events)
	if got := a.offerNextSteps(context.Background(), "x", "plain", nil); got != "plain" {
		t.Errorf("got %#v", got)
	}
	failed := models.StepsResult{Text: "x", Steps: []models.NextStep{{Label: "a"}}}
	if got := a.offerNextSteps(context.Background(), "x", failed, errors.New("boom")); !reflect.DeepEqual(got, failed) {
		t.Errorf("got %#v", got)
	}
	if got := a.offerNextSteps(context.Background(), "x", models.StepsResult{Text: "only text"}, nil); got != "only text" {
		t.Errorf("got %#v", got)
	}
	if len(events) != 0 {
		t.Errorf("no chips expected: %+v", events)
	}
}
