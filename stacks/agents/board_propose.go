package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// propose_board drafts a whole dashboard board: sections of panels, each panel one column of its section (ADR-0144). It writes nothing; the
// owner adds it from the chat card, which saves each panel and then the board (plan panels-rung2-board-draft).
const (
	// ProposeBoardTool is the tool's name, held in the SDK beside propose_panel's.
	ProposeBoardTool = stacksdk.ProposeBoardTool
	// BoardCardKind is the kind of the chat card a proposed board becomes.
	BoardCardKind = "board_draft"
	// The board's bounds. A section is a row of 1 to 3 equal columns (ADR-0144 allows 4, but a panel is wide); the total keeps the card, the
	// dry run and the saves short.
	MaxBoardSections = 4
	MaxBoardColumns  = 3
	MaxBoardPanels   = 6
	// boardTimeout is one deadline for the whole board: each panel's dry run may take up to resolveTimeout (45 s), so six in turn could take 270 s
	// and turn a valid board into a timeout. A slow source is told to the model as that panel's refusal.
	boardTimeout = 90 * time.Second
)

const proposeBoardDescription = "Draft a board: sections of panels, each a title and a tool. " +
	"A section is a row of 1 to 3 panels, at most 6 in all. The tool is weather, machine, an HTTP source or an MCP tool, and the pieces are built from its answer; " +
	"or it has pieces as propose_panel takes them, no buttons. The owner adds the board; nothing is saved. " +
	"For one panel use propose_panel."

// boardSchema is the tool's argument schema. A panel is propose_panel's own title, refresh and pieces, taken from its schema so the two cannot
// drift; the panel's buttons are left out.
var boardSchema = sync.OnceValue(func() json.RawMessage {
	var panel struct {
		Properties map[string]json.RawMessage `json:"properties"`
	}
	if err := json.Unmarshal([]byte(proposePanelSchema), &panel); err != nil {
		panic("propose_panel's schema is not JSON: " + err.Error())
	}
	// Written out in order, the tool right after the title: a map would sort them, and a model leaves out what it reads last (ADR-0177).
	var members []string
	for _, name := range []string{"title", "tool", "args", "show", "sort", "top", "total", "every", "pieces"} {
		members = append(members, fmt.Sprintf("%q:%s", name, panel.Properties[name]))
	}
	item := `{"type":"object","required":["title"],"properties":{` + strings.Join(members, ",") + `}}`
	out, err := json.Marshal(map[string]any{
		"type": "object", "required": []string{"title", "sections"},
		"properties": map[string]any{
			"title": map[string]any{"type": "string", "description": "the board's name, at most 40 characters"},
			"sections": map[string]any{"type": "array", "minItems": 1, "maxItems": MaxBoardSections, "items": map[string]any{
				"type": "object", "required": []string{"panels"},
				"properties": map[string]any{
					"title":  map[string]any{"type": "string", "description": "the row's heading; may be left out"},
					"panels": map[string]any{"type": "array", "minItems": 1, "maxItems": MaxBoardColumns, "items": json.RawMessage(item)},
				},
			}},
		},
	})
	if err != nil {
		panic(err)
	}
	return out
})

func proposeBoardTool() stacksdk.DynamicTool {
	return stacksdk.DynamicTool{
		Name: ProposeBoardTool, Title: "Propose a board", Source: "panels",
		Description: stacksdk.CleanText(proposeBoardDescription, stacksdk.MaxDynamicToolDescription), Schema: boardSchema(),
	}
}

// boardDraft is what propose_board reads and what its card carries.
type boardDraft struct {
	Title    string         `json:"title"`
	Sections []boardSection `json:"sections"`
	// Note tells the owner, on the card, which panels are not laid out as the assistant wrote them. It is ours, never the model's.
	Note string `json:"note,omitempty"`
}

type boardSection struct {
	Title  string       `json:"title,omitempty"`
	Panels []draftPanel `json:"panels"`
}

// boardShape is the refusal of a board whose shape is out of bounds, or "".
func boardShape(d boardDraft) string {
	n := 0
	for _, sec := range d.Sections {
		n += len(sec.Panels)
	}
	switch {
	case strings.TrimSpace(d.Title) == "":
		return "the board needs a title"
	case len(d.Sections) == 0:
		return "the board needs at least one section"
	case len(d.Sections) > MaxBoardSections:
		return fmt.Sprintf("a board has at most %d sections; put the rest in a second board", MaxBoardSections)
	case n > MaxBoardPanels:
		return fmt.Sprintf("a board has at most %d panels in all (this one has %d); leave some out", MaxBoardPanels, n)
	}
	for i, sec := range d.Sections {
		switch {
		case len(sec.Panels) == 0:
			return fmt.Sprintf("section %d has no panel", i+1)
		case len(sec.Panels) > MaxBoardColumns:
			return fmt.Sprintf("section %d has %d panels; a section holds at most %d side by side", i+1, len(sec.Panels), MaxBoardColumns)
		}
	}
	return ""
}

// boardDryRuns is how many panels of a board are run at once: a slow source then holds up two others at most, not the rest.
const boardDryRuns = 3

// proposeBoard checks a board draft, runs each panel once and hands it to the chat as a card. A refusal is the tool's own failure, worded so the
// model can correct it; it names the panel by its number in the board, counting across sections, and a board whose panels fail their dry run lists
// every one of them, as a single panel's draft lists every piece.
func (s *Stack) proposeBoard(ctx context.Context, t *toolsState, set settings, args json.RawMessage) stacksdk.ToolResult {
	names := readable(panelData(t, set), set.MCPServers)
	help := simpleForm(names, set)
	refuse := func(text string) stacksdk.ToolResult { return stacksdk.ToolResult{IsError: true, Text: text + help} }
	var d boardDraft
	if err := stacksdk.DecodeArgs(args, &d); err != nil {
		return refuse(fmt.Sprintf(argsRefused, err, "A board is a title and a list of sections, each with a list of panels"))
	}
	d.Title, d.Note = undated(d.Title, s.now()), ""
	for _, p := range d.drafts() {
		undate(p, s.now())
	}
	for i := range d.Sections { // a panel with nothing in it is no panel
		d.Sections[i].Panels = slices.DeleteFunc(d.Sections[i].Panels, func(p draftPanel) bool { return p.Title == "" && p.Tool == "" && len(p.Pieces) == 0 && p.Widget == "" })
	}
	if msg := boardShape(d); msg != "" {
		return refuse(msg)
	}
	ctx, cancel := context.WithTimeout(ctx, boardTimeout)
	defer cancel()
	settled := s.settleBoard(ctx, &d, t, set)
	help = simpleForm(names, set, d.drafts()...)
	if res := s.unseenInDrafts(ctx, t, names, d.drafts()...); res != nil {
		return *res
	}
	flat, notes, plain, msg := s.readyBoard(ctx, &d, t, set)
	if msg != "" {
		return refuse(msg)
	}
	if plain != "" {
		d.Note, notes = plain, tellPlain(plain)
	}
	card, err := json.Marshal(d)
	if err != nil {
		return refuse("the draft could not be written")
	}
	return stacksdk.ToolResult{
		Text: fmt.Sprintf("The board %q with %d panels in %d sections is checked and every piece showed a value. It is not on the dashboard yet: the owner adds it with the button on its card, so say that.%s", d.Title, len(flat), len(d.Sections), settled+notes),
		Card: stacksdk.ToolCard{Kind: BoardCardKind, Data: card},
	}
}

// settleBoard is settleDraft for every panel of a board; a note names the panel it is about.
func (s *Stack) settleBoard(ctx context.Context, d *boardDraft, t *toolsState, set settings) (notes string) {
	for i, p := range d.drafts() {
		raw, err := json.Marshal(p)
		if err != nil {
			continue // it is checked as it was written
		}
		if note := s.settleDraft(ctx, p, raw, t, set); note != "" {
			notes += fmt.Sprintf(" Panel %d:%s", i+1, note)
		}
	}
	return notes
}

// drafts is every panel of the board, in reading order.
func (d *boardDraft) drafts() (all []*draftPanel) {
	for i := range d.Sections {
		for j := range d.Sections[i].Panels {
			all = append(all, &d.Sections[i].Panels[j])
		}
	}
	return all
}

// boardPanels normalises each panel in place, gives it a free id (against the saved panels and the others of the board) and makes the checks that
// read nothing. It returns the panels in reading order, the panel that is at fault, or a refusal of the whole board.
func (s *Stack) boardPanels(ctx context.Context, d *boardDraft, t *toolsState, set settings) (flat []panels.Panel, notes string, faults []boardFault, msg string) {
	taken := append([]panels.Panel(nil), set.Panels...)
	data := panelData(t, set)
	for i := range d.Sections {
		d.Sections[i].Title = strings.TrimSpace(d.Sections[i].Title)
		for j := range d.Sections[i].Panels {
			n := len(flat) + 1
			p := d.Sections[i].Panels[j]
			if len(p.Actions) > 0 {
				return nil, "", nil, fmt.Sprintf("Panel %d: a board's panels have no buttons; draft that panel alone with propose_panel", n)
			}
			if len(p.Choices) > 0 {
				return nil, "", nil, fmt.Sprintf("Panel %d: a board's panels have no choices; draft that panel alone with propose_panel", n)
			}
			if p.Widget != "" {
				return nil, "", nil, fmt.Sprintf("Panel %d: %s", n, useProposeWidget)
			}
			p.ID = ""
			note, msg := s.complete(ctx, &p, t, set)
			if msg == "" {
				p.ID = freeID(p.ID, taken)
				msg = panelProblem(p.Panel, data, set.MCPServers)
			}
			if msg != "" {
				d.Sections[i].Panels[j].Title = p.Title
				return nil, "", []boardFault{{n, msg}}, ""
			}
			notes += note
			taken = append(taken, p.Panel)
			d.Sections[i].Panels[j] = p
			flat = append(flat, p.Panel)
		}
	}
	if len(set.Panels)+len(flat) > panels.MaxPanels {
		return nil, "", nil, fmt.Sprintf("%d panels are saved and a board adds %d, but at most %d panels can be saved; the owner removes some first", len(set.Panels), len(flat), panels.MaxPanels)
	}
	return flat, notes, nil, ""
}

// boardDryRuns runs every panel once, a few at a time, and words each failure; none when every piece of every panel showed a value.
func (s *Stack) boardDryRuns(ctx context.Context, flat []panels.Panel) (faults []boardFault) {
	failed := make([]string, len(flat))
	var wg sync.WaitGroup
	gate := make(chan struct{}, boardDryRuns)
	for i := range flat {
		wg.Add(1)
		gate <- struct{}{}
		go func() {
			defer wg.Done()
			defer func() { <-gate }()
			failed[i], _, _ = s.dryRun(ctx, flat[i])
		}()
	}
	wg.Wait()
	for i, msg := range failed {
		if msg != "" {
			faults = append(faults, boardFault{i + 1, msg})
		}
	}
	return faults
}
