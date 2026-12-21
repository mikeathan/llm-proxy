// job.go — the job of a run decides which tool schemas travel whole (ADR-0157). A run that is about building something (a script, a panel, a board)
// is shown the build tools, the tools that read what it builds on and the MCP server it names with their full schemas, and every other tool as a stub: still on the
// request and callable, validated against the full schema, but without the descriptions and types that fill a small window.
package toolpolicy

import (
	"slices"
	"strings"

	stacksdk "llm-proxy-stacks/sdk"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// Job is what a run is for, chosen by the owner: a slash command or a capabilities-menu pick. The empty Job leaves every tool whole.
type Job string

const (
	// JobScript is a run that builds a script over data (/script).
	JobScript Job = "script"
	// JobPanel is a run that builds a panel of values (/panel).
	JobPanel Job = "panel"
	// JobCreate is a run that builds any of the owner's saved things: a board, a source, a watch, a read (/create).
	JobCreate Job = "create"
)

const (
	// checkSetupTool is the Agents stack's setup check (stacks/agents CheckSetupTool); the build family reads what is set up before it drafts.
	checkSetupTool = "check_setup"
	// Name prefixes of the tools a source and an MCP server add (stacks/agents sources.ToolPrefix, mcpclient guide and dynamic names).
	sourceToolPrefix = "source__"
	mcpToolPrefix    = "mcp__"
	mcpGuidePrefix   = "mcp_guide__"
)

// buildFamily is the tools every job keeps whole beside the core: the drafting tools and the two that say what is set up.
var buildFamily = []string{
	stacksdk.ProposePanelTool, stacksdk.ProposeBoardTool, stacksdk.ProposeScriptTool, stacksdk.ProposeMCPReadTool,
	stacksdk.ProposeSourceTool, stacksdk.ProposeWatchTool, checkSetupTool, models.ToolCapabilities,
}

// jobCore is the everyday tools a job keeps whole beside the build family: reading what the build touches. The rest of the small-window core
// (memory writes, file edits, searches) is a stub for a job run: a build does not use them, and the window needs the room (2026-12-21: the
// 16k chat was 6-8k characters over with the whole core).
var jobCore = []string{models.ToolFileRead, models.ToolDirectoryList}

// consentGated are the tools whose description carries the rule that the owner asked or agreed ("only when the owner asks", "never both"):
// a stub keeps one sentence and would drop it, so they are never stubbed, on any run.
var consentGated = []string{models.ToolNotifyUser, models.ToolScheduleFollowUp, models.ToolProposeGoal, models.ToolScheduleReminder}

// ConsentGated reports whether the tool's description holds a consent rule its schema must keep whole.
func ConsentGated(name string) bool { return slices.Contains(consentGated, name) }

// ParseJob is the job a client named, or "" for anything that is not one.
func ParseJob(s string) Job {
	switch j := Job(s); j {
	case JobScript, JobPanel, JobCreate:
		return j
	}
	return ""
}

// JobOfTool is the job a capabilities-menu pick of this tool starts, "" for a tool that is no drafting tool.
func JobOfTool(tool string) Job {
	switch tool {
	case stacksdk.ProposeScriptTool:
		return JobScript
	case stacksdk.ProposePanelTool:
		return JobPanel
	case stacksdk.ProposeBoardTool, stacksdk.ProposeMCPReadTool, stacksdk.ProposeSourceTool, stacksdk.ProposeWatchTool:
		return JobCreate
	}
	return ""
}

// Focus is the tool the job is about, kept whole whatever else is stubbed; "" when it has none.
func (j Job) Focus() string {
	switch j {
	case JobScript:
		return stacksdk.ProposeScriptTool
	case JobPanel:
		return stacksdk.ProposePanelTool
	}
	return ""
}

// Whole says the run travels this tool with its full schema. servers are the MCP servers the message named: their tools and guides are whole,
// and when none was named every server's are, because the request may be about any of them. No job keeps every tool whole.
func (j Job) Whole(name string, servers []string) bool {
	switch {
	case j == "" || ConsentGated(name) || slices.Contains(jobCore, name) || slices.Contains(buildFamily, name) || strings.HasPrefix(name, sourceToolPrefix):
		return true
	case strings.HasPrefix(name, mcpToolPrefix), strings.HasPrefix(name, mcpGuidePrefix):
		return len(servers) == 0 || slices.Contains(servers, serverOf(name))
	}
	return false
}

// serverOf is the MCP server a tool or a guide belongs to: mcp__<server>__<tool> or mcp_guide__<server>; "" for any other name.
func serverOf(name string) string {
	if rest, ok := strings.CutPrefix(name, mcpGuidePrefix); ok {
		return rest
	}
	if rest, ok := strings.CutPrefix(name, mcpToolPrefix); ok {
		server, _, _ := strings.Cut(rest, "__")
		return server
	}
	return ""
}

// NamedServers is the MCP servers, among those the tools belong to, that the message names (case ignored), in the tools' order.
func NamedServers(message string, tools []proxy.Tool) []string {
	low := strings.ToLower(message)
	var out []string
	for _, t := range tools {
		server := serverOf(t.Function.Name)
		if server != "" && !slices.Contains(out, server) && strings.Contains(low, strings.ToLower(server)) {
			out = append(out, server)
		}
	}
	return out
}
