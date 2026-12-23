package agents

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
)

// The simple form of a drafted panel (ADR-0172): a title and a tool. The pieces are built from the tool's answer, so a model does not have to write a small
// program in paths it can get wrong in a dozen ways. propose_panel and propose_board read it alike, and every refusal of theirs offers it.

// draftPanel is one panel as a model writes it: its own pieces, or the tool to build them from.
type draftPanel struct {
	panels.Panel
	Tool string          `json:"tool,omitempty"`
	Args json.RawMessage `json:"args,omitempty"`
	// Show names the only values of the tool's answer to show, by their keys.
	Show []string `json:"show,omitempty"`
}

// simpleForm ends the refusal of a draft with the call that works whatever was wrong with the pieces.
func simpleForm(names map[string]bool) string {
	return fmt.Sprintf("\nThe simple way: leave pieces out and pass title and tool (args too if the tool needs them); the pieces are then built from the tool's answer. Tools: %s.", strings.Join(readableNames(slices.Collect(maps.Keys(names))), ", "))
}

// complete turns what the model wrote into pieces that can be checked: a tool alone, or a piece with nothing but a tool, becomes the pieces its answer
// makes; a title or a table's columns that were left out are filled in. It reads a tool only when a panel may. notes says what of show was left out; msg is a
// refusal, or "". After it the draft has only what a saved panel has.
func (s *Stack) complete(ctx context.Context, d *draftPanel, t *toolsState, set settings) (notes, msg string) {
	d.Tool = strings.TrimSpace(d.Tool)
	show := d.Show
	d.Pieces = toolPieces(d)
	d.Tool, d.Args, d.Show = "", nil, nil
	d.Panel = d.Normalize()
	for i := range d.Pieces {
		d.Pieces[i].Title = pieceTitle(d.Pieces[i])
	}
	if d.Title == "" {
		d.Title = draftTitle(d.Pieces)
	}
	if msg := panelsOnlyRefusal(d.Panel, set); msg != "" {
		return "", msg
	}
	if msg := toolProblem(d.Panel, panelData(t, set), set.MCPServers); msg != "" {
		return "", msg
	}
	for i, pc := range d.Pieces {
		if err := panels.ValidArgs(pc.Args); err != nil {
			return "", fmt.Sprintf("%s (piece %d)", strings.TrimPrefix(err.Error(), panels.ErrInvalid.Error()+": "), i+1)
		}
	}
	return s.expand(ctx, d, show)
}

// toolPieces is the draft's pieces with the panel's own tool put where a piece names none: one piece for the whole answer when there are no pieces.
func toolPieces(d *draftPanel) []panels.Piece {
	pieces := slices.Clone(d.Pieces)
	switch {
	case len(pieces) == 0 && d.Tool != "":
		pieces = []panels.Piece{{Tool: d.Tool, Args: d.Args}}
	case d.Tool != "":
		for i := range pieces {
			if strings.TrimSpace(pieces[i].Tool) == "" {
				pieces[i].Tool = d.Tool
				if len(pieces[i].Args) == 0 {
					pieces[i].Args = d.Args
				}
			}
		}
	}
	return pieces
}

// draftTitle names a panel drafted without a title by its first piece, or by the tool that one reads: "source__jellyfin" is "Jellyfin".
func draftTitle(pieces []panels.Piece) string {
	if len(pieces) == 0 {
		return ""
	}
	if first := pieces[0]; first.Title != "" && (first.Path != "" || first.Kind != "") {
		return first.Title
	}
	name := pieces[0].Tool
	if at := strings.LastIndex(name, "__"); at >= 0 {
		name = name[at+2:]
	}
	title, _ := panels.TitleOf(strings.TrimPrefix(name, ScriptToolPrefix))
	return title
}

// pieceTitle is the piece's title, or the one it was given in the wrong place (label is a path only in a list), or one from its path.
func pieceTitle(pc panels.Piece) string {
	if pc.Title != "" {
		return pc.Title
	}
	if label := strings.TrimSpace(pc.Label); label != "" && pc.Kind != panels.KindList {
		return panelsCut(label, panels.MaxTitleLen)
	}
	title, _ := panels.TitleOf(pc.Path)
	return title
}

// expand replaces each piece that names only a tool by the pieces its answer makes, and gives a table without columns the ones its rows have.
func (s *Stack) expand(ctx context.Context, d *draftPanel, show []string) (notes, msg string) {
	ctx, cancel := context.WithTimeout(ctx, resolveTimeout)
	defer cancel()
	caller := stackCaller{s: s}
	groups := make([][]panels.Piece, 0, len(d.Pieces))
	done := map[string]bool{}
	for _, pc := range d.Pieces {
		if pc.Kind == panels.KindTable && len(pc.Columns) == 0 && pc.Path != "" {
			pc.Columns = panels.RowColumns(panels.Rows(ctx, caller, pc))
		}
		if !pc.Whole() {
			groups = append(groups, []panels.Piece{pc})
			continue
		}
		if pc.Tool == coreMachineTool {
			pc.Args = nil // it takes none: invented ones made the same readings twice
		}
		key := pc.Tool + "\x00" + string(pc.Args)
		if done[key] {
			continue // the same answer once
		}
		done[key] = true
		built, note := composeAnswer(ctx, caller, pc, show)
		if built.Problem != "" {
			return "", fmt.Sprintf("%s could not be shown: %s", pc.Tool, built.Problem)
		}
		notes += note
		groups = append(groups, built.Pieces)
	}
	out, all := fitPieces(groups)
	if len(out) < all {
		notes += fmt.Sprintf(" Only %d of %d pieces fit; the rest needs a panel of its own.", len(out), all)
	}
	d.Pieces = out
	return notes, ""
}

// fitPieces is the pieces of every group in order, at most panels.MaxPieces: when there are more, each group gives its first ones in turn, so the second tool of
// a panel is not cut off by the first. all is how many there were.
func fitPieces(groups [][]panels.Piece) (out []panels.Piece, all int) {
	keep := make([]int, len(groups))
	for _, g := range groups {
		all += len(g)
	}
	for room := min(all, panels.MaxPieces); room > 0; {
		for i, g := range groups {
			if room > 0 && keep[i] < len(g) {
				keep[i]++
				room--
			}
		}
	}
	for i, g := range groups {
		out = append(out, g[:keep[i]]...)
	}
	return out, all
}

// composeAnswer builds the pieces of one tool's answer. When it has none of the parts named in show, it builds them all and
// the note says so: a small model names piece kinds there ("text", "table"), and a whole panel serves the owner better than none.
func composeAnswer(ctx context.Context, caller stackCaller, pc panels.Piece, show []string) (panels.Built, string) {
	recipe := panels.Recipe{Piece: pc, Show: show}
	switch {
	case pc.Tool == coreWeatherTool:
		recipe.Known = weatherPieces(pc.Args)
	case strings.HasPrefix(pc.Tool, sources.ToolPrefix):
		recipe.Skip = sources.HeaderKeys
	}
	built := panels.Compose(ctx, caller, recipe)
	if built.Problem != "" || len(built.Missing) == 0 {
		return built, ""
	}
	if len(built.Pieces) > 0 {
		return built, fmt.Sprintf(" Not in the answer of %s and left out: %s.", pc.Tool, strings.Join(built.Missing, ", "))
	}
	missing, have := strings.Join(built.Missing, ", "), panelsCut(strings.Join(built.Have, ", "), maxHaveShown)
	recipe.Show = nil
	return panels.Compose(ctx, caller, recipe), fmt.Sprintf(" The answer of %s has none of %s, so all of it is shown; it has: %s.", pc.Tool, missing, have)
}

// maxHaveShown bounds the names of an answer a refusal lists.
const maxHaveShown = 400
