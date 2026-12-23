package mcpclient

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"sort"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/certpin"
	"llm-proxy-stacks/sdk"
)

// ToolView is one tool of a server as the screen shows it.
type ToolView struct {
	Name        string `json:"name"`
	Description string `json:"description,omitempty"`
	Disabled    bool   `json:"disabled,omitempty"`
	// PanelRead says panels may read this tool of a server set to Ask without asking (Server.PanelTools).
	PanelRead bool `json:"panel_read,omitempty"`
	// Params are the arguments the tool takes, from its own schema: required ones first, then by name. The screen offers them when a read of the tool is
	// saved, so the owner never has to know them.
	Params []ParamView `json:"params,omitempty"`
}

// ParamView is one argument of a tool as its schema describes it, cleaned and cut.
type ParamView struct {
	Name        string `json:"name"`
	Required    bool   `json:"required,omitempty"`
	Type        string `json:"type,omitempty"`
	Description string `json:"description,omitempty"`
}

// maxViewParams bounds the arguments shown for one tool.
const maxViewParams = 24

// paramsOf reads a tool's JSON schema for its arguments: the properties, required first and then by name. A schema that is not an object schema has none.
func paramsOf(schema json.RawMessage) []ParamView {
	var sc struct {
		Required   []string `json:"required"`
		Properties map[string]struct {
			Type        json.RawMessage `json:"type"`
			Description string          `json:"description"`
		} `json:"properties"`
	}
	if len(schema) == 0 || json.Unmarshal(schema, &sc) != nil || len(sc.Properties) == 0 {
		return nil
	}
	out := make([]ParamView, 0, len(sc.Properties))
	for name, p := range sc.Properties {
		out = append(out, ParamView{Name: Text(name, 60), Required: slices.Contains(sc.Required, name), Type: typeWord(p.Type), Description: Text(p.Description, 160)})
	}
	slices.SortFunc(out, func(a, b ParamView) int {
		if a.Required != b.Required {
			if a.Required {
				return -1
			}
			return 1
		}
		return strings.Compare(a.Name, b.Name)
	})
	if len(out) > maxViewParams {
		out = out[:maxViewParams]
	}
	return out
}

// typeWord is a schema's type as one word: the type itself, or the first of a list that is not null.
func typeWord(raw json.RawMessage) string {
	var one string
	if json.Unmarshal(raw, &one) == nil {
		return Text(one, 20)
	}
	var many []string
	if json.Unmarshal(raw, &many) == nil {
		for _, w := range many {
			if w != "null" {
				return Text(w, 20)
			}
		}
	}
	return ""
}

// View is one server as the screen shows it: what the owner set (never the sign-in value) and how the connection is doing.
type View struct {
	Name       string   `json:"name"`
	URL        string   `json:"url"`
	Enabled    bool     `json:"enabled"`
	Trust      Trust    `json:"trust"`
	AuthKind   AuthKind `json:"auth_kind"`
	AuthHeader string   `json:"auth_header,omitempty"`
	HasSecret  bool     `json:"has_secret"`
	CACert     string   `json:"ca_cert,omitempty"`
	// CertPEM is the one certificate the server must present, and Certificate says who it names, for the screen; Untrusted is set on a test whose
	// problem is the server's certificate, with the one it presented (ADR-0113).
	CertPEM       string               `json:"cert_pem,omitempty"`
	Certificate   *certpin.Certificate `json:"certificate,omitempty"`
	Untrusted     *UntrustedView       `json:"untrusted,omitempty"`
	Status        string               `json:"status"`
	Problem       string               `json:"problem,omitempty"`
	ProblemCode   string               `json:"problem_code,omitempty"`
	ServerName    string               `json:"server_name,omitempty"`
	ServerVersion string               `json:"server_version,omitempty"`
	Protocol      string               `json:"protocol,omitempty"`
	Transport     string               `json:"transport,omitempty"`
	Instructions  string               `json:"instructions,omitempty"`
	Tools         []ToolView           `json:"tools"`
	// DisabledTools are the tools the owner switched off, kept here so a screen can send them back while the server is down and lists none.
	DisabledTools []string `json:"disabled_tools"`
	// PanelTools are the tools of a server set to Ask that panels may read, kept for the same reason.
	PanelTools []string `json:"panel_tools"`
	// Reads are the tool calls fixed for scripts to read (ADR-0154).
	Reads []SavedRead `json:"reads"`
}

// StatusOff is the status of a server the owner switched off: it has no connection.
const StatusOff = "off"

// Pool keeps one connection for each enabled server.
type Pool struct {
	http   stacksdk.HTTP
	open   Opener
	log    stacksdk.Logger
	timing Timing

	mu     sync.Mutex
	root   context.Context
	conns  map[string]*conn
	all    []Server // every listed server, switched on or off, for the screen
	active bool     // false while the module is switched off

	reads flight // saved reads in flight, so two askers of one read share a call (CallRead)
}

// NewPool returns a pool that opens no connection until Start and Reconcile.
func NewPool(h stacksdk.HTTP, open Opener, log stacksdk.Logger, tm Timing) *Pool {
	return &Pool{http: h, open: open, log: log, timing: tm, conns: map[string]*conn{}}
}

// Start gives the pool the context every connection lives under: when it ends, they all end.
func (p *Pool) Start(ctx context.Context) {
	p.mu.Lock()
	p.root = ctx
	p.mu.Unlock()
}

// Stop ends every connection and waits for them.
func (p *Pool) Stop() {
	p.mu.Lock()
	stopping := p.takeAll()
	p.root = nil
	p.mu.Unlock()
	stopAll(stopping)
}

func (p *Pool) takeAll() []*conn {
	out := make([]*conn, 0, len(p.conns))
	for name, c := range p.conns {
		out = append(out, c)
		delete(p.conns, name)
	}
	return out
}

func stopAll(list []*conn) {
	var wg sync.WaitGroup
	for _, c := range list {
		wg.Add(1)
		go func() {
			defer wg.Done()
			c.stop()
		}()
	}
	wg.Wait()
}

// Reconcile makes the connections match the listed servers while the module is active (when it is not, nothing is dialled and every server shows as off): a new enabled server gets one, a removed or switched-off one loses it, a changed
// address or sign-in reconnects, and a change of trust or of the tools switched off takes effect without reconnecting. A server that is not valid is
// left without a connection.
func (p *Pool) Reconcile(servers []Server, active bool) {
	p.mu.Lock()
	if p.root == nil {
		p.mu.Unlock()
		return
	}
	p.all, p.active = slices.Clone(servers), active
	stopping, starting := p.diffLocked(wanted(servers, active))
	root := p.root
	p.mu.Unlock()
	stopAll(stopping)
	for _, c := range starting {
		c.start(root)
	}
}

// wanted is the entries that should have a connection: valid, switched on, and only while the module is active.
func wanted(servers []Server, active bool) map[string]Server {
	want := map[string]Server{}
	for _, s := range servers {
		s = s.Normalize()
		if active && s.Enabled && s.Validate() == nil {
			want[s.Name] = s
		}
	}
	return want
}

// diffLocked makes p.conns match want and returns the connections to stop and the new ones to start. A change of trust or of the tools switched off
// is applied in place; a change of address, sign-in or switch replaces the connection. The caller holds p.mu.
func (p *Pool) diffLocked(want map[string]Server) (stopping, starting []*conn) {
	for name, c := range p.conns {
		next, ok := want[name]
		if ok && c.server().sameConnection(next) {
			c.setServer(next)
			continue
		}
		stopping = append(stopping, c)
		delete(p.conns, name)
	}
	for name, s := range want {
		if _, ok := p.conns[name]; !ok {
			c := newConn(s, p.http, p.open, p.log, p.timing)
			p.conns[name] = c
			starting = append(starting, c)
		}
	}
	return stopping, starting
}

func (p *Pool) sorted() []*conn {
	p.mu.Lock()
	defer p.mu.Unlock()
	list := make([]*conn, 0, len(p.conns))
	for _, c := range p.conns {
		list = append(list, c)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].server().Name < list[j].server().Name })
	return list
}

// Tools lists the tools of every ready server that the owner has not switched off, with the names the model sees. It answers from the caches and
// never waits on a server.
func (p *Pool) Tools() []stacksdk.DynamicTool {
	var out []stacksdk.DynamicTool
	seen := map[string]bool{}
	for _, c := range p.sorted() {
		st := c.snapshot()
		if st.Status != StatusReady {
			continue
		}
		srv := c.server()
		guide := hasGuide(st, srv)
		if guide && len(out) < stacksdk.MaxDynamicTools {
			out = append(out, guideTool(srv.Name))
			seen[GuideToolName(srv.Name)] = true
		}
		// By name, not in the order the server listed them: a server may answer in a different order on each connection, and the
		// tool list leads every request, so a model server's prompt cache holds only while it is the same bytes.
		tools := slices.Clone(st.Tools)
		slices.SortStableFunc(tools, func(a, b ToolInfo) int { return strings.Compare(a.Name, b.Name) })
		for _, t := range tools {
			name := ToolName(srv.Name, t.Name, stacksdk.MaxDynamicToolName)
			if slices.Contains(srv.DisabledTools, t.Name) || seen[name] || len(out) >= stacksdk.MaxDynamicTools {
				continue
			}
			seen[name] = true
			desc := t.Description
			if guide {
				desc = withGuidePointer(desc, GuideToolName(srv.Name))
			}
			out = append(out, stacksdk.DynamicTool{
				Name: name, Title: Text(t.Name, 120), Source: srv.Name, Description: desc, Schema: t.Schema, Ask: srv.Trust != TrustAllow, ReadOnly: t.ReadOnly,
			})
		}
	}
	return out
}

// hasGuide reports whether a ready server's guide is offered: it has one and the owner has not switched it off.
func hasGuide(st State, srv Server) bool {
	return len(st.Guide) > 0 && !slices.Contains(srv.DisabledTools, GuideToolID)
}

// guideFor answers a guide tool's name from the copy a ready server's connection holds.
func (p *Pool) guideFor(ctx context.Context, name string) (stacksdk.ToolResult, bool) {
	for _, c := range p.sorted() {
		st, srv := c.snapshot(), c.server()
		if st.Status == StatusReady && GuideToolName(srv.Name) == name && hasGuide(st, srv) {
			return guideResult(srv.Name, st.Guide, ctx)
		}
	}
	return stacksdk.ToolResult{}, false
}

// find resolves a model-facing name to the connection and the server's own tool name.
func (p *Pool) find(name string) (*conn, string, bool) {
	for _, c := range p.sorted() {
		st := c.snapshot()
		if st.Status != StatusReady {
			continue
		}
		srv := c.server()
		for _, t := range st.Tools {
			if ToolName(srv.Name, t.Name, stacksdk.MaxDynamicToolName) == name && !slices.Contains(srv.DisabledTools, t.Name) {
				return c, t.Name, true
			}
		}
	}
	return nil, "", false
}

// Resolve is the server and its own tool name behind a name Tools gave, of a server that is ready now.
func (p *Pool) Resolve(name string) (server, tool string, ok bool) {
	c, tool, ok := p.find(name)
	if !ok {
		return "", "", false
	}
	return c.server().Name, tool, true
}

// maxErrorText bounds the server's own words in an error that is handed on.
const maxErrorText = 300

// Call runs one tool by the name Tools gave it.
func (p *Pool) Call(ctx context.Context, name string, args json.RawMessage) (stacksdk.ToolResult, error) {
	if res, ok := p.guideFor(ctx, name); ok {
		return res, nil
	}
	c, tool, ok := p.find(name)
	if !ok {
		return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeNotFound, "no such tool is offered now: "+oneLine(name, 80))
	}
	var arguments map[string]any
	if len(args) > 0 && string(args) != "null" {
		if err := json.Unmarshal(args, &arguments); err != nil {
			return stacksdk.ToolResult{}, stacksdk.Errorf(stacksdk.CodeInvalid, "the arguments must be a JSON object")
		}
	}
	if arguments == nil {
		arguments = map[string]any{}
	}
	res, err := c.call(ctx, tool, arguments)
	if err != nil {
		return stacksdk.ToolResult{}, callError(ctx, err)
	}
	return Result(res), nil
}

// CallRead runs one tool of a server for a script's input and gives its answer as JSON (RawJSON), or the reason there is none. It is the one way a saved
// read becomes a call (ADR-0154): the server must be listed, on, set to Allow and ready, and the tool not switched off. The arguments are the owner's,
// fixed when the read was saved. The reason is a fixed phrase or the server's own words, cleaned and cut.
func (p *Pool) CallRead(ctx context.Context, server, tool string, args json.RawMessage) (json.RawMessage, string) {
	c, why := p.readableConn(server, tool)
	if c == nil {
		return nil, why
	}
	arguments := map[string]any{}
	if len(bytes.TrimSpace(args)) > 0 && string(args) != "null" {
		if err := json.Unmarshal(args, &arguments); err != nil || arguments == nil {
			return nil, string(errArgsNotObject)
		}
	}
	if why := missingRequired(c.snapshot().Tools, tool, arguments); why != "" {
		return nil, why
	}
	key := server + "\x00" + tool + "\x00" + compactArgs(arguments)
	return p.reads.do(ctx, key, func() (json.RawMessage, string) {
		res, err := c.call(ctx, tool, arguments)
		if err != nil {
			var e *stacksdk.Error
			if errors.As(callError(ctx, err), &e) {
				return nil, e.Message
			}
			return nil, "the tool could not be called"
		}
		return RawJSON(res)
	})
}

// missingRequired is the refusal of a call that leaves out an argument its tool's schema requires, or "" when none is missing (or the tool states no
// requirement). A model drafting a script may read "args" as optional; the server's own "target_name is required" then sends it looking for the wrong
// fault, so the words name the keys, and each one's description, before any call is made.
func missingRequired(tools []ToolInfo, tool string, args map[string]any) string {
	i := slices.IndexFunc(tools, func(t ToolInfo) bool { return t.Name == tool })
	if i < 0 {
		return ""
	}
	var sc struct {
		Required   []string                                `json:"required"`
		Properties map[string]struct{ Description string } `json:"properties"`
	}
	if json.Unmarshal(tools[i].Schema, &sc) != nil {
		return ""
	}
	var missing []string
	for _, k := range sc.Required {
		if v, ok := args[k]; !ok || v == nil {
			word := Text(k, 40)
			if d := Text(sc.Properties[k].Description, 80); d != "" {
				word += " (" + d + ")"
			}
			missing = append(missing, word)
		}
	}
	if len(missing) == 0 {
		return ""
	}
	return Text(tool, 60) + " requires " + strings.Join(missing, ", ") + " in args, and the call gave " + Text(compactArgs(args), 120) + ": put every required value in args"
}

// compactArgs is the arguments as one canonical text (encoding/json writes a map's keys in order), so spacing and key order never make two asks differ.
func compactArgs(args map[string]any) string {
	b, err := json.Marshal(args)
	if err != nil {
		return ""
	}
	return string(b)
}

// readableConn is the connection a script may call a tool on, or the reason there is none.
func (p *Pool) readableConn(server, tool string) (*conn, string) {
	for _, c := range p.sorted() {
		if c.server().Name != server {
			continue
		}
		srv := c.server().Normalize()
		switch {
		case !srv.Enabled:
			return nil, "the server is switched off"
		case srv.Trust != TrustAllow:
			return nil, "the server is not set to Allow, so a script may not call it"
		case slices.Contains(srv.DisabledTools, tool):
			return nil, "that tool is switched off on the server"
		case c.snapshot().Status != StatusReady:
			return nil, "the server is not connected"
		}
		return c, ""
	}
	return nil, "no such server is listed"
}

// callError turns a failed call into an *Error with a plain sentence; a server's own words are cleaned and cut.
func callError(ctx context.Context, err error) error {
	switch {
	case errors.Is(err, ErrNotConnected):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "the server is not connected")
	case errors.Is(err, context.DeadlineExceeded) || errors.Is(ctx.Err(), context.DeadlineExceeded):
		return stacksdk.Errorf(stacksdk.CodeTimeout, "the tool did not answer in time")
	case errors.Is(err, context.Canceled):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "the call was cancelled")
	}
	if phrase := classify(err); phrase != ProblemUnreachable && phrase != ProblemNotMCP {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, phrase.Words())
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, "the server answered with an error: "+oneLine(err.Error(), maxErrorText))
}

// Views describes every listed server, in the order they were listed.
func (p *Pool) Views() []View {
	p.mu.Lock()
	all, active := slices.Clone(p.all), p.active
	conns := make(map[string]*conn, len(p.conns))
	for k, v := range p.conns {
		conns[k] = v
	}
	p.mu.Unlock()
	out := make([]View, 0, len(all))
	for _, s := range all {
		s = s.Normalize()
		v := viewOf(s)
		if c, ok := conns[s.Name]; ok {
			v.apply(c.snapshot(), s)
		} else if s.Enabled && active {
			v.Status, v.Problem, v.ProblemCode = string(StatusStopped), problemOfInvalid(s), string(ProblemInvalid)
		} else {
			v.Status = StatusOff
		}
		out = append(out, v)
	}
	return out
}

func problemOfInvalid(s Server) string {
	if err := s.Validate(); err != nil {
		return "the entry is not valid: " + oneLine(err.Error(), 200)
	}
	return ""
}

// UntrustedView is the certificate a server presented that was not trusted, and whether another one was trusted before.
type UntrustedView struct {
	Certificate certpin.Certificate `json:"certificate"`
	Changed     bool                `json:"changed,omitempty"`
}

// untrustedOf is the offer in a failed connection, or nil when the failure is not an untrusted certificate the owner may trust.
func untrustedOf(err error, s Server) *UntrustedView {
	failure, ok := certpin.Untrusted(err, s.URL, s.CertPEM, time.Now())
	var u *certpin.UntrustedError
	if !ok || !errors.As(failure, &u) {
		return nil
	}
	return &UntrustedView{Certificate: u.Cert, Changed: u.Changed}
}

func viewOf(s Server) View {
	var trusted *certpin.Certificate
	if c, err := certpin.Parse(s.CertPEM, time.Now()); err == nil {
		trusted = &c
	}
	return View{CertPEM: s.CertPEM, Certificate: trusted,
		Name: s.Name, URL: s.URL, Enabled: s.Enabled, Trust: s.Trust, AuthKind: s.Auth.Kind, AuthHeader: s.Auth.Header,
		HasSecret: s.Auth.Sealed != "", CACert: s.CACert, Tools: []ToolView{}, DisabledTools: append([]string{}, s.DisabledTools...),
		PanelTools: append([]string{}, s.PanelTools...), Reads: slices.Clone(s.Reads),
	}
}

func (v *View) apply(st State, s Server) {
	v.Status, v.Problem, v.ProblemCode = string(st.Status), st.Problem.Words(), string(st.Problem)
	v.ServerName, v.ServerVersion, v.Protocol, v.Transport, v.Instructions = st.Info.Name, st.Info.Version, st.Info.Protocol, st.Info.Transport, st.Info.Instructions
	if len(st.Guide) > 0 {
		v.Tools = append(v.Tools, ToolView{Name: GuideToolID, Description: guideViewText(st.Guide), Disabled: slices.Contains(s.DisabledTools, GuideToolID)})
	}
	for _, t := range st.Tools {
		v.Tools = append(v.Tools, ToolView{
			Name: t.Name, Description: t.Description, Disabled: slices.Contains(s.DisabledTools, t.Name), PanelRead: slices.Contains(s.PanelTools, t.Name),
			Params: paramsOf(t.Schema),
		})
	}
}

// guideViewText is the guide's line on the screen: what it is and how many texts it holds.
func guideViewText(docs []GuideDoc) string {
	if len(docs) == 1 {
		return "The server's guide for the model (1 text: " + docs[0].Name + "). Reading it changes nothing and never asks."
	}
	return fmt.Sprintf("The server's guide for the model (%d texts). Reading it changes nothing and never asks.", len(docs))
}

// Test connects once, lists the tools and closes: it answers "does this work" for an entry that may not be saved. It holds no connection afterwards.
func (p *Pool) Test(ctx context.Context, s Server) View {
	s = s.Normalize()
	v := viewOf(s)
	if err := s.Validate(); err != nil {
		v.Status, v.Problem, v.ProblemCode = string(StatusStopped), problemOfInvalid(s), string(ProblemInvalid)
		return v
	}
	c := newConn(s, p.http, p.open, nil, p.timing)
	ctx, cancel := context.WithTimeout(ctx, 2*p.timing.Connect+p.timing.ListPage)
	defer cancel()
	cli, closeConn, err := c.connect(ctx)
	if err != nil {
		v.Status, v.Problem, v.ProblemCode = string(StatusStopped), classify(err).Words(), string(classify(err))
		v.Untrusted = untrustedOf(err, s)
		return v
	}
	defer c.drop(cli, closeConn)
	if err := c.refresh(ctx, cli); err != nil {
		v.Status, v.Problem, v.ProblemCode = string(StatusStopped), classify(err).Words(), string(classify(err))
		return v
	}
	v.apply(c.snapshot(), s)
	return v
}

// defaultWait is how long a caller waits for a first connection when it asked for one.
const defaultWait = 5 * time.Second

// WaitReady waits until every enabled server has settled (ready or stopped), at most d; a test and the screen's refresh use it.
func (p *Pool) WaitReady(ctx context.Context, d time.Duration) {
	if d <= 0 {
		d = defaultWait
	}
	deadline := time.NewTimer(d)
	defer deadline.Stop()
	tick := time.NewTicker(10 * time.Millisecond)
	defer tick.Stop()
	for {
		settled := true
		for _, c := range p.sorted() {
			if c.snapshot().Status == StatusConnecting {
				settled = false
			}
		}
		if settled {
			return
		}
		select {
		case <-ctx.Done():
			return
		case <-deadline.C:
			return
		case <-tick.C:
		}
	}
}
