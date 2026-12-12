package automation

import (
	"strings"
	"testing"

	"llm-proxy/models"
)

func call(id, name, args string) models.Message {
	return models.Message{Role: models.AssistantRole, ToolCalls: []models.ToolCall{{ID: id, Type: "function", Function: models.FunctionCall{Name: name, Arguments: args}}}}
}

func result(id, content string) models.Message {
	return models.Message{Role: models.ToolRole, ToolCallID: id, Content: content}
}

func TestExtractChatTraceKeepsGoalsAndSuccessfulToolsOnly(t *testing.T) {
	history := []models.Message{
		{Role: models.UserRole, Content: "fetch the price page and write prices.md"},
		call("1", models.ToolNetworkFetch, `{"url":"https://example.com/p"}`),
		result("1", "Error: connection refused"),
		call("2", models.ToolNetworkFetch, `{"url":"https://example.com/p"}`),
		result("2", "<html>prices</html>"),
		call("3", models.ToolFileWrite, `{"path":"prices.md"}`),
		result("3", "ok"),
		{Role: models.AssistantRole, Content: "Done, prices.md written."},
	}
	tr := ExtractChatTrace(history)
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
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolTerminalExecute, `{"command":"curl -H 'Authorization: `+secret+`'"}`), result("1", "ok")})
	if len(tr.Calls) != 1 || strings.Contains(tr.Calls[0].Args, secret) {
		t.Fatalf("secret reached the trace: %+v", tr.Calls)
	}
}

func TestDraftDefaultsNetworkNoneWhenNoNetworkToolSucceeded(t *testing.T) {
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolFileWrite, `{}`), result("1", "ok")})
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
	tr := ExtractChatTrace([]models.Message{call("1", models.ToolNetworkFetch, `{}`), result("1", "page")})
	if d := DraftDefaults(tr, "", nil); d.NetworkGrant != models.NetworkScopeInherit || d.Name != "chat-automation" {
		t.Fatalf("defaults = %+v", d)
	}
}

func TestSuggestTrigger(t *testing.T) {
	cases := map[string]string{"every morning please": "daily", "do it daily": "daily", "just once": "manual"}
	for in, want := range cases {
		if got := SuggestTrigger([]string{in}); got != want {
			t.Errorf("%q -> %q, want %q", in, got, want)
		}
	}
}
