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
	ScriptCardKind = "script_draft"
	// RouteScripts lists (GET), saves a ready build (POST) and removes (DELETE, the id in the query) a script.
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
)

// savedScript is a script as kept in the settings. Code and Paths are the builder's own words about the owner's data: they are shown as text only and
// run only by the core, against the recorded shape.
type savedScript struct {
	ID      string          `json:"id"`
	Title   string          `json:"title"`
	Request string          `json:"request"`
	Source  string          `json:"source"`
	Read    string          `json:"read"`
	Code    string          `json:"code"`
	Paths   json.RawMessage `json:"paths"`
	// Off says the owner switched it off: it runs nothing, a panel on it shows that, and a new panel is not offered it.
	Off bool `json:"off,omitempty"`
}

func (sc savedScript) toolName() string { return ScriptToolPrefix + sc.ID }

const (
	rebuildAdvice = " Ask the assistant to rebuild this script."
	scriptsOff    = "scripts are not available on this computer"
	noBuild       = "this build is no longer kept: ask again"
	scriptIsOff   = "this script is switched off: switch it on in Panels"
)

const proposeScriptDescription = "Build a script that reshapes or computes from one saved HTTP source's JSON answer (sum by key, percent change, join two lists, convert units, " +
	"rank, group) so a panel can show the result as a number, status, text, list, table or chart. Give the owner's request in plain words (source, read, request); never write code: " +
	"the core builds it from the answer's shape, sees none of the values, and it takes a few minutes. The owner follows it on a card and adds it from there. " +
	"A script sees only the one answer the read gives now: never an earlier answer, a history, or a 'last two readings' (it cannot compare with before), and it cannot reach the internet, files or secrets or take inputs. Ask only for what that one answer holds; use an ordinary read when picking values from it is enough. " + stacksdk.DraftFixRule

const proposeScriptSchema = `{"type":"object","required":["source","request"],"properties":{` +
	`"source":{"type":"string","description":"the saved source's name"},` +
	`"read":{"type":"string","description":"the read's name; may be left out when the source has one read. With several, name the one whose description says it holds the values the request needs (a generic read such as items usually lacks them); leave it out to be shown each read's description"},` +
	`"request":{"type":"string","description":"what the owner wants computed, in their words, at most 600 characters"}}}`

func proposeScriptTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeScriptTool, Title: "Build a script", Source: "scripts",
		Description: stacksdk.CleanText(proposeScriptDescription, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(proposeScriptSchema),
	}
}

// scriptable says whether a script could be built now: the host runs scripts and an enabled source is listed.
func scriptable(t *toolsState, set settings) bool {
	if t == nil || t.host.Script == nil || set.SourcesOff {
		return false
	}
	return slices.ContainsFunc(set.Sources, func(src sources.Source) bool { return src.Enabled && src.Validate() == nil })
}

// scriptableNames is the sentence naming the sources a script can be built over, for a refusal.
func scriptableNames(set settings) string {
	var names []string
	for _, src := range set.Sources {
		if src.Enabled && src.Validate() == nil {
			names = append(names, src.Name)
		}
	}
	if len(names) == 0 {
		return "No HTTP source is on."
	}
	return "The sources a script can be built over: " + strings.Join(names, ", ") + "."
}

// scriptTools are the saved scripts as tools: only for a panel (panelData), and only those whose source is still listed and switched on.
func scriptTools(set settings) []stacksdk.DynamicTool {
	if set.SourcesOff {
		return nil
	}
	var out []stacksdk.DynamicTool
	for _, sc := range set.Scripts {
		if src, ok := sourceNamed(set, sc.Source); sc.Off || !ok || !src.Enabled || src.Validate() != nil {
			continue
		}
		out = append(out, stacksdk.DynamicTool{
			Name: sc.toolName(), Title: sc.Title, Source: "scripts",
			Description: stacksdk.CleanText("The saved script \""+sc.Title+"\" over "+sc.Source+": its answer as JSON.", stacksdk.MaxDynamicToolDescription),
			Schema:      json.RawMessage(`{"type":"object","properties":{}}`),
		})
	}
	return out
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

// readHint is the owner's own words about a read, for the builder: its description and where it picks each value from. It is saved config, never a
// value of the answer, and the core cleans and caps it again.
func readHint(rd sources.Read) string {
	hint := strings.TrimSpace(rd.About)
	var picks []string
	for _, f := range rd.Fields {
		picks = append(picks, f.Label+" = "+f.Path)
	}
	if len(picks) > 0 {
		hint += ". The read picks: " + strings.Join(picks, "; ")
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

// dryRefusal words, for the owner, a read whose named fields the service did not send, so no model run is spent on data that cannot answer. Labels and
// paths are the owner's own text; they are cut like any text shown back.
func dryRefusal(source, read string, dry []sources.Field) stacksdk.ToolResult {
	parts := make([]string, 0, len(dry))
	for _, f := range dry {
		parts = append(parts, fmt.Sprintf("%s (%s)", stacksdk.CleanText(f.Label, 40), stacksdk.CleanText(f.Path, 80)))
	}
	return refuse("no script was started: the %s read of %s answers without %s, so a script would have nothing to work on. Tell the owner to fix that read in Sources "+
		"(the service may need a user or another parameter in its path) and then ask again. Do not offer another script on that read.",
		stacksdk.CleanText(read, 40), stacksdk.CleanText(source, 40), strings.Join(parts, ", "))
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
func (s *Stack) callScript(ctx context.Context, t *toolsState, set settings, sc savedScript) (stacksdk.ToolResult, error) {
	if t.host.Script == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, scriptsOff)
	}
	in, why := s.scriptInput(ctx, t, set, sc.Source, sc.Read)
	if why != "" {
		s.noteScript(t, sc.ID, why)
		return stacksdk.ToolResult{IsError: true, Text: why}, nil
	}
	res, err := t.host.Script.Run(ctx, stacksdk.ScriptRequest{Code: sc.Code, Paths: sc.Paths, Input: in})
	if err != nil {
		msg, transient := scriptProblem(err)
		if transient {
			return stacksdk.ToolResult{}, panels.TransientError{Message: msg}
		}
		s.noteScript(t, sc.ID, msg)
		return stacksdk.ToolResult{IsError: true, Text: msg}, nil
	}
	s.noteScript(t, sc.ID, "")
	return stacksdk.ToolResult{Text: string(res.Output)}, nil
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
	Build   string `json:"build"`
	Request string `json:"request"`
	Source  string `json:"source"`
	Read    string `json:"read"`
}

type scriptDraft struct {
	Source  string `json:"source"`
	Read    string `json:"read"`
	Request string `json:"request"`
}

// proposeScript starts a build for the model's request and hands the chat a card to follow it. It reads the source once for its shape, which only the
// core sees; the model gets a sentence. Nothing is saved.
func (s *Stack) proposeScript(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d scriptDraft
	if err := json.Unmarshal(args, &d); err != nil {
		return refuse("the arguments must be a source, optionally a read, and the request in plain words")
	}
	if t.host.Script == nil {
		return refuse("%s", scriptsOff)
	}
	src, rd, refused := proposalTarget(set, d)
	if refused != nil {
		return *refused
	}
	read := rd.Name
	in, shapeRefused := s.scriptShape(ctx, t, set, src, rd)
	if shapeRefused != nil {
		return *shapeRefused
	}
	id, err := t.host.Script.StartBuild(ctx, stacksdk.ScriptBuildRequest{Request: d.Request, Input: in, Hint: readHint(rd)})
	if err != nil {
		var e *stacksdk.Error
		if errors.As(err, &e) {
			return refuse("%s", e.Message)
		}
		return refuse("the build could not be started")
	}
	data, err := json.Marshal(scriptCard{Build: id, Request: stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes), Source: src.Name, Read: read})
	if err != nil {
		return refuse("the draft could not be written")
	}
	text := "A script is still being built for that request. It takes a few minutes, may fail, and runs without internet, files or secrets. The owner follows it on the card and adds it there; " +
		"nothing is saved yet, and you cannot see or change its code. Tell the owner only that it is being built and the card will show how it went; never say it is ready, done or saved. Do not write code yourself."
	if len(set.Scripts) >= MaxScripts {
		// The owner can still use the build, as a replacement of a saved script; the card says so.
		text += " The owner's scripts are full, so the card will offer only to replace one of them."
	}
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: ScriptCardKind, Data: data}}
}

// proposalTarget is the source and read a build is asked over, or the refusal in words the model can act on: no such source or read, or a full list
// that could not take the result. A full list can only take a replacement of a script over this source (the card offers that and nothing else), so a
// build that could not be saved is refused now, not after minutes of the model.
func proposalTarget(set settings, d scriptDraft) (sources.Source, sources.Read, *stacksdk.ToolResult) {
	no := func(res stacksdk.ToolResult) (sources.Source, sources.Read, *stacksdk.ToolResult) {
		return sources.Source{}, sources.Read{}, &res
	}
	src, ok := sourceNamed(set, d.Source)
	if !ok || !src.Enabled || src.Validate() != nil {
		return no(refuse("no saved HTTP source named %q is on: a script reads only a saved HTTP source's answer, never an MCP server's. %s",
			stacksdk.CleanText(d.Source, 40), scriptableNames(set)))
	}
	rd, found := src.ReadNamed(d.Read)
	if !found {
		return no(noSuchRead(src, d.Read))
	}
	if len(set.Scripts) >= MaxScripts && !slices.ContainsFunc(set.Scripts, func(sc savedScript) bool { return sc.Source == src.Name }) {
		return no(refuse("the owner's %d scripts are full and none reads %s, so a new one could not be saved: the owner removes one first", MaxScripts, src.Name))
	}
	return src, rd, nil
}

// noSuchRead refuses a read the source does not have, naming the ones it has with what each holds, so a model that left the read out of a source with
// several can pick the one that has the values the request needs (a bare name such as "items" tells it nothing, and it guessed that one).
func noSuchRead(src sources.Source, read string) stacksdk.ToolResult {
	lines := make([]string, 0, len(src.Reads))
	for _, r := range src.Reads {
		line := r.Name
		if about := stacksdk.CleanText(r.About, 120); about != "" {
			line += " (" + about + ")"
		}
		lines = append(lines, line)
	}
	return refuse("%s has no read %q; its reads are: %s. Say which read the script is over: the one whose description holds the values the request needs.",
		src.Name, stacksdk.CleanText(read, 40), strings.Join(lines, "; "))
}

// scriptView is a saved script as the Panels page lists it. Code is shown as text only.
type scriptView struct {
	ID      string `json:"id"`
	Title   string `json:"title"`
	Request string `json:"request"`
	Source  string `json:"source"`
	Read    string `json:"read"`
	Code    string `json:"code"`
	Tool    string `json:"tool"`
	Off     bool   `json:"off,omitempty"`
	// Gone says the source is not listed or not on now, so a panel on the script shows a problem.
	Gone bool `json:"gone,omitempty"`
	// LastRun is when it last ran since the stack started; Problem is the core's sentence for a failed run, empty for a good one.
	LastRun *time.Time `json:"last_run,omitempty"`
	Problem string     `json:"problem,omitempty"`
}

type scriptRoute func(context.Context, *toolsState, stacksdk.Request) stacksdk.Response

// handleScripts answers the scripts routes; found is false for any other request.
func (s *Stack) handleScripts(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn scriptRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteScripts:
		fn = s.scriptsList
	case http.MethodPost + " " + RouteScripts:
		fn = s.scriptsSave
	case http.MethodDelete + " " + RouteScripts:
		fn = s.scriptsRemove
	case http.MethodGet + " " + RouteScriptsBuild:
		fn = s.scriptsBuild
	case http.MethodPost + " " + RouteScriptsBuildCancel:
		fn = s.scriptsCancel
	case http.MethodPost + " " + RouteScriptsUpdate:
		fn = s.scriptsUpdate
	case http.MethodPost + " " + RouteScriptsRestore:
		fn = s.scriptsRestore
	case http.MethodPost + " " + RouteScriptsPanel:
		fn = s.scriptsPanel
	default:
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
		v := scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off}
		src, found := sourceNamed(set, sc.Source)
		v.Gone = set.SourcesOff || !found || !src.Enabled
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
	b, err := t.host.Script.Build(ctx, id)
	if err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
			return failure(http.StatusNotFound, noBuild)
		}
		return failure(http.StatusInternalServerError, "the build could not be read")
	}
	return ok(b)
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
	// Replaces is the id of a saved script this build takes the place of: the id, the switch and (unless Title is given) the name stay, so panels
	// keep reading it. The owner picks it on the card; the model never names it. Force replaces even when a panel would show nothing from the new code.
	Replaces string `json:"replaces,omitempty"`
	Force    bool   `json:"force,omitempty"`
}

// scriptsSave stores a ready build as a script. Everything is checked before the build is taken, because a taken build is gone.
func (s *Stack) scriptsSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b scriptSave
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.Build == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build and a title")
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
	src, rd, refusal := checkScriptSave(set, b)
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
	sc := savedScript{ID: freeScriptID(title, set.Scripts), Title: title, Request: draft.Request, Source: src.Name, Read: rd.Name, Code: draft.Code, Paths: draft.Paths}
	if err := s.saveScripts(ctx, set, append(slices.Clone(set.Scripts), sc), set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script: ask for it again")
	}
	resp := ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off})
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
	src, rd, refusal := checkScriptSave(set, b)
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
	if blank := s.panelsLeftBlank(ctx, set.Panels, old.toolName(), view.Result); len(blank) > 0 && !b.Force {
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
	next[at] = savedScript{ID: old.ID, Title: title, Request: draft.Request, Source: src.Name, Read: rd.Name, Code: draft.Code, Paths: draft.Paths, Off: old.Off}
	if err := s.saveScripts(ctx, set, next, set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script: ask for it again")
	}
	t.scriptRuns.Delete(old.ID)
	sc := next[at]
	return ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off})
}

// panelsLeftBlank names the saved panels with a piece on the script whose path finds nothing in the new answer: each such piece is resolved with
// the same code a card is drawn by, over the build's own dry-run result, and the pieces of other tools are left out.
func (s *Stack) panelsLeftBlank(ctx context.Context, list []panels.Panel, tool string, result json.RawMessage) []string {
	var names []string
	for _, p := range list {
		mine := slices.DeleteFunc(slices.Clone(p.Pieces), func(pc panels.Piece) bool { return pc.Tool != tool })
		if len(mine) == 0 {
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

func (s *Stack) scriptsRemove(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the script to remove is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	set := s.w.settings(ctx)
	list := set.Scripts
	at := slices.IndexFunc(list, func(sc savedScript) bool { return sc.ID == id })
	if at < 0 {
		return failure(http.StatusNotFound, "no script with that id")
	}
	if err := s.saveScripts(ctx, set, slices.Delete(slices.Clone(list), at, at+1), shelve(set.RemovedScripts, list[at])); err != nil {
		return failure(http.StatusInternalServerError, "failed to remove the script")
	}
	t.scriptRuns.Delete(id)
	// A panel that read only this script would stay on the dashboard with no data: it goes with the script (kept in the change ledger, so it can
	// be undone). A panel that reads something else keeps that and shows this piece's own problem.
	tool := list[at].toolName()
	if kept := withoutPanelsOnlyReading(set.Panels, tool); len(kept) != len(set.Panels) {
		if err := s.savePanels(ctx, t, kept); err != nil {
			return failure(http.StatusInternalServerError, "the script was removed but its panels were not: remove them from Panels")
		}
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}

// withoutPanelsOnlyReading drops the panels whose every piece reads the tool; a panel with a piece of another tool stays.
func withoutPanelsOnlyReading(list []panels.Panel, tool string) []panels.Panel {
	return slices.DeleteFunc(slices.Clone(list), func(p panels.Panel) bool {
		return len(p.Pieces) > 0 && !slices.ContainsFunc(p.Pieces, func(pc panels.Piece) bool { return pc.Tool != tool })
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
	if _, _, refusal := checkScriptSave(set, scriptSave{Source: sc.Source, Read: sc.Read}); refusal != nil {
		return *refusal
	}
	sc.ID = freeScriptID(sc.ID, set.Scripts)
	if err := s.saveScripts(ctx, set, append(slices.Clone(set.Scripts), sc), slices.Delete(slices.Clone(set.RemovedScripts), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to add the script back")
	}
	resp := ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off})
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
	return ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName(), Off: sc.Off})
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
	if !slices.EqualFunc(back.Scripts, list, func(a, b savedScript) bool { return a.ID == b.ID }) || len(back.RemovedScripts) != len(shelf) {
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

// checkScriptSave is every refusal of a save that can be told before the build is taken.
func checkScriptSave(set settings, b scriptSave) (sources.Source, sources.Read, *stacksdk.Response) {
	refuse := func(status int, msg string) (sources.Source, sources.Read, *stacksdk.Response) {
		r := failure(status, msg)
		return sources.Source{}, sources.Read{}, &r
	}
	if set.SourcesOff {
		return refuse(http.StatusConflict, errSourcesOff.Message)
	}
	if len(set.Scripts) >= MaxScripts && b.Replaces == "" {
		return refuse(http.StatusConflict, fmt.Sprintf("at most %d scripts can be saved: replace one or remove one first", MaxScripts))
	}
	src, found := sourceNamed(set, b.Source)
	if !found || !src.Enabled {
		return refuse(http.StatusBadRequest, "no source with that name is on")
	}
	rd, found := src.ReadNamed(b.Read)
	if !found {
		return refuse(http.StatusBadRequest, "that source has no read with that name")
	}
	return src, rd, nil
}
