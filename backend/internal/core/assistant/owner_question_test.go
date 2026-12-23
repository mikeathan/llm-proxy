package assistant

import (
	"context"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

const askWhichOne = `{"question":"Which sensor do you mean?","choices":["Garden","Greenhouse"]}`

func askingProfile() profile.Profile { return profile.Profile{ID: "general", MayAsk: true} }

// askAgent is a chat agent whose model answers with the given turns, one per request; the last one repeats.
func askAgent(p profile.Profile, channel EventChannel, events *[]AgentEvent, engine *MockEngine, turns ...proxy.Message) (*Agent, *MockClient) {
	client := &MockClient{}
	client.ChatFunc = func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
		turn := turns[min(client.Calls, len(turns))-1]
		return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: turn}}}, nil
	}
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: models.ToolFileRead}}}}
	return NewAgent(client, provider, engine, AgentOptions{Logger: logging.NewNopLogger(), Profile: p, Channel: channel, MaxSteps: 5,
		WorkspaceID: "workspace-1", Observer: func(ev AgentEvent) { *events = append(*events, ev) }}), client
}

func callTurn(calls ...proxy.ToolCall) proxy.Message {
	return proxy.Message{Role: proxy.AssistantRole, ToolCalls: calls}
}

func toolCallOf(id, name, args string) proxy.ToolCall {
	return proxy.ToolCall{ID: id, Type: "function", Function: proxy.FunctionCall{Name: name, Arguments: args}}
}

// The tool exists only where someone reads the question and can answer it: a profile that may ask, in a chat somebody attends.
func TestAskOwner_Offered(t *testing.T) {
	attended := context.Background()
	for _, tc := range []struct {
		name    string
		p       profile.Profile
		channel EventChannel
		ctx     context.Context
		want    bool
	}{
		{"a chat whose profile may ask", askingProfile(), ChannelAssistant, attended, true},
		{"a connector chat: the question goes out as text", askingProfile(), ChannelAssistant, models.WithOriginConnector(attended, "telegram"), true},
		{"a profile that may not ask", profile.Profile{ID: "auditor"}, ChannelAssistant, attended, false},
		{"an unattended run", askingProfile(), ChannelAssistant, models.WithUnattendedRun(attended), false},
		{"an automation", askingProfile(), ChannelAutomation, attended, false},
	} {
		a, _ := askAgent(tc.p, tc.channel, &[]AgentEvent{}, &MockEngine{}, proxy.Message{})
		if got := a.Offers(tc.ctx, models.ToolAskOwner); got != tc.want {
			t.Errorf("%s: offered = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// Asking ends the turn: the question with its choices is the answer and stays in the history the next turn reads, and the calls after
// it do not run.
func TestAskOwner_EndsTheTurnWithTheQuestion(t *testing.T) {
	var events []AgentEvent
	engine := &MockEngine{Result: "file"}
	a, client := askAgent(askingProfile(), ChannelAssistant, &events, engine,
		callTurn(toolCallOf("c1", models.ToolAskOwner, askWhichOne), toolCallOf("c2", models.ToolFileRead, `{"path":"a.txt"}`)))
	reply, history, err := a.Execute(context.Background(), []proxy.Message{{Role: proxy.UserRole, Content: "show the sensor"}})
	if err != nil {
		t.Fatal(err)
	}
	want := "Which sensor do you mean?\n\n- Garden\n- Greenhouse"
	if reply != want || client.Calls != 1 {
		t.Fatalf("reply = %q after %d requests", reply, client.Calls)
	}
	if len(history) != 5 {
		t.Fatalf("history = %+v", history)
	}
	if last := history[4]; last.Role != proxy.AssistantRole || last.Content != want || len(last.ToolCalls) != 0 {
		t.Errorf("the question is the last message: %+v", last)
	}
	if history[2].ToolCallID != "c1" || history[3].ToolCallID != "c2" || !strings.Contains(history[3].Content, "Not executed: the owner was asked") {
		t.Errorf("every call has a result, and the one after the question says why it did not run: %+v", history[2:4])
	}
	last, ok := lastEvent(events, EventMessage).(proxy.Message)
	if !ok || last.Content != want {
		t.Errorf("the owner is shown the question: %+v", last)
	}
	if run := a.StepsRun(context.Background(), nil); run.Wanted() {
		t.Errorf("a turn that ended in a question offers no next steps: %+v", run)
	}
}

func lastEvent(events []AgentEvent, kind AgentEventType) (payload any) {
	for _, ev := range events {
		if ev.Type == kind {
			payload = ev.Payload
		}
	}
	return payload
}

// A question that cannot be shown is sent back to the model, which asks again; the owner sees only the good one.
func TestAskOwner_ABadQuestionIsAskedAgain(t *testing.T) {
	var events []AgentEvent
	a, client := askAgent(askingProfile(), ChannelAssistant, &events, &MockEngine{},
		callTurn(toolCallOf("c1", models.ToolAskOwner, `{"question":"Which one?","choices":["Garden"]}`)),
		callTurn(toolCallOf("c2", models.ToolAskOwner, askWhichOne)))
	reply, history, err := a.Execute(context.Background(), []proxy.Message{{Role: proxy.UserRole, Content: "x"}})
	if err != nil || client.Calls != 2 || !strings.HasPrefix(reply, "Which sensor") {
		t.Fatalf("reply = %q after %d requests, %v", reply, client.Calls, err)
	}
	if !strings.Contains(history[2].Content, "INVALID ARGUMENTS") || !strings.Contains(history[2].Content, "2 to 6 choices") {
		t.Errorf("the model is told what to change: %q", history[2].Content)
	}
}

func TestParseOwnerQuestion(t *testing.T) {
	long := strings.Repeat("a", 301)
	for name, tc := range map[string]struct{ args, want string }{
		"no question":        {`{"question":"  ","choices":["a","b"]}`, "question is empty"},
		"a long question":    {`{"question":"` + long + `","choices":["a","b"]}`, "300 characters"},
		"seven choices":      {`{"question":"q","choices":["1","2","3","4","5","6","7"]}`, "2 to 6 choices"},
		"a blank choice":     {`{"question":"q","choices":["a","\u202e "]}`, "choice 2 is empty"},
		"a long choice":      {`{"question":"q","choices":["a","` + long[:81] + `"]}`, "80 characters"},
		"the same one twice": {`{"question":"q","choices":["Garden"," garden "]}`, "twice"},
		"not text":           {`{"question":"q","choices":[{"a":1},{"b":2}]}`, "list of short texts"},
	} {
		if _, err := parseOwnerQuestion(tc.args); err == nil || !strings.Contains(err.Error(), tc.want) {
			t.Errorf("%s: err = %v, want %q", name, err, tc.want)
		}
	}
	q, err := parseOwnerQuestion(`{"question":"Which\n one\u202e?","choices":["  The  garden ","/srv/data","👩‍🌾 me"]}`)
	if err != nil || q.question != "Which one?" || !slices.Equal(q.choices, []string{"The garden", "/srv/data", "👩‍🌾 me"}) {
		t.Errorf("one line each, without marks that reorder or hide text: %+v, %v", q, err)
	}
}

// A plan runs its steps without a turn to end, so it never holds the question tool.
func TestAskOwner_NotInAPlan(t *testing.T) {
	ask, read := proxy.Tool{Function: proxy.FunctionSchema{Name: models.ToolAskOwner}}, proxy.Tool{Function: proxy.FunctionSchema{Name: models.ToolFileRead}}
	if got := planTools([]proxy.Tool{ask, read}); len(got) != 1 || got[0].Function.Name != models.ToolFileRead {
		t.Errorf("plan tools = %+v", got)
	}
}
