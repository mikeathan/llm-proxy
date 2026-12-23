package assistant

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
)

// failingRun drives a run's tool steps; fail names the tools that fail now.
type failingRun struct {
	t       *testing.T
	agent   *Agent
	engine  *MockEngine
	history []proxy.Message
	mu      sync.Mutex
}

func newFailingRun(t *testing.T, channel EventChannel) *failingRun {
	engine := &MockEngine{}
	return &failingRun{t: t, agent: newToolPolicyAgent(channel, engine), engine: engine}
}

// call runs one tool and says whether it reached the engine.
func (r *failingRun) call(tool string, err error) (ran bool, got error) {
	r.t.Helper()
	before := r.engine.Calls
	r.engine.Err = err
	_, got = r.agent.executeSingleToolStep(context.Background(), policyToolCall(tool), &r.history, &r.mu)
	return r.engine.Calls > before, got
}

// conv_20261223134018: three refused drafts ended every tool, so the weather read that would have shown the draft's paths never ran.
func TestToolPolicy_ThreeFailuresOfOneToolStopThatToolOnly(t *testing.T) {
	r := newFailingRun(t, ChannelAssistant)
	bad := errors.New("pieces[0].label must be text, not a list")
	for range toolFailureStreakLimit {
		if ran, _ := r.call("propose_panel", bad); !ran {
			t.Fatal("the first three calls run")
		}
	}
	if ran, _ := r.call("propose_panel", bad); ran || !strings.Contains(lastToolContent(r.history), "propose_panel") {
		t.Fatalf("the fourth is answered without running, and names the tool: %q", lastToolContent(r.history))
	}
	if ran, err := r.call("weather", nil); !ran || err != nil {
		t.Fatalf("another tool runs: %v %v", ran, err)
	}
	if ran, _ := r.call("propose_panel", nil); !ran {
		t.Error("a tool that worked may have shown what was missing, so the failing one is open again")
	}
}

func TestToolPolicy_FailuresAcrossToolsStillEndAChat(t *testing.T) {
	r := newFailingRun(t, ChannelAssistant)
	bad := errors.New("boom")
	var last error
	for i := range runFailureStreakLimit {
		_, last = r.call([]string{"a", "b", "c"}[i%3], bad)
	}
	if !errors.Is(last, errToolFailureLimit) || !r.agent.toolFailure.suppressed {
		t.Fatalf("%v", last)
	}
	if ran, _ := r.call("d", nil); ran || !strings.Contains(lastToolContent(r.history), prompts.ToolCallsSuppressedPrompt[:20]) {
		t.Errorf("no tool runs any more: %q", lastToolContent(r.history))
	}
}

// A model that goes on calling a stopped tool is flailing too: those calls count, or nothing would end them but the step limit.
func TestToolPolicy_CallsOfAStoppedToolCountTowardsTheRunsLimit(t *testing.T) {
	r := newFailingRun(t, ChannelAssistant)
	for range runFailureStreakLimit {
		_, _ = r.call("propose_panel", errors.New("bad"))
	}
	if !r.agent.toolFailure.suppressed {
		t.Error("the run's limit is reached")
	}
}

// Nobody is there to correct an automation: it fails at three failures in a row, of whichever tools, as before.
func TestToolPolicy_AnAutomationStillFailsAtThreeInARow(t *testing.T) {
	r := newFailingRun(t, ChannelAutomation)
	var last error
	for _, tool := range []string{"a", "b", "c"} {
		_, last = r.call(tool, errors.New("boom"))
	}
	if !errors.Is(last, errToolFailureLimit) || !r.agent.toolFailureIsRunFatal(last) {
		t.Fatalf("%v", last)
	}
}

// A repaired call must reach the tool repaired: the check used to fix a copy, and the tool then failed on the broken text it had just accepted.
func TestProcessToolCalls_ARepairedCallReachesTheToolRepaired(t *testing.T) {
	engine := &recordingEngine{}
	agent := newToolPolicyAgent(ChannelAssistant, &MockEngine{})
	agent.deps.Engine = engine
	list := []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: "note", Parameters: map[string]any{
		"type": "object", "required": []any{"text"}, "properties": map[string]any{"text": map[string]any{"type": "string"}}}}}}
	history := []proxy.Message{}
	msg := proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{ID: "1", Type: "function", Function: proxy.FunctionCall{Name: "note", Arguments: `{"text":"say "hi" now"}`}}}}
	if _, err := agent.processToolCalls(context.Background(), msg, &history, list); err != nil {
		t.Fatal(err)
	}
	if engine.args != `{"text":"say \"hi\" now"}` {
		t.Errorf("the tool was given %q", engine.args)
	}
}

// A model that names a tool that does not exist is told which are near it.
func TestValidateToolArgs_AnUnknownToolIsAnsweredWithTheNearestNames(t *testing.T) {
	list := []proxy.Tool{{Function: proxy.FunctionSchema{Name: "mcp__nodeherder__query_device"}}, {Function: proxy.FunctionSchema{Name: "weather"}}}
	_, _, err := validateToolArgs(proxy.ToolCall{Function: proxy.FunctionCall{Name: "query_device", Arguments: `{}`}}, list)
	if err == nil || !strings.Contains(err.Error(), "mcp__nodeherder__query_device") || strings.Contains(err.Error(), "weather") {
		t.Errorf("%v", err)
	}
}

type recordingEngine struct{ args string }

func (e *recordingEngine) ExecuteTool(_ context.Context, call proxy.ToolCall) (any, error) {
	e.args = call.Function.Arguments
	return "ok", nil
}

// No arguments at all is a call that lacks its argument, not one that was cut off: the answer used to be "content too long".
func TestValidateToolArgs_NoArgumentsNamesTheMissingOne(t *testing.T) {
	list := []proxy.Tool{{Function: proxy.FunctionSchema{Name: "note", Parameters: map[string]any{
		"required": []any{"text"}, "properties": map[string]any{"text": map[string]any{"type": "string"}}}}}}
	_, _, err := validateToolArgs(proxy.ToolCall{Function: proxy.FunctionCall{Name: "note"}}, list)
	if err == nil || !strings.Contains(err.Error(), "missing required parameter 'text'") {
		t.Errorf("%v", err)
	}
}
