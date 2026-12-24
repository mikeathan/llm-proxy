package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/mcpclient"
	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// toolsNow is the Tools layer's state, or nil while the stack is not running.
func (s *Stack) toolsNow() *toolsState {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.tools
}

// settingsNow reads the settings on a path that must not wait.
func (s *Stack) settingsNow(ctx context.Context) settings {
	ctx, cancel := context.WithTimeout(ctx, settingsTimeout)
	defer cancel()
	return s.w.settings(ctx)
}

// ListTools offers, from what the stack already holds and without waiting on anything: the tools and guides of the ready MCP servers, one tool
// for each HTTP source, propose_panel when panels are on and there is something a panel could read, and propose_source when sources are on.
// A module that is off offers nothing.
func (s *Stack) ListTools(ctx context.Context) ([]stacksdk.DynamicTool, error) {
	t := s.toolsNow()
	if t == nil {
		return nil, nil
	}
	set := s.settingsNow(ctx)
	out := weatherIsOurs(chatTools(dataTools(t, set), set), t)
	// propose_panel costs bytes on every request, so the weather alone (a core read the dashboard's Weather card already shows) never offers it: it
	// appears once an MCP server or an HTTP source can be read, and the weather can then be combined with it (ADR-0118).
	if !set.PanelsOff && len(readable(out, set.MCPServers)) > 0 && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposePanelTool(set.Panels, keptNames(set)))
		if len(out) < stacksdk.MaxDynamicTools {
			out = append(out, proposeBoardTool())
		}
	}
	if items := s.setupItems(t, set); len(items) > 0 && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, checkSetupTool(items))
	}
	if !set.SourcesOff && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposeSourceTool())
	}
	return offerBuilders(out, t, set), nil
}

// otherWeather goes before the description of a server's weather tool, where the core has the weather of the owner's saved place.
const otherWeather = "The weather that %s has: only when the owner names %s. For any other question about the weather use the weather tool, unless it is not set up. "

// weatherIsOurs says of a server's tool that is called weather or forecast that it is not the one for a plain question. Asked what the weather is, LFM2.5 24B read a home
// server's (2026-12-24); the owner's rule is that theirs is read when they name it (ADR-0177).
func weatherIsOurs(tools []stacksdk.DynamicTool, t *toolsState) []stacksdk.DynamicTool {
	if t.host.Weather == nil {
		return tools
	}
	tools = slices.Clone(tools)
	for i, tl := range tools {
		own := splitWords(strings.ReplaceAll(bareTool(tl.Name), "_", " "))
		if mcpclient.IsToolName(tl.Name) && (slices.Contains(own, coreWeatherTool) || slices.Contains(own, "forecast")) {
			tools[i].Description = stacksdk.CleanText(fmt.Sprintf(otherWeather, tl.Source, tl.Source)+tl.Description, stacksdk.MaxDynamicToolDescription)
		}
	}
	return tools
}

// offerBuilders adds propose_widget, and the draft tools that need a number to watch or a source to build on: propose_watch and propose_script_source,
// each only while there is room for it.
func offerBuilders(out []stacksdk.DynamicTool, t *toolsState, set settings) []stacksdk.DynamicTool {
	// A widget needs nothing connected: only the builder, which is where the scripts are built.
	if !set.PanelsOff && t.host.Script != nil && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposeWidgetTool(set.Panels, readable(panelData(t, set), set.MCPServers)))
	}
	if watchable(t, set) && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposeWatchTool())
	}
	if scriptable(t, set) && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposeScriptTool())
	}
	if mcpReadable(t, set) && len(out) < stacksdk.MaxDynamicTools {
		out = append(out, proposeMCPReadTool())
	}
	return out
}

// dataTools are the tools that answer with data: the MCP servers' (and their guides) and the HTTP sources'.
func dataTools(t *toolsState, set settings) []stacksdk.DynamicTool {
	var out []stacksdk.DynamicTool
	if !set.MCPOff {
		out = append(out, t.pool.Tools()...)
	}
	if !set.SourcesOff {
		for _, src := range set.Sources {
			if len(out) >= stacksdk.MaxDynamicTools {
				break
			}
			if src.Enabled && src.Validate() == nil {
				out = append(out, src.Tool())
			}
		}
	}
	return out
}

// chatTools is tools without those of the sources the owner keeps for panels only (Source.PanelsOnly, ADR-0146): a chat is never offered them.
func chatTools(tools []stacksdk.DynamicTool, set settings) []stacksdk.DynamicTool {
	off := panelsOnly(set)
	if len(off) == 0 {
		return tools
	}
	return slices.DeleteFunc(tools, func(tl stacksdk.DynamicTool) bool { return off[tl.Name] })
}

// keptNames is the names of the enabled sources kept for panels only, in saved order.
func keptNames(set settings) []string {
	var out []string
	for _, src := range set.Sources {
		if src.PanelsOnly && src.Enabled && !set.SourcesOff {
			out = append(out, src.Name)
		}
	}
	return out
}

// panelsOnly is the tool names of the sources kept off the chat.
func panelsOnly(set settings) map[string]bool {
	off := map[string]bool{}
	for _, src := range set.Sources {
		if src.PanelsOnly {
			off[sources.ToolName(src.Name)] = true
		}
	}
	return off
}

// readable is the names a panel piece may read. A saved panel calls its tools without asking, so only tools the owner lets through qualify: an
// HTTP source, a tool of an MCP server set to Allow, or one tool of a server set to Ask that the owner lets panels read (Server.PanelTools,
// ADR-0099). A guide is words for the model, not data.
func readable(tools []stacksdk.DynamicTool, servers []mcpclient.Server) map[string]bool {
	let := panelLetThrough(servers)
	names := map[string]bool{}
	for _, tl := range tools {
		if (!tl.Ask || let[tl.Name]) && !strings.HasPrefix(tl.Name, mcpclient.GuideToolName("")) {
			names[tl.Name] = true
		}
	}
	return names
}

// panelLetThrough is the offered names of the tools the owner lets panels read on servers that ask first. The name carries the server's, so a
// switch on one server never lets another server's tool through.
func panelLetThrough(servers []mcpclient.Server) map[string]bool {
	let := map[string]bool{}
	for _, srv := range servers {
		for _, tool := range srv.PanelTools {
			let[mcpclient.ToolName(srv.Name, tool, stacksdk.MaxDynamicToolName)] = true
		}
	}
	return let
}

// toolProblem is why a piece of p may not be read at all, or "": it names no tool, one nothing offers, or one of a server that asks first. It is checked before
// anything is read.
func toolProblem(p panels.Panel, data []stacksdk.DynamicTool, servers []mcpclient.Server) string {
	names := readable(data, servers)
	if msg := unknownPieceTool(p, data, names); msg != "" {
		return msg
	}
	for _, pc := range p.Pieces {
		at := slices.IndexFunc(data, func(d stacksdk.DynamicTool) bool { return d.Name == pc.Tool })
		if at >= 0 && data[at].Ask && !names[pc.Tool] {
			return fmt.Sprintf("%s is on an MCP server that asks before each call, and a panel calls its tools without asking: the owner must set that server to Allow, or let panels read this tool, under Agents, Tools first", pc.Tool)
		}
	}
	return ""
}

// panelProblem is why p cannot be proposed, previewed or saved against the data tools offered now, or "" when it can. A tool of a server that
// asks first gets the two ways to let it through, not "not offered".
func panelProblem(p panels.Panel, data []stacksdk.DynamicTool, servers []mcpclient.Server) string {
	names := readable(data, servers)
	if msg := toolProblem(p, data, servers); msg != "" {
		return msg
	}
	if err := p.Validate(func(n string) bool { return names[n] }); err != nil {
		return strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")
	}
	if err := p.CheckChoices(func(n string) json.RawMessage { return schemaOf(data, n) }); err != nil {
		return strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")
	}
	acts := actable(data)
	if err := p.CheckActionTools(func(n string) bool { return acts[n] }); err != nil {
		return strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")
	}
	for _, a := range p.Actions {
		if err := a.CheckInputs(schemaOf(data, a.Tool)); err != nil {
			return strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")
		}
	}
	return ""
}

// schemaOf is the input schema of an offered tool, or none.
func schemaOf(data []stacksdk.DynamicTool, name string) json.RawMessage {
	if at := slices.IndexFunc(data, func(d stacksdk.DynamicTool) bool { return d.Name == name }); at >= 0 {
		return data[at].Schema
	}
	return nil
}

// CallDynamic runs one tool by the name ListTools gave it, for a chat: a source's answer is fitted to the chat's result cap.
func (s *Stack) CallDynamic(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	if strings.HasPrefix(name, ScriptToolPrefix) && s.toolsNow() != nil && s.isSavedScript(ctx, name) {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "a saved script is read by dashboard panels only: it is not offered to a chat")
	}
	if strings.HasPrefix(name, sources.ToolPrefix) && s.toolsNow() != nil && panelsOnly(s.settingsNow(ctx))[name] {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "the owner keeps this source for dashboard panels only: it is not read in a chat")
	}
	return s.callTool(ctx, name, args, callHow{limit: stacksdk.ResultChars(ctx), chat: true})
}

// callHow is how a tool is called: limit is the most characters of a source's answer the caller keeps (zero or less: the stack's own bound),
// and card says the owner's dashboard card or the builder's preview reads it, which also gets a source's whole answer (ADR-0147). Nothing that
// reaches a model sets card.
type callHow struct {
	limit int
	card  bool
	// chat says a chat made the call itself, so its model reads the answer (seen_answers.go).
	chat bool
}

// callTool is CallDynamic with how to call given outright. A panel reads with limit 0, whatever the context carries: it decodes the
// whole answer itself, and a chat's cap on the context (check_setup with fresh, a draft's check) must not shorten what a panel keeps for every
// screen, or be taken for a chat's own call when a read's outcome is noted.
func (s *Stack) callTool(ctx context.Context, name string, args json.RawMessage, how callHow) (stacksdk.ToolResult, error) {
	t := s.toolsNow()
	if t == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "the agents stack is not running")
	}
	set := s.settingsNow(ctx)
	if res, handled, err := s.callScripted(ctx, t, set, name, args); handled {
		return res, err
	}
	switch {
	case isDraftTool(name):
		return s.callDraft(ctx, t, set, name, args)
	case name == CheckSetupTool:
		return s.checkSetup(ctx, t, set, args), nil
	case name == ProposeSourceTool:
		if set.SourcesOff {
			return stacksdk.ToolResult{}, errSourcesOff
		}
		return s.proposeSource(set, args), nil
	case isCoreRead(name):
		return s.readCore(ctx, t, name, args)
	case strings.HasPrefix(name, sources.ToolPrefix):
		s.use.touch(kindSource, strings.TrimPrefix(name, sources.ToolPrefix), s.now())
		return s.callSource(ctx, t, set, name, args, how)
	}
	return s.callServer(ctx, t, set, name, args, how)
}

// callServer runs one tool of an MCP server, and remembers that a chat was given its answer.
func (s *Stack) callServer(ctx context.Context, t *toolsState, set settings, name string, args json.RawMessage, how callHow) (stacksdk.ToolResult, error) {
	if set.MCPOff {
		return stacksdk.ToolResult{}, errMCPOff
	}
	if srv := serverOfTool(name); srv != "" {
		s.use.touch(kindServer, srv, s.now())
	}
	res, err := t.pool.Call(ctx, name, args)
	if err == nil && !res.IsError && how.chat {
		t.seen.add(name, args, s.now())
	}
	return res, err
}

// noteFit remembers whether a chat's call of a read fitted: only a call with the chat's limit says so (a panel reads with the stack's larger
// bound, which would hide that a read is too large for the chat).
func noteFit(r *sources.Reader, src sources.Source, read string, limit int, cut bool, reading sources.Reading) {
	rd, ok := src.ReadNamed(read)
	if !ok || limit <= 0 {
		return
	}
	switch {
	case cut && reading.Values == nil:
		r.Note(src, rd, sources.StateNeedsPicks, "")
	case cut:
		r.Note(src, rd, sources.StateTooBig, "")
	case !reading.AllMissing():
		r.Note(src, rd, sources.StateOK, "")
	}
}

// callSource makes one saved read of one source; the read's name is checked against the saved ones here, not only by the schema. Its
// failures are the reader's fixed phrases, never the address.
func (s *Stack) callSource(ctx context.Context, t *toolsState, set settings, name string, args json.RawMessage, how callHow) (stacksdk.ToolResult, error) {
	if set.SourcesOff {
		return stacksdk.ToolResult{}, errSourcesOff
	}
	var in struct {
		Read string `json:"read"`
	}
	if err := stacksdk.DecodeArgs(args, &in); err != nil {
		return refuse(argsRefused, err, "Pass the name of a read in read"), nil
	}
	for _, src := range set.Sources {
		if sources.ToolName(src.Name) != name || !src.Enabled || src.Validate() != nil {
			continue
		}
		if in.Read == "" && len(src.Reads) == 1 {
			in.Read = src.Reads[0].Name // there is nothing to choose
		}
		if _, found := src.ReadNamed(in.Read); !found {
			return noRead(name, src.Reads, in.Read), nil
		}
		reading, err := t.reader.Read(ctx, src, in.Read)
		if err != nil {
			return stacksdk.ToolResult{IsError: true, Text: err.Error()}, nil
		}
		if how.card {
			return stacksdk.ToolResult{Text: reading.CardText()}, nil
		}
		text, cut := reading.Fit(how.limit)
		noteFit(t.reader, src, in.Read, how.limit, cut, reading)
		return stacksdk.ToolResult{Text: text}, nil
	}
	return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no such source is offered now")
}

// stackCaller lets a panel call the stack's data tools, and nothing else: never propose_panel, never a guide. card is set for the owner's
// card and the builder's preview, never for the check of a model's draft (callHow).
type stackCaller struct {
	s    *Stack
	card bool
}

// notOffered answers a panel's read of a tool that is not offered: a script the owner switched off is named as that, not as a source that is gone,
// so a panel on it says what to do.
func notOffered(set settings, tool string) (stacksdk.ToolResult, error) {
	if sc, found := scriptNamed(set, tool); found && sc.Off {
		return stacksdk.ToolResult{IsError: true, Text: scriptIsOff}, nil
	}
	return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "the tool is not offered now: its server or source is off or gone")
}

func (c stackCaller) Call(ctx context.Context, tool string, args json.RawMessage) (stacksdk.ToolResult, error) {
	t := c.s.toolsNow()
	if t == nil {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeUnavailable, "the agents stack is not running")
	}
	set := c.s.settingsNow(ctx)
	if !readable(panelData(t, set), set.MCPServers)[tool] {
		return notOffered(set, tool)
	}
	res, err := c.s.callTool(ctx, tool, args, callHow{card: c.card})
	if err == nil && res.IsError && tool == coreWeatherTool && res.Text != stacksdk.WeatherNotSetUp {
		// The service did not answer just now; the card keeps its last good reading. "Not set up" is not a blip and stays a refusal.
		return stacksdk.ToolResult{}, panels.TransientError{Message: res.Text}
	}
	if err == nil && res.IsError && strings.HasPrefix(tool, sources.ToolPrefix) && sources.Transient(res.Text) {
		// A source that did not answer will probably answer at the next refresh: the card keeps its last good reading (ADR-0113).
		return stacksdk.ToolResult{}, panels.TransientError{Message: res.Text}
	}
	return res, err
}

var _ panels.Caller = stackCaller{}

// isDraftTool reports whether name is one of the tools that drafts something for the owner and saves nothing, other than propose_source.
func isDraftTool(name string) bool {
	return name == ProposePanelTool || name == ProposeBoardTool || name == ProposeWatchTool || name == ProposeMCPReadTool || name == ProposeWidgetTool
}

// callDraft runs propose_panel, propose_board, propose_widget or propose_watch. A draft tool of a module that is off is refused in words.
func (s *Stack) callDraft(ctx context.Context, t *toolsState, set settings, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	switch name {
	case ProposePanelTool, ProposeBoardTool, ProposeWidgetTool:
		if set.PanelsOff {
			return stacksdk.ToolResult{}, errPanelsOff
		}
		switch name {
		case ProposeBoardTool:
			return s.proposeBoard(ctx, t, set, args), nil
		case ProposeWidgetTool:
			return s.proposeWidget(ctx, t, set, args), nil
		}
		return s.proposePanelOrScript(ctx, t, set, args), nil
	case ProposeMCPReadTool:
		return s.proposeMCPRead(ctx, t, set, args), nil
	}
	return s.proposeWatch(ctx, t, set, args), nil
}

// isSavedScript says whether name is a saved script's tool.
func (s *Stack) isSavedScript(ctx context.Context, name string) bool {
	_, ok := scriptNamed(s.settingsNow(ctx), name)
	return ok
}

// callScripted answers the two calls of scripted sources: propose_script_source, and a saved script's own tool (a panel's read). handled is false for any
// other name.
func (s *Stack) callScripted(ctx context.Context, t *toolsState, set settings, name string, args json.RawMessage) (res stacksdk.ToolResult, handled bool, err error) {
	if name == ProposeScriptTool {
		if set.SourcesOff {
			return stacksdk.ToolResult{}, true, errSourcesOff
		}
		return s.proposeScript(ctx, t, set, args), true, nil
	}
	if sc, ok := scriptNamed(set, name); ok && !set.SourcesOff {
		res, err = s.callScript(ctx, t, set, sc, args)
		return res, true, err
	}
	return stacksdk.ToolResult{}, false, nil
}
