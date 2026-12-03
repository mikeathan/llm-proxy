package assistant

import (
	"context"
	"errors"
	"reflect"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// toolList offers a fixed list of tools.
type toolList struct{ names []string }

func (l toolList) ListTools(context.Context) ([]proxy.Tool, error) {
	out := make([]proxy.Tool, len(l.names))
	for i, n := range l.names {
		out[i] = proxy.Tool{Type: "function", Function: models.FunctionSchema{Name: n}}
	}
	return out, nil
}
func (l toolList) UseNativeTools() bool { return true }

func stepsAgent(channel EventChannel) *Agent {
	var events []AgentEvent
	a := setupAgent(channel, &events)
	a.deps.Provider = toolList{names: []string{models.ToolNetworkScan, models.ToolDraftSetup}}
	a.deps.Logger = logging.NewNopLogger()
	return a
}

// call is a call of tool with no arguments.
func call(tool string) proxy.ToolCall {
	return proxy.ToolCall{Function: proxy.FunctionCall{Name: tool, Arguments: "{}"}}
}

var scanFacts = models.FactsResult{Text: "scan text", Facts: models.StepFacts{Devices: []models.StepDevice{{Address: "10.0.0.5", Standing: models.StandingNew}}}}

// The model reads a tool's text alone; an attended web chat keeps the facts and the tool for the end of the run, with what it was offered.
func TestNoteFacts_TheModelReadsTheTextAndTheRunKeepsTheFacts(t *testing.T) {
	a := stepsAgent(ChannelAssistant)
	if got := a.noteFacts(context.Background(), call(models.ToolNetworkScan), scanFacts, nil); got != "scan text" {
		t.Errorf("the model reads %#v, want the text alone", got)
	}
	r := a.StepsRun(context.Background(), nil)
	if !slices.Equal(r.Ran, []string{models.ToolNetworkScan}) || !reflect.DeepEqual(r.Facts.Devices, scanFacts.Facts.Devices) {
		t.Fatalf("run = %+v", r)
	}
	if !slices.Equal(r.Offered, []string{models.ToolNetworkScan, models.ToolDraftSetup}) {
		t.Errorf("offered = %v", r.Offered)
	}
}

// A result over the cap is cut in the middle when it is written, so its facts may name what the model never read: the tool is
// recorded, its facts are not.
func TestNoteFacts_ACutResultKeepsNoFacts(t *testing.T) {
	a := stepsAgent(ChannelAssistant)
	long := models.FactsResult{Text: strings.Repeat("x", proxy.MaxReturnChars), Facts: scanFacts.Facts}
	if got := a.noteFacts(context.Background(), call(models.ToolNetworkScan), long, nil); got != long.Text {
		t.Errorf("the model must still read the text")
	}
	r := a.StepsRun(context.Background(), nil)
	if !slices.Equal(r.Ran, []string{models.ToolNetworkScan}) || !r.Facts.Empty() {
		t.Fatalf("run = %+v, want the tool without its facts", r)
	}
}

func TestNoteFacts_NobodyElseKeepsFacts(t *testing.T) {
	for name, c := range map[string]struct {
		ctx     context.Context
		channel EventChannel
	}{
		"unattended": {models.WithUnattendedRun(context.Background()), ChannelAssistant},
		"connector":  {models.WithOriginConnector(context.Background(), "telegram"), ChannelAssistant},
		"automation": {context.Background(), ChannelAutomation},
	} {
		a := stepsAgent(c.channel)
		if got := a.noteFacts(c.ctx, call(models.ToolNetworkScan), scanFacts, nil); got != "scan text" {
			t.Errorf("%s: got %#v", name, got)
		}
		if r := a.StepsRun(context.Background(), nil); len(r.Ran) != 0 {
			t.Errorf("%s: kept %+v", name, r)
		}
	}
}

func TestNoteFacts_FailuresAndPlainResultsPassThrough(t *testing.T) {
	a := stepsAgent(ChannelAssistant)
	if got := a.noteFacts(context.Background(), call(models.ToolNetworkScan), scanFacts, errors.New("boom")); !reflect.DeepEqual(got, scanFacts) {
		t.Errorf("a failed call passes through, got %#v", got)
	}
	if r := a.StepsRun(context.Background(), nil); len(r.Ran) != 0 {
		t.Errorf("a failed call is not a tool that ran: %+v", r)
	}
	if got := a.noteFacts(context.Background(), call(models.ToolHostCheck), "plain", nil); got != "plain" {
		t.Errorf("got %#v", got)
	}
	if r := a.StepsRun(context.Background(), nil); !slices.Equal(r.Ran, []string{models.ToolHostCheck}) {
		t.Errorf("a plain result still counts as a tool that ran: %+v", r)
	}
}

func TestStepsRun_EmptyWithoutACapabilityTool(t *testing.T) {
	a := stepsAgent(ChannelAssistant)
	a.noteFacts(context.Background(), call(models.ToolFileRead), "file text", nil)
	if r := a.StepsRun(context.Background(), nil); len(r.Ran) != 0 || len(r.Offered) != 0 {
		t.Errorf("run = %+v, want empty", r)
	}
	a.steps.reset()
	a.noteFacts(context.Background(), call(models.ToolNetworkScan), scanFacts, nil)
	a.steps.reset()
	if r := a.StepsRun(context.Background(), nil); len(r.Ran) != 0 {
		t.Errorf("a new run starts empty: %+v", r)
	}
}

// A tool the core does not know is looked up among the owner's services; the run keeps them and the saved read the call asked for.
func TestStepsRun_LooksUpTheOwnersServicesAfterAToolOfOne(t *testing.T) {
	a := stepsAgent(ChannelAssistant)
	a.deps.Provider = toolList{names: []string{"source__jellyfin"}}
	jellyfin := models.StepService{Kind: models.StepServiceHTTP, Name: "jellyfin", Tools: []string{"source__jellyfin"}, Reads: []string{"items", "movies"}}
	looked := 0
	lookup := func(context.Context) []models.StepService { looked++; return []models.StepService{jellyfin} }
	read := proxy.ToolCall{Function: proxy.FunctionCall{Name: "source__jellyfin", Arguments: `{"read":"items"}`}}
	a.noteFacts(context.Background(), read, "the items", nil)
	r := a.StepsRun(context.Background(), lookup)
	if looked != 1 || len(r.Services) != 1 || !slices.Equal(r.Reads["source__jellyfin"], []string{"items"}) || !slices.Equal(r.Offered, []string{"source__jellyfin"}) {
		t.Fatalf("run = %+v (looked up %d times)", r, looked)
	}
	if r := a.StepsRun(context.Background(), nil); len(r.Ran) != 0 {
		t.Errorf("without the services the tool is no capability tool: %+v", r)
	}
	a.steps.reset()
	a.noteFacts(context.Background(), call(models.ToolHostCheck), "plain", nil)
	if a.StepsRun(context.Background(), lookup); looked != 1 {
		t.Error("a run of the core's own capability tools must not look the services up")
	}
}
