package assistant

import (
	"strings"
	"testing"

	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// The acceptance test of docs/PLANS/cross-cutting/job-run-tool-room-fit.md. conv_20261221124521 (a /script run on Qwen3.6, 16,384-token window) sent
// 23 tools whole, left the conversation no room, and the sieve cut every tool result to 256 characters, so the model drafted without seeing an answer.
// The tool list here has the recorded sizes: the built-ins and the consent tools come from the real manifests, the dynamic tools (propose_*, source__*,
// mcp__nodeherder__*), which have no manifest in this module, are built to the sizes the recording showed (full schema in characters, in brackets).

// sizedTool is a tool whose full schema is chars long, to within a few characters.
func sizedTool(name string, chars int, props ...string) proxy.Tool {
	build := func(pad int) proxy.Tool {
		p := map[string]any{}
		for _, k := range props {
			p[k] = map[string]any{"type": "string", "description": "d"}
		}
		p[props[0]] = map[string]any{"type": "string", "description": strings.Repeat("d", pad)}
		return proxy.Tool{Type: "function", Function: proxy.FunctionSchema{Name: name, Description: "Does the thing. More detail follows here.",
			Parameters: map[string]any{"type": "object", "properties": models.OrderedByRequired(p, props[:1]), "required": []any{props[0]}}}}
	}
	pad := 1
	for range 3 {
		pad = max(pad+chars-toolSchemaChars([]proxy.Tool{build(pad)}), 1)
	}
	return build(pad)
}

func recordedJobTools(t *testing.T) []proxy.Tool {
	t.Helper()
	tools := []proxy.Tool{
		manifestTool(t, models.ToolFileRead), manifestTool(t, models.ToolDirectoryList),
		manifestTool(t, models.ToolNotifyUser), manifestTool(t, models.ToolScheduleFollowUp), manifestTool(t, models.ToolProposeGoal), manifestTool(t, models.ToolScheduleReminder),
		sizedTool("propose_script_source", 2177, "request", "calls", "source", "read"), // 2,263 in the recording, whole
		sizedTool("propose_panel", 3449, "title", "pieces"), sizedTool("propose_source", 2700, "name", "url"), sizedTool("propose_board", 2404, "title", "panels"),
		sizedTool("propose_mcp_read", 1685, "server", "name", "tool"), sizedTool("propose_watch", 1146, "name", "tool"),
		sizedTool("check_setup", 1454, "what"), sizedTool(models.ToolCapabilities, 432, "topic"),
		sizedTool("source__hollyar", 1429, "read"), sizedTool("source__jellyfin", 1353, "read"), sizedTool("source__portainer", 846, "read"),
		sizedTool("mcp__nodeherder__list_integrations", 438, "x"), sizedTool("mcp__nodeherder__query_device", 1096, "target_name", "metrics"),
		sizedTool("mcp__nodeherder__query_integration", 474, "target_name"), sizedTool("mcp_guide__nodeherder", 260, "topic"),
	}
	// The 26 built-ins the recording already had as stubs (7,963 characters).
	for i := range 26 {
		tools = append(tools, sizedTool("builtin_"+string(rune('a'+i)), 620, "arg", "other"))
	}
	return tools
}

// jobRoomAgent is a /script run on the 16,384-token window (ContextBudget 49152, output 4,096) with the ratio the model has measured.
func jobRoomAgent(t *testing.T, tools []proxy.Tool, measured float64) (*Agent, []proxy.Message) {
	t.Helper()
	a, _ := deferAgent(49152)
	a.deps.Provider = &MockProvider{Tools: tools}
	a.deps.Orchestrator = &orchestrator.Orchestrator{Ratios: orchestrator.NewTokenRatios()}
	if measured > 0 {
		a.deps.Orchestrator.Ratios.Observe(a.config.ModelName, int(measured*10000), 10000)
	}
	a.config.ConversationID = "chat-A"
	a.SetJob(toolpolicy.JobScript, "build me a script to list all info from nodeherder for attic room rain sensor, garden temperature and integrations weather alert")
	// The head and the memory reminder of the recording together: 4,128 + 3,196 characters.
	return a, []proxy.Message{{Role: proxy.SystemRole, Content: strings.Repeat("s", 7324)}}
}

func TestJobScript_RecordedSizes_LeavesOneResultOfRoom(t *testing.T) {
	tools := recordedJobTools(t)
	a, head := jobRoomAgent(t, tools, 3.67)
	log := newCaptureLogger(1 << 16)
	a.deps.Logger = log
	a.fitSchemasToWindow(head, tools)

	limit := a.stubLimit()
	fixed := a.fixedRequestChars(head, tools)
	if over := fixed + hotMemoryMinChars + a.conversationRoom(limit) - limit; over > 0 {
		t.Fatalf("the job's tools leave the conversation %d characters less than its room (limit %d, fixed %d, room %d); stubs %v", over, limit, fixed, a.conversationRoom(limit), a.deferred)
	}
	for _, kept := range []string{"propose_script_source", "check_setup", "mcp__nodeherder__query_device", "mcp__nodeherder__list_integrations", "mcp_guide__nodeherder", models.ToolFileRead, models.ToolDirectoryList} {
		if a.deferred[kept] {
			t.Errorf("%s is tier 0 and must never be a stub: %v", kept, a.deferred)
		}
	}
	for _, rest := range []string{"propose_board", "propose_source", "propose_watch", "source__hollyar", "source__jellyfin", "source__portainer"} {
		if !a.deferred[rest] {
			t.Errorf("%s is outside the job and must be a stub", rest)
		}
	}
	if strings.Contains(log.String(), "still_over true") {
		t.Errorf("the room is met, so the run must not say it is over: %s", log.String())
	}
	if !strings.Contains(log.String(), "job script") {
		t.Errorf("the decision line names the job: %s", log.String())
	}
}

func TestJobScript_RecordedSizes_AModelNeverMeasuredIsStillOverAndSaysSoAtWarn(t *testing.T) {
	tools := recordedJobTools(t)
	a, head := jobRoomAgent(t, tools, 0) // no ratio observed: judged at the default 3.0, limit 36,864
	log := newCaptureLogger(1 << 16)
	a.deps.Logger = log
	a.fitSchemasToWindow(head, tools)
	out := log.String()
	if !strings.Contains(out, "WARN") || !strings.Contains(out, "still over") || !strings.Contains(out, "over_chars") {
		t.Fatalf("a window the tools cannot be fitted to must be a Warn line that says by how much: %s", out)
	}
	if strings.Contains(out, "limit_chars 0") {
		t.Errorf("the job line logs the limit it measured against: %s", out)
	}
	if !a.deferred["propose_panel"] || a.deferred["propose_script_source"] {
		t.Errorf("under pressure tier 1 yields and tier 0 stays: %v", a.deferred)
	}
}

// The stub set of a chat does not move with the learned ratio (the model server reads the whole prompt again when the tools field changes).
func TestJobScript_TheStubSetOfAChatDoesNotMoveWithTheLearnedRatio(t *testing.T) {
	tools := recordedJobTools(t)
	a, head := jobRoomAgent(t, tools, 3.67)
	a.fitSchemasToWindow(head, tools)
	first := len(a.deferred)

	b, head := jobRoomAgent(t, tools, 3.67)
	b.deps.Orchestrator = a.deps.Orchestrator
	a.deps.Orchestrator.Ratios.Observe(a.config.ModelName, 50000, 10000) // the next replies say 5.0: the same chat keeps what it first read
	b.fitSchemasToWindow(head, tools)
	if len(b.deferred) != first {
		t.Fatalf("the same chat, a later message: %d stubs became %d", first, len(b.deferred))
	}
}

var _ = toolpolicy.TierKept
