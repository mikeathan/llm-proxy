package agents

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"maps"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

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
	// RouteWidgetReadings saves a ready build together with the readings its widget is given (ADR-0160). It is a step-up route, as a panel's save is: each
	// reading is a call made from then on without asking, and the code that gets the answers is approved in the same press.
	RouteWidgetReadings = "/admin/api/widgets/readings"
	// RouteWidgetAllow confirms, with the passphrase, that a widget may have its readings in a browser that cannot keep its frame closed (ADR-0160). It
	// changes nothing here: the browser that asked keeps the answer, for this code and these readings only.
	RouteWidgetAllow = "/admin/api/widgets/allow"
	// ProposeWidgetTool starts the build of a widget.
	ProposeWidgetTool = stacksdk.ProposeWidgetTool
	// WidgetCardKind is the kind of the chat card a started widget build becomes.
	WidgetCardKind = "widget_draft"

	noWidget  = "this widget's code is no longer kept: remove the panel and ask for the widget again"
	notWidget = "that build is not a widget"
	// readingsNeedPassphrase refuses the ordinary save anything to do with readings: new ones, or new code for a widget that has some.
	readingsNeedPassphrase = "a widget with readings is saved with the passphrase"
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
//
// widgetReads and widgetReadsNothing end it: which one depends on whether anything of the owner's can be read.
const proposeWidgetDescription = "Build an interactive widget for the owner's dashboard: a calculator, converter, timer, game, drawing, diagram or 3D scene. " +
	"Give the request in plain words; never write code: the core builds it in a few minutes and the owner tries it and adds it from a card. " +
	"A widget has no internet. "

const (
	widgetReadsNothing = "It has no live or saved data."
	widgetReads        = "To draw the owner's live values (a gauge, a dial, a diagram), list them in readings; it gets those and no others. For plain numbers, lists and charts use propose_panel."
	// widgetReadsMachine names the one read the chat has no tool of its own for, so the model cannot learn its paths by calling it (ADR-0118).
	widgetReadsMachine = ` This computer: tool "machine", number paths cpu_percent, memory_percent, disks.system.used_percent, disks.home.used_percent (only if home is its own disk); no call first.`
)

const widgetReadingsSchema = `"readings":{"type":"array","maxItems":8,"items":{"type":"object","required":["kind","title","tool"]},"description":"values it is given: pieces as in propose_panel (kind, title, tool, args, path, ...), each with its own title. ` +
	`First call each tool to see its answer. With replaces: leave out to keep the saved ones, [] for none"},"every":{"type":"integer","description":"seconds between readings, 30 to 86400; default 60"},`

const proposeWidgetSchema = `{"type":"object","required":["title","request"],"properties":{` +
	`"title":{"type":"string","description":"the card's title, 1 to 5 words"},` +
	`"request":{"type":"string","description":"what it does and how it looks, with every detail the owner gave, at most 600 characters"},` +
	`"replaces":{"type":"string","description":"the id of a saved widget to change; then request says only what changes"}}}`

// proposeWidgetTool is the tool; readable is the names a widget could be given the answers of: with none, it takes no readings.
func proposeWidgetTool(saved []panels.Panel, readable map[string]bool) stacksdk.DynamicTool {
	desc, schema := proposeWidgetDescription+widgetReadsNothing, proposeWidgetSchema
	if len(readable) > 0 {
		desc = proposeWidgetDescription + widgetReads
		if readable[coreMachineTool] {
			desc += widgetReadsMachine
		}
		schema = strings.Replace(schema, `"replaces":`, widgetReadingsSchema+`"replaces":`, 1)
	}
	if mine := slices.DeleteFunc(slices.Clone(saved), func(p panels.Panel) bool { return p.Widget == "" }); len(mine) > 0 {
		desc += savedList(mine, stacksdk.MaxDynamicToolDescription-len(desc))
	}
	return stacksdk.DynamicTool{
		Name: ProposeWidgetTool, Title: "Build a widget", Source: "panels",
		Description: stacksdk.CleanText(desc, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(schema),
	}
}

// widgetCard is what a started build's card carries.
type widgetCard struct {
	Build         string `json:"build"`
	Title         string `json:"title"`
	Request       string `json:"request"`
	Replaces      string `json:"replaces,omitempty"`
	ReplacesTitle string `json:"replaces_title,omitempty"`
	// ReplacesReads says that the widget it takes the place of has readings, so its save needs the passphrase even when the new one has none.
	ReplacesReads bool `json:"replaces_reads,omitempty"`
	// Readings are the exact calls the widget would be given the answers of; the card lists them and the save sends them back.
	Readings []panels.Piece `json:"readings,omitempty"`
	Every    int            `json:"every,omitempty"`
}

// widgetDraft is what propose_widget reads.
type widgetDraft struct {
	Title    string `json:"title"`
	Request  string `json:"request"`
	Replaces string `json:"replaces"`
	// Readings is nil when the model left them out: a change then keeps the saved ones.
	Readings *[]panels.Piece `json:"readings"`
	Every    int             `json:"every"`
}

const requestTooLong = "nothing was built: the request is %d characters and may be at most %d. Say it shorter: what it does and how it looks, not how to program it"

// widgetUnderWay answers a model that asks again for the widget it has just started. It is no failure: there is nothing it could do about one.
const widgetUnderWay = "This widget is already being built, from your earlier call, and the owner has its card. Nothing more is needed from you: do not call this again. " +
	"It is not ready yet. Tell the owner only that it is being built, never that it has been built, and end your answer."

// beingBuilt says whether the widget a card asks for is the one being built now. Only the request and what it replaces are compared: a model that was refused
// changes the numbers beside them and asks again.
func (s *Stack) beingBuilt(ctx context.Context, t *toolsState, card widgetCard) bool {
	s.captureDrafts(ctx, t)
	list, err := s.drafts.change(func(l []keptDraft) ([]keptDraft, bool) { return l, false })
	s.drafts.warn(err)
	return slices.ContainsFunc(list, func(k keptDraft) bool {
		return k.state() == stateBuilding && k.Asked == "" && k.Request == card.Request && k.Replaces == card.Replaces
	})
}

// proposeWidget starts a build for the model's request and hands the chat a card to follow it. Nothing is saved.
func (s *Stack) proposeWidget(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var d widgetDraft
	if err := stacksdk.DecodeArgs(args, &d); err != nil {
		return refuse(argsRefused, err, "A widget is a title and the request in plain words")
	}
	if strings.TrimSpace(d.Request) == "" {
		return refuse("request is empty: say in plain words what the widget does and how it looks")
	}
	if t.host.Script == nil {
		return refuse("widgets cannot be built on this computer")
	}
	// A small model writes "&amp;" for "&": the owner reads both on the card.
	d.Title, d.Request = html.UnescapeString(d.Title), strings.TrimSpace(html.UnescapeString(d.Request))
	if n := utf8.RuneCountInString(d.Request); n > stacksdk.MaxScriptRequestRunes {
		return refuse(requestTooLong, n, stacksdk.MaxScriptRequestRunes)
	}
	card := widgetCard{Title: cutRunes(stacksdk.CleanText(d.Title, stacksdk.MaxScriptRequestRunes), panels.MaxTitleLen), Request: stacksdk.CleanText(d.Request, stacksdk.MaxScriptRequestRunes)}
	req := stacksdk.ScriptBuildRequest{Kind: stacksdk.BuildWidget, Request: d.Request}
	if why := s.aimWidget(set, strings.TrimSpace(d.Replaces), &card, &req); why != "" {
		return refuse("%s", why)
	}
	if refusal := s.aimReadings(ctx, t, set, d, &card, &req); refusal != nil {
		return *refusal
	}
	id, err := t.host.Script.StartBuild(ctx, req)
	if err != nil {
		if stacksdk.CodeOf(err) == stacksdk.CodeUnavailable && s.beingBuilt(ctx, t, card) {
			return stacksdk.ToolResult{Text: widgetUnderWay}
		}
		var e *stacksdk.Error
		if errors.As(err, &e) {
			return refuse("%s", e.Message)
		}
		return refuse("the build could not be started")
	}
	card.Build = id
	s.noteDraft(keptDraft{widgetCard: card})
	data, err := json.Marshal(card)
	if err != nil {
		return refuse("the draft could not be written")
	}
	return stacksdk.ToolResult{
		Text: "The widget is being built. It takes a few minutes and may fail. The owner follows it on the card, tries it there, changes it there if they want, and adds it; nothing is saved yet and you cannot see its code. " +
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
		ids := make([]string, 0, len(set.Panels))
		for _, p := range set.Panels {
			if p.Widget != "" {
				ids = append(ids, p.ID)
			}
		}
		if len(ids) == 0 {
			ids = append(ids, "none")
		}
		return fmt.Sprintf("no saved widget has the id %q (the saved widgets: %s); leave replaces out to build a new one", stacksdk.CleanText(replaces, 40), strings.Join(ids, ", "))
	}
	code, kept, err := s.widgets.code(set.Panels[at].Widget)
	if err != nil || !kept {
		return noWidget
	}
	old := set.Panels[at]
	req.Previous, card.Replaces, card.ReplacesTitle, card.ReplacesReads = code, replaces, old.Title, len(old.Pieces) > 0
	card.Readings, card.Every = old.Pieces, old.Every
	if card.Title == "" {
		card.Title = card.ReplacesTitle
	}
	return ""
}

// machineWords are the ways a request names this computer's own numbers. "Memory" and "disk" need a word of use beside them: a memory game reads nothing.
var machineWords = regexp.MustCompile(`(?i)\b(?:cpu|processor)\b|\b(?:memory|ram|disks?)\W+(?:\w+\W+){0,3}?(?:use|used|usage|load|percent|free|full|space)\b`)

// asksForMachine says whether a request is about this computer's own numbers.
func asksForMachine(request string) bool { return machineWords.MatchString(request) }

// machineReadingsMissing goes back to a model that asked for this computer's numbers and passed none: the widget would have been built with nothing to show
// (conv_20261222175755). It holds a draft that works, and the way to say that none are wanted.
const machineReadingsMissing = `nothing was built: the request is about this computer's numbers, and without readings the widget gets none. Call it again with the ones it needs, for example ` +
	`"readings":[{"kind":"number","title":"CPU","tool":"machine","path":"cpu_percent","unit":"%"},{"kind":"number","title":"Memory","tool":"machine","path":"memory_percent","unit":"%"}], ` +
	`or with "readings":[] when it is to show no live value`

// aimReadings settles which readings the widget is given and tells the builder their names and shapes, never a value. New ones are held to what a drafted
// panel's pieces are, in the same order: a source kept for panels only is refused before anything is read, and each is read once to see that it shows
// something. The saved ones of a widget being changed were approved already and only have to be readable still.
func (s *Stack) aimReadings(ctx context.Context, t *toolsState, set settings, d widgetDraft, card *widgetCard, req *stacksdk.ScriptBuildRequest) *stacksdk.ToolResult {
	if d.Readings != nil {
		card.Readings = *d.Readings
	}
	if d.Every != 0 {
		card.Every = d.Every
	}
	if len(card.Readings) == 0 {
		card.Readings, card.Every = nil, 0
		if d.Readings == nil && asksForMachine(d.Request) && readable(panelData(t, set), set.MCPServers)[coreMachineTool] {
			return &stacksdk.ToolResult{IsError: true, Corrective: true, Text: machineReadingsMissing}
		}
		return nil
	}
	if refusal := s.checkReadings(ctx, t, set, d.Readings != nil, card); refusal != nil {
		return refusal
	}
	req.Readings = shapesOf(card.Readings)
	return nil
}

// readingsOptional ends every refusal of readings a model named: one gave a terminal command for a widget that needed no value at all.
const readingsOptional = `. A widget that needs no live value of the owner's is built with "readings":[]`

// checkReadings holds the card's readings to a panel's rules and puts them in their stored form; fresh says the model named them now.
func (s *Stack) checkReadings(ctx context.Context, t *toolsState, set settings, fresh bool, card *widgetCard) *stacksdk.ToolResult {
	p := panels.Panel{Title: card.Title, Every: card.Every, Pieces: card.Readings, Widget: widgetID("")}.Normalize()
	fail := func(msg string, corrective bool) *stacksdk.ToolResult {
		if fresh {
			msg = strings.TrimSuffix(msg, ".") + readingsOptional
		}
		return &stacksdk.ToolResult{IsError: true, Corrective: corrective, Text: msg}
	}
	if fresh {
		if msg := settlePieces(p, t, set); msg != "" {
			return fail(msg, false)
		}
		if msg := s.fillPieces(ctx, p.Pieces); msg != "" {
			return fail(msg, true)
		}
	}
	if msg := panelProblem(p, panelData(t, set), set.MCPServers); msg != "" {
		return fail(msg, false)
	}
	if fresh {
		if msg, corrective, _ := s.dryRun(ctx, p); msg != "" {
			return fail(msg, corrective)
		}
	}
	card.Readings, card.Every = p.Pieces, p.Every
	return nil
}

// shapesOf is what the builder is told of the readings: names and shapes, never a value.
func shapesOf(pieces []panels.Piece) []stacksdk.WidgetReading {
	var out []stacksdk.WidgetReading
	for _, pc := range pieces {
		r := stacksdk.WidgetReading{Name: pc.Title, Kind: string(pc.Kind), Unit: pc.Unit}
		for _, c := range pc.Columns {
			r.Columns = append(r.Columns, c.Label)
		}
		out = append(out, r)
	}
	return out
}

// handleWidgets answers the widget routes; found is false for any other request.
func (s *Stack) handleWidgets(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn panelRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RouteWidgets:
		fn = s.widgetCode
	case http.MethodPost + " " + RouteWidgets:
		fn = s.widgetSave
	case http.MethodPost + " " + RouteWidgetReadings:
		fn = s.widgetReadingsSave
	case http.MethodPost + " " + RouteWidgetAllow:
		fn = s.widgetAllow
	case http.MethodPost + " " + RouteWidgetChange:
		fn = s.widgetChange
	case http.MethodPost + " " + RouteWidgetRetry:
		fn = s.widgetRetry
	case http.MethodGet + " " + RouteWidgetDrafts:
		fn = s.draftsList
	case http.MethodDelete + " " + RouteWidgetDrafts:
		fn = s.draftDiscard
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
	// Readings are the calls whose answers the widget is given, and Every how often they are read (RouteWidgetReadings only).
	Readings []panels.Piece `json:"readings,omitempty"`
	Every    int            `json:"every,omitempty"`
}

func readWidgetBody(req stacksdk.Request) (widgetBody, bool) {
	var b widgetBody
	return b, len(req.Body) <= maxBody && json.Unmarshal(req.Body, &b) == nil && b.Build != ""
}

const badWidgetBody = "the request must be a JSON object with the build and a title"

// widgetSave is the ordinary save: a widget with no readings, over nothing or over one that has none. New code for a widget that has readings would be given
// what was approved for the old, so that is refused here.
func (s *Stack) widgetSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, good := readWidgetBody(req)
	if !good {
		return failure(http.StatusBadRequest, badWidgetBody)
	}
	if len(b.Readings) > 0 {
		return failure(http.StatusForbidden, readingsNeedPassphrase)
	}
	return s.storeWidget(ctx, t, b, false)
}

// widgetReadingsSave is the save with the passphrase: the readings are checked as a panel's pieces are.
func (s *Stack) widgetReadingsSave(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	b, good := readWidgetBody(req)
	if !good {
		return failure(http.StatusBadRequest, badWidgetBody)
	}
	if len(b.Readings) > 0 {
		p := panels.Panel{Title: "widget", Every: b.Every, Pieces: b.Readings, Widget: widgetID("")}.Normalize()
		set := s.w.settings(ctx)
		if msg := panelProblem(p, panelData(t, set), set.MCPServers); msg != "" {
			return failure(http.StatusBadRequest, msg)
		}
		b.Readings, b.Every = p.Pieces, p.Every
	}
	return s.storeWidget(ctx, t, b, true)
}

// widgetAllow answers whether the widget the owner is looking at is still the saved one and has readings. That the passphrase was given is the route's own
// check; naming the code keeps a yes from reaching code that took its place meanwhile.
func (s *Stack) widgetAllow(ctx context.Context, _ *toolsState, req stacksdk.Request) stacksdk.Response {
	var b struct {
		ID     string `json:"id"`
		Widget string `json:"widget"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &b) != nil || b.ID == "" || b.Widget == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the panel's id and its widget")
	}
	list := s.w.settings(ctx).Panels
	at := slices.IndexFunc(list, func(p panels.Panel) bool { return p.ID == b.ID })
	switch {
	case at < 0:
		return failure(http.StatusNotFound, "that widget is gone")
	case list[at].Widget != b.Widget || len(list[at].Pieces) == 0:
		return failure(http.StatusConflict, "this widget has changed: refresh the page and look at it again")
	}
	return ok(map[string]string{"id": b.ID, "widget": b.Widget})
}

// storeWidget makes a ready build a panel, or puts its code in a saved widget. The build is forgotten only once the panel is saved, so a save that fails can
// be pressed again.
func (s *Stack) storeWidget(ctx context.Context, t *toolsState, b widgetBody, approved bool) stacksdk.Response {
	if t.host.Script == nil {
		return failure(http.StatusServiceUnavailable, "widgets cannot be built on this computer")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	build, refusal := s.readyWidget(ctx, t, b.Build)
	if refusal != nil {
		return *refusal
	}
	list, at, refusal := placeWidget(s.w.settings(ctx).Panels, b)
	if refusal != nil {
		return *refusal
	}
	if !approved && len(list[at].Pieces) > 0 {
		return failure(http.StatusForbidden, readingsNeedPassphrase)
	}
	id, err := s.widgets.put(build.Code)
	if err != nil {
		return failure(http.StatusInternalServerError, "failed to save the widget")
	}
	list[at] = withReadings(list[at], b, id)
	if err := s.savePanels(ctx, t, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the widget")
	}
	_, _ = t.host.Script.TakeBuild(ctx, b.Build) // only to forget it: what it held is saved
	_, err = s.dropDraft(ctx, t, b.Build)
	s.drafts.warn(err)
	resp := ok(list[at])
	if b.Replaces == "" {
		resp.Status = http.StatusCreated
	}
	return resp
}

// withReadings is the panel with its code and exactly the readings of this save. One that is given its first readings starts to refresh by itself; one that
// had some keeps the way the owner set it to refresh.
func withReadings(p panels.Panel, b widgetBody, id string) panels.Panel {
	if len(p.Pieces) == 0 {
		p.Manual = false
	}
	p.Widget, p.Pieces = id, b.Readings
	if b.Every != 0 && len(b.Readings) > 0 { // checked with the readings; without any there is nothing to repeat
		p.Every = b.Every
	}
	return p.Normalize()
}

// readyWidget is the build a save names, when it is a widget and is done.
func (s *Stack) readyWidget(ctx context.Context, t *toolsState, id string) (stacksdk.ScriptBuild, *stacksdk.Response) {
	refuse := func(status int, msg string) (stacksdk.ScriptBuild, *stacksdk.Response) {
		r := failure(status, msg)
		return stacksdk.ScriptBuild{}, &r
	}
	build, err := s.build(ctx, t, id)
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
