// owner_question.go — the ask_owner tool: one question with a few choices, asked when a request can be read in more than one way. The agent
// owns it because asking ends the turn: the question becomes the run's answer, and the owner's next message is the reply.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"unicode"
	"unicode/utf8"

	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

const (
	maxQuestionChars = 300
	minChoices       = 2
	maxChoices       = 6
	maxChoiceChars   = 80
)

// ownerAskedResult is the ask_owner call's own result, for the model's next turn.
const ownerAskedResult = "Asked. The owner's next message is their answer: one of the choices, or their own words."

// ownerQuestion is a checked question: every part is one line.
type ownerQuestion struct {
	question string
	choices  []string
}

// text is the question as the conversation keeps it and a chat without buttons shows it. The web chat draws its buttons from this text, so
// a change here needs the same change in frontend/src/utils/assistant/ownerQuestion.ts.
func (q ownerQuestion) text() string {
	if len(q.choices) == 0 { // a question of ours for the owner's own words (tellDraftReply)
		return q.question
	}
	return q.question + "\n\n- " + strings.Join(q.choices, "\n- ")
}

// askOwnerSchema is the ask_owner tool's schema, read once from its embedded manifest.
var askOwnerSchema = sync.OnceValues(func() (proxy.Tool, error) {
	params, desc, err := tools.LoadManifestAsTool(models.CategorySystem, models.ToolAskOwner)
	if err != nil {
		return proxy.Tool{}, fmt.Errorf("load the ask_owner tool manifest: %w", err)
	}
	return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: models.ToolAskOwner, Description: desc, Parameters: params}}, nil
})

// askingProvider adds the ask_owner tool to a chat's tools. An unattended run has nobody to answer and never sees it; a profile that may not
// ask hides it (Profile.ExcludedTools).
type askingProvider struct{ ToolProvider }

func withAskOwnerTool(provider ToolProvider, channel EventChannel) ToolProvider {
	if channel != ChannelAssistant {
		return provider
	}
	return askingProvider{provider}
}

func (p askingProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	list, err := p.ToolProvider.ListTools(ctx)
	if err != nil || models.IsUnattendedRun(ctx) {
		return list, err
	}
	tool, err := askOwnerSchema()
	if err != nil {
		return list, nil // a broken manifest is a build defect the manifest tests catch; the run goes on without it
	}
	return append(slices.Clone(list), tool), nil
}

// planTools is the tools a plan may use: its steps run one after another with no turn that could end in a question.
func planTools(list []proxy.Tool) []proxy.Tool {
	return slices.DeleteFunc(slices.Clone(list), func(t proxy.Tool) bool { return t.Function.Name == models.ToolAskOwner })
}

// askOwner handles an ask_owner call: a good question is kept for handleToolTurn, which ends the turn with it, and a bad one goes back to the
// model with what to change. Either way the calls after it do not run.
func (a *Agent) askOwner(ctx context.Context, tc proxy.ToolCall, history *[]proxy.Message, mu *sync.Mutex) batchStep {
	q, err := parseOwnerQuestion(tc.Function.Arguments)
	if err != nil {
		return a.rejectInvalidToolArgs(ctx, tc, err, history, mu)
	}
	a.asked = &q
	a.notifyToolCall(tc)
	mu.Lock()
	defer mu.Unlock()
	a.appendToolResult(history, tc, ownerAskedResult)
	a.notifyToolResult(tc.ID, tc.Function.Name, ownerAskedResult)
	if t := usage.FromContext(ctx); t != nil {
		t.AddToolCall(tc.Function.Name)
	}
	return batchStep{stop: true}
}

// endWithQuestion ends the run with the question as its answer.
func (s *runSession) endWithQuestion(q ownerQuestion) (done bool, reply string, err error) {
	msg := proxy.Message{Role: proxy.AssistantRole, Content: q.text()}
	s.history = append(s.history, msg)
	s.agent.notify(EventMessage, msg)
	reply, _, err = s.completeWith(q.text())
	return true, reply, err
}

// parseOwnerQuestion reads and checks a call's arguments. Text that is too long is refused, never cut: half a question or half a choice could
// mean something else.
func parseOwnerQuestion(raw string) (ownerQuestion, error) {
	var args struct {
		Question string   `json:"question"`
		Choices  []string `json:"choices"`
	}
	if err := json.Unmarshal([]byte(raw), &args); err != nil {
		return ownerQuestion{}, errors.New("question is one text and choices is a list of short texts")
	}
	q := ownerQuestion{question: oneLine(args.Question)}
	switch {
	case q.question == "":
		return ownerQuestion{}, errors.New("the question is empty")
	case utf8.RuneCountInString(q.question) > maxQuestionChars:
		return ownerQuestion{}, fmt.Errorf("the question is longer than %d characters: ask one short question", maxQuestionChars)
	case len(args.Choices) < minChoices || len(args.Choices) > maxChoices:
		return ownerQuestion{}, fmt.Errorf("give %d to %d choices, not %d; a question without choices is asked in a normal answer", minChoices, maxChoices, len(args.Choices))
	}
	for i, choice := range args.Choices {
		choice = oneLine(choice)
		switch {
		case choice == "":
			return ownerQuestion{}, fmt.Errorf("choice %d is empty", i+1)
		case utf8.RuneCountInString(choice) > maxChoiceChars:
			return ownerQuestion{}, fmt.Errorf("choice %d is longer than %d characters: name it in a few words", i+1, maxChoiceChars)
		case slices.ContainsFunc(q.choices, func(c string) bool { return strings.EqualFold(c, choice) }):
			return ownerQuestion{}, fmt.Errorf("choice %d is there twice", i+1)
		}
		q.choices = append(q.choices, choice)
	}
	return q, nil
}

// oneLine is text on one line without control characters or the invisible marks that hide or reorder what the owner reads. The two joiners
// stay: emoji and several scripts are written with them.
func oneLine(s string) string {
	s = strings.Map(func(r rune) rune {
		switch {
		case unicode.IsSpace(r):
			return ' '
		case r == '\u200c' || r == '\u200d':
			return r
		case r == utf8.RuneError, unicode.IsControl(r), unicode.Is(unicode.Cf, r):
			return -1
		}
		return r
	}, s)
	return strings.Join(strings.Fields(s), " ")
}
