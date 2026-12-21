// tool_defer.go — a run on a local window the tool schemas do not fit in sends the tools outside the everyday core as
// names-only stubs. Every tool stays on the request and callable by name; only what a schema spends on descriptions and
// types is left out (ADR-0155).
package assistant

import (
	"context"
	"maps"
	"slices"
	"strings"
	"unicode/utf8"

	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/proxy"
)

// stubDescriptionMax bounds the one line of description a stub keeps.
const stubDescriptionMax = 140

// minConversationRoomChars is the least room a run that may stub schemas keeps for the conversation beyond the fixed part of its
// request: one tool result at its ceiling (resultCapCeiling). With only the 4% share (about 1.9k characters on a 16k window) the
// sieve cut every result of conv_20261220212749 to about 300 characters, and the model, unable to read what it had fetched,
// thought until the window ran out.
const minConversationRoomChars = resultCapCeiling

// wireTools is the tool list a request carries: tools as they are, or, when this run deferred schemas, the same tools with the
// deferred ones as stubs. Only the request is affected: validation, the tool manual and the plan prompt read the full list.
func (a *Agent) wireTools(tools []proxy.Tool) []proxy.Tool {
	if len(a.deferred) == 0 {
		return tools
	}
	out := make([]proxy.Tool, len(tools))
	for i, t := range tools {
		out[i] = t
		if a.deferred[t.Function.Name] {
			out[i] = stubTool(t)
		}
	}
	return out
}

// stubTool is a tool as a request names it when its schema is deferred: the same name, the first sentence of the
// description, and the schema's property names, each with its type only, and the required list. The names must stay: the model server builds the
// call grammar from them, so a tool with no properties could be called with no arguments at all (verified on the Qwen3-Coder
// template, 2026-12-20). A tool without properties already is as small as it gets and is returned as it is.
func stubTool(t proxy.Tool) proxy.Tool {
	params, ok := t.Function.Parameters.(map[string]any)
	props, hasProps := params["properties"].(map[string]any)
	if !ok || !hasProps || len(props) == 0 {
		return t
	}
	names := make([]string, 0, len(props))
	for name := range props {
		names = append(names, name)
	}
	slices.Sort(names) // a fixed order: the request prefix must be byte-identical every turn
	stubProps := make(map[string]any, len(props))
	for _, name := range names {
		stubProps[name] = stubProperty(props[name])
	}
	schema := map[string]any{"type": "object", "properties": stubProps}
	if required := requiredFields(params); len(required) > 0 {
		schema["required"] = required
	}
	t.Function.Parameters = schema
	t.Function.Description = firstSentence(t.Function.Description, stubDescriptionMax)
	return t
}

// stubProperty is a property reduced to its type and its allowed values. The type must stay: with an empty schema the Qwen3-Coder template
// hands every value back as a string, so an object or array argument arrives as text (measured on the live server, 2026-12-20: type
// alone keeps objects, arrays, booleans and integers intact at 345 prompt tokens against 725 for the full schema). An enum stays too, or
// the model invents values and nothing but the tool checks them. A type written as a list, or as anyOf/oneOf members (common in MCP
// schemas), reads as its first member that is not null.
func stubProperty(prop any) map[string]any {
	m, ok := prop.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	out := map[string]any{}
	if typ := propertyType(m); typ != "" {
		out["type"] = typ
	}
	if enum, ok := m["enum"].([]any); ok && len(enum) > 0 {
		out["enum"] = enum
	}
	return out
}

func propertyType(m map[string]any) string {
	switch typ := m["type"].(type) {
	case string:
		return typ
	case []any:
		for _, v := range typ {
			if s, ok := v.(string); ok && s != "null" {
				return s
			}
		}
	}
	for _, key := range []string{"anyOf", "oneOf"} {
		if members, ok := m[key].([]any); ok {
			for _, member := range members {
				if mm, ok := member.(map[string]any); ok {
					if typ := propertyType(mm); typ != "" && typ != "null" {
						return typ
					}
				}
			}
		}
	}
	return ""
}

// firstSentence is text up to its first sentence end, cut at max bytes on a rune boundary.
func firstSentence(text string, max int) string {
	text = strings.TrimSpace(text)
	if i := strings.Index(text, ". "); i >= 0 {
		text = text[:i+1]
	}
	if len(text) <= max {
		return text
	}
	cut := text[:max]
	for !utf8.ValidString(cut) {
		cut = cut[:len(cut)-1]
	}
	return strings.TrimSpace(cut)
}

// fitSchemasToWindow decides, once per run, which tools are sent as stubs. The fixed part of the request (the head system message as
// the turn prepares it, the memory floor and the full tool schemas) is measured against the request limit; when it leaves less than the
// conversation's room (conversationRoom), tools outside the everyday core are stubbed, the largest saving first (ties by name), and only until the rest
// fits. Below the trigger nothing changes, so the request is the same as without this. The set depends on the tool list and the head
// alone, never on the conversation, so every turn of the run, and the model server's prompt cache with it, sees the same tools.
func (a *Agent) fitSchemasToWindow(head []proxy.Message, tools []proxy.Tool) {
	a.deferred = a.jobDeferred(tools)
	if len(a.deferred) > 0 {
		a.logDeferral(deferral{decision: schemaFitJob, head: historyMessagesChars(head), full: toolSchemaChars(tools), sent: toolSchemaChars(a.wireTools(tools))})
	}
	if blocker := a.schemaFitBlocker(); blocker != "" {
		a.logSchemaFit(schemaFitLog{decision: blocker, tools: len(tools)})
		return
	}
	limit := a.requestLimit()
	fixed := a.fixedRequestChars(head, tools)
	room := a.conversationRoom(limit)
	over := fixed + hotMemoryMinChars + room - limit
	if limit <= 0 || over <= 0 {
		decision := schemaFitFits
		if limit <= 0 {
			decision = schemaFitNoBudget
		}
		a.logSchemaFit(schemaFitLog{decision: decision, limit: limit, fixed: fixed, room: room, tools: len(tools)})
		return
	}
	deferred, left := a.chooseDeferred(tools, over)
	if len(deferred) == 0 {
		a.logSchemaFit(schemaFitLog{decision: schemaFitNothingToStub, limit: limit, fixed: fixed, room: room, tools: len(tools)})
		return
	}
	if a.deferred == nil {
		a.deferred = deferred
	} else {
		maps.Copy(a.deferred, deferred)
	}
	a.logDeferral(deferral{decision: schemaFitDeferred, limit: limit, head: historyMessagesChars(head), full: toolSchemaChars(tools), sent: toolSchemaChars(a.wireTools(tools)), stillOver: left > 0})
}

// schemaFit is the decision fitSchemasToWindow reached for a run, logged by name so the journal says why a run did or did not stub
// its tool schemas. The 2026-12-21 chat on a 16k window sent all 46 schemas whole and the journal held no line saying why.
type schemaFit string

const (
	schemaFitDeferred      schemaFit = "deferred"        // some tools go as stubs (logged by logDeferral)
	schemaFitJob           schemaFit = "job"             // the run's job keeps its own tools whole and stubs the rest (ADR-0157)
	schemaFitFits          schemaFit = "fits"            // the fixed part leaves the conversation its room
	schemaFitNotLocal      schemaFit = "not_local"       // a cloud budget is a cost allowance, not a window
	schemaFitNotChat       schemaFit = "not_chat"        // an automation is never trimmed
	schemaFitSmallWindow   schemaFit = "small_window"    // already on the 8k core list
	schemaFitNotNative     schemaFit = "not_native"      // the XML path renders the manual into the prompt
	schemaFitNoBudget      schemaFit = "no_budget"       // no context budget, or no request limit from it
	schemaFitNothingToStub schemaFit = "nothing_to_stub" // over the limit, but every tool is core or already as small as a stub
	schemaFitListError     schemaFit = "list_error"      // the tool list could not be read
	schemaFitNoRun         schemaFit = "no_run"          // no run in progress to read the head from
)

// schemaFitBlocker is why this run may not stub schemas, or "" when it may (see defersSchemas for the reasons).
func (a *Agent) schemaFitBlocker() schemaFit {
	switch {
	case !a.isLocalWorkload():
		return schemaFitNotLocal
	case a.config.Channel != ChannelAssistant:
		return schemaFitNotChat
	case a.smallWindow:
		return schemaFitSmallWindow
	case !a.config.UseNativeTools:
		return schemaFitNotNative
	case a.config.ContextBudget <= 0:
		return schemaFitNoBudget
	}
	return ""
}

// schemaFitLog is what the per-run decision line carries: the sizes the decision was made on.
type schemaFitLog struct {
	decision           schemaFit
	limit, fixed, room int
	tools              int
}

// logSchemaFit writes the one line per run that names the decision (Info: the per-run measurement ADR-0155 asked for).
func (a *Agent) logSchemaFit(l schemaFitLog) {
	if a.deps.Logger == nil {
		return
	}
	a.deps.Logger.Info("tool schema fit", "decision", string(l.decision), "model", a.config.ModelName, "limit_chars", l.limit,
		"fixed_chars", l.fixed, "room_chars", l.room, "tools", l.tools)
}

// chooseDeferred picks, from the tools outside the core, those to stub to save at least over characters: the largest saving first,
// ties by name, so the choice is the same for the same tool list. It also returns what is still over when every candidate is stubbed.
func (a *Agent) chooseDeferred(tools []proxy.Tool, over int) (map[string]bool, int) {
	type candidate struct {
		name   string
		saving int
	}
	var candidates []candidate
	for _, t := range tools {
		name := t.Function.Name
		if toolpolicy.KeptOnSmallWindow(name) || name == a.keepWhole || a.deferred[name] {
			continue
		}
		if saving := toolSchemaChars([]proxy.Tool{t}) - toolSchemaChars([]proxy.Tool{stubTool(t)}); saving > 0 {
			candidates = append(candidates, candidate{name, saving})
		}
	}
	slices.SortFunc(candidates, func(x, y candidate) int {
		if x.saving != y.saving {
			return y.saving - x.saving
		}
		return strings.Compare(x.name, y.name)
	})
	deferred := map[string]bool{}
	for _, c := range candidates {
		if over <= 0 {
			break
		}
		deferred[c.name] = true
		over -= c.saving
	}
	return deferred, max(over, 0)
}

// KeepSchemaWhole names a tool this run sends with its whole schema even when others are stubbed: the one the owner picked from the
// capabilities menu (ADR-0153), whose call is the point of the request. Call it before Execute.
func (a *Agent) KeepSchemaWhole(name string) { a.keepWhole = name }

// defersSchemas is whether this run is one that may send stubs: a local assistant chat that takes its tools natively and is not already
// on the small-window core list. Cloud budgets are cost allowances, not windows; an automation is never trimmed (nobody is there to see a
// missing tool); the XML path renders the full manual into the prompt.
func (a *Agent) defersSchemas() bool { return a.schemaFitBlocker() == "" }

// conversationRoom is what a local request keeps for the conversation beyond its fixed part (head system message, memory, tool
// schemas): the share of the limit (ADR-0126), and on a run that may stub schemas on the smallest window that keeps every tool
// (16,384 tokens) at least one tool result at its ceiling. The stubs and the memory cap both leave it, so memory does not take back
// what the stubs freed. Every other run (cloud, automation, the XML path, the 8k core list, and any larger window, where the floor
// would cut memory at the default token ratio) keeps the share alone, and its request is unchanged.
func (a *Agent) conversationRoom(limit int) int {
	room := int(float64(limit) * hotMemoryConversationShare)
	if a.defersSchemas() && toolpolicy.AtSmallestFullWindow(a.config.WorkloadClass, a.config.ContextBudget, a.config.MaxTokens) {
		room = max(room, minConversationRoomChars)
	}
	return room
}

// deferral is what a run's decision to defer is logged with.
type deferral struct {
	decision                schemaFit
	limit, head, full, sent int
	stillOver               bool
}

func (a *Agent) logDeferral(d deferral) {
	if a.deps.Logger == nil {
		return
	}
	names := make([]string, 0, len(a.deferred))
	for name := range a.deferred {
		names = append(names, name)
	}
	slices.Sort(names)
	a.deps.Logger.Info("tool schemas do not fit the window: tools outside the core are sent as stubs",
		"decision", string(d.decision), "limit_chars", d.limit, "head_chars", d.head, "schema_chars_full", d.full, "schema_chars_sent", d.sent,
		"deferred", len(names), "still_over", d.stillOver, "deferred_tools", names)
}

// SetJob gives the run its job and the message the owner typed, before Execute. The job's set of tools travels whole and the others as stubs, on any
// provider (ADR-0157); a message that names an MCP server adds that server's tools and guide to the set.
func (a *Agent) SetJob(job toolpolicy.Job, message string) {
	a.job, a.jobMessage = job, message
}

// jobDeferred is the tools the run's job sends as stubs: every tool outside its set whose stub is smaller than its schema. A run with no job, a
// chat that does not take native tools, an automation and a run already on the core list have none.
func (a *Agent) jobDeferred(tools []proxy.Tool) map[string]bool {
	if a.job == "" || a.config.Channel != ChannelAssistant || !a.config.UseNativeTools || a.smallWindow {
		return nil
	}
	servers := toolpolicy.NamedServers(a.jobMessage, tools)
	var deferred map[string]bool
	for _, t := range tools {
		name := t.Function.Name
		if a.job.Whole(name, servers) || name == a.keepWhole || name == a.job.Focus() || toolSchemaChars([]proxy.Tool{t}) <= toolSchemaChars([]proxy.Tool{stubTool(t)}) {
			continue
		}
		if deferred == nil {
			deferred = map[string]bool{}
		}
		deferred[name] = true
	}
	return deferred
}

// deferToolSchemas runs fitSchemasToWindow for the run being started: the head system message and the tool list the run is offered.
func (a *Agent) deferToolSchemas(ctx context.Context) {
	tools, err := a.deps.Provider.ListTools(ctx)
	if err != nil {
		a.logSchemaFit(schemaFitLog{decision: schemaFitListError})
		return
	}
	if a.runS == nil {
		a.logSchemaFit(schemaFitLog{decision: schemaFitNoRun, tools: len(tools)})
		return
	}
	var head []proxy.Message
	if h := a.runS.history; len(h) > 0 && h[0].Role == proxy.SystemRole {
		head = h[:1]
	}
	a.fitSchemasToWindow(head, tools)
}
