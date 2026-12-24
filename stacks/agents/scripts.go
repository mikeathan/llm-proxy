package agents

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// Scripted sources (rung 3, ADR-0152): a transform the core's builder model wrote from the shape of one source's answer and that the core runs in its
// jail. The stack stores it and feeds it; it never writes, runs or sees the interpreter. A saved script is a tool only panels read (script_<id>), never
// one a chat is offered: a chat would otherwise get a way to run saved code on a model's say.
const (
	// ProposeScriptTool is the tool the model asks for a script with. It takes the owner's words and a source and never any code.
	ProposeScriptTool = stacksdk.ProposeScriptTool
	// ScriptToolPrefix starts the name of a saved script's tool.
	ScriptToolPrefix = "script_"
	// ScriptCardKind is the kind of the chat card a started build becomes.
	ScriptCardKind = stacksdk.DraftScriptCard
	// RouteScripts lists (GET), saves a ready build (POST) and removes (DELETE, the id in the query, repeated for several) scripts.
	RouteScripts = "/admin/api/scripts"
	// RouteScriptsBuild reads a build by the id in the query; RouteScriptsBuildCancel stops it (the id in the body).
	RouteScriptsBuild       = "/admin/api/scripts/build"
	RouteScriptsBuildCancel = "/admin/api/scripts/build/cancel"
	// RouteScriptsUpdate switches a script off or on and renames it (the id in the body). The id never changes, so a panel keeps reading it.
	RouteScriptsUpdate = "/admin/api/scripts/update"
	// RouteScriptsRestore puts a removed script back (the id in the body), from the shelf the last few removed ones are kept on.
	RouteScriptsRestore = "/admin/api/scripts/restore"
	// CodePanelsBlank is the problem code of a replace refused because a saved panel would show nothing from the new code (Force overrides it).
	CodePanelsBlank = "panels_blank"
	// MaxScripts bounds what is saved: every one is a tool a panel may name.
	MaxScripts = 12
	// MaxRemovedScripts bounds the shelf of removed scripts a chat card can add back.
	MaxRemovedScripts = 12
	// maxScriptTitle is the longest title, in characters.
	maxScriptTitle = 60
	// maxOfferedTitle is the longest name a card offers, in characters: it heads a dashboard card, so it is shorter than a name may be.
	maxOfferedTitle = 48
)

// savedScript is a script as kept in the settings. Code and Paths are the builder's own words about the owner's data: they are shown as text only and
// run only by the core, against the recorded shape.
type savedScript struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Request string `json:"request"`
	Source  string `json:"source"`
	// SourceKind says what Source names: empty is an HTTP source, as every script stored before MCP reads was.
	SourceKind string          `json:"source_kind,omitempty"`
	Read       string          `json:"read"`
	Code       string          `json:"code"`
	Paths      json.RawMessage `json:"paths"`
	// Off says the owner switched it off: it runs nothing, a panel on it shows that, and a new panel is not offered it.
	Off bool `json:"off,omitempty"`
	// Calls are the MCP tool calls of a script of kind mcp-calls (ADR-0156), their arguments fixed by the owner's step-up save.
	Calls []scriptCall `json:"calls,omitempty"`
	// Choices are the lists a panel on it may offer (script_choices.go): each sets an argument of the calls that hold its first option.
	Choices []panels.Choice `json:"choices,omitempty"`
	// SavedAt is when this code was saved (a new script, or a build put in place of one), RFC 3339 in UTC; empty for a script saved before dates were
	// kept. It is text, not a time, so a script without one reads and compares exactly as the change ledger kept it.
	SavedAt string `json:"saved_at,omitempty"`
}

// SourceMCP is the source kind of a script over a saved read of an MCP server (ADR-0154).
const SourceMCP = "mcp"

func (sc savedScript) fromMCP() bool { return sc.SourceKind == SourceMCP }

// only is the scriptSave.Only that keeps a save, restore or undo to the kind this script was made over.
func (sc savedScript) only() string {
	if sc.fromCalls() {
		return SourceMCPCalls
	}
	if sc.fromMCP() {
		return SourceMCP
	}
	return "http"
}

func viewOfScript(sc savedScript) scriptView {
	return scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, SourceKind: sc.SourceKind, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off, Calls: sc.Calls, Choices: sc.Choices, SavedAt: sc.SavedAt}
}

func (sc savedScript) toolName() string { return ScriptToolPrefix + sc.ID }

const (
	rebuildAdvice = " Ask the assistant to rebuild this script."
	scriptsOff    = "scripts are not available on this computer"
	noBuild       = "this build is no longer kept: ask again"
	scriptIsOff   = "this script is switched off: switch it on under Agents, Tools, Scripts"
)

const proposeScriptDescription = "Build a script that computes from JSON answers what a panel cannot: percent change, a join, other units, groups. " +
	"Give the request in plain words, never code: the core builds it in a few minutes and the owner adds it from a card. " +
	"In calls name the tools whose answers it needs, with the args that worked when you tried them; the core finds the values. " +
	"A script sees only the answers now: never an earlier answer, a history or a 'last two readings'; no internet, files or secrets. Picking, ranking and totals need no script: use propose_panel. " + stacksdk.DraftFixRule

const proposeScriptSchema = `{"type":"object","required":["request"],"properties":{` +
	`"request":{"type":"string","description":"what to compute, in the owner's words"},` +
	`"title":{"type":"string","description":"2 to 5 words saying what it shows"},` +
	`"calls":{"type":"array","minItems":1,"maxItems":4,"description":"the tools the script reads, each called once now","items":{"type":"object","required":["tool"],"properties":{` +
	`"tool":{"type":"string","description":"an MCP or source__ tool, named as in your list of tools"},"args":{"type":"object","description":"every value the tool requires"}}}},` +
	choicesProperty + `}}`

func proposeScriptTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeScriptTool, Title: "Build a script", Source: "scripts",
		Description: stacksdk.CleanText(proposeScriptDescription, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(proposeScriptSchema),
	}
}

// scriptable says whether a script could be built now: the host runs scripts and either an enabled HTTP source or an MCP server's saved read is listed.
func scriptable(t *toolsState, set settings) bool {
	if t == nil || t.host.Script == nil {
		return false
	}
	hasHTTP := !set.SourcesOff && slices.ContainsFunc(set.Sources, func(src sources.Source) bool { return src.Enabled && src.Validate() == nil })
	return hasHTTP || len(mcpScriptServers(set)) > 0 || mcpReadable(t, set)
}

// scriptableNames is the sentence naming the sources a script can be built over, for a refusal.
func scriptableNames(set settings) string {
	var http []string
	if !set.SourcesOff {
		for _, src := range set.Sources {
			if src.Enabled && src.Validate() == nil {
				http = append(http, src.Name)
			}
		}
	}
	mcp := mcpScriptServers(set)
	switch {
	case len(http) == 0 && len(mcp) == 0:
		return "No HTTP source is on and no MCP server has a saved read."
	case len(mcp) == 0:
		return "The sources a script can be built over: " + strings.Join(http, ", ") + ". No MCP server has a saved read."
	case len(http) == 0:
		return "No HTTP source is on. The MCP servers with a saved read a script can be built over: " + strings.Join(mcp, ", ") + "."
	}
	return "The HTTP sources a script can be built over: " + strings.Join(http, ", ") + ". The MCP servers with a saved read: " + strings.Join(mcp, ", ") + "."
}

// scriptTools are the saved scripts as tools: only for a panel (panelData), and only those whose source is still listed and switched on.
func scriptTools(set settings) []stacksdk.DynamicTool {
	var out []stacksdk.DynamicTool
	for _, sc := range set.Scripts {
		if sc.Off || !scriptSourceOn(set, sc) {
			continue
		}
		out = append(out, stacksdk.DynamicTool{
			Name: sc.toolName(), Title: sc.Title, Source: "scripts",
			Description: stacksdk.CleanText("The saved script \""+sc.Title+"\" over "+sc.Source+": its answer as JSON.", stacksdk.MaxDynamicToolDescription),
			Schema:      choicesSchema(sc.Choices),
		})
	}
	return out
}

// scriptSourceOn says the source a saved script reads is still there to read: an enabled HTTP source, or a saved read of an enabled MCP server set to Allow.
func scriptSourceOn(set settings, sc savedScript) bool {
	if sc.fromCalls() {
		return callsOn(set, sc.Calls)
	}
	if sc.fromMCP() {
		_, ok := mcpReadNamed(set, sc.Source, sc.Read)
		return ok
	}
	src, ok := sourceNamed(set, sc.Source)
	return !set.SourcesOff && ok && src.Enabled && src.Validate() == nil
}

func scriptNamed(set settings, tool string) (savedScript, bool) {
	i := slices.IndexFunc(set.Scripts, func(sc savedScript) bool { return sc.toolName() == tool })
	if i < 0 {
		return savedScript{}, false
	}
	return set.Scripts[i], true
}

// scriptInput reads one saved read of a source and returns its whole answer as JSON: the decoded body, never the rendered text a model reads (that
// is cut to a cap and shows picked values only).
func (s *Stack) scriptInput(ctx context.Context, t *toolsState, set settings, source, read string) (json.RawMessage, string) {
	in, _, why := s.scriptReading(ctx, t, set, source, read)
	return in, why
}

// savedScriptInput is the input of a saved script, from the kind of source it was built over.
func (s *Stack) savedScriptInput(ctx context.Context, t *toolsState, set settings, sc savedScript) (json.RawMessage, string) {
	if sc.fromCalls() {
		return s.callsInput(ctx, t, set, sc.Calls)
	}
	if sc.fromMCP() {
		return mcpReadInput(ctx, t, set, sc.Source, sc.Read)
	}
	return s.scriptInput(ctx, t, set, sc.Source, sc.Read)
}

// mcpReadInput calls a server's saved read for a script's input: the whole answer as JSON (mcpclient.RawJSON), never the text a model reads. The
// arguments are the ones the owner saved; the pool refuses a server that is off, not set to Allow, or not connected.
func mcpReadInput(ctx context.Context, t *toolsState, set settings, server, read string) (json.RawMessage, string) {
	if t == nil || t.pool == nil {
		return nil, "MCP servers are not available now"
	}
	rd, ok := mcpReadNamed(set, server, read)
	if !ok {
		return nil, "that saved read is gone: " + stacksdk.CleanText(read, 40) + " on " + stacksdk.CleanText(server, 40)
	}
	return t.pool.CallRead(ctx, server, rd.Tool, rd.Args)
}

// mcpReadNamed is the saved read of a listed, enabled server set to Allow; a server that is off or on Ask has none a script may use.
func mcpReadNamed(set settings, server, read string) (mcpclient.SavedRead, bool) {
	if set.MCPOff {
		return mcpclient.SavedRead{}, false
	}
	i := slices.IndexFunc(set.MCPServers, func(sv mcpclient.Server) bool { return sv.Name == server })
	if i < 0 {
		return mcpclient.SavedRead{}, false
	}
	sv := set.MCPServers[i].Normalize()
	if !sv.Enabled || sv.Trust != mcpclient.TrustAllow {
		return mcpclient.SavedRead{}, false
	}
	j := slices.IndexFunc(sv.Reads, func(r mcpclient.SavedRead) bool { return r.Name == read })
	if j < 0 {
		return mcpclient.SavedRead{}, false
	}
	return sv.Reads[j], true
}

// mcpScriptServers names the servers a script may be built over now: enabled, set to Allow, with at least one saved read.
func mcpScriptServers(set settings) []string {
	var out []string
	if set.MCPOff {
		return nil
	}
	for _, sv := range set.MCPServers {
		if sv = sv.Normalize(); sv.Enabled && sv.Trust == mcpclient.TrustAllow && len(sv.Reads) > 0 {
			out = append(out, sv.Name)
		}
	}
	return out
}

// mcpScriptReads are the saved reads of a server a script may be built over, as ordinary reads (name, words, fields) so the builder, Dry and the
// refusal that lists them treat both kinds of source the same.
func mcpScriptReads(set settings, server string) []sources.Read {
	if !slices.Contains(mcpScriptServers(set), server) {
		return nil
	}
	var out []sources.Read
	for _, sv := range set.MCPServers {
		if sv.Name != server {
			continue
		}
		for _, r := range sv.Reads {
			rd := sources.Read{Name: r.Name, About: r.About}
			for _, f := range r.Fields {
				rd.Fields = append(rd.Fields, sources.Field{Label: f.Label, Path: f.Path, Unit: f.Unit})
			}
			out = append(out, rd)
		}
	}
	return out
}

// readOf is the read named, or the only one when none is named.
func readOf(reads []sources.Read, name string) (sources.Read, bool) {
	if name == "" && len(reads) == 1 {
		return reads[0], true
	}
	for _, r := range reads {
		if r.Name == name {
			return r, true
		}
	}
	return sources.Read{}, false
}

// scriptReading is scriptInput that also returns the reading, so a caller can check the read's fields against the answer.
func (s *Stack) scriptReading(ctx context.Context, t *toolsState, set settings, source, read string) (json.RawMessage, sources.Reading, string) {
	src, ok := sourceNamed(set, source)
	if !ok || !src.Enabled || src.Validate() != nil {
		return nil, sources.Reading{}, "no such source is on now"
	}
	reading, err := t.reader.Read(ctx, src, read)
	if err != nil {
		return nil, reading, err.Error()
	}
	if reading.Body == nil {
		return nil, reading, "the source did not answer with JSON a script can work on"
	}
	in, err := json.Marshal(reading.Body)
	if err != nil {
		return nil, reading, "the source's answer could not be written as JSON"
	}
	return in, reading, ""
}

// readHint is the owner's own words about a read, for the builder: its description and where it picks each value from, as the Python subscripts that
// read it from the top of the input (a path that starts with data otherwise reads as the script's own data variable; see callsHint). It is saved
// config, never a value of the answer, and the core cleans and caps it again.
func readHint(rd sources.Read) string {
	hint := strings.TrimSpace(rd.About)
	var picks []string
	for _, f := range rd.Fields {
		picks = append(picks, f.Label+" at "+strings.TrimSpace(subscripts(f.Path)))
	}
	if len(picks) > 0 {
		hint += ". The read picks, each at the place shown from the top of the input: " + strings.Join(picks, "; ")
	}
	return hint
}

// scriptShape reads the answer a build works on and refuses, before any model run, an answer that cannot hold what the read names.
func (s *Stack) scriptShape(ctx context.Context, t *toolsState, set settings, src sources.Source, rd sources.Read) (json.RawMessage, *stacksdk.ToolResult) {
	in, reading, why := s.scriptReading(ctx, t, set, src.Name, rd.Name)
	if why != "" {
		res := refuse("the source could not be read for its shape: %s", why)
		return nil, &res
	}
	if dry := reading.Dry(rd); len(dry) > 0 {
		res := dryRefusal(src.Name, rd.Name, dry)
		return nil, &res
	}
	return in, nil
}

// mcpScriptShape reads the saved read of an MCP server for a build's shape and refuses, before any model run, an answer that cannot hold what the read
// names. Its fields are picked by sources.ReadingOf, the same code a fetched answer goes through.
func (s *Stack) mcpScriptShape(ctx context.Context, t *toolsState, set settings, server string, rd sources.Read) (json.RawMessage, *stacksdk.ToolResult) {
	in, why := mcpReadInput(ctx, t, set, server, rd.Name)
	if why != "" {
		res := refuse("the MCP read could not be read for its shape: %s", stacksdk.CleanText(why, 200))
		return nil, &res
	}
	var body any
	if err := json.Unmarshal(in, &body); err != nil {
		res := refuse("the MCP read's answer could not be read as JSON")
		return nil, &res
	}
	if dry := sources.ReadingOf(server, rd, body, s.now()).Dry(rd); len(dry) > 0 {
		res := dryRefusalIn("under Agents, Tools (the tool may need other arguments)", server, rd.Name, dry)
		return nil, &res
	}
	return in, nil
}

// dryRefusal words, for the owner, a read whose named fields the service did not send, so no model run is spent on data that cannot answer. Labels and
// paths are the owner's own text; they are cut like any text shown back.
func dryRefusal(source, read string, dry []sources.Field) stacksdk.ToolResult {
	return dryRefusalIn("in Sources (the service may need a user or another parameter in its path)", source, read, dry)
}

// dryRefusalIn is dryRefusal naming where the owner fixes the read.
func dryRefusalIn(where, source, read string, dry []sources.Field) stacksdk.ToolResult {
	parts := make([]string, 0, len(dry))
	for _, f := range dry {
		parts = append(parts, fmt.Sprintf("%s (%s)", stacksdk.CleanText(f.Label, 40), stacksdk.CleanText(f.Path, 80)))
	}
	return refuse("no script was started: the %s read of %s answers without %s, so a script would have nothing to work on. Tell the owner to fix that read %s and then ask again. "+
		"Do not offer another script on that read.",
		stacksdk.CleanText(read, 40), stacksdk.CleanText(source, 40), strings.Join(parts, ", "), where)
}

// scriptProblem words a refusal of the Script port. Every sentence is the core's own fixed one, so none carries the script or the data.
func scriptProblem(err error) (msg string, transient bool) {
	var e *stacksdk.Error
	if !errors.As(err, &e) {
		return "the script could not be run", false
	}
	switch e.Code {
	case stacksdk.CodeUnavailable:
		return e.Message, true
	case stacksdk.CodeInvalid:
		return e.Message + rebuildAdvice, false
	}
	return e.Message, false
}

// callScript runs a saved script on its source's answer. A busy host is transient (a panel keeps its last good reading); every other failure is the
// core's fixed sentence, noted for the Panels page.
func (s *Stack) callScript(ctx context.Context, t *toolsState, set settings, sc savedScript, args json.RawMessage) (stacksdk.ToolResult, error) {
	at, why := pickedOptions(sc.Choices, args)
	if why != "" {
		return stacksdk.ToolResult{IsError: true, Text: why}, nil
	}
	sc.Calls = pickedCalls(sc.Choices, sc.Calls, at)
	res, _, err := s.runScript(ctx, t, set, sc)
	return res, err
}

// runScript is callScript that also returns the input the script was given, for the panel step to read declared units from.
func (s *Stack) runScript(ctx context.Context, t *toolsState, set settings, sc savedScript) (stacksdk.ToolResult, json.RawMessage, error) {
	if t.host.Script == nil {
		return stacksdk.ToolResult{}, nil, stacksdk.Errorf(stacksdk.CodeUnavailable, scriptsOff)
	}
	in, why := s.savedScriptInput(ctx, t, set, sc)
	if why != "" {
		s.noteScript(t, sc.ID, why)
		return stacksdk.ToolResult{IsError: true, Text: why}, nil, nil
	}
	res, err := t.host.Script.Run(ctx, stacksdk.ScriptRequest{Code: sc.Code, Paths: sc.Paths, Input: in})
	if err != nil {
		msg, transient := scriptProblem(err)
		if transient {
			return stacksdk.ToolResult{}, nil, panels.TransientError{Message: msg}
		}
		s.noteScript(t, sc.ID, msg)
		return stacksdk.ToolResult{IsError: true, Text: msg}, nil, nil
	}
	s.noteScript(t, sc.ID, "")
	return stacksdk.ToolResult{Text: string(res.Output)}, in, nil
}

// noteScript keeps the last outcome of a script's run in memory: empty is ok. It is shown on the Panels page and written nowhere.
func (s *Stack) noteScript(t *toolsState, id, problem string) {
	t.scriptRuns.Store(id, scriptRun{At: s.now(), Problem: problem})
}

type scriptRun struct {
	At      time.Time
	Problem string
}

// scriptCard is what a started build's card carries: the build to follow (the core keeps it; a reload finds it again by id) and what it was asked.
type scriptCard struct {
	Build string `json:"build"`
	// Title is the name the card offers to save it under: the model's short one, or the start of the request in whole words.
	Title   string `json:"title,omitempty"`
	Request string `json:"request"`
	Source  string `json:"source"`
	// SourceKind is "mcp" for a script over an MCP server's saved read; empty for an HTTP source.
	SourceKind string `json:"source_kind,omitempty"`
	Read       string `json:"read"`
	// Calls are the exact MCP calls a script of kind mcp-calls makes, shown on the card because saving approves them, and Choices the values its lists may
	// put in them, approved with them.
	Calls   []scriptCall    `json:"calls,omitempty"`
	Choices []panels.Choice `json:"choices,omitempty"`
	// Replaces is the id of the saved script this build changes, set only when the owner started it from that script (scripts_change.go).
	Replaces string `json:"replaces,omitempty"`
}

type scriptDraft struct {
	Title   string          `json:"title"`
	Source  string          `json:"source"`
	Read    string          `json:"read"`
	Request string          `json:"request"`
	Calls   []scriptCall    `json:"calls"`
	Choices []panels.Choice `json:"choices"`
}

// settled is the draft with its calls settled. One read of one source is a script over that source, as ever: it needs no passphrase to save, and can be put
// back from the shelf.
func (d scriptDraft) settled(t *toolsState, set settings) scriptDraft {
	if d.Source != "" {
		return d
	}
	d.Calls = settleCalls(d.Calls, t, set)
	if len(d.Calls) == 1 && len(d.Choices) == 0 {
		if source, read := d.Calls[0].sourceRead(set); read != "" {
			d.Source, d.Read, d.Calls = source, read, nil
		}
	}
	return d
}

// panelsOnlyScript refuses a script over a source kept for panels only.
const panelsOnlyScript = "%s is kept for dashboard panels only, so a chat cannot read it or draft a script over it"

// panelsOnlySource is the first source of a settled draft that the owner keeps off the chat (ADR-0146), or "". It is asked before anything is read: a refused
// draft shows the model the start of an answer.
func (d scriptDraft) panelsOnlySource(set settings) string {
	hidden := panelsOnly(set)
	if hidden[sources.ToolName(d.Source)] {
		return d.Source
	}
	for _, c := range d.Calls {
		if c.ofSource() && hidden[c.Tool] {
			return c.readsFrom()
		}
	}
	return ""
}

// fault says what is wrong with a settled draft before anything is read, or "".
func (d scriptDraft) fault(t *toolsState, set settings) string {
	if name := d.panelsOnlySource(set); name != "" {
		return fmt.Sprintf(panelsOnlyScript, stacksdk.CleanText(name, 40))
	}
	switch {
	case d.Source != "" && len(d.Calls) > 0:
		return "give either a saved source (source, read) or calls, not both"
	case len(d.Calls) > 0:
		return ""
	case len(d.Choices) > 0:
		return "choices set an argument of a call: a saved source's read has none, so give calls or leave choices out"
	case d.Source == "":
		return fmt.Sprintf("name a saved source and its read, or give calls: up to %d tools the script reads, each with its args. The tools: %s", maxScriptCalls, strings.Join(scriptToolNames(t, set), ", "))
	}
	return ""
}

// proposeScript starts a build for the model's request and hands the chat a card to follow it. It reads the source once for its shape, which only the
// core sees; the model gets a sentence. Nothing is saved.
func (s *Stack) proposeScript(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d scriptDraft
	if err := stacksdk.DecodeArgs(args, &d); err != nil {
		return refuse(argsRefused, err, "A script is the request in plain words, and either a source and its read, or calls")
	}
	if t.host.Script == nil {
		return refuse("%s", scriptsOff)
	}
	d = d.settled(t, set)
	if msg := d.fault(t, set); msg != "" {
		return refuse("%s", msg)
	}
	if len(d.Calls) > 0 {
		return s.proposeFromCalls(ctx, t, set, d)
	}
	kind, source, rd, in, refused := s.proposeTarget(ctx, t, set, d)
	if refused != nil {
		return *refused
	}
	id, err := t.host.Script.StartBuild(ctx, stacksdk.ScriptBuildRequest{Request: d.Request, Input: in, Hint: readHint(rd)})
	if err != nil {
		var e *stacksdk.Error
		if errors.As(err, &e) {
			return refuse("%s", e.Message)
		}
		return refuse("the build could not be started")
	}
	t.held.put(id, heldBuild{declared: declaredInRead(rd, in)})
	data, err := json.Marshal(scriptCard{Build: id, Title: d.name(), Request: stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes), Source: source, SourceKind: kind, Read: rd.Name})
	if err != nil {
		return refuse("the draft could not be written")
	}
	return stacksdk.ToolResult{Text: buildStartedText(set), Card: stacksdk.ToolCard{Kind: ScriptCardKind, Data: data}}
}

// name is what the card offers to call the script.
func (d scriptDraft) name() string {
	if t := cutRunes(stacksdk.CleanText(d.Title, stacksdk.MaxScriptRequestRunes), maxOfferedTitle); t != "" {
		return t
	}
	return cutRunes(stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes), maxOfferedTitle)
}

// buildStartedText is what the model is told once a build has started, and, when the owner's scripts are full, what that means: the owner may not know
// that every script ever added is still kept, on a panel or not.
func buildStartedText(set settings) string {
	text := "A script is still being built for that request. It takes a few minutes, may fail, and runs without internet, files or secrets. The owner follows it on the card and adds it there; " +
		"nothing is saved yet, and you cannot see or change its code. Tell the owner only that it is being built and the card will show how it went; never say it is ready, done or saved. Do not write code yourself."
	if len(set.Scripts) >= MaxScripts {
		// The owner can still use the build, as a replacement of a saved script; the card says so.
		unused := 0
		for _, sc := range set.Scripts {
			if len(panelsReading(set.Panels, sc.toolName())) == 0 {
				unused++
			}
		}
		text += fmt.Sprintf(" The owner has %d saved scripts, the most that are kept (%d of them on no panel; all are listed under Agents, Tools, Scripts), so the card will offer only to replace one of them.", len(set.Scripts), unused)
	}
	return text
}

// proposeTarget finds what a proposal is over and reads its answer for the shape: the saved HTTP source of that name, else the saved reads of an MCP
// server of that name. An HTTP source wins a name both kinds share, as before MCP reads existed. It returns the source's kind ("" for HTTP), name, the
// read, and the whole answer; or a refusal worded for the model.
func (s *Stack) proposeTarget(ctx context.Context, t *toolsState, set settings, d scriptDraft) (kind, source string, rd sources.Read, in json.RawMessage, refused *stacksdk.ToolResult) {
	fail := func(res stacksdk.ToolResult) (string, string, sources.Read, json.RawMessage, *stacksdk.ToolResult) {
		return "", "", sources.Read{}, nil, &res
	}
	if src, ok := sourceNamed(set, d.Source); ok && src.Enabled && src.Validate() == nil && !set.SourcesOff {
		rd, found := src.ReadNamed(d.Read)
		if !found {
			return fail(noSuchRead(src.Name, src.Reads, d.Read))
		}
		if full := listFullFor(set, src.Name, ""); full != nil {
			return fail(*full)
		}
		in, refusal := s.scriptShape(ctx, t, set, src, rd)
		if refusal != nil {
			return fail(*refusal)
		}
		return "", src.Name, rd, in, nil
	}
	rd, in, refusal := s.mcpTarget(ctx, t, set, d)
	if refusal != nil {
		return fail(*refusal)
	}
	return SourceMCP, d.Source, rd, in, nil
}

// mcpTarget is proposeTarget for an MCP server: its saved read, named (an MCP read is never guessed: the only read of a server may be about something
// else, and a build over it costs minutes), and the read's answer for the shape; or a refusal worded for the model.
func (s *Stack) mcpTarget(ctx context.Context, t *toolsState, set settings, d scriptDraft) (sources.Read, json.RawMessage, *stacksdk.ToolResult) {
	reads := mcpScriptReads(set, d.Source)
	if len(reads) == 0 {
		res := noReadsRefusal(set, d.Source)
		return sources.Read{}, nil, &res
	}
	rd, found := readOf(reads, d.Read)
	if !found || d.Read == "" {
		res := mcpNoSuchRead(d.Source, reads, d.Read)
		return sources.Read{}, nil, &res
	}
	if full := listFullFor(set, d.Source, SourceMCP); full != nil {
		return sources.Read{}, nil, full
	}
	in, refusal := s.mcpScriptShape(ctx, t, set, d.Source, rd)
	return rd, in, refusal
}

// listFullFor refuses a build when the saved list is full and none of its scripts reads this source: the card then offers only to replace a script
// over this source, so a build that could not be saved is refused now, not after minutes of the model.
func listFullFor(set settings, source, kind string) *stacksdk.ToolResult {
	if len(set.Scripts) < MaxScripts || slices.ContainsFunc(set.Scripts, func(sc savedScript) bool { return sc.Source == source && sc.SourceKind == kind }) {
		return nil
	}
	res := refuse("the owner's %d scripts are full and none reads %s, so a new one could not be saved: the owner removes one first", MaxScripts, source)
	return &res
}

// noSuchRead refuses a read the source does not have, naming the ones it has with what each holds, so a model that left the read out of a source with
// several can pick the one that has the values the request needs (a bare name such as "items" tells it nothing, and it guessed that one).
func noSuchRead(source string, reads []sources.Read, read string) stacksdk.ToolResult {
	lines := make([]string, 0, len(reads))
	for _, r := range reads {
		lines = append(lines, r.Name+inBrackets(r.About))
	}
	return refuse("%s has no read %q; its reads are: %s. Say which read the script is over: the one whose description holds the values the request needs.",
		source, stacksdk.CleanText(read, 40), strings.Join(lines, "; "))
}

// scriptView is a saved script as the Panels page lists it. Code is shown as text only.
type scriptView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Request string `json:"request"`
	Source  string `json:"source"`
	// SourceKind is "mcp" for a script over an MCP server's saved read; empty for an HTTP source.
	SourceKind string `json:"source_kind,omitempty"`
	Read       string `json:"read"`
	Code       string `json:"code"`
	Tool       string `json:"tool"`
	Off        bool   `json:"off,omitempty"`
	// Gone says the source is not listed or not on now, so a panel on the script shows a problem.
	Gone bool `json:"gone,omitempty"`
	// Calls are the MCP calls of a script of kind mcp-calls, shown as text.
	Calls   []scriptCall    `json:"calls,omitempty"`
	Choices []panels.Choice `json:"choices,omitempty"`
	// Panels are the titles of the saved panels that read it; none means the script is kept but nothing shows it. Filled by the list only.
	Panels []string `json:"panels,omitempty"`
	// LastRun is when it last ran since the stack started; Problem is the core's sentence for a failed run, empty for a good one.
	LastRun *time.Time `json:"last_run,omitempty"`
	Problem string     `json:"problem,omitempty"`
	// SavedAt is when the code was saved, for the newest-first order of the page; empty for a script saved before dates were kept.
	SavedAt string `json:"saved_at,omitempty"`
}

// panelsReading names the saved panels with a piece on the tool.
func panelsReading(list []panels.Panel, tool string) []string {
	var names []string
	for _, p := range list {
		if slices.ContainsFunc(p.Pieces, func(pc panels.Piece) bool { return pc.Tool == tool }) {
			names = append(names, p.Title)
		}
	}
	return names
}

type scriptRoute func(context.Context, *toolsState, stacksdk.Request) stacksdk.Response

// scriptRoutes is the scripts routes by method and path.
func (s *Stack) scriptRoutes() map[string]scriptRoute {
	return map[string]scriptRoute{
		http.MethodGet + " " + RouteScripts:             s.scriptsList,
		http.MethodPost + " " + RouteScripts:            s.scriptsSave,
		http.MethodPost + " " + RouteScriptsCalls:       s.scriptsSaveCalls,
		http.MethodDelete + " " + RouteScripts:          s.scriptsRemove,
		http.MethodGet + " " + RouteScriptsBuild:        s.scriptsBuild,
		http.MethodPost + " " + RouteScriptsBuildCancel: s.scriptsCancel,
		http.MethodPost + " " + RouteScriptsUpdate:      s.scriptsUpdate,
		http.MethodPost + " " + RouteScriptsRestore:     s.scriptsRestore,
		http.MethodPost + " " + RouteScriptsPanel:       s.scriptsPanel,
		http.MethodPost + " " + RouteScriptsChange:      s.scriptsChange,
	}
}

// handleScripts answers the scripts routes; found is false for any other request.
func (s *Stack) handleScripts(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	fn := s.scriptRoutes()[req.Method+" "+req.Path]
	if fn == nil {
		return stacksdk.Response{}, false
	}
	t := s.toolsNow()
	if t == nil {
		return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
	}
	if t.host.Script == nil {
		return failure(http.StatusServiceUnavailable, scriptsOff), true
	}
	return fn(ctx, t, req), true
}

func (s *Stack) scriptsList(ctx context.Context, t *toolsState, _ stacksdk.Request) stacksdk.Response {
	set := s.w.settings(ctx)
	views := make([]scriptView, 0, len(set.Scripts))
	for _, sc := range set.Scripts {
		v := viewOfScript(sc)
		v.Gone = !scriptSourceOn(set, sc)
		v.Panels = panelsReading(set.Panels, sc.toolName())
		if r, ran := t.scriptRuns.Load(sc.ID); ran {
			run := r.(scriptRun)
			v.LastRun, v.Problem = &run.At, run.Problem
		}
		views = append(views, v)
	}
	return ok(map[string]any{"enabled": !set.SourcesOff, "scripts": views, "max": MaxScripts})
}

func (s *Stack) scriptsBuild(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the build is required")
	}
	b, err := s.build(ctx, t, id)
	if err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusInternalServerError, "the build could not be read")
	}
	return ok(scriptBuildView{ScriptBuild: b, Preview: s.buildPreview(ctx, t, b)})
}

// scriptBuildView is a build as the card reads it. Preview is a ready build's own dry-run result as its panel would draw it, so the owner sees what
// "Add to dashboard" gives and not the JSON behind it.
type scriptBuildView struct {
	stacksdk.ScriptBuild
	Preview []panels.PieceView `json:"preview,omitempty"`
}

// buildPreview draws a ready build's result with the code that drafts and draws its panel; nothing is run or read again.
func (s *Stack) buildPreview(ctx context.Context, t *toolsState, b stacksdk.ScriptBuild) []panels.PieceView {
	if b.State != "ready" || b.Kind != stacksdk.BuildScript {
		return nil
	}
	draft, why := scriptPanel(savedScript{ID: "preview", Title: "Result"}, b.Result)
	if why != "" {
		return nil
	}
	held, _ := t.held.get(b.ID)
	draft = withDeclaredUnits(draft, b.Result, held.declared)
	return panels.Resolve(ctx, draft, fixedAnswer{text: string(b.Result)}, s.now()).Pieces
}

func (s *Stack) scriptsCancel(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b struct {
		ID string `json:"id"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" {
		return failure(http.StatusBadRequest, "the id of the build is required")
	}
	if err := t.host.Script.CancelBuild(ctx, b.ID); err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusInternalServerError, "the build could not be stopped")
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}

// scriptSave is what the save route reads: a ready build, what to call it and the read it works on.
type scriptSave struct {
	Build  string `json:"build"`
	Title  string `json:"title"`
	Source string `json:"source"`
	Read   string `json:"read"`
	// Only limits what the source may be: "http" or "mcp"; empty takes an HTTP source first, then an MCP server's saved read. Not read from the request.
	Only string `json:"-"`
	// Replaces is the id of a saved script this build takes the place of: the id, the switch and (unless Title is given) the name stay, so panels
	// keep reading it. The owner picks it on the card; the model never names it. Force replaces even when a panel would show nothing from the new code.
	Replaces string `json:"replaces,omitempty"`
	Force    bool   `json:"force,omitempty"`
	// calls are the calls of a build proposed with calls, and choices its lists, taken from what the stack held (scriptsSaveCalls); never read from a
	// request.
	calls   []scriptCall
	choices []panels.Choice
}

// scriptsSave stores a ready build as a script. Everything is checked before the build is taken, because a taken build is gone.
func (s *Stack) scriptsSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b scriptSave
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.Build == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build and a title")
	}
	if held, _ := t.held.get(b.Build); len(held.calls) > 0 {
		return callsRefusedHere()
	}
	return s.saveBuild(ctx, t, b)
}

// saveBuild stores a ready build as a new script or in place of one (b.Replaces), over the source b names or the calls it carries. A widget's build is
// refused here, before it is taken: its code is never run as a script.
func (s *Stack) saveBuild(ctx context.Context, t *toolsState, b scriptSave) stacksdk.Response {
	if v, err := t.host.Script.Build(ctx, b.Build); err == nil && v.Kind != stacksdk.BuildScript {
		return failure(http.StatusBadRequest, "that build is not a script")
	}
	if b.Replaces != "" {
		return s.scriptsReplace(ctx, t, b)
	}
	title := strings.TrimSpace(stacksdk.CleanText(b.Title, maxScriptTitle))
	if title == "" {
		return failure(http.StatusBadRequest, "the script needs a title")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	target, refusal := checkScriptSave(set, b)
	if refusal != nil {
		return *refusal
	}
	draft, err := t.host.Script.TakeBuild(ctx, b.Build)
	if err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusInternalServerError, "the script could not be taken")
	}
	t.held.drop(b.Build)
	sc := savedScript{ID: freeScriptID(title, set.Scripts), Title: title, Request: draft.Request, Source: target.Source, SourceKind: target.Kind, Read: target.Read, Code: draft.Code, Paths: draft.Paths, Calls: b.calls, Choices: b.choices, SavedAt: s.savedNow()}
	if err := s.saveScripts(ctx, set, append(slices.Clone(set.Scripts), sc), set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script: ask for it again")
	}
	resp := ok(viewOfScript(sc))
	resp.Status = http.StatusCreated
	return resp
}

// scriptsReplace puts a ready build in place of a saved script, keeping its id so every panel on it keeps reading it. Everything is checked before the
// build is taken (a taken build is gone): the script is still saved, the build is ready, and no panel on the script would show nothing from the new
// code unless the owner forced it.
func (s *Stack) scriptsReplace(ctx context.Context, t *toolsState, b scriptSave) stacksdk.Response {
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.Scripts, func(sc savedScript) bool { return sc.ID == b.Replaces })
	if at < 0 {
		return failure(http.StatusNotFound, "the script to replace is no longer saved: add this one as a new script")
	}
	target, refusal := checkScriptSave(set, b)
	if refusal != nil {
		return *refusal
	}
	view, err := t.host.Script.Build(ctx, b.Build)
	if err != nil {
		// Only a build the core no longer holds closes the card; any other failure is a blip the owner can press again after.
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusServiceUnavailable, "the build could not be read just now: try again")
	}
	if view.State != "ready" {
		return failure(http.StatusConflict, "the build is not ready yet")
	}
	old := set.Scripts[at]
	if blank := s.panelsLeftBlank(ctx, set.Panels, old.toolName(), view.Result, b.choices); len(blank) > 0 && !b.Force {
		body, _ := json.Marshal(map[string]any{"error": "panels on this script would show nothing from the new one: " + strings.Join(blank, ", "), "code": CodePanelsBlank, "detail": strings.Join(blank, ", "), "panels": blank})
		return stacksdk.Response{Status: http.StatusConflict, ContentType: "application/json", Body: append(body, '\n')}
	}
	draft, err := t.host.Script.TakeBuild(ctx, b.Build)
	if err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusInternalServerError, "the script could not be taken")
	}
	title := old.Title
	if given := strings.TrimSpace(stacksdk.CleanText(b.Title, maxScriptTitle)); given != "" {
		title = given
	}
	next := slices.Clone(set.Scripts)
	t.held.drop(b.Build)
	next[at] = savedScript{ID: old.ID, Title: title, Request: draft.Request, Source: target.Source, SourceKind: target.Kind, Read: target.Read, Code: draft.Code, Paths: draft.Paths, Off: old.Off, Calls: b.calls, Choices: b.choices, SavedAt: s.savedNow()}
	if err := s.saveScripts(ctx, set, next, set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script: ask for it again")
	}
	t.scriptRuns.Delete(old.ID)
	sc := next[at]
	return ok(viewOfScript(sc))
}

// panelsLeftBlank names the saved panels with a piece on the script whose list asks for what the new one does not take, or whose path finds nothing in the new answer: each such piece is resolved with
// the same code a card is drawn by, over the build's own dry-run result, and the pieces of other tools are left out.
func (s *Stack) panelsLeftBlank(ctx context.Context, list []panels.Panel, tool string, result json.RawMessage, choices []panels.Choice) []string {
	var names []string
	for _, p := range list {
		mine := slices.DeleteFunc(slices.Clone(p.Pieces), func(pc panels.Piece) bool { return pc.Tool != tool })
		if len(mine) == 0 {
			continue
		}
		if !takesPicks(choices, p.Choices, mine) {
			names = append(names, p.Title)
			continue
		}
		p.Pieces, p.Actions = mine, nil
		view := panels.Resolve(ctx, p, fixedAnswer{text: string(result)}, s.now())
		if slices.ContainsFunc(view.Pieces, func(pv panels.PieceView) bool { return pv.Problem != "" }) {
			names = append(names, p.Title)
		}
	}
	return names
}

// fixedAnswer is a panels.Caller that answers every read with one text: the dry-run result of a build, so a panel can be tried on it.
type fixedAnswer struct{ text string }

func (f fixedAnswer) Call(context.Context, string, json.RawMessage) (stacksdk.ToolResult, error) {
	return stacksdk.ToolResult{Text: f.text}, nil
}

// savedNow is the save date of a script's code.
func (s *Stack) savedNow() string { return s.now().UTC().Format(time.RFC3339) }

// removedScripts is the answer of a removal: the scripts that went, and the panels that showed nothing else and went with them, so the screen can
// offer to bring all of it back.
type removedScripts struct {
	Scripts []string `json:"scripts"`
	Panels  []string `json:"panels"`
}

// scriptsRemove removes the scripts named (the id repeated in the query), in one save. Every id must be saved: a list that names one that is gone is
// out of date, so nothing is removed and the owner looks again.
func (s *Stack) scriptsRemove(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	ids := query["id"]
	if err != nil || len(ids) == 0 || slices.Contains(ids, "") {
		return failure(http.StatusBadRequest, "the id of the script to remove is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	kept, shelf := make([]savedScript, 0, len(set.Scripts)), set.RemovedScripts
	out := removedScripts{Scripts: []string{}}
	tools := map[string]bool{}
	for _, sc := range set.Scripts {
		if !slices.Contains(ids, sc.ID) {
			kept = append(kept, sc)
			continue
		}
		shelf = shelve(shelf, sc)
		tools[sc.toolName()] = true
		out.Scripts = append(out.Scripts, sc.ID)
	}
	if slices.ContainsFunc(ids, func(id string) bool { return !slices.Contains(out.Scripts, id) }) {
		return failure(http.StatusNotFound, "no script with that id")
	}
	if err := s.saveScripts(ctx, set, kept, shelf); err != nil {
		return failure(http.StatusInternalServerError, "failed to remove the script")
	}
	for _, id := range out.Scripts {
		t.scriptRuns.Delete(id)
	}
	// A panel that read only these scripts would stay on the dashboard with no data: it goes with them (kept in the change ledger, so it can
	// be undone). A panel that reads something else keeps that and shows this piece's own problem.
	keptPanels := withoutPanelsOnlyReading(set.Panels, tools)
	if len(keptPanels) != len(set.Panels) {
		if err := s.savePanels(ctx, t, keptPanels); err != nil {
			return failure(http.StatusInternalServerError, "the script was removed but its panels were not: remove them from Panels")
		}
	}
	out.Panels = panelsGone(set.Panels, keptPanels)
	return ok(out)
}

// panelsGone are the ids of the panels in before that kept does not hold.
func panelsGone(before, kept []panels.Panel) []string {
	gone := []string{}
	for _, p := range before {
		if !slices.ContainsFunc(kept, func(k panels.Panel) bool { return k.ID == p.ID }) {
			gone = append(gone, p.ID)
		}
	}
	return gone
}

// withoutPanelsOnlyReading drops the panels whose every piece reads one of the tools; a panel with a piece of another tool stays.
func withoutPanelsOnlyReading(list []panels.Panel, tools map[string]bool) []panels.Panel {
	return slices.DeleteFunc(slices.Clone(list), func(p panels.Panel) bool {
		return len(p.Pieces) > 0 && !slices.ContainsFunc(p.Pieces, func(pc panels.Piece) bool { return !tools[pc.Tool] })
	})
}

// shelve puts a removed script on the shelf, newest last, and keeps the newest MaxRemovedScripts; a script of the same id is replaced.
func shelve(shelf []savedScript, removed savedScript) []savedScript {
	out := slices.DeleteFunc(slices.Clone(shelf), func(sc savedScript) bool { return sc.ID == removed.ID })
	out = append(out, removed)
	if over := len(out) - MaxRemovedScripts; over > 0 {
		out = out[over:]
	}
	return out
}

// scriptsRestore adds a removed script back from the shelf, with the code it had: the build it came from is long forgotten. It is refused when a
// script could not be saved now (its source is gone or off, the list is full).
func (s *Stack) scriptsRestore(ctx context.Context, _ *toolsState, req stacksdk.Request) stacksdk.Response {
	var b struct {
		ID string `json:"id"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" {
		return failure(http.StatusBadRequest, "the id of the script to add back is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.RemovedScripts, func(sc savedScript) bool { return sc.ID == b.ID })
	if at < 0 {
		return failure(http.StatusNotFound, "that script is not on the shelf of removed ones")
	}
	sc := set.RemovedScripts[at]
	if sc.fromCalls() {
		return failure(http.StatusForbidden, "a script with calls needs the passphrase to come back: use Undo, or ask the assistant to build it again")
	}
	if _, refusal := checkScriptSave(set, scriptSave{Source: sc.Source, Read: sc.Read, Only: sc.only()}); refusal != nil {
		return *refusal
	}
	sc.ID = freeScriptID(sc.ID, set.Scripts)
	if err := s.saveScripts(ctx, set, append(slices.Clone(set.Scripts), sc), slices.Delete(slices.Clone(set.RemovedScripts), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to add the script back")
	}
	resp := ok(viewOfScript(sc))
	resp.Status = http.StatusCreated
	return resp
}

// saveScripts saves the owner's change of the scripts and notes it in the change ledger, so the latest change of a script can be undone.
func (s *Stack) saveScripts(ctx context.Context, before settings, list, shelf []savedScript) error {
	if err := s.persistScripts(ctx, list, shelf); err != nil {
		return err
	}
	s.recordScripts(before.Scripts, list)
	return nil
}

// scriptUpdate is the body of a switch or a rename: the id, and whichever of off and title the owner changed.
type scriptUpdate struct {
	ID    string  `json:"id"`
	Off   *bool   `json:"off"`
	Title *string `json:"title"`
}

// scriptsUpdate switches a script off or on and renames it. Nothing else of a script can change: its code is only ever replaced by a new build.
func (s *Stack) scriptsUpdate(ctx context.Context, _ *toolsState, req stacksdk.Request) stacksdk.Response {
	var b scriptUpdate
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" || (b.Off == nil && b.Title == nil) {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the script's id and what to change: off, title or both")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	at := slices.IndexFunc(set.Scripts, func(sc savedScript) bool { return sc.ID == b.ID })
	if at < 0 {
		return failure(http.StatusNotFound, "no script with that id")
	}
	next := slices.Clone(set.Scripts)
	if b.Title != nil {
		title := strings.TrimSpace(stacksdk.CleanText(*b.Title, maxScriptTitle))
		if title == "" {
			return failure(http.StatusBadRequest, "the script needs a title")
		}
		next[at].Title = title
	}
	if b.Off != nil {
		next[at].Off = *b.Off
	}
	if err := s.saveScripts(ctx, set, next, set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script")
	}
	sc := next[at]
	return ok(viewOfScript(sc))
}

func (s *Stack) persistScripts(ctx context.Context, list, shelf []savedScript) error {
	if list == nil {
		list = []savedScript{}
	}
	if shelf == nil {
		shelf = []savedScript{}
	}
	doc, err := json.Marshal(map[string][]savedScript{"scripts": list, "removed_scripts": shelf})
	if err != nil {
		return err
	}
	if err := s.w.config.Save(ctx, doc); err != nil {
		return err
	}
	// A core whose settings shape lacks a field drops it without an error (that is how every saved script once vanished): read it back.
	back := s.w.settings(ctx)
	if !slices.EqualFunc(back.Scripts, list, func(a, b savedScript) bool {
		return a.ID == b.ID && a.SourceKind == b.SourceKind && len(a.Calls) == len(b.Calls) && len(a.Choices) == len(b.Choices)
	}) || len(back.RemovedScripts) != len(shelf) {
		return errors.New("the settings did not keep the scripts")
	}
	return nil
}

// freeScriptID is a tool-name-safe id from the title that no saved script has: letters, digits and underscores, with a number when taken.
func freeScriptID(title string, have []savedScript) string {
	var b strings.Builder
	for _, r := range strings.ToLower(title) {
		switch {
		case r < unicode.MaxASCII && (unicode.IsLetter(r) || unicode.IsDigit(r)):
			b.WriteRune(r)
		case b.Len() > 0 && !strings.HasSuffix(b.String(), "_"):
			b.WriteByte('_')
		}
	}
	base := strings.Trim(b.String(), "_")
	if base == "" {
		base = "script"
	}
	if len(base) > 40 {
		base = strings.TrimRight(base[:40], "_")
	}
	id := base
	for n := 2; slices.ContainsFunc(have, func(sc savedScript) bool { return sc.ID == id }); n++ {
		id = fmt.Sprintf("%s_%d", base, n)
	}
	return id
}

// scriptTarget is what a save is over: the kind ("" for HTTP), the source and the read, as named.
type scriptTarget struct{ Kind, Source, Read string }

// checkScriptSave is every refusal of a save that can be told before the build is taken. The kind is found from the settings, never taken from the
// request: an HTTP source of that name wins (as at the proposal), else an MCP server on Allow holding that saved read.
func checkScriptSave(set settings, b scriptSave) (scriptTarget, *stacksdk.Response) {
	refuse := func(status int, msg string) (scriptTarget, *stacksdk.Response) {
		r := failure(status, msg)
		return scriptTarget{}, &r
	}
	if len(set.Scripts) >= MaxScripts && b.Replaces == "" {
		return refuse(http.StatusConflict, fmt.Sprintf("at most %d scripts can be saved: replace one or remove one first", MaxScripts))
	}
	if len(b.calls) > 0 {
		return callsSaveTarget(set, b.calls)
	}
	return sourceSaveTarget(set, b)
}

// sourceSaveTarget is a save over a saved source: the same eligibility as a proposal (proposeTarget), an HTTP source that is on, valid and not
// switched off, else an MCP saved read, or the refusal.
func sourceSaveTarget(set settings, b scriptSave) (scriptTarget, *stacksdk.Response) {
	refuse := func(status int, msg string) (scriptTarget, *stacksdk.Response) {
		r := failure(status, msg)
		return scriptTarget{}, &r
	}
	src, found := sourceNamed(set, b.Source)
	httpAsked := found && src.Enabled && b.Only != SourceMCP
	if httpAsked && !set.SourcesOff && src.Validate() == nil {
		return httpSaveTarget(src, b.Read)
	}
	if b.Only != "http" {
		if rd, ok := readOf(mcpScriptReads(set, b.Source), b.Read); ok {
			return scriptTarget{Kind: SourceMCP, Source: b.Source, Read: rd.Name}, nil
		}
	}
	if httpAsked && set.SourcesOff {
		return refuse(http.StatusConflict, errSourcesOff.Message)
	}
	return refuse(http.StatusBadRequest, "no source with that name is on")
}

// callsSaveTarget is a save over calls, or the refusal that something they read is gone, off or not on Allow.
func callsSaveTarget(set settings, calls []scriptCall) (scriptTarget, *stacksdk.Response) {
	if !callsOn(set, calls) {
		r := failure(http.StatusConflict, callsAreOff)
		return scriptTarget{}, &r
	}
	return scriptTarget{Kind: SourceMCPCalls, Source: callsServers(calls)}, nil
}

// httpSaveTarget is a save over an HTTP source's read, or the refusal that it has no read of that name.
func httpSaveTarget(src sources.Source, read string) (scriptTarget, *stacksdk.Response) {
	rd, ok := src.ReadNamed(read)
	if !ok {
		r := failure(http.StatusBadRequest, "that source has no read with that name")
		return scriptTarget{}, &r
	}
	return scriptTarget{Source: src.Name, Read: rd.Name}, nil
}

// mcpWithoutRead says whether the name is an enabled MCP server on Allow that holds no saved read: the one case where a read can be drafted for it.
func mcpWithoutRead(set settings, server string) bool {
	return !set.MCPOff && slices.ContainsFunc(set.MCPServers, func(sv mcpclient.Server) bool {
		sv = sv.Normalize()
		return sv.Name == server && sv.Enabled && sv.Trust == mcpclient.TrustAllow && len(sv.Reads) == 0
	})
}

// noReadsRefusal words the refusal of a name that is no saved HTTP source and holds no saved MCP read: an Allow server with none is told how to get
// one, anything else what a script can be built over.
func noReadsRefusal(set settings, source string) stacksdk.ToolResult {
	if mcpWithoutRead(set, source) {
		return refuse("%s is an MCP server with no saved read yet: draft one with %s (read its guide tool first for the exact values), tell the owner to save it, then build the script over it",
			stacksdk.CleanText(source, 40), ProposeMCPReadTool)
	}
	return refuse("no saved HTTP source or MCP server with a saved read is named %q: a script reads a saved HTTP source's answer or an MCP server's saved read, nothing else. %s",
		stacksdk.CleanText(source, 40), scriptableNames(set))
}

// mcpNoSuchRead is noSuchRead for an MCP server, ending with the way to get the read the request needs. With no read named it asks for one.
func mcpNoSuchRead(server string, reads []sources.Read, read string) stacksdk.ToolResult {
	res := noSuchRead(server, reads, read)
	if read == "" {
		_, list, _ := strings.Cut(res.Text, "its reads are: ")
		res.Text = fmt.Sprintf("name the read the script is over; the reads of %s are: %s", stacksdk.CleanText(server, 40), list)
	}
	res.Text += " If none of them holds the values the request needs, draft one with " + ProposeMCPReadTool + " (read the server's guide tool first), tell the owner to save it, then build the script."
	return res
}
