package assistant

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// A refusal that carries the answer the draft was checked against is guidance, not a failure of the tool: it neither adds to the consecutive-failure
// streak nor resets it, so a draft refused for a wrong name is not cut off by the very refusal that names the right ones (conv_20261221164624).
func TestToolFailureState_ACorrectiveRefusalMovesNeitherTheStreakNorItsReset(t *testing.T) {
	var s toolFailureState
	s.noteFailure("probe", toolFailureStreakLimit)
	s.noteFailure("probe", toolFailureStreakLimit)
	if s.noteCorrective("propose_script_source") {
		t.Fatal("one corrective refusal does not spend the tool's revisions")
	}
	if s.streak != 2 {
		t.Fatalf("the streak stays where it was: %d", s.streak)
	}
	if !s.noteFailure("probe", toolFailureStreakLimit) {
		t.Error("a plain failure after two still trips the bound at 3")
	}
}

// A tool is revised a bounded number of times: the third corrective refusal of one tool ends that tool for the run and no other.
func TestToolFailureState_TheThirdCorrectiveRefusalOfOneToolEndsThatToolOnly(t *testing.T) {
	var s toolFailureState
	for i := 1; i <= 2; i++ {
		if s.noteCorrective("propose_script_source") {
			t.Fatalf("revision %d is allowed", i)
		}
	}
	if !s.noteCorrective("propose_script_source") {
		t.Fatal("the third spends them")
	}
	directive, blocked := s.shortCircuit("propose_script_source")
	if !blocked || !strings.HasPrefix(directive, prompts.ToolRevisionsSpentPrefix) {
		t.Fatalf("the spent tool is answered with its own wording: %q %v", directive, blocked)
	}
	if strings.Contains(directive, "configuration") {
		t.Errorf("it did not fail for configuration: %q", directive)
	}
	if _, blocked := s.shortCircuit("mcp__nodeherder__query_device"); blocked {
		t.Error("another tool stays usable")
	}
	if s.suppressed {
		t.Error("the run is not suppressed")
	}
}

func TestCorrectiveRefusal_IsRecognisedWhereverItIsWrapped(t *testing.T) {
	err := &models.CorrectiveRefusal{Text: "no script was started"}
	if !errors.Is(err, models.ErrCorrectiveRefusal) || !strings.Contains(err.Error(), "no script was started") {
		t.Fatalf("%v", err)
	}
	if errors.Is(errors.New("tool execution error: x"), models.ErrCorrectiveRefusal) {
		t.Error("a plain failure is not corrective")
	}
}

// The sequence of conv_20261221164624 through the loop's own step: a probe refused, a draft refused with guidance, a probe refused, a draft refused with
// the names. The streak ends at 2, so the next draft runs; the third guidance refusal of the draft tool ends that tool alone.
func TestToolPolicy_ReplayOfTheScriptRun_CorrectiveRefusalsDoNotSuppressTheRun(t *testing.T) {
	engine := &MockEngine{}
	agent := newToolPolicyAgent(ChannelAssistant, engine)
	history := []proxy.Message{}
	var mu sync.Mutex
	step := func(tool string, err error) error {
		engine.Err = err
		_, got := agent.executeSingleToolStep(context.Background(), policyToolCall(tool), &history, &mu)
		return got
	}
	plain := errors.New("device not found")
	corrective := &models.CorrectiveRefusal{Text: "no script was started. The start of its answer: candidates Attic Room Rain Sensor"}

	_ = step("probe", plain)
	_ = step("propose", corrective)
	_ = step("probe", plain)
	if err := step("propose", corrective); !errors.Is(err, models.ErrCorrectiveRefusal) {
		t.Fatalf("the refusal comes back as it is: %v", err)
	}
	if agent.toolFailure.suppressed || agent.toolFailure.streak != 2 {
		t.Fatalf("suppressed=%v streak=%d: the refusal that names the right devices must not end the run", agent.toolFailure.suppressed, agent.toolFailure.streak)
	}
	before := engine.Calls
	if err := step("probe", nil); err != nil || engine.Calls != before+1 {
		t.Fatalf("the next call runs: %v", err)
	}
	if agent.toolFailure.streak != 0 {
		t.Errorf("a success resets the streak: %d", agent.toolFailure.streak)
	}
	_ = step("propose", corrective) // the third guidance refusal of this tool
	before = engine.Calls
	_ = step("propose", nil)
	if engine.Calls != before || !strings.Contains(lastToolContent(history), prompts.ToolRevisionsSpentPrefix) {
		t.Errorf("the spent tool is not run again: %q", lastToolContent(history))
	}
	if err := step("probe", nil); err != nil || engine.Calls != before+1 {
		t.Errorf("another tool still runs: %v", err)
	}
}
