package assistant

import (
	"encoding/json"
	"llm-proxy/internal/core/orchestrator"
	"maps"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

// Builtin tools carry their schema's properties as models.OrderedProperties (authored argument order), not a plain map. The 2026-12-21
// chat on vertex (conv_20261221111538, journal `decision nothing_to_stub tools 46`) sent every builtin schema whole, with and without a
// job, because stubTool only read a plain map: the synthetic tests all used maps, so nothing caught it.
func manifestTool(t *testing.T, name string) proxy.Tool {
	t.Helper()
	params, desc, err := tools.LoadManifestAsTool(models.CategoryOf(name), name)
	if err != nil {
		t.Fatalf("load manifest for %s: %v", name, err)
	}
	return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name, Description: desc, Parameters: params}}
}

func TestStubTool_ShrinksABuiltinToolWhoseSchemaKeepsAuthoredOrder(t *testing.T) {
	for _, name := range []string{"newsroom_follow", "schedule_reminder", "network_scan", "delegate_task"} {
		full := manifestTool(t, name)
		if _, plain := full.Function.Parameters.(map[string]any)["properties"].(map[string]any); plain {
			t.Fatalf("test setup: %s properties are a plain map; the manifest loader no longer orders them", name)
		}
		fullChars, stubChars := toolSchemaChars([]proxy.Tool{full}), toolSchemaChars([]proxy.Tool{stubTool(full)})
		if stubChars >= fullChars {
			t.Errorf("%s: stub %d chars is not smaller than full %d: a builtin tool is never stubbed", name, stubChars, fullChars)
		}
	}
}

func TestArgumentShape_ReadsABuiltinToolWhoseSchemaKeepsAuthoredOrder(t *testing.T) {
	schema := manifestTool(t, "read_file").Function.Parameters.(map[string]any)
	if got := argumentShape(schema); got == "" {
		t.Error("argumentShape is empty for read_file: the error hint for a wrong call has nothing to show")
	}
}

func propNames(t *testing.T, tool proxy.Tool) []string {
	t.Helper()
	ordered, ok := tool.Function.Parameters.(map[string]any)["properties"].(models.OrderedProperties)
	if !ok {
		t.Fatalf("%s: stub properties are %T, want models.OrderedProperties (authored order)", tool.Function.Name, tool.Function.Parameters.(map[string]any)["properties"])
	}
	return ordered.Keys()
}

// A model writes a call in the order the schema lists its arguments (read_file with offset: 10 of 10 authored, 1 of 10 sorted), so a stub keeps it.
func TestStubTool_KeepsTheAuthoredArgumentOrderOfARealManifest(t *testing.T) {
	for _, name := range []string{"read_file", "newsroom_follow", "schedule_reminder"} {
		full := manifestTool(t, name)
		want := full.Function.Parameters.(map[string]any)["properties"].(models.OrderedProperties).Keys()
		if got := propNames(t, stubTool(full)); !slices.Equal(got, want) {
			t.Errorf("%s: stub order %v, authored %v", name, got, want)
		}
	}
}

// The same through the loader the stacks and MCP servers use (OrderedByRequired): required first, then by name, and the same on every call.
func TestStubTool_OrdersAPlainMapRequiredFirstAndStably(t *testing.T) {
	tool := plainFatTool("mcp__a__t", "zeta", "alpha", "mid")
	tool.Function.Parameters.(map[string]any)["required"] = []any{"zeta"}
	first := propNames(t, stubTool(tool))
	if !slices.Equal(first, []string{"zeta", "alpha", "mid"}) {
		t.Fatalf("got %v", first)
	}
	for range 20 {
		if !slices.Equal(propNames(t, stubTool(tool)), first) {
			t.Fatal("the stub order changed between calls: the request prefix would miss the cache")
		}
	}
}

func TestStubTool_KeepsTheItemShapeOfARealManifest(t *testing.T) {
	b, _ := json.Marshal(stubTool(manifestTool(t, "newsroom_follow")).Function.Parameters)
	for _, want := range []string{`"kind"`, `"target"`, `"items"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("newsroom_follow stub lost %s: %s", want, b)
		}
	}
	b, _ = json.Marshal(stubTool(manifestTool(t, "delegate_task")).Function.Parameters)
	for _, want := range []string{`"agent"`, `"task"`} {
		if !strings.Contains(string(b), want) {
			t.Errorf("delegate_task stub lost %s: %s", want, b)
		}
	}
}

func TestStubTool_CutsTheDescriptionOfAToolWithNoProperties(t *testing.T) {
	tool := proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: "host_check", Description: "Checks a host. " + strings.Repeat("More detail. ", 40), Parameters: map[string]any{"type": "object"}}}
	got := stubTool(tool)
	if got.Function.Description != "Checks a host." {
		t.Fatalf("got %q", got.Function.Description)
	}
	if got.Function.Parameters == nil {
		t.Fatal("the schema stays")
	}
}

func TestFirstSentence_CutsAtAWordNotInsideOne(t *testing.T) {
	got := firstSentence("Hand a self-contained job to a helper agent and return a short summary of what it found without more words than needed here ok", 60)
	if !strings.HasSuffix(got, "…") || strings.Contains(got, "shor…") || len(got) > 60+len("…") {
		t.Fatalf("got %q", got)
	}
	if strings.HasSuffix(strings.TrimSuffix(got, "…"), " ") {
		t.Fatalf("trailing space before the ellipsis: %q", got)
	}
}

// A consent rule lives in the description a stub would cut, so the window pass never stubs these however much room it needs.
func TestFitSchemasToWindow_NeverStubsAConsentGatedTool(t *testing.T) {
	a, _ := deferAgent(49152)
	tools := []proxy.Tool{manifestTool(t, "read_file"), manifestTool(t, "notify_user"), manifestTool(t, "schedule_followup"), manifestTool(t, "propose_goal"), manifestTool(t, "schedule_reminder"), manifestTool(t, "network_scan")}
	a.deps.Provider = &MockProvider{Tools: tools}
	a.fitSchemasToWindow([]proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}, tools)
	if !a.deferred["network_scan"] {
		t.Fatalf("test setup: the window should force stubs, got %v", a.deferred)
	}
	for _, name := range []string{"notify_user", "schedule_followup", "propose_goal", "schedule_reminder"} {
		if a.deferred[name] {
			t.Errorf("%s carries a consent rule and must stay whole", name)
		}
	}
}

// The set of stubs must not move with the learned ratio: a flip between two messages of one chat changes the tools field and the model
// server reads the whole prompt again.
func TestFitSchemasToWindow_TheSetDoesNotMoveWithTheLearnedRatio(t *testing.T) {
	var first []string
	for _, ratio := range []float64{3.0, 3.5, 3.91, 4.2} {
		a, _ := deferAgent(49152)
		tools := []proxy.Tool{manifestTool(t, "read_file"), manifestTool(t, "network_scan"), manifestTool(t, "newsroom_follow"), manifestTool(t, "audit_start"), manifestTool(t, "radio_digest")}
		a.deps.Provider = &MockProvider{Tools: tools}
		a.deps.Orchestrator = &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
		a.deps.Orchestrator.Ratios.Observe(a.config.ModelName, int(ratio*1000), 1000)
		a.fitSchemasToWindow([]proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 32000)}}, tools)
		got := slices.Sorted(maps.Keys(a.deferred))
		if len(got) == 0 {
			t.Fatalf("test setup: ratio %.2f stubbed nothing", ratio)
		}
		if first == nil {
			first = got
		} else if !slices.Equal(first, got) {
			t.Errorf("ratio %.2f: stubbed %v, ratio 3.0 stubbed %v", ratio, got, first)
		}
	}
}
