package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// Widgets (ADR-0159): a panel whose body is code the core's builder wrote from the owner's request, run by the owner's browser in the core's widget frame.
// The panel holds only the id of its code; the code is in a file of its own, so the panels list, a rename and an Undo stay small. The chat model never
// sends or sees the code, and no route takes any: a save names a build, and the code comes from the build.
const (
	// WidgetsFile holds the code of the widgets that a panel or the change ledger still names.
	WidgetsFile = "agent-widgets.json"
	// RouteWidgets reads one widget's code (GET, its id in the query) and saves a ready build as a widget panel (POST, an ordinary signed-in write as a
	// script's save is: a widget calls no tool, ADR-0150). The build itself is followed and cancelled at the scripts' build routes.
	RouteWidgets = "/admin/api/widgets"
	// ProposeWidgetTool starts the build of a widget.
	ProposeWidgetTool = stacksdk.ProposeWidgetTool
	// WidgetCardKind is the kind of the chat card a started widget build becomes.
	WidgetCardKind = "widget_draft"

	noWidget  = "this widget's code is no longer kept: remove the panel and ask for the widget again"
	notWidget = "that build is not a widget"
)

// widgetID names code by its content, so the same widget on two panels is kept once and a saved panel can never come to run other code.
func widgetID(code string) string {
	sum := sha256.Sum256([]byte(code))
	return hex.EncodeToString(sum[:panels.WidgetIDLen/2])
}

// widgetStore is the file of codes by id.
type widgetStore struct {
	mu  sync.Mutex
	dir stacksdk.DataDir
	log stacksdk.Logger
}

type widgetDoc struct {
	Codes map[string]string `json:"codes"`
}

func (w *widgetStore) read() (widgetDoc, error) {
	doc := widgetDoc{Codes: map[string]string{}}
	if w.dir == nil {
		return doc, errors.New("the widgets have no folder")
	}
	data, err := w.dir.Read(WidgetsFile)
	if stacksdk.CodeOf(err) == stacksdk.CodeNotFound {
		return doc, nil
	}
	if err != nil {
		return doc, fmt.Errorf("failed to read the widgets: %w", err)
	}
	if err := json.Unmarshal(data, &doc); err != nil {
		return doc, errors.Join(fmt.Errorf("failed to decode the widgets: %w", err), w.dir.Quarantine(WidgetsFile))
	}
	if doc.Codes == nil {
		doc.Codes = map[string]string{}
	}
	return doc, nil
}

func (w *widgetStore) write(doc widgetDoc) error {
	data, err := json.Marshal(doc)
	if err != nil {
		return fmt.Errorf("failed to encode the widgets: %w", err)
	}
	if err := w.dir.Write(WidgetsFile, data); err != nil {
		return fmt.Errorf("failed to save the widgets: %w", err)
	}
	return nil
}

// code is a widget's code, false when it is not kept.
func (w *widgetStore) code(id string) (string, bool, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	doc, err := w.read()
	code, ok := doc.Codes[id]
	return code, ok, err
}

// put keeps code and returns its id.
func (w *widgetStore) put(code string) (string, error) {
	w.mu.Lock()
	defer w.mu.Unlock()
	doc, err := w.read()
	if err != nil {
		return "", err
	}
	id := widgetID(code)
	if _, kept := doc.Codes[id]; kept {
		return id, nil
	}
	doc.Codes[id] = code
	return id, w.write(doc)
}

// sweep drops every code that is not in keep.
func (w *widgetStore) sweep(keep map[string]bool) {
	w.mu.Lock()
	defer w.mu.Unlock()
	doc, err := w.read()
	if err == nil {
		before := len(doc.Codes)
		maps.DeleteFunc(doc.Codes, func(id, _ string) bool { return !keep[id] })
		if len(doc.Codes) == before {
			return
		}
		err = w.write(doc)
	}
	if err != nil && w.log != nil {
		w.log.Log(stacksdk.LevelWarn, "widgets", "error", err.Error())
	}
}

// sweepWidgets drops the code nothing names any more: neither a saved panel nor a change that can still be undone. A ledger that cannot be read keeps
// everything, since it may name any of them.
func (s *Stack) sweepWidgets(list []panels.Panel) {
	s.led.mu.Lock()
	doc, err := s.led.read()
	s.led.mu.Unlock()
	if err != nil {
		return
	}
	keep := map[string]bool{}
	for _, p := range list {
		keep[p.Widget] = true
	}
	for _, c := range doc.Changes {
		if c.Key != ledgerPanels {
			continue
		}
		for _, side := range []json.RawMessage{c.Before, c.After} {
			var p panels.Panel
			if len(side) > 0 && json.Unmarshal(side, &p) == nil {
				keep[p.Widget] = true
			}
		}
	}
	s.widgets.sweep(keep)
}

// widgetProblem refuses a panel that names code which is not kept: a client may rename, copy or move a widget, never bring one.
func (s *Stack) widgetProblem(p panels.Panel) string {
	if p.Widget == "" {
		return ""
	}
	if _, kept, err := s.widgets.code(p.Widget); err != nil || !kept {
		return noWidget
	}
	return ""
}

// proposeWidgetDescription is short on purpose: every chat with panels on pays for it.
const proposeWidgetDescription = "Build an interactive widget for the owner's dashboard: a calculator, converter, timer, game, drawing, diagram or 3D scene. " +
	"Give the request in plain words; never write code: the core builds it in a few minutes and the owner tries it and adds it from a card. " +
	"A widget has no internet and no live or saved data: to show values from a source use propose_panel."

const proposeWidgetSchema = `{"type":"object","required":["title","request"],"properties":{` +
	`"title":{"type":"string","description":"the card's title, 1 to 5 words"},` +
	`"request":{"type":"string","description":"what it does and how it looks, with every detail the owner gave, at most 600 characters"},` +
	`"replaces":{"type":"string","description":"the id of a saved widget to change; then request says only what changes"}}}`

func proposeWidgetTool(saved []panels.Panel) stacksdk.DynamicTool {
	desc := proposeWidgetDescription
	if mine := slices.DeleteFunc(slices.Clone(saved), func(p panels.Panel) bool { return p.Widget == "" }); len(mine) > 0 {
		desc += savedList(mine, stacksdk.MaxDynamicToolDescription-len(desc))
	}
	return stacksdk.DynamicTool{
		Name: ProposeWidgetTool, Title: "Build a widget", Source: "panels",
		Description: stacksdk.CleanText(desc, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(proposeWidgetSchema),
	}
}

// widgetCard is what a started build's card carries.
type widgetCard struct {
	Build         string `json:"build"`
	Title         string `json:"title"`
	Request       string `json:"request"`
	Replaces      string `json:"replaces,omitempty"`
	ReplacesTitle string `json:"replaces_title,omitempty"`
}

// widgetDraft is what propose_widget reads.
type widgetDraft struct {
	Title    string `json:"title"`
	Request  string `json:"request"`
	Replaces string `json:"replaces"`
}

// proposeWidget starts a build for the model's request and hands the chat a card to follow it. Nothing is saved.
func (s *Stack) proposeWidget(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d widgetDraft
	if err := json.Unmarshal(args, &d); err != nil || strings.TrimSpace(d.Request) == "" {
		return refuse("the arguments must be a title and the request in plain words")
	}
	if t.host.Script == nil {
		return refuse("widgets cannot be built on this computer")
	}
	card := widgetCard{Title: cutRunes(stacksdk.CleanText(d.Title, stacksdk.MaxScriptRequestRunes), panels.MaxTitleLen), Request: stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes)}
	req := stacksdk.ScriptBuildRequest{Kind: stacksdk.BuildWidget, Request: d.Request}
	if why := s.aimWidget(set, strings.TrimSpace(d.Replaces), &card, &req); why != "" {
		return refuse("%s", why)
	}
	id, err := t.host.Script.StartBuild(ctx, req)
	if err != nil {
		var e *stacksdk.Error
		if errors.As(err, &e) {
			return refuse("%s", e.Message)
		}
		return refuse("the build could not be started")
	}
	card.Build = id
	data, err := json.Marshal(card)
	if err != nil {
		return refuse("the draft could not be written")
	}
	return stacksdk.ToolResult{
		Text: "The widget is being built. It takes a few minutes and may fail. The owner follows it on the card, tries it there and adds it; nothing is saved yet and you cannot see its code. " +
			"Tell the owner only that it is being built; never say it is ready, and do not write code yourself.",
		Card: stacksdk.ToolCard{Kind: WidgetCardKind, Data: data},
	}
}

// aimWidget says what the build is for: a saved widget to change, whose code goes to the builder, or a new one there is room for. It answers why not, or "".
func (s *Stack) aimWidget(set settings, replaces string, card *widgetCard, req *stacksdk.ScriptBuildRequest) string {
	if replaces == "" {
		switch {
		case card.Title == "":
			return "the widget needs a title"
		case len(set.Panels) >= panels.MaxPanels:
			return fmt.Sprintf("the owner has %d panels, the most that can be saved: they remove one first, under Agents, Tools, Panels", panels.MaxPanels)
		}
		return ""
	}
	at := slices.IndexFunc(set.Panels, func(p panels.Panel) bool { return p.ID == replaces && p.Widget != "" })
	if at < 0 {
		return fmt.Sprintf("no saved widget has the id %q; leave replaces out to build a new one", stacksdk.CleanText(replaces, 40))
	}
	code, kept, err := s.widgets.code(set.Panels[at].Widget)
	if err != nil || !kept {
		return noWidget
	}
	req.Previous, card.Replaces, card.ReplacesTitle = code, replaces, set.Panels[at].Title
	if card.Title == "" {
		card.Title = card.ReplacesTitle
	}
	return ""
}

// handleWidgets answers the widget routes; found is false for any other request.
func (s *Stack) handleWidgets(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn panelRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteWidgets:
		fn = s.widgetCode
	case http.MethodPost + " " + RouteWidgets:
		fn = s.widgetSave
	default:
		return stacksdk.Response{}, false
	}
	t := s.toolsNow()
	if t == nil {
		return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
	}
	return fn(ctx, t, req), true
}

func (s *Stack) widgetCode(ctx context.Context, _ *toolsState, req stacksdk.Request) stacksdk.Response {
	if s.w.settings(ctx).PanelsOff {
		return failure(http.StatusServiceUnavailable, errPanelsOff.Message)
	}
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the widget is required")
	}
	code, kept, err := s.widgets.code(id)
	switch {
	case err != nil:
		return failure(http.StatusInternalServerError, "the widget could not be read")
	case !kept:
		return failure(http.StatusNotFound, noWidget)
	}
	return ok(map[string]string{"id": id, "code": code})
}

// widgetBody is what the save reads: the build, the card's title and the widget it takes the place of, if any.
type widgetBody struct {
	Build    string `json:"build"`
	Title    string `json:"title"`
	Replaces string `json:"replaces,omitempty"`
}

// widgetSave makes a ready build a panel, or puts its code in a saved widget. The build is forgotten only once the panel is saved, so a save that fails can
// be pressed again.
func (s *Stack) widgetSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b widgetBody
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.Build == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build and a title")
	}
	if t.host.Script == nil {
		return failure(http.StatusServiceUnavailable, "widgets cannot be built on this computer")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	build, refusal := readyWidget(ctx, t, b.Build)
	if refusal != nil {
		return *refusal
	}
	list, at, refusal := placeWidget(s.w.settings(ctx).Panels, b)
	if refusal != nil {
		return *refusal
	}
	id, err := s.widgets.put(build.Code)
	if err != nil {
		return failure(http.StatusInternalServerError, "failed to save the widget")
	}
	list[at].Widget = id
	if err := s.savePanels(ctx, t, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the widget")
	}
	_, _ = t.host.Script.TakeBuild(ctx, b.Build) // only to forget it: what it held is saved
	resp := ok(list[at])
	if b.Replaces == "" {
		resp.Status = http.StatusCreated
	}
	return resp
}

// readyWidget is the build a save names, when it is a widget and is done.
func readyWidget(ctx context.Context, t *toolsState, id string) (stacksdk.ScriptBuild, *stacksdk.Response) {
	refuse := func(status int, msg string) (stacksdk.ScriptBuild, *stacksdk.Response) {
		r := failure(status, msg)
		return stacksdk.ScriptBuild{}, &r
	}
	build, err := t.host.Script.Build(ctx, id)
	switch {
	case stacksdk.CodeOf(err) == stacksdk.CodeNotFound:
		return refuse(http.StatusNotFound, noBuild)
	case err != nil:
		return refuse(http.StatusInternalServerError, "the build could not be read")
	case build.Kind != stacksdk.BuildWidget:
		return refuse(http.StatusBadRequest, notWidget)
	case build.State != "ready" || build.Code == "" || len(build.Code) > stacksdk.MaxWidgetCodeBytes:
		return refuse(http.StatusConflict, "the widget is not ready")
	}
	return build, nil
}

// placeWidget is the panels with room for the widget: a new panel at the end, or the saved widget it replaces, which keeps its id and so its place on a board.
func placeWidget(saved []panels.Panel, b widgetBody) (list []panels.Panel, at int, refusal *stacksdk.Response) {
	refuse := func(status int, msg string) ([]panels.Panel, int, *stacksdk.Response) {
		r := failure(status, msg)
		return nil, 0, &r
	}
	title := strings.TrimSpace(cutRunes(stacksdk.CleanText(b.Title, stacksdk.MaxScriptRequestRunes), panels.MaxTitleLen))
	list = slices.Clone(saved)
	if b.Replaces != "" {
		at = slices.IndexFunc(list, func(p panels.Panel) bool { return p.ID == b.Replaces && p.Widget != "" })
		if at < 0 {
			return refuse(http.StatusNotFound, "the widget to replace is gone")
		}
		if title != "" {
			list[at].Title = title
		}
		return list, at, nil
	}
	switch {
	case title == "":
		return refuse(http.StatusBadRequest, "the widget needs a title")
	case len(list) >= panels.MaxPanels:
		return refuse(http.StatusBadRequest, fmt.Sprintf("at most %d panels can be saved", panels.MaxPanels))
	}
	p := panels.Panel{Title: title, Manual: true}.Normalize()
	p.ID = freeID(p.ID, saved)
	return append(list, p), len(list), nil
}
