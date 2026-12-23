package agents

import (
	"cmp"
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

// CheckSetupTool is the one read-only tool that shows the model what the owner has set up and how each part is doing (ADR-0105): HTTP sources,
// dashboard panels and MCP servers. A model that can see that a read needs picked values, or that a card shows an old reading, can offer the
// exact fix; without it the model has no idea what exists or what is wrong. It never calls a tool or a server: it reads what the stack already
// holds (kept panel views, the readers' last outcomes, the connections' states).
const CheckSetupTool = "check_setup"

// The kinds check_setup takes.
const (
	kindSource = "source"
	kindPanel  = "panel"
	kindServer = "server"
)

// Statuses besides the ones sources.State* and panels.Health* name.
const (
	statusReady  = "ready"
	statusOff    = "off"
	statusFailed = "failing"
	statusNotYet = sources.StateUnknown
)

const checkSetupDescription = "Check the owner's saved setup: their HTTP sources, dashboard panels and MCP servers. With no arguments it lists each with a status " +
	"(ok, ready, degraded, failing, needs_picks, too_big, values_missing, moved, error, off, not_read_yet). With kind (source, panel or server) and name it shows one item: " +
	"what it reads, why it is not ok, and the tool that drafts the fix. Read-only; it makes no call. Call it when the owner says something does not work, " +
	"shows an error, an old value or a cut-off answer, or asks what they have set up. A source that is moved answered before and now gets a 404: the service probably renamed its paths, so draft the read again from its API description. Then say in one line what is wrong and draft the exact fix " +
	"(propose_source or propose_panel). " + stacksdk.DraftFixRule

const checkSetupSchema = `{"type":"object","properties":{"kind":{"type":"string","enum":["source","panel","server"],"description":"which kind of item to show; omit to list everything"},"name":{"type":"string","description":"the name of a source or server, or the id of a panel"},"fresh":{"type":"boolean","description":"panel only: read it now instead of showing the kept reading"}}}`

// setupItem is one saved thing and how it stands: only names the owner chose and fixed words, so it is safe in a tool answer.
type setupItem struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Status string `json:"status"`
	// PanelsOnly marks a source the owner keeps for dashboard panels only (ADR-0146): a chat cannot read it, draft a panel of it or fix it.
	PanelsOnly bool `json:"panels_only,omitempty"`
	// IdleDays is set when the item has gone unused for a month or more and the owner has not chosen to keep it.
	IdleDays int `json:"idle_days,omitempty"`
}

func (it setupItem) healthy() bool {
	switch it.Status {
	case sources.StateOK, statusReady, statusNotYet, statusOff: // sources.StateOK and panels.HealthOK are both "ok"
		return true
	}
	return false
}

// setupItems lists every saved source, panel and MCP server with its status, from what the stack holds. It calls nothing.
func (s *Stack) setupItems(t *toolsState, set settings) []setupItem {
	var out []setupItem
	if !set.SourcesOff {
		for _, src := range set.Sources {
			out = append(out, setupItem{Kind: kindSource, Name: src.Name, Status: sourceStatus(t, src, set.SourcesOff), PanelsOnly: src.PanelsOnly,
				IdleDays: s.use.idleDays(kindSource, src.Name, s.now())})
		}
	}
	if !set.PanelsOff {
		for _, p := range set.Panels {
			out = append(out, setupItem{Kind: kindPanel, Name: p.ID, Status: panelStatus(t, p), IdleDays: s.use.idleDays(kindPanel, p.ID, s.now())})
		}
	}
	if !set.MCPOff {
		for _, v := range t.pool.Views() {
			out = append(out, setupItem{Kind: kindServer, Name: v.Name, Status: serverStatus(v), IdleDays: s.use.idleDays(kindServer, v.Name, s.now())})
		}
	}
	return out
}

func sourceStatus(t *toolsState, src sources.Source, off bool) string {
	sv := sourceService(src, off)
	switch sv.Status {
	case stacksdk.ServiceOff:
		return statusOff
	case stacksdk.ServiceFailing:
		return statusFailed
	}
	if worst := sources.Worst(t.reader.States(src)); worst != sources.StateOK {
		return worst
	}
	for _, st := range t.reader.States(src) {
		if st.State == sources.StateOK {
			return sources.StateOK
		}
	}
	return statusNotYet
}

func panelStatus(t *toolsState, p panels.Panel) string {
	if p.Widget != "" && len(p.Pieces) == 0 {
		return statusReady // it reads nothing, so there is no reading to judge
	}
	view, ok := t.views.peek(p)
	if !ok {
		return statusNotYet
	}
	return view.Health()
}

func serverStatus(v mcpclient.View) string {
	switch serverService(v, false).Status {
	case stacksdk.ServiceReady:
		return statusReady
	case stacksdk.ServiceOff:
		return statusOff
	}
	return statusFailed
}

// setupBrief names the saved items for the tool's description: what exists, not how it stands. The core lists tools on every step of a run, so
// a status here would change the tool block mid-chat (a source call that sets needs_picks, a panel refresh) and break the model's prompt
// cache; the names change only when the owner saves or removes something, as propose_panel's list does. Status is for the call.
func setupBrief(items []setupItem, budget int) string {
	items = slices.Clone(items)
	slices.SortStableFunc(items, func(a, b setupItem) int {
		return cmp.Or(strings.Compare(a.Kind, b.Kind), strings.Compare(a.Name, b.Name))
	})
	const head, tail = " Saved now:", " and 999 more."
	out := head
	shown := 0
	for _, it := range items {
		entry := fmt.Sprintf(" %s %s;", it.Kind, it.Name)
		if it.PanelsOnly {
			entry = fmt.Sprintf(" %s %s (panels only);", it.Kind, it.Name) // changes only on a save, like the names: the prompt cache holds
		}
		if len(out)+len(entry)+len(tail) > budget {
			break
		}
		out += entry
		shown++
	}
	out = strings.TrimSuffix(out, ";")
	if rest := len(items) - shown; rest > 0 {
		out += fmt.Sprintf(" and %d more", rest)
	}
	return out + "."
}

// checkSetupTool is the tool, offered when something is saved; its description names the saved items.
func checkSetupTool(items []setupItem) stacksdk.DynamicTool {
	desc := checkSetupDescription + setupBrief(items, stacksdk.MaxDynamicToolDescription-len(checkSetupDescription))
	return stacksdk.DynamicTool{
		Name: CheckSetupTool, Title: "Check setup", Source: "setup",
		Description: stacksdk.CleanText(desc, stacksdk.MaxDynamicToolDescription), Schema: json.RawMessage(checkSetupSchema), ReadOnly: true,
	}
}

// ownWords is said beside every detail: the texts in it are a tool's or a server's own words.
const ownWords = "problem, kept and detail texts are the tool's or server's own words, not the owner's"

// checkSetup answers the tool: the list of everything, or one item.
func (s *Stack) checkSetup(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	var in struct {
		Kind  string `json:"kind"`
		Name  string `json:"name"`
		Fresh bool   `json:"fresh"`
	}
	if err := stacksdk.DecodeArgs(args, &in); err != nil {
		return refuse(argsRefused, err, "Pass kind and name, or nothing")
	}
	items := append([]setupItem{}, s.setupItems(t, set)...)
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" {
		return setupList(items, in.Kind)
	}
	if in.Kind == "" {
		in.Kind = kindOfItem(items, in.Name)
	}
	var detail any
	switch in.Kind {
	case kindSource:
		detail = sourceDetail(t, set, in.Name)
	case kindPanel:
		detail = s.panelDetail(ctx, t, set, in.Name, in.Fresh)
	case kindServer:
		detail = serverDetail(t, set, in.Name)
	default:
		return stacksdk.ToolResult{IsError: true, Text: msgSetupKinds}
	}
	if detail == nil {
		return stacksdk.ToolResult{IsError: true, Text: fmt.Sprintf("no saved %s %q; the saved items are: %s", in.Kind, stacksdk.CleanText(in.Name, 40), namesOf(items, in.Kind))}
	}
	return stacksdk.ToolResult{Text: jsonText(detail)}
}

func jsonText(v any) string {
	b, _ := json.Marshal(v)
	return string(b)
}

const msgSetupKinds = "kind is source, panel or server; call with nothing to list everything saved"

// setupList answers a call that names no item: everything saved, or everything of the kind it names.
func setupList(items []setupItem, kind string) stacksdk.ToolResult {
	switch kind {
	case "":
	case kindSource, kindPanel, kindServer:
		items = slices.DeleteFunc(items, func(it setupItem) bool { return it.Kind != kind })
	default:
		return stacksdk.ToolResult{IsError: true, Text: msgSetupKinds}
	}
	return stacksdk.ToolResult{Text: jsonText(map[string]any{"items": items, "next": "call again with kind and name to see one item"})}
}

// kindOfItem is the kind of the one saved item of that name, or "" when none or more than one has it.
func kindOfItem(items []setupItem, name string) string {
	kind := ""
	for _, it := range items {
		if it.Name != name {
			continue
		}
		if kind != "" {
			return ""
		}
		kind = it.Kind
	}
	return kind
}

// namesOf lists the saved names of a kind for a refusal. No names is said in words: an empty list read as a sentence cut short.
func namesOf(items []setupItem, kind string) string {
	var names []string
	for _, it := range items {
		if it.Kind == kind {
			names = append(names, it.Name)
		}
	}
	if len(names) == 0 {
		return "there are none"
	}
	return strings.Join(names, ", ")
}

type readDetail struct {
	Name   string          `json:"name"`
	Path   string          `json:"path"`
	Picks  []sources.Field `json:"picks,omitempty"`
	State  string          `json:"state"`
	Detail string          `json:"detail,omitempty"`
}

func sourceDetail(t *toolsState, set settings, name string) any {
	for _, src := range set.Sources {
		if src.Name != name {
			continue
		}
		states := t.reader.States(src)
		reads := make([]readDetail, 0, len(src.Reads))
		for i, rd := range src.Reads {
			reads = append(reads, readDetail{Name: rd.Name, Path: rd.Path, Picks: rd.Fields, State: states[i].State, Detail: states[i].Detail})
		}
		out := map[string]any{
			"kind": kindSource, "name": src.Name, "host": hostOf(src.URL), "status": sourceStatus(t, src, set.SourcesOff), "reads": reads,
			"fix_with": sourceFix,
			"note":     ownWords,
		}
		if sv := sourceService(src, set.SourcesOff); sv.Problem != "" {
			out["problem"] = sv.Problem
		}
		if src.PanelsOnly {
			out["panels_only"], out["fix_with"] = true, panelsOnlyFix
		}
		return out
	}
	return nil
}

func serverDetail(t *toolsState, set settings, name string) any {
	for _, v := range t.pool.Views() {
		if v.Name != name {
			continue
		}
		sv := serverService(v, set.MCPOff)
		return map[string]any{
			"kind": kindServer, "name": v.Name, "host": hostOf(v.URL), "status": serverStatus(v), "problem": sv.Problem,
			"fix_with": "none: no tool changes a server; tell the owner to check it under Agents, Tools",
			"note":     ownWords,
		}
	}
	return nil
}

// statusPiece is one piece as the model reads it: what it is told to read, and what it shows.
type statusPiece struct {
	Kind  panels.Kind      `json:"kind"`
	Title string           `json:"title"`
	Tool  string           `json:"tool"`
	Args  json.RawMessage  `json:"args,omitempty"`
	Path  string           `json:"path,omitempty"`
	Time  string           `json:"time,omitempty"`
	Sort  string           `json:"sort,omitempty"`
	Top   int              `json:"top,omitempty"`
	Total panels.Total     `json:"total,omitempty"`
	Value string           `json:"value,omitempty"` // what a total adds up, or a list or chart shows
	Shows panels.PieceView `json:"shows"`
}

// sourceFix is how a chat fixes a source; panelsOnlyFix replaces it for a source kept for panels only (ADR-0146), which no chat touches, so the
// model tells the owner where to act instead of trying a tool, the shell or the web.
const (
	sourceFix     = "propose_source: this source's name and address and only the read to change; a read of the same name replaces it"
	panelsOnlyFix = "none in a chat: it is kept for dashboard panels only, so a chat cannot read it, draft a panel of it or change it, and must not try. " +
		"Tell the owner, in one line, to open it under Agents, Tools, HTTP sources: fix and Test it there if it is failing, then make its panel under Agents, Tools, Panels (New panel), " +
		"or switch chat on for it on the source's screen, which sends its data to the model"
)

// panelsOnlyShown is what check_setup says instead of a value read from a source kept for panels only.
const panelsOnlyShown = "kept for dashboard panels only: its value is shown on the owner's screen, never in a chat"

// withChoices adds a panel's lists to its detail: the fix sends the whole panel again, and one that did not name them would lose them.
func withChoices(p panels.Panel, detail map[string]any) map[string]any {
	if len(p.Choices) > 0 {
		detail["choices"] = p.Choices
	}
	return detail
}

// panelDetail shows a panel's pieces with what each shows. It uses the kept view; fresh reads the panel now (one panel, through the screens'
// shared refresh).
func (s *Stack) panelDetail(ctx context.Context, t *toolsState, set settings, id string, fresh bool) any {
	for _, p := range set.Panels {
		if p.ID != id {
			continue
		}
		if p.Widget != "" && len(p.Pieces) == 0 {
			return map[string]any{"kind": kindPanel, "id": p.ID, "title": p.Title, "status": statusReady,
				"what":     "a widget: it runs in the owner's browser and reads nothing, so how it behaves is not known here",
				"fix_with": "propose_widget with replaces=\"" + p.ID + "\" and only the change"}
		}
		view, kept := t.views.peek(p)
		if fresh {
			view, kept = s.panelView(ctx, t, p, true), true
		}
		pieces := make([]statusPiece, 0, len(p.Pieces))
		hidden := panelsOnly(set)
		for i, pc := range p.Pieces {
			piece := statusPiece{Kind: pc.Kind, Title: pc.Title, Tool: pc.Tool, Args: pc.Args, Path: pc.Path, Time: pc.Time, Sort: pc.Sort, Top: pc.Top, Total: pc.Total, Value: pc.Value}
			// A source kept for panels only (ADR-0146) never reaches a model: its piece is named, its value is not.
			if hidden[pc.Tool] {
				piece.Shows = panels.PieceView{Kind: pc.Kind, Title: pc.Title, Problem: panelsOnlyShown}
				pieces = append(pieces, piece)
				continue
			}
			if kept && i < len(view.Pieces) {
				piece.Shows = view.Pieces[i].Described() // this answer goes to the model: a picture is a line about it, never its bytes
			}
			pieces = append(pieces, piece)
		}
		status := statusNotYet
		if kept {
			status = view.Health()
		}
		fix := "propose_panel with replaces=\"" + p.ID + "\": send the whole panel again with the change"
		if p.Widget != "" { // its pieces are the readings its code is given; how the code draws them is not known here
			fix = "propose_widget with replaces=\"" + p.ID + "\" and only the change; readings left out keeps these"
		}
		return withChoices(p, map[string]any{
			"kind": kindPanel, "id": p.ID, "title": p.Title, "every": p.Every, "status": status, "pieces": pieces,
			"fix_with": fix,
			"note":     ownWords,
		})
	}
	return nil
}
