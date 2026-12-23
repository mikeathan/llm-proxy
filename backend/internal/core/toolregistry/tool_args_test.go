package toolregistry_test

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/agentwatch/secretstool"
	"llm-proxy/internal/core/netaudit/audittool"
	"llm-proxy/internal/core/netaudit/findingstool"
	"llm-proxy/internal/core/netaudit/hostchecktool"
	"llm-proxy/internal/core/netaudit/scantool"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/core/tools"
	"llm-proxy/internal/core/tools/disktool"
	"llm-proxy/internal/core/tools/followuptool"
	"llm-proxy/internal/core/tools/goaltool"
	"llm-proxy/internal/core/tools/processtool"
	"llm-proxy/internal/core/tools/weathertool"
	"llm-proxy/models"
)

// everyTool is a registry with every built-in tool family and nothing behind them: a call that gets past its arguments fails or panics, and reaches nothing.
func everyTool() *toolregistry.LocalToolRegistry {
	yes := func(context.Context) bool { return true }
	audits := func(string) []string { return []string{"home"} }
	r := toolregistry.NewLocalToolRegistry(nil, nil, nil, nil, nil, tools.NewMemoryToolProvider(nil))
	r.WithJournal(nil).WithSessions(nil).WithReminders(nil, func() bool { return true })
	for _, m := range []toolregistry.Module{
		secretstool.Module(nil), disktool.Module(nil), processtool.Module(nil), weathertool.Module(nil, time.Now), followuptool.Module(nil, yes, time.Now),
		goaltool.ProposeModule(nil, yes), audittool.Module(nil, audits), hostchecktool.Module(nil, audits), findingstool.Module(nil, audits), scantool.Module(scantool.Deps{Available: yes}),
	} {
		r.Use(m)
	}
	return r
}

// callArgs runs a tool and returns its error; a panic of the empty registry behind it is an error too.
func callArgs(r *toolregistry.LocalToolRegistry, tool, args string) (err error) {
	defer func() {
		if p := recover(); p != nil {
			err = fmt.Errorf("the tool ran: %v", p)
		}
	}()
	_, err = r.ExecuteTool(models.WithJournalRun(models.WithWorkspaceID(context.Background(), "w")), proxy.ToolCall{Function: proxy.FunctionCall{Name: tool, Arguments: args}})
	if err == nil {
		return fmt.Errorf("the tool ran")
	}
	return err
}

// Every argument a built-in tool's schema offers is one its code reads, and a value of the wrong kind is answered with that argument's name. A number or a yes
// or no sent as text, as a model in XML text mode sends all of them, is read.
func TestEveryTool_ReadsTheArgumentsItsSchemaOffersAndNamesAWrongOne(t *testing.T) {
	r := everyTool()
	schemas := map[string]map[string]any{}
	for _, ctx := range []context.Context{models.WithWorkspaceID(context.Background(), "w"), models.WithJournalRun(context.Background())} {
		listed, err := r.ListTools(ctx)
		if err != nil {
			t.Fatal(err)
		}
		for _, tl := range listed {
			schemas[tl.Function.Name] = tl.Function.Parameters.(map[string]any)
		}
	}
	if len(schemas) < 25 {
		t.Errorf("only %d tools are listed", len(schemas))
	}
	for tool, schema := range schemas {
		props, _ := models.SchemaProperties(schema)
		for name, raw := range props {
			prop := asMap(t, raw)
			tolerated := tool == models.ToolMemorySearch && name == "query" // an empty object there is read as no query (MemoryToolProvider.Search)
			if err := callArgs(r, tool, fmt.Sprintf(`{%q:{"x":[1]}}`, name)); !tolerated && !strings.HasPrefix(err.Error(), name+" ") {
				t.Errorf("%s: a wrong %s is answered %q", tool, name, err)
			}
			sent := map[any]string{"integer": `"7"`, "number": `"7"`, "boolean": `"true"`}[prop["type"]]
			if sent == "" {
				continue
			}
			if err := callArgs(r, tool, fmt.Sprintf(`{%q:%s}`, name, sent)); strings.HasPrefix(err.Error(), name+" must be") || strings.HasPrefix(err.Error(), name+" could not") {
				t.Errorf("%s: %s sent as text is refused: %v", tool, name, err)
			}
		}
	}
}

func asMap(t *testing.T, v any) map[string]any {
	t.Helper()
	if m, ok := v.(map[string]any); ok {
		return m
	}
	raw, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatal(err)
	}
	return m
}
