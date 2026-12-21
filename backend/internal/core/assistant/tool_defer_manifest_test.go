package assistant

import (
	"encoding/json"
	"llm-proxy/internal/core/assistant/toolpolicy"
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

// A consent rule lives in the sentences a plain stub would cut, so the stub of a consent-gated tool carries them (toolpolicy.ConsentNote), taken from
// the tool's own description. This reads the real manifests: a reworded description whose rule is no longer found fails here, and the tool then stays
// whole rather than lose its rule.
func TestFitSchemasToWindow_AConsentGatedToolIsStubbedAndKeepsItsRule(t *testing.T) {
	a, _ := deferAgent(49152)
	names := []string{"notify_user", "schedule_followup", "propose_goal", "schedule_reminder"}
	tools := []proxy.Tool{manifestTool(t, "read_file"), manifestTool(t, "network_scan")}
	for _, name := range names {
		tools = append(tools, manifestTool(t, name))
	}
	a.deps.Provider = &MockProvider{Tools: tools}
	a.fitSchemasToWindow([]proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 36000)}}, tools)
	wire := map[string]proxy.Tool{}
	for _, tl := range a.wireTools(tools) {
		wire[tl.Function.Name] = tl
	}
	for _, name := range names {
		full := manifestTool(t, name)
		note, ok := toolpolicy.ConsentNote(name, full.Function.Description)
		if !ok {
			t.Fatalf("%s: the rule sentences are no longer found in its description %q: reword the markers in toolpolicy/job.go with it", name, full.Function.Description)
		}
		if !a.deferred[name] {
			t.Errorf("%s: the window needed room and the tool is consent-gated but stubbable: %v", name, a.deferred)
			continue
		}
		if got := wire[name].Function.Description; !strings.Contains(got, note) {
			t.Errorf("%s: the stub lost its rule.\n stub: %q\n rule: %q", name, got, note)
		}
		if toolSchemaChars([]proxy.Tool{wire[name]}) >= toolSchemaChars([]proxy.Tool{full}) {
			t.Errorf("%s: the stub is no smaller than the full schema", name)
		}
	}
}

// A description whose rule cannot be found is never stubbed: losing a consent rule is worse than the room.
func TestStubTool_AConsentGatedToolWithAReWordedDescriptionStaysWhole(t *testing.T) {
	full := manifestTool(t, "schedule_followup")
	full.Function.Description = "Leave yourself a note. Use it freely."
	if got := stubTool(full); got.Function.Description != full.Function.Description || toolSchemaChars([]proxy.Tool{got}) != toolSchemaChars([]proxy.Tool{full}) {
		t.Fatalf("a consent-gated tool whose rule is not found must stay whole: %q", got.Function.Description)
	}
}

// The set of stubs must not move inside a chat while the learned ratio does: a flip between two messages changes the tools field and the model
// server reads the whole prompt again. A new chat reads the learned ratio (stepped), so a model measured once is not judged at the default for ever.
func TestFitSchemasToWindow_TheSetOfAChatDoesNotMoveWithTheLearnedRatio(t *testing.T) {
	ratios := orchestrator.NewTokenRatios()
	stubbed := func(chat string) []string {
		a, _ := deferAgent(49152)
		tools := []proxy.Tool{manifestTool(t, "read_file"), manifestTool(t, "network_scan"), manifestTool(t, "newsroom_follow"), manifestTool(t, "audit_start"), manifestTool(t, "radio_digest")}
		a.deps.Provider = &MockProvider{Tools: tools}
		a.deps.Orchestrator = &orchestrator.Orchestrator{Ratios: ratios}
		a.config.ConversationID = chat
		a.fitSchemasToWindow([]proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 32000)}}, tools)
		return slices.Sorted(maps.Keys(a.deferred))
	}
	first := stubbed("chat-1") // judged at the default 3.0: a model never measured
	if len(first) == 0 {
		t.Fatal("test setup: the default ratio stubbed nothing")
	}
	ratios.Observe("", 42000, 10000) // the model is now measured at 4.2
	if got := stubbed("chat-1"); !slices.Equal(first, got) {
		t.Errorf("a later message of the same chat moved the set: %v then %v", first, got)
	}
	if got := stubbed("chat-2"); len(got) >= len(first) {
		t.Errorf("a new chat reads the measured ratio and needs fewer stubs: %v against %v", got, first)
	}
}
