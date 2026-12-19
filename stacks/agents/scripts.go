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
	// RouteScriptsRestore puts a removed script back (the id in the body), from the shelf the last few removed ones are kept on.
	RouteScriptsRestore = "/admin/api/scripts/restore"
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
}

func (sc savedScript) toolName() string { return ScriptToolPrefix + sc.ID }

const (
	rebuildAdvice = " Ask the assistant to rebuild this script."
	scriptsOff    = "scripts are not available on this computer"
	noBuild       = "this build is no longer kept: ask again"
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
	if t == nil || t.host.Script == nil || set.SourcesOff || len(set.Scripts) >= MaxScripts {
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
		if src, ok := sourceNamed(set, sc.Source); !ok || !src.Enabled || src.Validate() != nil {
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
	if len(set.Scripts) >= MaxScripts {
		return refuse("at most %d scripts can be saved: the owner removes one first", MaxScripts)
	}
	src, ok := sourceNamed(set, d.Source)
	if !ok || !src.Enabled || src.Validate() != nil {
		return refuse("no saved HTTP source named %q is on: a script reads only a saved HTTP source's answer, never an MCP server's. %s",
			stacksdk.CleanText(d.Source, 40), scriptableNames(set))
	}
	rd, found := src.ReadNamed(d.Read)
	if !found {
		return noSuchRead(src, d.Read)
	}
	read := rd.Name
	in, refused := s.scriptShape(ctx, t, set, src, rd)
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
	data, err := json.Marshal(scriptCard{Build: id, Request: stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes), Source: src.Name, Read: read})
	if err != nil {
		return refuse("the draft could not be written")
	}
	text := "A script is still being built for that request. It takes a few minutes, may fail, and runs without internet, files or secrets. The owner follows it on the card and adds it there; " +
		"nothing is saved yet, and you cannot see or change its code. Tell the owner only that it is being built and the card will show how it went; never say it is ready, done or saved. Do not write code yourself."
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: ScriptCardKind, Data: data}}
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
		v := scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName()}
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
}

// scriptsSave stores a ready build as a script. Everything is checked before the build is taken, because a taken build is gone.
func (s *Stack) scriptsSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b scriptSave
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.Build == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build and a title")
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
	if err := s.persistScripts(ctx, append(slices.Clone(set.Scripts), sc), set.RemovedScripts); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the script: ask for it again")
	}
	resp := ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName()})
	resp.Status = http.StatusCreated
	return resp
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
	if err := s.persistScripts(ctx, slices.Delete(slices.Clone(list), at, at+1), shelve(set.RemovedScripts, list[at])); err != nil {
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
	if err := s.persistScripts(ctx, append(slices.Clone(set.Scripts), sc), slices.Delete(slices.Clone(set.RemovedScripts), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to add the script back")
	}
	resp := ok(scriptView{ID: sc.ID, Title: sc.Title, Request: sc.Request, Source: sc.Source, Read: sc.Read, Code: sc.Code, Tool: sc.toolName()})
	resp.Status = http.StatusCreated
	return resp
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
	if len(set.Scripts) >= MaxScripts {
		return refuse(http.StatusConflict, fmt.Sprintf("at most %d scripts can be saved: remove one first", MaxScripts))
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
