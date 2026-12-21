// tool_defer.go — a run on a window the tool schemas do not fit in sends the tools outside the everyday core as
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
	"llm-proxy/models"
)

// stubDescriptionMax bounds the one line of description a stub keeps.
const stubDescriptionMax = 140

// tightDescriptionMax is the same bound for a tight stub: enough to say what the tool is for.
const tightDescriptionMax = 100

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
		switch name := t.Function.Name; {
		case a.tight[name]:
			out[i] = tightStub(t)
		case a.deferred[name]:
			out[i] = stubTool(t)
		}
	}
	return out
}

// stubTool is a tool as a request names it when its schema is deferred: the same name, the first sentence of the description, and the
// schema's property names in the order the author wrote them (required arguments first), each with its type, its allowed values and, for a list
// or an object, the shape of what it holds, and the required lists. The names must stay: the model server builds the call grammar from them, so
// a tool with no properties could be called with no arguments at all (verified on the Qwen3-Coder template, 2026-12-20). What goes is the
// descriptions, formats and bounds. A tool without properties keeps its schema and only its description is cut.
func stubTool(t proxy.Tool) proxy.Tool { return stubAt(t, stubDescriptionMax, 0) }

// tightStub is stubTool for a run whose plain stubs still do not fit: a shorter sentence, and of a list or an object argument only its type and what it
// holds, not the shape inside. Every argument keeps its name and type, so the tool stays callable, and a wrong inner shape is answered by the tool itself.
func tightStub(t proxy.Tool) proxy.Tool { return stubAt(t, tightDescriptionMax, maxStubDepth-1) }

// stubAt stubs a tool with a description of at most descriptionMax and the shape of its arguments from the given depth on (maxStubDepth ends it).
func stubAt(t proxy.Tool, descriptionMax, depth int) proxy.Tool {
	params, ok := t.Function.Parameters.(map[string]any)
	if !ok {
		return t
	}
	if toolpolicy.ConsentGated(t.Function.Name) {
		note, ok := toolpolicy.ConsentNote(t.Function.Name, t.Function.Description)
		if !ok {
			return t // the rule cannot be found in a reworded description: the tool stays whole rather than lose it
		}
		t.Function.Description = joinSentences(firstSentence(t.Function.Description, descriptionMax), note)
	} else {
		t.Function.Description = firstSentence(t.Function.Description, descriptionMax)
	}
	// A built-in tool's properties are models.OrderedProperties, not a plain map (2026-12-21: asserting a map left every built-in whole).
	props, hasProps := models.SchemaProperties(params)
	if !hasProps || len(props) == 0 {
		return t
	}
	defs := schemaDefs(params)
	schema := map[string]any{"type": "object", "properties": stubProperties(params["properties"], props, requiredFields(params), defs, depth)}
	if required := requiredFields(params); len(required) > 0 {
		schema["required"] = required
	}
	t.Function.Parameters = schema
	return t
}

// stubProperties is a schema's properties with each value stubbed, in authored order when the source keeps one, else required first and then by name:
// the order is fixed, so the request prefix is byte-identical every turn, and it is the order a model writes its call in.
func stubProperties(source any, props map[string]any, required []string, defs map[string]any, depth int) models.OrderedProperties {
	if ordered, ok := source.(models.OrderedProperties); ok {
		return ordered.MapValues(func(_ string, v any) any { return stubProperty(v, defs, depth) })
	}
	out := make(map[string]any, len(props))
	for name, v := range props {
		out[name] = stubProperty(v, defs, depth)
	}
	return models.OrderedByRequired(out, required)
}

// maxStubDepth is how many levels of list items and object properties a stub keeps the shape of.
const maxStubDepth = 3

// stubProperty is a property reduced to its type, its allowed values and the shape of what it holds. The type must stay: with an empty schema
// the Qwen3-Coder template hands every value back as a string, so an object or array argument arrives as text (measured on the live server,
// 2026-12-20: type alone keeps objects, arrays, booleans and integers intact at 345 prompt tokens against 725 for the full schema). An enum stays
// too, or the model invents values and nothing but the tool checks them. The item type of a list and the property names of an object stay (to
// maxStubDepth), or the model cannot tell a call with the wrong item shape from a right one, and validation only reads the top level. A $ref
// reads as the definition it points at, a type written as a list or as anyOf/oneOf members (common in MCP schemas) as its first member that is
// not null.
func stubProperty(prop any, defs map[string]any, depth int) map[string]any {
	m, ok := prop.(map[string]any)
	if !ok {
		return map[string]any{}
	}
	m = flattenSchema(m, defs)
	out := map[string]any{}
	typ := propertyType(m)
	if typ != "" {
		out["type"] = typ
	}
	if enum, ok := m["enum"].([]any); ok && len(enum) > 0 {
		out["enum"] = enum
	}
	if depth >= maxStubDepth {
		return out
	}
	if items, ok := m["items"].(map[string]any); ok {
		out["items"] = stubProperty(items, defs, depth+1)
	}
	if props, ok := models.SchemaProperties(m); ok && len(props) > 0 {
		out["properties"] = stubProperties(m["properties"], props, requiredFields(m), defs, depth+1)
		if required := requiredFields(m); len(required) > 0 {
			out["required"] = required
		}
	}
	return out
}

// schemaDefs is the definitions a schema's $ref can point at ($defs, or definitions in older drafts).
func schemaDefs(params map[string]any) map[string]any {
	for _, key := range []string{"$defs", "definitions"} {
		if defs, ok := params[key].(map[string]any); ok {
			return defs
		}
	}
	return nil
}

// flattenSchema follows a $ref, and an anyOf/oneOf with no type of its own, to the schema that says what the value is. A $ref it cannot resolve
// reads as an object: an empty stub would hand the value back as text.
func flattenSchema(m map[string]any, defs map[string]any) map[string]any {
	for range 4 {
		if ref, ok := m["$ref"].(string); ok {
			target, found := defs[ref[strings.LastIndex(ref, "/")+1:]].(map[string]any)
			if !found {
				return map[string]any{"type": "object"}
			}
			m = target
			continue
		}
		if _, typed := m["type"]; typed {
			return m
		}
		next := firstMember(m)
		if next == nil {
			return m
		}
		m = next
	}
	return m
}

// firstMember is the first anyOf/oneOf member that is not null, nil when there is none.
func firstMember(m map[string]any) map[string]any {
	for _, key := range []string{"anyOf", "oneOf"} {
		members, _ := m[key].([]any)
		for _, member := range members {
			if mm, ok := member.(map[string]any); ok && mm["type"] != "null" {
				return mm
			}
		}
	}
	return nil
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

// joinSentences is a stub's first sentence followed by the consent note, once: the note may start with that sentence.
func joinSentences(first, note string) string {
	if strings.HasPrefix(note, strings.TrimSuffix(first, "…")) {
		return note
	}
	return first + " " + note
}

// firstSentence is text up to its first sentence end. Text that runs past max bytes is cut at the last word that fits, with an ellipsis, so a stub
// never ends in the middle of a word.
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
	if i := strings.LastIndex(cut, " "); i > 0 {
		cut = cut[:i]
	}
	return strings.TrimSpace(cut) + "…"
}

// fitSchemasToWindow decides, once per run, which tools are sent as stubs. The fixed part of the request (the head system message as
// the turn prepares it, the memory floor and the full tool schemas) is measured against the request limit; when it leaves less than the
// conversation's room (conversationRoom), tools outside the everyday core are stubbed, the largest saving first (ties by name), and only until the rest
// fits. Below the trigger nothing changes, so the request is the same as without this. The set depends on the tool list and the head
// alone, never on the conversation, so every turn of the run, and the model server's prompt cache with it, sees the same tools.
func (a *Agent) fitSchemasToWindow(head []proxy.Message, tools []proxy.Tool) {
	a.deferred = a.jobDeferred(tools)
	if a.job != "" || len(a.deferred) > 0 { // a job that stubbed nothing says so: the 2026-12-21 journal could not tell that from a job that never arrived
		a.logDeferral(deferral{decision: schemaFitJob, limit: a.stubLimit(), head: historyMessagesChars(head), full: toolSchemaChars(tools), sent: toolSchemaChars(a.wireTools(tools))})
	}
	if blocker := a.schemaFitBlocker(); blocker != "" {
		a.logSchemaFit(schemaFitLog{decision: blocker, tools: len(tools)})
		return
	}
	limit := a.stubLimit()
	fixed := a.fixedRequestChars(head, tools)
	room := a.conversationRoom(limit)
	over := fixed + hotMemoryMinChars + room - limit
	before := len(a.deferred)
	if limit <= 0 || over <= 0 {
		decision := schemaFitFits
		if limit <= 0 {
			decision = schemaFitNoBudget
		}
		a.logSchemaFit(schemaFitLog{decision: decision, limit: limit, fixed: fixed, room: room, tools: len(tools)})
		return
	}
	left := a.deferToFit(tools, over)
	if len(a.deferred) == before && len(a.tight) == 0 {
		a.logSchemaFit(schemaFitLog{decision: schemaFitNothingToStub, limit: limit, fixed: fixed, room: room, tools: len(tools), over: over})
		return
	}
	a.logDeferral(deferral{decision: schemaFitDeferred, limit: limit, head: historyMessagesChars(head), full: toolSchemaChars(tools), sent: toolSchemaChars(a.wireTools(tools)), stillOver: left > 0, over: left})
}

// deferToFit stubs tools until over characters are saved, and when every stub together does not save them, tightens the stubs. It returns what is
// still over.
func (a *Agent) deferToFit(tools []proxy.Tool, over int) int {
	deferred, left := a.chooseDeferred(tools, over)
	if a.deferred == nil {
		a.deferred = deferred
	} else {
		maps.Copy(a.deferred, deferred)
	}
	if left > 0 {
		a.tight, left = a.chooseTight(tools, left)
	}
	return left
}

// schemaFit is the decision fitSchemasToWindow reached for a run, logged by name so the journal says why a run did or did not stub
// its tool schemas. The 2026-12-21 chat on a 16k window sent all 46 schemas whole and the journal held no line saying why.
type schemaFit string

const (
	schemaFitDeferred      schemaFit = "deferred"        // some tools go as stubs (logged by logDeferral)
	schemaFitJob           schemaFit = "job"             // the run's job keeps its own tools whole and stubs the rest (ADR-0157)
	schemaFitFits          schemaFit = "fits"            // the fixed part leaves the conversation its room
	schemaFitNoWindow      schemaFit = "no_window"       // a cloud model whose window is not known: its budget is a cost allowance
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
	case !a.isLocalWorkload() && a.config.WindowTokens <= 0:
		return schemaFitNoWindow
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

// schemaFitLog is what the per-run decision line carries: the sizes the decision was made on, and, when the tools could not be fitted, by how much.
type schemaFitLog struct {
	decision           schemaFit
	limit, fixed, room int
	tools              int
	over               int
}

// logSchemaFit writes the one line per run that names the decision (Info: the per-run measurement ADR-0155 asked for). A decision that leaves the
// conversation short of its room says so at Warn with the amount (2026-12-21: it was an Info line with no number, so a run that read blind looked fine).
func (a *Agent) logSchemaFit(l schemaFitLog) {
	if a.deps.Logger == nil {
		return
	}
	args := []any{"decision", string(l.decision), "model", a.config.ModelName, "limit_chars", l.limit, "fixed_chars", l.fixed, "room_chars", l.room, "tools", l.tools}
	if l.over > 0 {
		a.deps.Logger.Warn("tool schema fit: the window cannot be fitted, the conversation is left short of its room (still over)", append(args, "over_chars", l.over)...)
		return
	}
	a.deps.Logger.Info("tool schema fit", args...)
}

// chooseDeferred picks, from the tools outside the core, those to stub to save at least over characters: the largest saving first,
// ties by name, so the choice is the same for the same tool list. It also returns what is still over when every candidate is stubbed.
func (a *Agent) chooseDeferred(tools []proxy.Tool, over int) (map[string]bool, int) {
	var candidates []stubSaving
	named := a.jobNamed(tools)
	for _, t := range tools {
		name := t.Function.Name
		if toolpolicy.KeptOnSmallWindow(name) || a.deferred[name] || a.tierOf(name, named) == toolpolicy.TierKept {
			continue
		}
		if saving := toolSchemaChars([]proxy.Tool{t}) - toolSchemaChars([]proxy.Tool{stubTool(t)}); saving > 0 {
			candidates = append(candidates, stubSaving{name: name, saving: saving})
		}
	}
	return takeSavings(candidates, over)
}

// chooseTight picks, from the stubs, those to tighten to save at least over characters: the tools outside the job before those it follows with, then the
// largest saving first. It also returns what is still over when every stub is tight.
func (a *Agent) chooseTight(tools []proxy.Tool, over int) (map[string]bool, int) {
	var candidates []stubSaving
	named := a.jobNamed(tools)
	for _, t := range tools {
		name := t.Function.Name
		if !a.deferred[name] {
			continue
		}
		if saving := toolSchemaChars([]proxy.Tool{stubTool(t)}) - toolSchemaChars([]proxy.Tool{tightStub(t)}); saving > 0 {
			candidates = append(candidates, stubSaving{name: name, saving: saving, last: a.job != "" && a.tierOf(name, named) != toolpolicy.TierRest})
		}
	}
	return takeSavings(candidates, over)
}

// stubSaving is what stubbing, or tightening, one tool saves; last marks a tool that gives way only after the others.
type stubSaving struct {
	name   string
	saving int
	last   bool
}

// takeSavings takes tools until over characters are saved: those marked last at the end, else the largest saving first, ties by name, so the choice is the
// same for the same tool list. It returns the tools taken and what is still over.
func takeSavings(candidates []stubSaving, over int) (map[string]bool, int) {
	slices.SortFunc(candidates, func(x, y stubSaving) int {
		switch {
		case x.last != y.last && y.last:
			return -1
		case x.last != y.last:
			return 1
		case x.saving != y.saving:
			return y.saving - x.saving
		}
		return strings.Compare(x.name, y.name)
	})
	taken := map[string]bool{}
	for _, c := range candidates {
		if over <= 0 {
			break
		}
		taken[c.name] = true
		over -= c.saving
	}
	return taken, max(over, 0)
}

// KeepSchemaWhole names a tool this run sends with its whole schema even when others are stubbed: the one the owner picked from the
// capabilities menu (ADR-0153), whose call is the point of the request. Call it before Execute.
func (a *Agent) KeepSchemaWhole(name string) { a.keepWhole = name }

// defersSchemas is whether this run is one that may send stubs: an assistant chat on a model whose window is known (served locally, or
// published by a cloud provider) that takes its tools natively and is not already on the small-window core list. An automation is never trimmed (nobody is there to see a
// missing tool); the XML path renders the full manual into the prompt.
func (a *Agent) defersSchemas() bool { return a.schemaFitBlocker() == "" }

// conversationRoom is what a request keeps for the conversation beyond its fixed part (head system message, memory, tool
// schemas): the share of the limit (ADR-0126), and on a run that may stub schemas on the smallest window that keeps every tool
// (16,384 tokens) at least one tool result at its ceiling. The stubs and the memory cap both leave it, so memory does not take back
// what the stubs freed. Every other run (a cloud model whose window is not known, automation, the XML path, the 8k core list, and any larger window, where the floor
// would cut memory at the default token ratio) keeps the share alone, and its request is unchanged.
func (a *Agent) conversationRoom(limit int) int {
	room := int(float64(limit) * hotMemoryConversationShare)
	if a.defersSchemas() && toolpolicy.AtSmallestFullWindow(a.windowTokens()) {
		room = max(room, minConversationRoomChars)
	}
	return room
}

// deferral is what a run's decision to defer is logged with.
type deferral struct {
	decision                schemaFit
	limit, head, full, sent int
	stillOver               bool
	over                    int // by how much the tools still leave the conversation short of its room, when stillOver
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
	msg := "tool schemas do not fit the window: tools outside the core are sent as stubs"
	log := a.deps.Logger.Info
	if d.stillOver {
		msg = "tool schemas do not fit the window and are still over after every tool that may be stubbed is (still over)"
		log = a.deps.Logger.Warn
	}
	log(msg, "decision", string(d.decision), "job", string(a.job), "limit_chars", d.limit, "head_chars", d.head, "schema_chars_full", d.full, "schema_chars_sent", d.sent,
		"deferred", len(names), "tightened", len(a.tight), "still_over", d.stillOver, "over_chars", d.over, "deferred_tools", names)
}

// SetJob gives the run its job and the message the owner typed, before Execute. The job's set of tools travels whole and the others as stubs, on any
// provider (ADR-0157); a message that names an MCP server adds that server's tools and guide to the set.
func (a *Agent) SetJob(job toolpolicy.Job, message string) {
	a.job, a.jobMessage = job, message
}

// jobNames is what the job's message named: the MCP servers and the saved sources whose tools the run is about.
type jobNames struct{ servers, sources []string }

// jobNamed is the servers and sources the job's message names; the zero value when the run has no job.
func (a *Agent) jobNamed(tools []proxy.Tool) jobNames {
	if a.job == "" {
		return jobNames{}
	}
	return jobNames{servers: toolpolicy.NamedServers(a.jobMessage, tools), sources: toolpolicy.NamedSources(a.jobMessage, tools)}
}

// tierOf is how firmly this run keeps a tool's full schema: the job's tier (docs/PLANS/cross-cutting/job-run-tool-room-fit.md), the tool the owner
// picked from the capabilities menu always, and for a run with no job every tool yields to the window, which is what it did before jobs.
func (a *Agent) tierOf(name string, n jobNames) toolpolicy.Tier {
	switch {
	case name == a.keepWhole:
		return toolpolicy.TierKept
	case a.job == "":
		return toolpolicy.TierYields
	}
	return a.job.TierOf(name, n.servers, n.sources)
}

// jobDeferred is the tools the run's job sends as stubs: every tool outside its tiers 0 and 1 whose stub is smaller than its schema. Tier 1 stays
// whole here and yields to the window pass only when the window has not room. A run with no job, a chat that does not take native tools, an
// automation and a run already on the core list have none.
func (a *Agent) jobDeferred(tools []proxy.Tool) map[string]bool {
	if a.job == "" || a.config.Channel != ChannelAssistant || !a.config.UseNativeTools || a.smallWindow {
		return nil
	}
	named := a.jobNamed(tools)
	var deferred map[string]bool
	for _, t := range tools {
		name := t.Function.Name
		if a.tierOf(name, named) != toolpolicy.TierRest || toolSchemaChars([]proxy.Tool{t}) <= toolSchemaChars([]proxy.Tool{stubTool(t)}) {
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
