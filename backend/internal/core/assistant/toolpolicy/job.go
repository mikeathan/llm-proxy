// job.go — the job of a run decides which tool schemas travel whole (ADR-0157). A run that is about building something (a script, a panel, a board)
// is shown the tool it is about, the MCP server and source it names, and the tools that read what it builds on with their full schemas; the tools it usually
// follows with travel whole while the window has room; every other tool is a stub: still on the request and callable, validated against the full
// schema, but without the descriptions and types that fill a small window (docs/PLANS/cross-cutting/job-run-tool-room-fit.md).
package toolpolicy

import (
	"slices"
	"strings"
	"unicode"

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
	// JobWidget is a run that builds a widget (/widget): a calculator, a gauge, a game.
	JobWidget Job = "widget"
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

// buildFamily is the drafting tools: a job run follows its own with the others (a script with a panel over it), so they are tier 1 where they are not
// the job's focus.
var buildFamily = []string{
	stacksdk.ProposePanelTool, stacksdk.ProposeBoardTool, stacksdk.ProposeScriptTool, stacksdk.ProposeMCPReadTool,
	stacksdk.ProposeSourceTool, stacksdk.ProposeWatchTool, stacksdk.ProposeWidgetTool,
}

// Drafts reports whether a tool drafts one of the owner's saved things, which they get as a card to add.
func Drafts(name string) bool { return slices.Contains(buildFamily, name) }

// followsJob is the drafting tools a job usually follows with, beside the capabilities menu: tier 1. The create job is about any of the owner's
// saved things, so it has the whole family.
func followsJob(j Job) []string {
	switch j {
	case JobScript:
		return []string{stacksdk.ProposePanelTool, stacksdk.ProposeMCPReadTool}
	case JobPanel:
		return []string{stacksdk.ProposeScriptTool, stacksdk.ProposeMCPReadTool}
	case JobWidget:
		return []string{stacksdk.ProposePanelTool}
	case JobCreate:
		return buildFamily
	}
	return nil
}

// jobCore is the everyday tools a job keeps whole beside the build family: reading what the build touches. The rest of the small-window core
// (memory writes, file edits, searches) is a stub for a job run: a build does not use them, and the window needs the room (2026-12-21: the
// 16k chat was 6-8k characters over with the whole core).
var jobCore = []string{models.ToolFileRead, models.ToolDirectoryList}

// consentGated are the tools whose description carries the rule that the owner asked or agreed ("only when the owner asks"): a stub keeps one
// sentence and would drop it, so a stub of one of these also carries ConsentNote.
var consentGated = []string{models.ToolNotifyUser, models.ToolScheduleFollowUp, models.ToolProposeGoal, models.ToolScheduleReminder}

// ConsentGated reports whether the tool's description holds a consent rule its stub must keep.
func ConsentGated(name string) bool { return slices.Contains(consentGated, name) }

// consentMarkers are, for each consent-gated tool, the phrases that open the sentences of its description a stub keeps: when the tool may be used,
// and what to say when it fails (a model that is not told an error means "not delivered" says it succeeded). A phrase is looked up in the tool's own
// description, so a reworded description is noticed by the test that reads the real ones, and a tool whose phrase is not found keeps its description whole.
var consentMarkers = map[string][]string{
	models.ToolNotifyUser:       {"Do NOT use this to deliver task results", "If this tool returns an error"},
	models.ToolScheduleFollowUp: {"Use it only when the owner", "If this tool returns an error"},
	models.ToolProposeGoal:      {"Use it only when the owner", "If this tool returns an error"},
	models.ToolScheduleReminder: {"Use it when the user says", "If this tool returns an error"},
}

// ConsentNote is the rule a stub of a consent-gated tool keeps: from each marker of the tool to the end of its sentence, in the description's words. It
// is false for a tool that is not consent-gated and for a description where any marker is missing.
func ConsentNote(name, description string) (string, bool) {
	markers, ok := consentMarkers[name]
	if !ok {
		return "", false
	}
	parts := make([]string, 0, len(markers))
	for _, m := range markers {
		i := strings.Index(description, m)
		if i < 0 {
			return "", false
		}
		rest := description[i:]
		if end := strings.Index(rest, ". "); end >= 0 {
			rest = rest[:end+1]
		}
		parts = append(parts, strings.TrimSpace(rest))
	}
	return strings.Join(parts, " "), true
}

// ParseJob is the job a client named, or "" for anything that is not one.
func ParseJob(s string) Job {
	switch j := Job(s); j {
	case JobScript, JobPanel, JobWidget, JobCreate:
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
	case stacksdk.ProposeWidgetTool:
		return JobWidget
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
	case JobWidget:
		return stacksdk.ProposeWidgetTool
	}
	return ""
}

// Tier is how firmly a job run keeps a tool's full schema.
type Tier int

const (
	// TierKept tools are never stubbed: the tool the job is about, what it reads, the server and the source the message names, the capabilities the
	// owner picked. Stubbing them would take the argument shape from the model that is about to fill it in (2026-12-21 review).
	TierKept Tier = iota
	// TierYields tools travel whole while the window has room for the conversation, and are stubbed, largest saving first, when it has not.
	TierYields
	// TierRest tools are stubs for a job run: still on the request and callable, validated against the full schema.
	TierRest
)

// TierOf is the tier of a tool for a run with this job, given the MCP servers and the sources the message named. A run with no job keeps every tool
// whole. With no server named every server's tools are tier 1, because the request may be about any of them; a source nobody named is a stub.
func (j Job) TierOf(name string, servers, sources []string) Tier {
	switch {
	case j == "" || name == j.Focus() || name == checkSetupTool || slices.Contains(jobCore, name):
		return TierKept
	case strings.HasPrefix(name, sourceToolPrefix):
		if slices.Contains(sources, strings.TrimPrefix(name, sourceToolPrefix)) {
			return TierKept
		}
	case strings.HasPrefix(name, mcpToolPrefix), strings.HasPrefix(name, mcpGuidePrefix):
		switch {
		case slices.Contains(servers, serverOf(name)):
			return TierKept
		case len(servers) == 0:
			return TierYields
		}
	case name == models.ToolCapabilities, slices.Contains(followsJob(j), name):
		return TierYields
	}
	return TierRest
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

// minTypoName is the shortest name that is still recognised with one letter wrong: in a shorter one, one letter makes another word.
const minTypoName = 6

// messageNames reports whether a message names a thing: it holds the name, or a word one letter off a long one ("nodeherde" for nodeherder, as the owner typed
// it on 2026-12-21). A wrong match only sends a few tools whole; a missed one takes the argument shapes from the server the run is about.
func messageNames(message, name string) bool {
	if strings.Contains(message, name) {
		return true
	}
	if len(name) < minTypoName {
		return false
	}
	words := strings.FieldsFunc(message, func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) && r != '-' && r != '_' })
	return slices.ContainsFunc(words, func(w string) bool { return oneEditApart(w, name) })
}

// oneEditApart reports whether a becomes b by adding, dropping or changing one byte.
func oneEditApart(a, b string) bool {
	if len(a) > len(b) {
		a, b = b, a
	}
	if len(b)-len(a) > 1 {
		return false
	}
	i := 0
	for i < len(a) && a[i] == b[i] {
		i++
	}
	if len(a) == len(b) {
		return i == len(a) || a[i+1:] == b[i+1:]
	}
	return a[i:] == b[i+1:]
}

// NamedServers is the MCP servers, among those the tools belong to, that the message names (case ignored, one letter off allowed), in the tools' order.
func NamedServers(message string, tools []proxy.Tool) []string {
	low := strings.ToLower(message)
	var out []string
	for _, t := range tools {
		server := serverOf(t.Function.Name)
		if server != "" && !slices.Contains(out, server) && messageNames(low, strings.ToLower(server)) {
			out = append(out, server)
		}
	}
	return out
}

// NamedSources is the saved HTTP sources, among those the tools belong to, that the message names (case ignored), in the tools' order.
func NamedSources(message string, tools []proxy.Tool) []string {
	low := strings.ToLower(message)
	var out []string
	for _, t := range tools {
		source, ok := strings.CutPrefix(t.Function.Name, sourceToolPrefix)
		if ok && source != "" && !slices.Contains(out, source) && messageNames(low, strings.ToLower(source)) {
			out = append(out, source)
		}
	}
	return out
}
