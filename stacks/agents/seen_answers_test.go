package agents

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"
)

// The owner, 2026-12-23: "do we want to ask the user for input if the model does not know what the user meant?" A server asked for a name it does not know
// answers with a question. A draft over a call the chat never made would be built on that question unread, so the model is shown the answer first.
func TestPropose_ACallTheChatHasNotSeenAnsweredIsShownFirst(t *testing.T) {
	for name, c := range map[string]struct{ tool, args string }{
		"a script": {ProposeScriptTool, `{"request":"the rain","calls":[{"tool":"mcp__home__query_device","args":{"device":"rain"}}]}`},
		"a panel":  {ProposePanelTool, `{"title":"Rain","tool":"mcp__home__query_device","args":{"device":"rain"}}`},
		"a board":  {ProposeBoardTool, `{"title":"Home","sections":[{"title":"Garden","panels":[{"title":"Rain","tool":"mcp__home__query_device","args":{"device":"rain"}},{"title":"Alert","tool":"mcp__home__query_device","args":{"device":"alert"}}]}]}`},
	} {
		s, fs := scriptEvalStack(t)
		res, err := s.CallDynamic(t.Context(), c.tool, json.RawMessage(c.args))
		if err != nil || !res.IsError || !res.Corrective || res.Card.Kind != "" || len(fs.started) != 0 {
			t.Fatalf("%s: %v %+v", name, err, res)
		}
		for _, want := range []string{`"candidates"`, "rain-sensor", "ask the owner which one", "propose again"} {
			if !strings.Contains(res.Text, want) {
				t.Errorf("%s: no %q in %s", name, want, res.Text)
			}
		}
		// It has seen the answer now, and the draft is its own decision.
		if res, err := s.CallDynamic(t.Context(), c.tool, json.RawMessage(c.args)); err != nil || strings.Contains(res.Text, "have not seen") {
			t.Errorf("%s: asked twice: %v %s", name, err, res.Text)
		}
	}
}

func TestPropose_ACallTheChatMadeIsNotShownAgain(t *testing.T) {
	s, _ := scriptEvalStack(t)
	if _, err := s.CallDynamic(t.Context(), "mcp__home__query_device", json.RawMessage(`{ "device" : "rain-sensor" }`)); err != nil {
		t.Fatal(err)
	}
	for tool, args := range map[string]string{
		ProposeScriptTool: `{"request":"x","calls":[{"tool":"mcp__home__query_device","args":{"device":"rain-sensor"}}]}`,
		ProposePanelTool:  `{"title":"Rain","tool":"mcp__home__query_device","args":{"device":"rain-sensor"}}`,
	} {
		if res, err := s.CallDynamic(t.Context(), tool, json.RawMessage(args)); err != nil || res.IsError {
			t.Errorf("%s: %v %s", tool, err, res.Text)
		}
	}
	// Nothing can be mistaken in a call that names nothing, in a source's saved read, or in a draft that says where its values are: those are checked.
	s, _ = scriptEvalStack(t)
	for tool, args := range map[string]string{
		ProposeScriptTool: `{"request":"x","calls":[{"tool":"mcp__home__list_disks"},{"tool":"source__jellyfin","args":{"read":"films"}},{"tool":"mcp__home__query_device","args":{"device":"rain-sensor"},"fields":[{"label":"State","path":"data[0].values[0].value"}]}]}`,
		ProposePanelTool:  `{"title":"Rain","pieces":[{"kind":"text","title":"Rain","tool":"mcp__home__query_device","args":{"device":"rain-sensor"},"path":"data[0].values[0].value"}]}`,
	} {
		if res, err := s.CallDynamic(t.Context(), tool, json.RawMessage(args)); err != nil || res.IsError {
			t.Errorf("%s: %v %s", tool, err, res.Text)
		}
	}
}

func TestSeenAnswers_AreBoundedAndForgotten(t *testing.T) {
	var seen seenAnswers
	now := time.Now()
	for i := range maxSeenAnswers + 5 {
		seen.add("t", json.RawMessage(fmt.Sprintf(`{"n":%d}`, i)), now)
	}
	last := json.RawMessage(fmt.Sprintf(`{"n":%d}`, maxSeenAnswers+4))
	if len(seen.at) > maxSeenAnswers || seen.has("t", json.RawMessage(`{"n":0}`), now) || !seen.has("t", last, now) {
		t.Errorf("%d kept", len(seen.at))
	}
	if seen.has("t", last, now.Add(seenFor+time.Second)) {
		t.Error("an old answer is no longer what the chat has before it")
	}
}
