package automation

import (
	"encoding/json"
	"fmt"
	"regexp"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/models"
)

func call(id, name, args string) models.Message {
	return models.Message{Role: models.AssistantRole, ToolCalls: []models.ToolCall{{ID: id, Type: "function", Function: models.FunctionCall{Name: name, Arguments: args}}}}
}

// result stores a tool result the way the agent loop does: as JSON.
func result(id string, content any) models.Message {
	raw, _ := json.Marshal(content)
	return models.Message{Role: models.ToolRole, ToolCallID: id, Content: string(raw)}
}

func TestExtractChatTraceKeepsGoalsAndSuccessfulToolsOnly(t *testing.T) {
	history := []models.Message{
		{Role: models.UserRole, Content: "fetch the price page and write prices.md"},
		call("1", models.ToolNetworkFetch, `{"url":"https://example.com/p"}`),
		result("1", map[string]string{"error": "connection refused"}),
		call("2", models.ToolNetworkFetch, `{"url":"https://example.com/p"}`),
		result("2", "<html>prices</html>"),
		call("3", models.ToolFileWrite, `{"path":"prices.md"}`),
		result("3", "ok"),
		{Role: models.AssistantRole, Content: "Done, prices.md written."},
	}
	tr := ExtractChatTrace(history, nil)
	if len(tr.Goals) != 1 || tr.Goals[0] != "fetch the price page and write prices.md" {
		t.Fatalf("goals = %v", tr.Goals)
	}
	if got := strings.Join(tr.UsedTools, ","); got != models.ToolNetworkFetch+","+models.ToolFileWrite {
		t.Fatalf("used tools = %s", got)
	}
	if len(tr.FailedTools) != 1 || tr.FailedTools[0] != models.ToolNetworkFetch {
		t.Fatalf("failed = %v", tr.FailedTools)
	}
	if tr.FinalAnswer != "Done, prices.md written." {
		t.Fatalf("final = %q", tr.FinalAnswer)
	}
	if len(tr.Calls) != 2 {
		t.Fatalf("a failed call is not a step: %d calls", len(tr.Calls))
	}
}

func TestExtractChatTraceRedactsSecretsInArguments(t *testing.T) {
	secret := "sk-" + strings.Repeat("a", 40)
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolTerminalExecute, `{"command":"curl -H 'Authorization: `+secret+`'"}`), result("1", "ok")}, nil)
	if len(tr.Calls) != 1 || strings.Contains(tr.Calls[0].Args, secret) {
		t.Fatalf("secret reached the trace: %+v", tr.Calls)
	}
}

func TestDraftDefaultsNetworkNoneWhenNoNetworkToolSucceeded(t *testing.T) {
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolFileWrite, `{}`), result("1", "ok")}, nil)
	d := DraftDefaults(tr, "My Chat Title", []string{"my-chat-title"})
	if d.NetworkGrant != models.NetworkScopeNone {
		t.Fatalf("grant = %q", d.NetworkGrant)
	}
	if d.Name != "my-chat-title-2" {
		t.Fatalf("name = %q", d.Name)
	}
	if len(d.AllowedTools) != 1 || d.AllowedTools[0] != models.ToolFileWrite {
		t.Fatalf("allowed = %v", d.AllowedTools)
	}
}

func TestDraftDefaultsInheritsNetworkWhenAFetchSucceeded(t *testing.T) {
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolNetworkFetch, `{}`), result("1", "page")}, nil)
	if d := DraftDefaults(tr, "", nil); d.NetworkGrant != models.NetworkScopeInherit || d.Name != "chat-automation" {
		t.Fatalf("defaults = %+v", d)
	}
}

func TestSuggestTrigger(t *testing.T) {
	cases := map[string]Suggestion{
		"every morning please":                  {SuggestDaily, ""},
		"do it daily":                           {SuggestDaily, ""},
		"just once":                             {SuggestManual, ""},
		"summarise each new file in inbox":      {SuggestFile, "inbox/*"},
		"when a file arrives in the reports/in": {SuggestFile, "reports/in/*"},
		"when a file arrives in ../outside":     {SuggestManual, ""},
		"I have a file in my head":              {SuggestManual, ""},
	}
	for in, want := range cases {
		if got := SuggestTrigger([]string{in}); got != want {
			t.Errorf("%q -> %+v, want %+v", in, got, want)
		}
	}
}

func TestExtractChatTraceKnowsWhenTheLastTurnFailed(t *testing.T) {
	failed := []models.Message{call("1", models.ToolFileRead, `{}`), result("1", "ok"), {Role: models.AssistantRole, Error: "model unavailable"}}
	if !ExtractChatTrace(failed, nil).LastTurnFailed {
		t.Fatal("a run failure at the end is a failed chat")
	}
	recovered := append(failed, models.Message{Role: models.AssistantRole, Content: "Done."})
	if ExtractChatTrace(recovered, nil).LastTurnFailed {
		t.Fatal("a later answer clears it")
	}
}

// A search that found nothing says "error: none found" and still worked; a denial, an unavailable tool and a skipped call did not.
func TestExtractChatTraceTellsFailureFromTextThatSaysError(t *testing.T) {
	history := []models.Message{
		call("1", models.ToolTerminalExecute, `{"command":"grep error log"}`), result("1", "error: none found"),
		call("2", models.ToolFileRead, `{}`), result("2", prompts.ToolUnavailablePrefix+"read_file is off"),
		call("3", models.ToolFileWrite, `{}`), result("3", prompts.ToolCallNotExecuted),
		call("4", models.ToolNetworkFetch, `{}`), result("4", map[string]string{"error": "Guardrail violation: blocked"}),
	}
	tr := ExtractChatTrace(history, nil)
	if len(tr.Calls) != 1 || tr.Calls[0].Tool != models.ToolTerminalExecute {
		t.Fatalf("only the grep worked: %+v", tr.Calls)
	}
	if len(tr.FailedTools) != 3 {
		t.Fatalf("failed = %v", tr.FailedTools)
	}
}

// The notices that stand in for a call the loop did not make are not steps that worked: a chat made into an automation would repeat them.
func TestExtractChatTraceDoesNotCountACallTheLoopStopped(t *testing.T) {
	for name, notice := range map[string]string{
		"stopped after its failures": fmt.Sprintf(prompts.ToolStoppedPrompt, "propose_panel"),
		"every tool ended":           prompts.ToolCallsSuppressedPrompt,
		"its drafts are spent":       fmt.Sprintf(prompts.ToolRevisionsSpentPrompt, "propose_panel"),
	} {
		tr := ExtractChatTrace([]models.Message{call("1", "propose_panel", `{}`), result("1", notice)}, nil)
		if len(tr.Calls) != 0 || len(tr.UsedTools) != 0 || len(tr.FailedTools) != 1 {
			t.Errorf("%s: %+v", name, tr)
		}
	}
}

func TestExtractChatTraceSkipsInjectedMessagesAndBoundsALongChat(t *testing.T) {
	history := []models.Message{{Role: models.UserRole, Content: "nudge"}}
	for i := 0; i < 20; i++ {
		history = append(history, models.Message{Role: models.UserRole, Content: "goal " + strings.Repeat("x", 2000)})
		history = append(history, call("c", models.ToolFileRead, `{}`), result("c", "ok"))
	}
	for i := 0; i < 30; i++ {
		history = append(history, call("d", models.ToolFileRead, `{}`), result("d", "ok"))
	}
	tr := ExtractChatTrace(history, func(m models.Message) bool { return m.Content == "nudge" })
	if len(tr.Goals) != maxTraceGoals || len(tr.Goals[0]) != traceGoalLimit || strings.HasPrefix(tr.Goals[0], "nudge") {
		t.Fatalf("goals = %d, first %d bytes", len(tr.Goals), len(tr.Goals[0]))
	}
	if len(tr.Calls) != maxTraceCalls {
		t.Fatalf("calls = %d", len(tr.Calls))
	}
}

func TestDraftDefaultsNameIsShortAndValid(t *testing.T) {
	d := DraftDefaults(ChatTrace{}, strings.Repeat("Fetch the Prices! ", 20), nil)
	if len(d.Name) > 48 || strings.HasPrefix(d.Name, "-") || strings.HasSuffix(d.Name, "-") || !regexp.MustCompile(`^[a-z0-9-]+$`).MatchString(d.Name) {
		t.Fatalf("name = %q", d.Name)
	}
}

// A question to the owner is no step of the job: an automation has nobody to answer it, and may not hold the tool.
func TestExtractChatTraceLeavesOutAQuestionToTheOwner(t *testing.T) {
	tr := ExtractChatTrace([]models.Message{
		call("1", models.ToolAskOwner, `{"question":"Which one?","choices":["a","b"]}`), result("1", "Asked."),
		call("2", models.ToolFileRead, `{}`), result("2", prompts.ToolCallNotExecutedAsked),
		call("3", models.ToolFileRead, `{}`), result("3", "text"),
	}, nil)
	if len(tr.Calls) != 1 || len(tr.UsedTools) != 1 || tr.UsedTools[0] != models.ToolFileRead {
		t.Errorf("trace = %+v", tr)
	}
}
