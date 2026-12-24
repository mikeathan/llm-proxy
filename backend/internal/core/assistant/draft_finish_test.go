package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/assistant/profile"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

const weatherRequest = "Make a dashboard panel with today's weather"

// draftEngine refuses every draft a model writes, as the stack refused those of conv_20261223201436, and answers the code's own call with finish.
type draftEngine struct {
	finish    any
	finishErr error
	refusal   error
	first     any  // what the call before the model gives; nil leaves it to the model
	fresh     bool // every other tool answers with something new each time
	reads     int
	drafts    int
	firsts    int
	asked     []map[string]any // the arguments of the code's own calls
	cards     bool             // every draft of the model is made
	turnTakes time.Duration    // what each turn of the model takes
}

func (e *draftEngine) ExecuteTool(_ context.Context, call proxy.ToolCall) (any, error) {
	if call.Function.Name != stacksdk.ProposePanelTool {
		if e.reads++; e.fresh {
			return e.reads, nil
		}
		return `{"hours":[]}`, nil
	}
	var args map[string]any
	_ = json.Unmarshal([]byte(call.Function.Arguments), &args)
	if args[stacksdk.OwnerFirstArg] == true {
		if e.firsts++; e.first == nil {
			return "Nothing is drafted yet. What fits: weather", nil
		}
		return e.first, nil
	}
	if args[stacksdk.OwnerRequestArg] != nil {
		e.asked = append(e.asked, args)
		return e.finish, e.finishErr
	}
	e.drafts++
	if e.cards {
		return draftCard, nil
	}
	if e.refusal != nil {
		return "read this first", e.refusal
	}
	return "refused", errors.New("a panel has 1 to 8 pieces")
}

func replyCard(t *testing.T, text string, choices ...string) models.ToolCardResult {
	t.Helper()
	data, err := json.Marshal(stacksdk.DraftReply{Text: text, Choices: choices})
	if err != nil {
		t.Fatal(err)
	}
	return models.ToolCardResult{Text: "nothing was drafted", Kind: stacksdk.DraftReplyCard, Data: data}
}

type draftRun struct {
	reply   string
	history []proxy.Message
	events  []AgentEvent
	calls   int
}

// runDraft runs the real loop with a model that answers with the given turns, the last one repeated.
func runDraft(t *testing.T, ctx context.Context, p profile.Profile, engine *draftEngine, history []proxy.Message, turns ...proxy.Message) draftRun {
	t.Helper()
	var run draftRun
	client := &MockClient{}
	client.ChatFunc = func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
		return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: turns[min(client.Calls, len(turns))-1]}}}, nil
	}
	provider := &MockProvider{}
	for _, name := range []string{stacksdk.ProposePanelTool, models.ToolWeather, "mcp__home__list", models.ToolFileRead, models.ToolDirectoryList, models.ToolTerminalExecute, models.ToolMemorySearch, models.ToolDiskUsage} {
		provider.Tools = append(provider.Tools, proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name}})
	}
	a := NewAgent(client, provider, engine, AgentOptions{Logger: logging.NewNopLogger(), Profile: p, Channel: ChannelAssistant, MaxSteps: 12,
		WorkspaceID: "workspace-1", Observer: func(ev AgentEvent) { run.events = append(run.events, ev) }})
	clock := time.Now()
	a.now = func() time.Time { clock = clock.Add(engine.turnTakes); return clock } // read before and after a turn
	var err error
	if run.reply, run.history, err = a.Execute(ctx, history); err != nil {
		t.Fatal(err)
	}
	run.calls = client.Calls
	return run
}

func said(text string) []proxy.Message {
	return []proxy.Message{{Role: proxy.UserRole, Content: text}}
}

func draftTurn(n int) proxy.Message {
	id := string(rune('a' + n))
	return callTurn(toolCallOf(id, stacksdk.ProposePanelTool, `{"title":"Weather `+id+`"}`))
}

func claimTurn() proxy.Message { return proxy.Message{Role: proxy.AssistantRole, Content: claimed} }

func (r draftRun) cards() (n int) {
	for _, ev := range r.events {
		if ev.Type == EventToolCard {
			n++
		}
	}
	return n
}

// The chat of conv_20261223201436: draft after draft refused, then other tools, then "it is on your dashboard". The code makes the card after the second.
func TestExecute_APanelTheModelCannotDraftIsMade(t *testing.T) {
	engine := &draftEngine{finish: draftCard}
	run := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), draftTurn(0), draftTurn(1), callTurn(toolCallOf("m", "mcp__home__list", `{}`)), claimTurn())
	if run.reply != prompts.PanelReady || run.cards() != 1 || engine.drafts != 2 || run.calls != 2 {
		t.Fatalf("%q, %d cards, %d drafts, %d requests", run.reply, run.cards(), engine.drafts, run.calls)
	}
	if engine.asked[0][stacksdk.OwnerRequestArg] != weatherRequest {
		t.Errorf("the owner's own words are used: %v", engine.asked[0])
	}
	if last := run.history[len(run.history)-1]; last.Content != run.reply || strings.Contains(last.Content, "created your") {
		t.Errorf("%+v", last)
	}
}

func TestExecute_EveryWayToMakeNoPanelEndsInOne(t *testing.T) {
	first := proxy.Message{Role: proxy.AssistantRole, Content: "I have made the panel. Anything else?"}
	for name, turns := range map[string][]proxy.Message{
		"a claim with no call at all":              {first},
		"a claim after another tool":               {callTurn(toolCallOf("w", models.ToolWeather, `{}`)), claimTurn()},
		"a claim after one refusal and the nudge":  {draftTurn(0), claimTurn(), claimTurn()},
		"the same bad draft again and again":       {draftTurn(0)},
		"one refusal, then going round in circles": {draftTurn(0), callTurn(toolCallOf("m", "mcp__home__list", `{}`))},
	} {
		for _, answerFirst := range []bool{true, false} {
			p := askingProfile()
			p.AnswerFirst = answerFirst
			run := runDraft(t, t.Context(), p, &draftEngine{finish: draftCard}, said(weatherRequest), turns...)
			if run.reply != prompts.PanelReady || run.cards() != 1 {
				t.Errorf("%s (answer first %v): %q, %d cards", name, answerFirst, run.reply, run.cards())
			}
		}
	}
}

// A model server that fails takes the layout with it and not the panel.
func TestExecute_AFailingModelStillLeavesAPanel(t *testing.T) {
	client := &MockClient{ChatFunc: func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
		return nil, errors.New("the model server is gone")
	}}
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: stacksdk.ProposePanelTool}}}}
	a := NewAgent(client, provider, &draftEngine{finish: draftCard}, AgentOptions{Logger: logging.NewNopLogger(), Profile: askingProfile(), Channel: ChannelAssistant, MaxSteps: 5})
	if reply, _, err := a.Execute(t.Context(), said(weatherRequest)); err != nil || reply != prompts.PanelReady {
		t.Errorf("%q %v", reply, err)
	}
	if _, _, err := a.Execute(t.Context(), said("what is the weather")); err == nil {
		t.Error("any other run fails as it did")
	}
}

// Nine chats of 2026-12-24 said "I could not find the tv socket" while the model server was down: the owner is told of the failure, and is not asked about words nobody read.
func TestExecute_AQuestionDoesNotHideAFailingModel(t *testing.T) {
	question := replyCard(t, "I could not find “tv socket”. What should the panel show?", "Weather", "This computer")
	gone := errors.New("the model server is gone")
	provider := &MockProvider{Tools: []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: stacksdk.ProposePanelTool}}}}
	client := &MockClient{}
	run := func(turns ...proxy.Message) (string, error) {
		client.Calls = 0
		client.ChatFunc = func(context.Context, proxy.ChatRequest) (*proxy.ChatResponse, error) {
			if client.Calls > len(turns) {
				return nil, gone
			}
			return &proxy.ChatResponse{Choices: []proxy.Choice{{Message: turns[client.Calls-1]}}}, nil
		}
		a := NewAgent(client, provider, &draftEngine{finish: question}, AgentOptions{Logger: logging.NewNopLogger(), Profile: askingProfile(), Channel: ChannelAssistant, MaxSteps: 5})
		reply, _, err := a.Execute(t.Context(), said("Make a panel with the tv socket power"))
		return reply, err
	}
	if reply, err := run(); err == nil || !strings.Contains(err.Error(), gone.Error()) {
		t.Errorf("a model that never answered: %q %v", reply, err)
	}
	if reply, err := run(draftTurn(0)); err != nil || !strings.Contains(reply, "tv socket") {
		t.Errorf("a model that tried and then failed: %q %v", reply, err)
	}
}

// An answer the model is shown first counts as no refusal, and three of them end its tries.
func TestExecute_ADraftToReadFirstIsNoRefusal(t *testing.T) {
	engine := &draftEngine{finish: draftCard, refusal: &models.CorrectiveRefusal{Text: "read this first"}}
	run := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), draftTurn(0), draftTurn(1), draftTurn(2), draftTurn(3), claimTurn())
	if engine.drafts < 3 || run.reply != prompts.PanelReady {
		t.Errorf("%d drafts, %q", engine.drafts, run.reply)
	}
}

func TestExecute_WhatTheWordsDoNotSettleIsAskedWithButtons(t *testing.T) {
	question := replyCard(t, "What should the panel show?", "Weather", "jellyfin: counts")
	run := runDraft(t, t.Context(), askingProfile(), &draftEngine{finish: question}, said("Make me a dashboard panel"), claimTurn())
	if run.reply != "What should the panel show?\n\n- Weather\n- jellyfin: counts" || run.cards() != 0 {
		t.Fatalf("%q", run.reply)
	}
	if !slices.ContainsFunc(run.events, func(ev AgentEvent) bool {
		tc, ok := ev.Payload.(proxy.ToolCall)
		return ev.Type == EventToolCall && ok && tc.Function.Name == models.ToolAskOwner
	}) {
		t.Error("the chat draws its buttons from the ask_owner step")
	}

	// The choice is pressed, and the model fails again: the request and the answer both reach the code's call.
	engine := &draftEngine{finish: draftCard}
	next := append(run.history, proxy.Message{Role: proxy.UserRole, Content: "jellyfin: counts"})
	if run = runDraft(t, t.Context(), askingProfile(), engine, next, draftTurn(5), draftTurn(6)); run.reply != prompts.PanelReady {
		t.Fatalf("%q", run.reply)
	}
	if got := engine.asked[0]; got[stacksdk.OwnerRequestArg] != "Make me a dashboard panel" || !slices.Equal(got[stacksdk.OwnerAnswersArg].([]any), []any{"jellyfin: counts"}) {
		t.Errorf("%v", got)
	}
}

func TestExecute_AQuestionForTheOwnersOwnWordsIsPlainText(t *testing.T) {
	run := runDraft(t, t.Context(), askingProfile(), &draftEngine{finish: replyCard(t, "“air” needs a value first (city). What should it be?")}, said("a panel of the air"), claimTurn())
	if !strings.HasSuffix(run.reply, "What should it be?") {
		t.Fatalf("%q", run.reply)
	}
	if request, answers := ownerWords(append(run.history, said("Athens")...), ""); request != "a panel of the air" || !slices.Equal(answers, []string{"Athens"}) {
		t.Errorf("%q %v", request, answers)
	}
}

// Where the code cannot make it either, the run ends as before: the model's words with our own line under them.
func TestExecute_APanelNobodyCanMakeIsSaidPlainly(t *testing.T) {
	run := runDraft(t, t.Context(), askingProfile(), &draftEngine{finish: "no", finishErr: errors.New("the module is off")}, said(weatherRequest), draftTurn(0), draftTurn(1), claimTurn())
	if !strings.HasSuffix(run.reply, prompts.NothingDraftedNotice(stacksdk.ProposePanelTool)) || run.cards() != 0 {
		t.Errorf("%q", run.reply)
	}
}

func TestExecute_TheCodeKeepsOutOfOtherRuns(t *testing.T) {
	answer := proxy.Message{Role: proxy.AssistantRole, Content: "It is 9 degrees and cloudy at your place."}
	for name, tc := range map[string]struct {
		ctx     context.Context
		request string
		turns   []proxy.Message
	}{
		"another question":        {t.Context(), "How do dashboard panels work?", []proxy.Message{answer}},
		"nobody is there":         {models.WithUnattendedRun(t.Context()), weatherRequest, []proxy.Message{answer}},
		"a connector's chat":      {models.WithOriginConnector(t.Context(), "telegram"), weatherRequest, []proxy.Message{answer}},
		"a change of a saved one": {t.Context(), "Show humidity on my weather panel", []proxy.Message{callTurn(toolCallOf("r", stacksdk.ProposePanelTool, `{"replaces":"weather"}`)), answer}},
	} {
		engine := &draftEngine{finish: draftCard}
		if run := runDraft(t, tc.ctx, askingProfile(), engine, said(tc.request), tc.turns...); len(engine.asked) != 0 || run.cards() != 0 {
			t.Errorf("%s: %q", name, run.reply)
		}
	}
	engine := &draftEngine{finish: replyCard(t, "Which?", "a", "b")}
	run := runDraft(t, t.Context(), profile.Profile{ID: "auditor"}, engine, said(weatherRequest), draftTurn(0), draftTurn(1), claimTurn())
	if strings.Contains(run.reply, "Which?") || !strings.Contains(run.reply, "Nothing was drafted") {
		t.Errorf("a profile that may not ask does not: %q", run.reply)
	}
}

func TestAsksForPanel(t *testing.T) {
	for message, want := range map[string]bool{
		weatherRequest: true, "make me a dashboard panel": true, "Can you please add a weather panel to my dashboard?": true, "I want a board with CPU and weather": true,
		"I'd like to have a panel of my films": true, "a panel with the weather": true, "set up a dashboard for the garden": true, "Hi! Build a small, simple panel for the weather.": true,
		"Add the weather to my dashboard": true, "Put today's weather on the dashboard": true, "make weather panel": true, "Create another board of my servers": true,

		"How do I make a panel?": false, "What does my dashboard show?": false, "make a script over jellyfin": false, "Delete the weather panel": false,
		"Is there a panel for this?": false, "Make tea. My dashboard is broken": false, "have a look at my dashboard": false, "Give me an overview of my dashboard": false,
		"Add a row to the weather panel": false, "Put the weather panel first on my dashboard": false, "make the weather panel bigger": false, "Make a script for my dashboard": false,
		"Show me what is on my dashboard panel": false, "Don't make a panel": false, "": false,
	} {
		if got := asksForPanel(message); got != want {
			t.Errorf("%q: %v", message, got)
		}
	}
}

// Words that leave nothing open need no model at all.
func TestExecute_APanelTheWordsNameIsThereBeforeTheModel(t *testing.T) {
	engine := &draftEngine{first: draftCard}
	run := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), claimTurn())
	if run.reply != prompts.PanelReady || run.cards() != 1 || run.calls != 0 {
		t.Fatalf("%q, %d cards, %d requests", run.reply, run.cards(), run.calls)
	}
	engine = &draftEngine{first: replyCard(t, "What should the panel show?", "Weather", "Machine")}
	if run = runDraft(t, t.Context(), askingProfile(), engine, said("Make me a dashboard panel"), claimTurn()); run.calls != 0 || !strings.HasPrefix(run.reply, "What should") {
		t.Errorf("%q after %d requests", run.reply, run.calls)
	}
	engine = &draftEngine{first: replyCard(t, "What should the panel show?", "Weather", "Machine")}
	if run = runDraft(t, t.Context(), profile.Profile{ID: "auditor", AnswerFirst: true}, engine, said("Make me a dashboard panel"), claimTurn()); run.calls == 0 {
		t.Error("a profile that may not ask goes on with its model")
	}
}

// What the words leave open is for the model, which reads what fits them first.
func TestExecute_AModelStartsWithWhatFits(t *testing.T) {
	engine := &draftEngine{finish: draftCard}
	run := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), draftTurn(0), draftTurn(1))
	if engine.firsts != 1 || !strings.Contains(run.history[2].Content, "What fits: weather") {
		t.Errorf("%d, %+v", engine.firsts, run.history[2])
	}
	engine = &draftEngine{}
	runDraft(t, t.Context(), askingProfile(), engine, said("How do dashboard panels work?"), proxy.Message{Role: proxy.AssistantRole, Content: "They show the readings of a tool."})
	if engine.firsts != 0 {
		t.Error("nobody asked for a panel")
	}
}

func TestOwnerWords(t *testing.T) {
	history := []proxy.Message{
		{Role: proxy.UserRole, Content: "what is the weather"}, {Role: proxy.AssistantRole, Content: "Cloudy."},
		{Role: proxy.UserRole, Content: "make a panel"}, callTurn(toolCallOf("q", models.ToolAskOwner, askWhichOne)), {Role: proxy.ToolRole, Content: "asked", ToolCallID: "q"},
		{Role: proxy.AssistantRole, Content: "Which?"}, {Role: proxy.UserRole, Content: "Garden\n\n[local time 21:00]"},
	}
	request, answers := ownerWords(history, "Garden")
	if request != "make a panel" || !slices.Equal(answers, []string{"Garden"}) {
		t.Errorf("%q %q", request, answers)
	}
	if request, answers = ownerWords(nil, ""); request != "" || len(answers) != 0 {
		t.Errorf("%q %q", request, answers)
	}
}

func TestFinishDraft_ThePanelJobNeedsNoWordForIt(t *testing.T) {
	s := draftSession(t)
	s.agent.job = toolpolicy.JobPanel
	if !s.wantsPanel() {
		t.Error("/panel weather asks for a panel")
	}
}

// The owner may answer our question with something else altogether, and then the model's answer to that stands.
func TestExecute_AnAnswerAboutSomethingElseIsLeftToTheModel(t *testing.T) {
	asked := append(said("Make me a dashboard panel"), callTurn(toolCallOf("q", models.ToolAskOwner, askWhichOne)), proxy.Message{Role: proxy.ToolRole, Content: "asked", ToolCallID: "q"},
		proxy.Message{Role: proxy.AssistantRole, Content: "Which?"})
	answer := proxy.Message{Role: proxy.AssistantRole, Content: "I will remind you at six to call your mother."}
	for _, message := range []string{"Remind me at six to call my mother", "never mind", "No."} {
		engine := &draftEngine{finish: replyCard(t, "What should the panel show?", "a", "b")}
		run := runDraft(t, t.Context(), askingProfile(), engine, append(slices.Clone(asked), said(message)...), answer)
		if !strings.HasPrefix(run.reply, answer.Content) || len(engine.asked) != 0 {
			t.Errorf("%q: %q", message, run.reply)
		}
	}
}

func TestExecute_TheCodesOwnCallsNeverShareAnID(t *testing.T) {
	first := runDraft(t, t.Context(), askingProfile(), &draftEngine{first: draftCard}, said(weatherRequest), claimTurn())
	again := runDraft(t, t.Context(), askingProfile(), &draftEngine{first: draftCard}, append(first.history, said(weatherRequest)...), claimTurn())
	ids := map[string]bool{}
	for _, m := range again.history {
		for _, tc := range m.ToolCalls {
			if ids[tc.ID] {
				t.Errorf("%s twice", tc.ID)
			}
			ids[tc.ID] = true
		}
	}
	if len(ids) != 2 {
		t.Errorf("%v", ids)
	}
}

// "Show only the temperature" after a card of ours is made from the words behind that card, and is not asked of the model.
func TestExecute_LessOfOurOwnCardNeedsNoModel(t *testing.T) {
	engine := &draftEngine{first: draftCard}
	history := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), claimTurn()).history
	for range 2 { // and less of that again
		history = append(history, proxy.Message{Role: proxy.UserRole, Content: "show only the temperature"})
		run := runDraft(t, t.Context(), askingProfile(), engine, history, claimTurn())
		if run.reply != prompts.PanelReady || run.calls != 0 {
			t.Fatalf("%q after %d requests", run.reply, run.calls)
		}
		history = run.history
		call := history[len(history)-3].ToolCalls[0].Function.Arguments
		if !strings.Contains(call, `"owner_request":"`+weatherRequest) || !strings.Contains(call, `"owner_change":"show only the temperature"`) {
			t.Fatalf("%s", call)
		}
	}
	// What the words do not settle is the model's, and its text answer stands: no panel was asked for.
	engine = &draftEngine{finish: draftCard}
	answer := proxy.Message{Role: proxy.AssistantRole, Content: "It is 12 degrees."}
	if run := runDraft(t, t.Context(), askingProfile(), engine, history, answer); run.calls == 0 || len(engine.asked) != 0 || !strings.HasPrefix(run.reply, answer.Content) {
		t.Errorf("%q, %d own calls", run.reply, len(engine.asked))
	}
	// A card that the model made, or a chat with none, is not known here.
	for _, before := range [][]proxy.Message{nil, append(said(weatherRequest), draftTurn(0), proxy.Message{Role: proxy.ToolRole, ToolCallID: "a", Content: "ok"}, proxy.Message{Role: proxy.AssistantRole, Content: "Done."})} {
		engine = &draftEngine{first: draftCard}
		runDraft(t, t.Context(), askingProfile(), engine, append(before, said("show only the temperature")...), answer)
		if engine.firsts != 0 {
			t.Error("the words behind it are not known")
		}
	}
}

func TestAsksForLess(t *testing.T) {
	for message, want := range map[string]bool{
		"show only the temperature": true, "Only the temperature, please": true, "can you just show the wind?": true, "I want only the wind": true, "keep only the rain": true,
		"what is only the temperature": false, "I just added it, thanks": false, "show the temperature": false, "why only the wind?": false, "": false,
	} {
		if got := asksForLess(message); got != want {
			t.Errorf("%q: %v", message, got)
		}
	}
}

// Device ids of a server tried one by one, each with the same answer: after a few the owner is asked.
func TestExecute_GoingRoundOtherToolsForNothingEndsInTheQuestion(t *testing.T) {
	engine := &draftEngine{finish: replyCard(t, "I could not find “garden humidity” in what a panel can read here. What should the panel show?", "Weather", "Machine")}
	var turns []proxy.Message
	for i := range 10 {
		id := string(rune('a' + i))
		turns = append(turns, callTurn(toolCallOf(id, "mcp__home__list", `{"device":"`+id+`"}`)))
	}
	run := runDraft(t, t.Context(), askingProfile(), engine, said("Make a panel with the garden humidity"), turns...)
	if run.calls != maxIdleReads+1 || !strings.HasPrefix(run.reply, "I could not find") {
		t.Errorf("%q after %d requests", run.reply, run.calls)
	}
	// The same tour in a run that was asked for something else is none of this.
	engine = &draftEngine{finish: draftCard}
	if run = runDraft(t, t.Context(), askingProfile(), engine, said("Find the garden sensor"), append(turns, proxy.Message{Role: proxy.AssistantRole, Content: "There is none."})...); len(engine.asked) != 0 {
		t.Errorf("%q", run.reply)
	}
}

// A real tour (LFM2.5 24B, 2026-12-24): a panel of a library's size, which no source has. Every answer was new, and it went on for seven minutes.
func TestExecute_LookingThroughFilesForAPanelEndsInTheQuestion(t *testing.T) {
	tour := func() (turns []proxy.Message) {
		for i, tool := range []string{"list_directory", "execute_terminal_command", "read_file", "execute_terminal_command", "disk_usage", "memory_search", "memory_search", "read_file"} {
			id := string(rune('a' + i))
			turns = append(turns, callTurn(toolCallOf(id, tool, `{"path":"`+id+`","command":"ls `+id+`"}`)))
		}
		return append(turns, proxy.Message{Role: proxy.AssistantRole, Content: "Done."})
	}
	engine := &draftEngine{fresh: true, finish: replyCard(t, "Which of these should the panel show?", "Weather", "Machine")}
	run := runDraft(t, t.Context(), askingProfile(), engine, said("Make a dashboard panel with the total size of my library"), tour()...)
	if run.calls != maxIdleReads || !strings.HasPrefix(run.reply, "Which of these") {
		t.Errorf("%q after %d requests", run.reply, run.calls)
	}
	// Work in files that ends in a panel is left to go on.
	engine = &draftEngine{fresh: true, finish: draftCard}
	if run = runDraft(t, t.Context(), askingProfile(), engine, said("Fix the bug in tools/sum.py, then make a panel with the weather"), tour()...); run.calls <= maxIdleReads {
		t.Errorf("cut off after %d requests: %q", run.calls, run.reply)
	}
}

// Every answer is new and no draft is refused, so only the time says that the model goes round (five to nine minutes, 2026-12-24).
func TestExecute_APanelThatTakesTooLongIsSettled(t *testing.T) {
	read := func(n int) proxy.Message {
		return callTurn(toolCallOf(string(rune('a'+n)), "mcp__home__list", `{"page":`+string(rune('0'+n))+`}`))
	}
	reads := []proxy.Message{read(0), read(1), read(2), read(3), read(4), {Role: proxy.AssistantRole, Content: "Done."}}
	engine := &draftEngine{fresh: true, finish: replyCard(t, "Which of these should the panel show?", "Weather", "Machine"), turnTakes: time.Minute}
	run := runDraft(t, t.Context(), askingProfile(), engine, said("Make a dashboard panel with the garden pollen"), reads...)
	if run.calls != 4 || !strings.HasPrefix(run.reply, "Which of these") {
		t.Errorf("the first turn is free, three more are the time there is: %q after %d", run.reply, run.calls)
	}
	engine = &draftEngine{fresh: true, finish: draftCard, turnTakes: 10 * time.Second}
	if run = runDraft(t, t.Context(), askingProfile(), engine, said("Make a dashboard panel with the garden pollen"), reads...); run.calls <= 4 {
		t.Errorf("a quick model is cut off after %d", run.calls)
	}
	engine = &draftEngine{fresh: true, turnTakes: time.Minute}
	if run = runDraft(t, t.Context(), askingProfile(), engine, said("Read me the list of devices at home"), reads...); run.reply != "Done." {
		t.Errorf("a run for no panel has no such time: %q", run.reply)
	}
}

func TestExecute_ACardThatIsChangedForTooLongStands(t *testing.T) {
	drafts := []proxy.Message{draftTurn(0), draftTurn(1), draftTurn(2), draftTurn(3), draftTurn(4), claimTurn()}
	engine := &draftEngine{cards: true, turnTakes: time.Minute}
	run := runDraft(t, t.Context(), askingProfile(), engine, said("Make a dashboard panel with the garden pollen"), drafts...)
	if run.reply != prompts.PanelAsLastDrafted || run.calls != 4 || len(engine.asked) != 0 {
		t.Errorf("%q after %d requests, asked %v", run.reply, run.calls, engine.asked)
	}
	engine = &draftEngine{cards: true, fresh: true, turnTakes: 2 * time.Minute}
	run = runDraft(t, t.Context(), askingProfile(), engine, said("Make a dashboard panel with the garden pollen"), callTurn(toolCallOf("l", "mcp__home__list", `{}`)), draftTurn(0), claimTurn())
	if !strings.HasPrefix(run.reply, claimed) {
		t.Errorf("one card, and the model has its last word: %q", run.reply)
	}
}

func TestDraftOutcome_AsideReads(t *testing.T) {
	var d draftOutcome
	for i, c := range []struct {
		tool string
		want int
	}{{"read_file", 1}, {"memory_search", 2}, {"mcp__home__query", 0}, {"execute_terminal_command", 1}, {"weather", 0}} {
		d.noteTry(c.tool)
		if d.note(toolCallOf("c", c.tool, "{}"), i, nil); d.asideReads() != c.want {
			t.Errorf("%s: %d, want %d", c.tool, d.asideReads(), c.want)
		}
	}
}

func TestDraftOutcome_IdleReads(t *testing.T) {
	var d draftOutcome
	read := func(id, answer string, err error) int {
		d.note(toolCallOf("c", "mcp__home__query", `{"device":"`+id+`"}`), answer, err)
		return d.idleReads()
	}
	for i, id := range []string{"kitchen", "hall", "shed"} {
		if n := read(id, "there is no device "+id, nil); n != i {
			t.Errorf("%s: %d", id, n)
		}
	}
	if n := read("attic", "", errors.New("no such device")); n != 3 {
		t.Errorf("a failure tells nothing new: %d", n)
	}
	if n := read("garden", `{"humidity":71}`, nil); n != 0 {
		t.Errorf("something new starts the count again: %d", n)
	}
}

// The calls that told the model something go with the owner's words, for the panel may be one of them.
func TestExecute_WhatTheModelReadGoesWithTheLastTry(t *testing.T) {
	engine := &draftEngine{finish: draftCard}
	runDraft(t, t.Context(), askingProfile(), engine, said("Make a panel with the garden humidity"), callTurn(toolCallOf("m", "mcp__home__list", `{"device":"garden"}`)), draftTurn(0), draftTurn(1))
	if raw, err := json.Marshal(engine.asked[0][stacksdk.OwnerSeenArg]); err != nil || string(raw) != `[{"args":{"device":"garden"},"tool":"mcp__home__list"}]` {
		t.Errorf("%s %v", raw, err)
	}
}

// conv_h3_6493_1 of 2026-12-23: three drafts to correct, then the tool was closed and called seven times more.
func TestExecute_AClosedDraftingToolEndsInTheCodesOwnTry(t *testing.T) {
	engine := &draftEngine{finish: draftCard, refusal: models.ErrCorrectiveRefusal}
	run := runDraft(t, t.Context(), askingProfile(), engine, said(weatherRequest), draftTurn(0), draftTurn(1), draftTurn(2), draftTurn(3), draftTurn(4), draftTurn(5), claimTurn())
	if run.reply != prompts.PanelReady || run.calls != revisionsPerTool+1 || run.cards() != 1 {
		t.Errorf("%q after %d requests, %d cards", run.reply, run.calls, run.cards())
	}
}

// A share of two readings is built as a script: the last message says so, and never that a panel is ready.
func TestExecute_AValueToWorkOutEndsOnTheScriptsCard(t *testing.T) {
	engine := &draftEngine{finish: models.ToolCardResult{Text: "being built", Kind: stacksdk.DraftScriptCard, Data: json.RawMessage(`{"build":"b1"}`)}}
	run := runDraft(t, t.Context(), askingProfile(), engine, said("Make a panel with the free space of each folder as a share of its disk"), draftTurn(0), draftTurn(1), claimTurn())
	if run.reply != prompts.ScriptBuilding || run.cards() != 1 || run.calls != 2 {
		t.Errorf("%q, %d cards, %d requests", run.reply, run.cards(), run.calls)
	}
}

// Two chats of 2026-12-24 were told that the tv socket was not found, with its call in the drafts that were refused.
func TestExecute_TheCallsOfARefusedDraftAreHandedOn(t *testing.T) {
	engine := &draftEngine{finish: draftCard}
	draft := func(id, args string) proxy.Message { return callTurn(toolCallOf(id, stacksdk.ProposePanelTool, args)) }
	piece := `{"kind":"number","tool":"mcp__home__query","args":{"target":"tv"},"path":"x"}`
	runDraft(t, t.Context(), askingProfile(), engine, said("Make a panel with the tv socket power"),
		draft("a", `{"title":"TV","pieces":[`+piece+`,`+piece+`]}`), draft("b", `{"title":"TV","tool":"mcp__home__query","args":{"target":"lamp"},"pieces":"none"}`), claimTurn())
	got, _ := json.Marshal(engine.asked[0][stacksdk.OwnerSeenArg])
	if want := `[{"args":{"target":"tv"},"tool":"mcp__home__query"}]`; string(got) != want {
		t.Errorf("%s, want %s", got, want)
	}
}
