package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// A small model is told what is wrong with the layout it wrote, and sends the same fault again (ADR-0174, amended). Beside the layout it has written the simple
// form, the tool and what to sort by, and that is enough: the second time, the panel is built from the tool's answer, and the card says that it was.

// plainerDraft is a refused draft without its layout, asking for the values the layout named. ok is false the first time, so that the model may correct it, and
// wherever the simple form does not say all of it: pieces of another tool or with other arguments, buttons, lists to pick from. It is also false for a call that
// may be answered with a question, which would be drawn as if it were the reading.
func (s *Stack) plainerDraft(t *toolsState, set settings, names map[string]bool, written draftPanel) (plain draftPanel, ok bool) {
	settleTool(&written, names, set)
	call := answered{tool: written.Tool, args: written.Args}
	if !names[written.Tool] || call.canMislead() || written.Widget != "" || len(written.Actions) > 0 || len(written.Choices) > 0 {
		return draftPanel{}, false
	}
	wanted, same := simplePart(&written)
	if !same {
		return draftPanel{}, false
	}
	if !t.lost.has(call.tool, call.args, s.now()) {
		t.lost.add(call.tool, call.args, s.now())
		return draftPanel{}, false
	}
	if len(wanted) > 0 {
		written.Show = wanted
	}
	written.Pieces = nil
	return written, true
}

// simplePart is the values that the pieces of a draft ask for, and takes their order where the draft has none of its own. ok is false when a piece reads something
// else than the draft's own call, or wants a rank that nothing orders.
func simplePart(d *draftPanel) (wanted []string, ok bool) {
	ranked := false
	for _, pc := range d.Pieces {
		otherTool := pc.Tool != "" && pc.Tool != d.Tool
		if otherTool || !panels.NoArgs(pc.Args) && seenKey("", pc.Args) != seenKey("", d.Args) {
			return nil, false
		}
		names, rank := pc.Wanted()
		wanted, ranked = append(wanted, names...), ranked || rank
		if d.Sort == "" && d.Top == 0 {
			d.Sort, d.Top = pc.Sort, pc.Top
		}
	}
	return wanted, !ranked || d.Sort != ""
}

// maxPlainNote bounds the note on a card, in characters.
const maxPlainNote = 400

// plainNote tells the owner that a panel is not laid out as it was drafted; notes say what the answer did not have.
func plainNote(tool, notes string) string {
	return stacksdk.CleanText("The layout the assistant wrote could not be read, so this one was made from the answer of "+tool+"."+notes, maxPlainNote)
}

// tellPlain is what the model is told of it.
func tellPlain(note string) string {
	return " " + note + " The card says this too: say so to the owner, with anything they asked for that is missing."
}

// withoutPieces reads a draft whose layout cannot be read at all, for its simple form.
func withoutPieces(args json.RawMessage) (d panelDraft) {
	var all map[string]json.RawMessage
	if json.Unmarshal(args, &all) != nil {
		return panelDraft{}
	}
	delete(all, "pieces")
	rest, err := json.Marshal(all)
	if err != nil || stacksdk.DecodeArgs(rest, &d) != nil {
		return panelDraft{}
	}
	return d
}

// boardFault is a panel of a board that was refused: its number, counted from one across the sections, and why.
type boardFault struct {
	n   int
	msg string
}

// faultsText words the refused panels of a board.
func faultsText(faults []boardFault, d *boardDraft) string {
	all := d.drafts()
	parts := make([]string, 0, len(faults))
	for _, f := range faults {
		parts = append(parts, fmt.Sprintf("Panel %d %q: %s", f.n, all[f.n-1].Title, f.msg))
	}
	return strings.Join(parts, "\n")
}

// readyBoard completes and tries every panel of a board, and where a panel's layout is lost for the second time builds that panel from its answer. d is the
// checked board after it; plain is the note for the card.
func (s *Stack) readyBoard(ctx context.Context, d *boardDraft, t *toolsState, set settings) (flat []panels.Panel, notes, plain, msg string) {
	written := d.clone()
	names := readable(panelData(t, set), set.MCPServers)
	var changed []string
	for range MaxBoardPanels + 1 {
		*d = written.clone()
		var faults []boardFault
		flat, notes, faults, msg = s.boardPanels(ctx, d, t, set)
		if msg == "" && len(faults) == 0 {
			faults = s.boardDryRuns(ctx, flat)
		}
		if msg != "" || len(faults) == 0 {
			break
		}
		msg = faultsText(faults, d)
		all, fixed := written.drafts(), true
		for _, f := range faults {
			p, ok := s.plainerDraft(t, set, names, *all[f.n-1])
			if fixed = fixed && ok; ok {
				*all[f.n-1] = p
				changed = append(changed, fmt.Sprintf("%s: %s", d.drafts()[f.n-1].Title, plainNote(p.Tool, "")))
			}
		}
		if !fixed {
			return nil, "", "", msg
		}
	}
	if len(changed) > 0 && msg == "" {
		plain = stacksdk.CleanText(strings.Join(changed, " ")+notes, 2*maxPlainNote)
	}
	return flat, notes, plain, msg
}

// clone is the board with panels of its own: completing a draft writes into it.
func (d *boardDraft) clone() boardDraft {
	out := boardDraft{Title: d.Title, Sections: make([]boardSection, len(d.Sections))}
	for i, sec := range d.Sections {
		out.Sections[i] = boardSection{Title: sec.Title, Panels: append([]draftPanel(nil), sec.Panels...)}
	}
	return out
}
