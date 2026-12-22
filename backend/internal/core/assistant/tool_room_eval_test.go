package assistant

import (
	"encoding/json"
	"maps"
	"os"
	"slices"
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// The tool-room eval: every failure the tool definitions have caused, as one table over the kinds of model a chat runs on. A change to a tool, a
// description, the job tiers or the stubs is judged here by what it leaves the conversation, not by the size of one tool. Offline and
// deterministic: no model is asked. The live counterpart is scripts/window-eval.py.

// evalRun is one kind of model a /script chat runs on.
type evalRun struct {
	name     string
	workload models.WorkloadClass
	window   int     // tokens
	output   int     // max_tokens
	ratio    float64 // measured characters a token; 0 for a model never measured
	minRoom  int     // the least the conversation must be left, in characters
}

// evalAgent is the run's agent, with the budget its kind of model derives from its window.
func evalAgent(r evalRun, tools []proxy.Tool) *Agent {
	native := true
	cfg := models.ModelConfig{MaxTokens: r.output, Provider: models.ProviderOpenAI}
	budget, _ := orchestrator.LocalBudgetPolicy{}.Derive(cfg, orchestrator.ContextResolution{ServingContext: r.window})
	if r.workload != models.WorkloadLocal {
		budget, _ = orchestrator.CloudBudgetPolicy{}.Derive(cfg, orchestrator.ContextResolution{PublishedContext: r.window, PublishedContextKnown: true, OutputCap: r.output})
	}
	a := NewAgent(&MockClient{}, &MockProvider{UseNative: &native, Tools: tools}, &MockEngine{}, AgentOptions{
		WorkloadClass: r.workload, ContextBudget: budget.ContextBudget, MaxResponseTokens: budget.MaxTokens, UseNativeTools: &native, ModelName: "m",
		WindowTokens: r.window, ConversationID: "chat-A", Orchestrator: &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()},
	})
	if r.ratio > 0 {
		a.deps.Orchestrator.Ratios.Observe("m", int(r.ratio*10000), 10000)
	}
	a.SetJob(toolpolicy.JobScript, "build a script listing the garden temperature and the rain sensor from nodeherder")
	return a
}

// evalChatTools are the built-in tools the recorded chat (conv_20261221214235) was offered.
var evalChatTools = strings.Fields(`execute_terminal_command notify_user internet_search list_directory read_file write_file append_file edit_file_block
	fetch_url get_network_info memory_search memory_update memory_forget capabilities draft_setup system_error session_search network_scan
	network_findings host_check audit_start agent_secrets_check newsroom_follow newsroom_watches schedule_reminder list_reminders cancel_reminder
	schedule_followup propose_goal top_processes disk_usage weather`)

// evalTools is that chat's tool list: the built-ins from their manifests, the drafting tools and three sources from the definitions the agents stack
// writes out (stacks/agents/prompt_budget_test.go keeps the file current), and one MCP server's tools at their recorded sizes.
func evalTools(t *testing.T) []proxy.Tool {
	t.Helper()
	var out []proxy.Tool
	for _, name := range evalChatTools {
		out = append(out, manifestTool(t, name))
	}
	raw, err := os.ReadFile("../../../../stacks/agents/testdata/prompt-tools.json")
	if err != nil {
		t.Fatal(err)
	}
	var offered []struct {
		Name, Description string
		Schema            map[string]any
	}
	if err := json.Unmarshal(raw, &offered); err != nil {
		t.Fatal(err)
	}
	for _, d := range offered {
		tool := proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: d.Name, Description: d.Description, Parameters: d.Schema}}
		out = append(out, tool)
		if d.Name == "source__media" {
			for _, more := range []string{"source__photos", "source__containers"} {
				tool.Function.Name = more
				out = append(out, tool)
			}
		}
	}
	return append(out, sizedTool("mcp__nodeherder__list_integrations", 438, "x"), sizedTool("mcp__nodeherder__query_device", 1096, "target_name", "metrics"),
		sizedTool("mcp__nodeherder__query_integration", 474, "target_name"), sizedTool("mcp_guide__nodeherder", 260, "topic"))
}

// evalRuns: the 16k rows are the two recorded chats (3.67 characters a token on conv_20261221124521, 3.25 on conv_20261221214235).
var evalRuns = []evalRun{
	{"local 16k, dense ratio (conv_20261221214235)", models.WorkloadLocal, 16384, 4096, 3.25, 12000},
	{"local 16k, prose ratio (conv_20261221124521)", models.WorkloadLocal, 16384, 4096, 3.67, 12000},
	{"local 16k, never measured", models.WorkloadLocal, 16384, 4096, 0, 9000},
	{"local 32k", models.WorkloadLocal, 32768, 8192, 3.25, 12000},
	{"cloud 16k", models.WorkloadCloud, 16384, 4096, 3.25, 12000},
	{"cloud 32k", models.WorkloadCloud, 32768, 8192, 3.25, 12000},
	{"cloud 128k", models.WorkloadCloud, 128000, 16384, 3.25, 12000},
}

func TestToolRoomEval_EveryKindOfModelKeepsRoomToReadAnAnswer(t *testing.T) {
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7324)}}
	for _, r := range evalRuns {
		t.Run(r.name, func(t *testing.T) {
			tools := evalTools(t)
			a := evalAgent(r, tools)
			a.fitSchemasToWindow(head, tools)
			ratio := r.ratio
			if ratio == 0 {
				ratio = orchestrator.DefaultCharsPerToken
			}
			wire := a.wireTools(tools)
			room := int(float64(r.window-r.output)*ratio) - historyMessagesChars(head) - toolSchemaChars(wire)
			t.Logf("%d tools, %d -> %d characters, %d stubs of which %d tight, room %d", len(tools), toolSchemaChars(tools), toolSchemaChars(wire), len(a.deferred), len(a.tight), room)
			if room < r.minRoom {
				t.Errorf("the tools leave the conversation %d characters, want at least %d", room, r.minRoom)
			}
			checkWireTools(t, a, tools, wire)
		})
	}
}

// A widget's own tool says how a widget is given live values in the last lines of its description, which a stub cuts: the gauge of conv_20261222175755 was
// built with no readings because its run was the panel job's. The window is the recorded one.
func TestToolRoomEval_AWidgetRunIsToldHowToReadLiveValues(t *testing.T) {
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7324)}}
	tools := evalTools(t)
	a := evalAgent(evalRuns[0], tools)
	a.SetJob(toolpolicy.JobOfTool("propose_widget"), "Build a widget: a round gauge of this computer's memory and CPU use, green to red")
	a.fitSchemasToWindow(head, tools)
	wire := a.wireTools(tools)
	for _, w := range wire {
		if w.Function.Name == "propose_widget" && (!strings.Contains(w.Function.Description, "memory_percent") || !strings.Contains(string(mustJSON(t, w)), "readings")) {
			t.Errorf("the widget tool went as a stub: %s", w.Function.Description)
		}
	}
	if room := int(float64(evalRuns[0].window-evalRuns[0].output)*evalRuns[0].ratio) - historyMessagesChars(head) - toolSchemaChars(wire); room < evalRuns[0].minRoom {
		t.Errorf("the tools leave the conversation %d characters, want at least %d", room, evalRuns[0].minRoom)
	}
}

func mustJSON(t *testing.T, v any) []byte {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// checkWireTools is what must hold of the tools a job run sends, whatever the window: nothing is dropped, every argument can still be named, the
// tools the job works with are whole, and the list is the same bytes the next time (the prompt cache).
func checkWireTools(t *testing.T, a *Agent, full, wire []proxy.Tool) {
	t.Helper()
	if len(wire) != len(full) {
		t.Fatalf("%d of %d tools are on the request: a tool must never be dropped", len(wire), len(full))
	}
	for i := range full {
		name := full[i].Function.Name
		if wire[i].Function.Name != name {
			t.Fatalf("tool %d became %s, was %s", i, wire[i].Function.Name, name)
		}
		if got, want := argumentNames(wire[i]), argumentNames(full[i]); !slices.Equal(got, want) {
			t.Errorf("%s: arguments %v, want %v: the server builds the call from them", name, got, want)
		}
		if note, ok := toolpolicy.ConsentNote(name, full[i].Function.Description); ok && !strings.Contains(wire[i].Function.Description, note) {
			t.Errorf("%s lost its consent rule: %q", name, wire[i].Function.Description)
		}
	}
	for _, whole := range []string{"propose_script_source", "check_setup", "mcp__nodeherder__query_device", "mcp_guide__nodeherder", models.ToolFileRead} {
		if a.deferred[whole] || a.tight[whole] {
			t.Errorf("%s is what the job works with and must travel whole", whole)
		}
	}
	first, _ := json.Marshal(wire)
	again, _ := json.Marshal(a.wireTools(full))
	if string(first) != string(again) {
		t.Error("the tools changed between two turns of one chat: the model server reads the whole prompt again")
	}
}

// argumentNames is the tool's top-level arguments, sorted (a schema decoded from JSON has no authored order to keep).
func argumentNames(tool proxy.Tool) []string {
	params, _ := tool.Function.Parameters.(map[string]any)
	props, _ := models.SchemaProperties(params)
	return slices.Sorted(maps.Keys(props))
}

// builtinFullBudget and builtinStubBudget are the most the built-in tools may cost a request, whole and as stubs, in characters. They are the sizes of
// 2026-12-21 with a little headroom. A new tool or a longer description that passes them is paid by every chat on every turn: shorten it, or raise the
// number in the same change and say why.
const (
	builtinFullBudget = 30000
	builtinStubBudget = 13000
	// builtinStubMax is the most one built-in tool may cost as a stub.
	builtinStubMax = 900
)

func TestToolRoomEval_BuiltinToolsStayWithinTheirPromptBudget(t *testing.T) {
	full := manifestTools(t)
	stubs := make([]proxy.Tool, 0, len(full))
	for _, tool := range full {
		stub := stubTool(tool)
		stubs = append(stubs, stub)
		if n := toolSchemaChars([]proxy.Tool{stub}); n > builtinStubMax {
			t.Errorf("%s costs %d characters as a stub, at most %d", tool.Function.Name, n, builtinStubMax)
		}
	}
	whole, stubbed := toolSchemaChars(full), toolSchemaChars(stubs)
	t.Logf("%d built-in tools: %d characters whole, %d as stubs", len(full), whole, stubbed)
	if whole > builtinFullBudget {
		t.Errorf("the built-in tools cost %d characters whole, over the budget of %d", whole, builtinFullBudget)
	}
	if stubbed > builtinStubBudget {
		t.Errorf("the built-in tools cost %d characters as stubs, over the budget of %d", stubbed, builtinStubBudget)
	}
}

// Tightening is the last step: a run that fits with plain stubs has none, and one that does not gives up nested shapes and long sentences of the tools
// outside the job before those the job follows with.
func TestTightStubs_OnlyWhenTheStubsAloneDoNotFit(t *testing.T) {
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7324)}}
	tools := evalTools(t)
	roomy := evalAgent(evalRun{workload: models.WorkloadLocal, window: 32768, output: 8192, ratio: 3.25}, tools)
	roomy.fitSchemasToWindow(head, tools)
	if len(roomy.tight) != 0 {
		t.Errorf("a window the stubs fit in tightens nothing, got %v", roomy.tight)
	}
	pressed := evalAgent(evalRun{workload: models.WorkloadLocal, window: 16384, output: 4096}, tools)
	pressed.fitSchemasToWindow(head, tools)
	if len(pressed.tight) == 0 {
		t.Fatal("a run still over with every stub tightens them")
	}
	for name := range pressed.tight {
		if !pressed.deferred[name] {
			t.Errorf("%s is tightened but not a stub", name)
		}
	}
}

func TestTightStub_KeepsTheTopLevelTypesAndDropsWhatIsInside(t *testing.T) {
	full := manifestTool(t, "newsroom_follow")
	plain, tight := stubTool(full), tightStub(full)
	if !slices.Equal(propNames(t, tight), propNames(t, full)) {
		t.Fatalf("arguments %v, want %v", propNames(t, tight), propNames(t, full))
	}
	if a, b := toolSchemaChars([]proxy.Tool{tight}), toolSchemaChars([]proxy.Tool{plain}); a >= b {
		t.Errorf("a tight stub is smaller than a stub: %d against %d", a, b)
	}
	props, _ := models.SchemaProperties(tight.Function.Parameters.(map[string]any))
	for name, p := range props {
		if m, _ := p.(map[string]any); m["type"] == nil {
			t.Errorf("%s lost its type: a value would come back as text", name)
		}
	}
}

// A cloud model whose provider publishes a small window is held to it: its tools are stubbed, its history gives way and its output cap is lowered to the
// room, as on a local model. One whose window is not published, or is large, is sent exactly what it was before.
func TestCloudWindow_ASmallPublishedWindowIsHeldAndALargeOneChangesNothing(t *testing.T) {
	head := []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7324)}}
	tools := evalTools(t)
	fit := func(window int) *Agent {
		a := evalAgent(evalRun{workload: models.WorkloadCloud, window: 128000, output: 4096, ratio: 3.25}, tools)
		a.config.WindowTokens = window
		a.SetJob("", "")
		a.fitSchemasToWindow(head, tools)
		return a
	}
	for name, window := range map[string]int{"unknown": 0, "large": 128000} {
		a := fit(window)
		if len(a.deferred) != 0 {
			t.Errorf("%s window: stubs %v, want none", name, a.deferred)
		}
		if size := a.measureRequest(head, tools); size.held != 0 {
			t.Errorf("%s window: the allowance must not be cut, cut by %d", name, size.held)
		}
	}
	small := fit(16384)
	if len(small.deferred) == 0 {
		t.Error("a 16k cloud window the tools do not fit in must stub them")
	}
	if size := small.measureRequest(head, tools); size.held <= 0 {
		t.Error("a 16k cloud window leaves less than the history allowance: the difference must be held back")
	}
}

func TestCloudWindow_LowersTheOutputCapButLeavesTheRefusalToTheProvider(t *testing.T) {
	a := evalAgent(evalRun{workload: models.WorkloadCloud, window: 16384, output: 4096, ratio: 4}, nil)
	if err := a.fitTurnOutput(requestSize{full: 14000 * 4}); err != nil {
		t.Fatal(err)
	}
	if got := a.requestMaxTokens(); got != 2384 {
		t.Errorf("max_tokens %d, want the 2384 the window leaves", got)
	}
	if err := a.fitTurnOutput(requestSize{full: 20000 * 4}); err != nil {
		t.Errorf("a published window is not a measurement: the provider says no, with counts, not the estimate: %v", err)
	}
}
