package assistant

import (
	"context"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

func repairTool(name string, props map[string]any, required ...any) proxy.Tool {
	return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name, Parameters: map[string]any{"type": "object", "required": required, "properties": props}}}
}

func typed(typ string) map[string]any { return map[string]any{"type": typ} }

// runOne runs one call through the loop's own path and returns what the tool was given ("" when it did not run) and the model's answer.
func runOne(t *testing.T, a *Agent, tool proxy.Tool, args string) (given, answer string) {
	t.Helper()
	engine := &recordingEngine{}
	a.deps.Engine = engine
	history := []proxy.Message{}
	msg := proxy.Message{Role: proxy.AssistantRole, ToolCalls: []proxy.ToolCall{{ID: "1", Type: "function", Function: proxy.FunctionCall{Name: tool.Function.Name, Arguments: args}}}}
	if _, err := a.processToolCalls(context.Background(), msg, &history, []proxy.Tool{tool}); err != nil {
		t.Fatal(err)
	}
	return engine.args, lastToolContent(history)
}

// ADR-0173: the one gate every tool of every kind passes repairs a call that can mean one thing, and the tool gets that call.
func TestProcessToolCalls_ACallThatCanMeanOneThingRunsWhateverTheTool(t *testing.T) {
	a := newToolPolicyAgent(ChannelAssistant, &MockEngine{})
	list := map[string]any{"type": "array", "items": typed("string")}
	for name, c := range map[string]struct {
		tool       proxy.Tool
		args, want string
	}{
		"built-in":            {repairTool("remember", map[string]any{"tags": list}), `{"tags":"garden"}`, `{"tags":["garden"]}`},
		"built-in, ordered":   {repairTool("remember", nil), `{"title":["a"]}`, `{"title":"a"}`},
		"MCP server":          {repairTool("mcp__home__query", map[string]any{"device": typed("string"), "last": map[string]any{"anyOf": []any{typed("integer"), typed("null")}}}), `{"device":["lamp"],"last":"5"}`, `{"device":"lamp","last":5}`},
		"source":              {repairTool("source__media", map[string]any{"read": typed("string"), "limit": typed("integer")}), `{"read":"films","limit":null}`, `{"read":"films"}`},
		"quotes and a list":   {repairTool("note", map[string]any{"text": typed("string"), "tags": list}), `{"text":"say "hi" now","tags":"x"}`, `{"text":"say \"hi\" now","tags":["x"]}`},
		"the call as a text":  {repairTool("note", map[string]any{"text": typed("string")}, "text"), `"{\"text\":\"a\"}"`, `{"text":"a"}`},
		"two readings, as is": {repairTool("note", map[string]any{"tags": list}), `{"tags":"a, b"}`, `{"tags":"a, b"}`},
	} {
		if name == "built-in, ordered" { // a built-in tool holds its properties in authored order, not in a plain map
			c.tool.Function.Parameters.(map[string]any)["properties"] = models.OrderedByRequired(map[string]any{"title": typed("string")}, nil)
		}
		if got, answer := runOne(t, a, c.tool, c.args); got != c.want {
			t.Errorf("%s: the tool was given %q, want %q (%s)", name, got, c.want, answer)
		}
	}
}

// The guardrails judge the call that runs: what they block written rightly, they block when it had to be repaired, and what they judge is not repaired.
func TestProcessToolCalls_TheGuardrailsJudgeTheRepairedCall(t *testing.T) {
	a := newBatchAgent(ChannelAutomation, &MockEngine{})
	secret := repairTool("note", map[string]any{"tags": map[string]any{"type": "array", "items": typed("string")}})
	for name, args := range map[string]string{"right": `{"tags":["AKIA1234567890123456"]}`, "repaired": `{"tags":"AKIA1234567890123456"}`} {
		if got, answer := runOne(t, a, secret, args); got != "" {
			t.Errorf("%s: a secret must not reach the tool: %q %s", name, got, answer)
		}
	}
	a.deps.Guardrails = guardrails.NewGuardrailEngine(func() models.AgentGuardrailsConfig {
		return models.AgentGuardrailsConfig{FileSystem: models.FileSystemGuardrailsConfig{Enabled: true, AllowedExtensions: []string{".md"}}}
	}, storage.NewPathResolver("", "", ""), nil, nil)
	write := repairTool(models.ToolFileWrite, map[string]any{"path": typed("string"), "content": typed("string")}, "path", "content")
	for name, args := range map[string]string{
		"outside, right":    `{"path":"/etc/passwd","content":"x"}`,
		"outside, repaired": `{"path":"/etc/passwd","content":["x"]}`,
		"a listed path":     `{"path":["/etc/passwd"],"content":"x"}`,
		"a path twice":      `{"path":"a.md","Path":"/etc/passwd","content":["x"]}`,
	} {
		if got, answer := runOne(t, a, write, args); got != "" {
			t.Errorf("%s: the write must not run: %q %s", name, got, answer)
		}
	}
}

// Told one fault at a time a model spends its tries on them one by one.
func TestValidateToolArgs_NamesEveryMissingArgumentAtOnce(t *testing.T) {
	list := []proxy.Tool{repairTool("note", map[string]any{"a": typed("string"), "b": typed("string"), "c": typed("integer"), "d": map[string]any{"type": []any{"string", "null"}}}, "a", "b", "c", "d")}
	_, _, err := validateToolArgs(proxy.ToolCall{Function: proxy.FunctionCall{Name: "note", Arguments: `{"b":" ","c":null,"d":null}`}}, list)
	if err == nil {
		t.Fatal("three arguments are wrong")
	}
	for _, want := range []string{"missing required parameter 'a'", "parameter 'b' cannot be empty", "missing required parameter 'c'"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("%q does not say %q", err, want)
		}
	}
	if strings.Contains(err.Error(), "parameter 'd'") {
		t.Errorf("null is a value there: %v", err)
	}
}
