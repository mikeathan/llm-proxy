package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// The panels module and its routes (plan sources-and-panels). Saving a panel is a step-up route (owner decision P7): a saved panel calls its
// tools on every refresh without asking, so saving it is the owner's approval of those exact calls. Reading its data is an ordinary signed-in
// read. The preview is step-up as well, because it calls the tools of a panel that is not saved.
const (
	PanelsModuleID    = "panels"
	RoutePanels       = "/admin/api/panels"
	RoutePanelData    = "/admin/api/panels/data"
	RoutePanelPreview = "/admin/api/panels/preview"
	// ProposePanelTool is the tool the model drafts a panel with; the chat shows the draft on a card with Preview and Add.
	ProposePanelTool = "propose_panel"
	// PanelCardKind is the kind of the chat card a proposed panel becomes.
	PanelCardKind = "panel_draft"
	// resolveTimeout bounds one refresh of a panel.
	resolveTimeout = 45 * time.Second
)

var errPanelsOff = stacksdk.Errorf(stacksdk.CodeUnavailable, "panels are switched off: switch them on under Stacks")

// panelViews keeps each panel's last data so every screen that shows it shares one refresh a period (owner decision P6).
type panelViews struct {
	mu sync.Mutex
	m  map[string]*panelEntry
}

type panelEntry struct {
	mu   sync.Mutex
	key  string
	view panels.View
}

func newPanelViews() *panelViews { return &panelViews{m: map[string]*panelEntry{}} }

func (v *panelViews) entry(id string) *panelEntry {
	v.mu.Lock()
	defer v.mu.Unlock()
	e, ok := v.m[id]
	if !ok {
		e = &panelEntry{}
		v.m[id] = e
	}
	return e
}

// forget drops the kept data of panels no longer listed.
func (v *panelViews) forget(keep []panels.Panel) {
	v.mu.Lock()
	defer v.mu.Unlock()
	for id := range v.m {
		if !slices.ContainsFunc(keep, func(p panels.Panel) bool { return p.ID == id }) {
			delete(v.m, id)
		}
	}
}

// panelView answers a panel's data: the kept one while it is younger than the panel's period and the panel is unchanged, else a new
// refresh. Two screens at once wait for the same refresh.
func (s *Stack) panelView(ctx context.Context, t *toolsState, p panels.Panel) panels.View {
	e := t.views.entry(p.ID)
	e.mu.Lock()
	defer e.mu.Unlock()
	key, _ := json.Marshal(p)
	now := s.now()
	if e.key == string(key) && now.Sub(e.view.FetchedAt) < time.Duration(p.Every)*time.Second {
		return e.view
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	e.view, e.key = panels.Resolve(ctx, p, stackCaller{s}, now), string(key)
	return e.view
}

// toolChoice is one tool a piece can read, for the panel form.
type toolChoice struct {
	Name        string          `json:"name"`
	Title       string          `json:"title,omitempty"`
	Source      string          `json:"source,omitempty"`
	Description string          `json:"description,omitempty"`
	Schema      json.RawMessage `json:"schema,omitempty"`
}

type panelRoute func(context.Context, *toolsState, stacksdk.Request) stacksdk.Response

// handlePanels answers the panel routes; found is false for any other request.
func (s *Stack) handlePanels(ctx context.Context, req stacksdk.Request) (stacksdk.Response, bool) {
	var fn panelRoute
	switch req.Method + " " + req.Path {
	case http.MethodGet + " " + RoutePanels:
		fn = s.panelsList
	case http.MethodGet + " " + RoutePanelData:
		fn = s.panelsData
	case http.MethodPost + " " + RoutePanels:
		fn = s.panelsAdd
	case http.MethodPut + " " + RoutePanels:
		fn = s.panelsChange
	case http.MethodDelete + " " + RoutePanels:
		fn = s.panelsRemove
	case http.MethodPost + " " + RoutePanelPreview:
		fn = s.panelsPreview
	default:
		return stacksdk.Response{}, false
	}
	t := s.toolsNow()
	if t == nil {
		return failure(http.StatusServiceUnavailable, "the agents stack is not running"), true
	}
	return fn(ctx, t, req), true
}

func (s *Stack) panelsList(ctx context.Context, t *toolsState, _ stacksdk.Request) stacksdk.Response {
	set := s.w.settings(ctx)
	choices := []toolChoice{}
	data := dataTools(t, set)
	names := readable(data)
	for _, tl := range data {
		if names[tl.Name] {
			choices = append(choices, toolChoice{Name: tl.Name, Title: tl.Title, Source: tl.Source, Description: tl.Description, Schema: tl.Schema})
		}
	}
	list := set.Panels
	if list == nil {
		list = []panels.Panel{}
	}
	return ok(map[string]any{"enabled": !set.PanelsOff, "panels": list, "tools": choices})
}

func (s *Stack) panelsData(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the panel is required")
	}
	set := s.w.settings(ctx)
	if set.PanelsOff {
		return failure(http.StatusServiceUnavailable, errPanelsOff.Message)
	}
	at := slices.IndexFunc(set.Panels, func(p panels.Panel) bool { return p.ID == id })
	if at < 0 {
		return failure(http.StatusNotFound, "no panel with that id")
	}
	return ok(s.panelView(ctx, t, set.Panels[at]))
}

// decodePanel reads a panel from a body and checks it against the tools offered now.
func (s *Stack) decodePanel(ctx context.Context, t *toolsState, req stacksdk.Request) (panels.Panel, string) {
	var p panels.Panel
	if len(req.Body) > maxBody {
		return p, "the request is too large"
	}
	if err := json.Unmarshal(req.Body, &p); err != nil {
		return p, "the request must be a JSON panel"
	}
	p = p.Normalize()
	names := readable(dataTools(t, s.w.settings(ctx)))
	if err := p.Validate(func(n string) bool { return names[n] }); err != nil {
		return p, strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")
	}
	return p, ""
}

func (s *Stack) panelsAdd(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	p, msg := s.decodePanel(ctx, t, req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Panels
	switch {
	case slices.ContainsFunc(list, func(o panels.Panel) bool { return o.ID == p.ID }):
		return failure(http.StatusConflict, "a panel with that id is already saved")
	case len(list) >= panels.MaxPanels:
		return failure(http.StatusBadRequest, fmt.Sprintf("at most %d panels can be saved", panels.MaxPanels))
	}
	if err := s.savePanels(ctx, t, append(slices.Clone(list), p)); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the panel")
	}
	resp := ok(p)
	resp.Status = http.StatusCreated
	return resp
}

func (s *Stack) panelsChange(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	p, msg := s.decodePanel(ctx, t, req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Panels
	at := slices.IndexFunc(list, func(o panels.Panel) bool { return o.ID == p.ID })
	if at < 0 {
		return failure(http.StatusNotFound, "no panel with that id")
	}
	list = slices.Clone(list)
	list[at] = p
	if err := s.savePanels(ctx, t, list); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the panel")
	}
	return ok(p)
}

func (s *Stack) panelsRemove(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	query, err := url.ParseQuery(req.Query)
	id := query.Get("id")
	if err != nil || id == "" {
		return failure(http.StatusBadRequest, "the id of the panel to remove is required")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	list := s.w.settings(ctx).Panels
	at := slices.IndexFunc(list, func(o panels.Panel) bool { return o.ID == id })
	if at < 0 {
		return failure(http.StatusNotFound, "no panel with that id")
	}
	if err := s.savePanels(ctx, t, slices.Delete(slices.Clone(list), at, at+1)); err != nil {
		return failure(http.StatusInternalServerError, "failed to remove the panel")
	}
	return stacksdk.Response{Status: http.StatusNoContent}
}

// panelsPreview draws a panel that is not saved, once, from fresh answers.
func (s *Stack) panelsPreview(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	p, msg := s.decodePanel(ctx, t, req)
	if msg != "" {
		return failure(http.StatusBadRequest, msg)
	}
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	return ok(panels.Resolve(ctx, p, stackCaller{s}, s.now()))
}

func (s *Stack) savePanels(ctx context.Context, t *toolsState, list []panels.Panel) error {
	doc, err := json.Marshal(map[string][]panels.Panel{"panels": list})
	if err != nil {
		return err
	}
	if err := s.w.config.Save(ctx, doc); err != nil {
		return err
	}
	t.views.forget(list)
	return nil
}

// proposePanelDescription tells the model what a panel is and how to write one. The paths it may use are the closed grammar of pick.
const proposePanelDescription = "Draft a dashboard panel from the tools of the owner's MCP servers and HTTP sources (never another tool). " +
	"First call each tool you want to show, so you know the shape of its answer. Each piece names one tool, the arguments it is always called with, " +
	"and paths into its JSON answer: keys joined by dots, [n] for a list position, [*] for every item (for example data[0].values[0].value). " +
	"Kinds: number, status (good: the values that mean OK), text, list (path to the list; label and value in each item), " +
	"table (path to the list; columns, each a label and a path in the item), chart (path to the list; x and value in each item). " +
	"The draft is checked and shown to the owner on a card with Preview and Add; nothing is saved by this tool."

// proposePanelSchema is the tool's argument schema.
const proposePanelSchema = `{"type":"object","required":["title","pieces"],"properties":{"title":{"type":"string","description":"the panel's title, at most 60 characters"},"every":{"type":"integer","description":"seconds between refreshes, 30 to 86400; default 60"},"pieces":{"type":"array","minItems":1,"maxItems":8,"items":{"type":"object","required":["kind","title","tool"],"properties":{"kind":{"type":"string","enum":["number","status","text","list","table","chart"]},"title":{"type":"string"},"tool":{"type":"string","description":"the name of an MCP tool or an HTTP source tool"},"args":{"type":"object","description":"the arguments the tool is always called with"},"path":{"type":"string","description":"where the value (or, for list, table and chart, the list) is in the answer"},"unit":{"type":"string"},"good":{"type":"array","items":{"type":"string"},"description":"status: the values that mean OK"},"label":{"type":"string","description":"list: the path of each item's label"},"value":{"type":"string","description":"list and chart: the path of each item's value"},"x":{"type":"string","description":"chart: the path of each point's time or label"},"columns":{"type":"array","items":{"type":"object","required":["label","path"],"properties":{"label":{"type":"string"},"path":{"type":"string"},"unit":{"type":"string"}}}}}}}}}`

func proposePanelTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposePanelTool, Title: "Propose a panel", Source: "panels",
		Description: proposePanelDescription, Schema: json.RawMessage(proposePanelSchema),
	}
}

// proposePanel checks a draft and hands it to the chat as a card. A draft that fails a check is the tool's own failure, worded so the model
// can correct it. An id a saved panel already has gets a number, so Add never replaces a panel by surprise.
func (s *Stack) proposePanel(_ context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var p panels.Panel
	if err := json.Unmarshal(args, &p); err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the arguments must be a panel: a title and a list of pieces"}
	}
	p.ID = ""
	p = p.Normalize()
	p.ID = freeID(p.ID, set.Panels)
	names := readable(dataTools(t, set))
	if err := p.Validate(func(n string) bool { return names[n] }); err != nil {
		return stacksdk.ToolResult{IsError: true, Text: strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": ")}
	}
	data, err := json.Marshal(p)
	if err != nil {
		return stacksdk.ToolResult{IsError: true, Text: "the draft could not be written"}
	}
	text := fmt.Sprintf("The panel %q with %d pieces is checked: every piece names a tool that is offered and paths that parse. It is not saved.", p.Title, len(p.Pieces))
	return stacksdk.ToolResult{Text: text, Card: stacksdk.ToolCard{Kind: PanelCardKind, Data: data}}
}

// freeID is id, or id with the first number that no saved panel uses, kept within the id's bound.
func freeID(id string, saved []panels.Panel) string {
	taken := func(c string) bool { return slices.ContainsFunc(saved, func(p panels.Panel) bool { return p.ID == c }) }
	if !taken(id) {
		return id
	}
	for n := 2; ; n++ {
		suffix := fmt.Sprintf("-%d", n)
		base := id
		if len(base)+len(suffix) > panels.MaxIDLen {
			base = strings.Trim(base[:panels.MaxIDLen-len(suffix)], "-")
		}
		if c := base + suffix; !taken(c) {
			return c
		}
	}
}
