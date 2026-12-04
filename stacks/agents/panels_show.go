package agents

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"strings"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
	"llm-proxy-stacks/sdk"
)

// RoutePanelShow sets how one saved value of a source is shown (a named conversion, ADR-0108): the card's "Show as". A step-up route, like
// every change to a source.
const RoutePanelShow = "/admin/api/sources/show-as"

// rawFloor is the smallest number a column offers "Show as" for: a count, a year or a rating is as it should be, and a runtime in ticks is not.
const rawFloor = 100000

type showBody struct {
	Source string `json:"source"`
	Read   string `json:"read"`
	Field  string `json:"field"`
	Show   string `json:"show"`
}

func (s *Stack) sourcesShowAs(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var b showBody
	if err := json.Unmarshal(req.Body, &b); err != nil {
		return failure(http.StatusBadRequest, "the request is not valid JSON")
	}
	s.mcpMu.Lock()
	defer s.mcpMu.Unlock()
	next, err := sources.WithShow(s.w.settings(ctx).Sources, b.Source, b.Read, b.Field, b.Show)
	if err != nil {
		return failure(http.StatusBadRequest, sourceMessage(err))
	}
	if err := s.saveSources(ctx, t, next); err != nil {
		return failure(http.StatusInternalServerError, "failed to save the source")
	}
	t.views.staleAll()
	return ok(map[string]string{"show": b.Show})
}

// staleAll makes every panel read afresh next time: a source's values changed under them.
func (v *panelViews) staleAll() {
	v.mu.Lock()
	ids := make([]string, 0, len(v.m))
	for id := range v.m {
		ids = append(ids, id)
	}
	v.mu.Unlock()
	for _, id := range ids {
		v.stale(id)
	}
}

// withShows marks each column of a table that reads a saved source's number and offers "Show as". It copies the pieces it changes: the view
// is the kept one.
func withShows(p panels.Panel, v panels.View, saved []sources.Source) panels.View {
	pieces := make([]panels.PieceView, len(v.Pieces))
	copy(pieces, v.Pieces)
	for i := range pieces {
		if i < len(p.Pieces) && pieces[i].Kind == panels.KindTable {
			pieces[i].Shows = columnShows(p.Pieces[i], pieces[i], saved)
		}
	}
	v.Pieces = pieces
	return v
}

func columnShows(pc panels.Piece, pv panels.PieceView, saved []sources.Source) []*panels.ColumnShow {
	name, ok := strings.CutPrefix(pc.Tool, sources.ToolPrefix)
	var args struct {
		Read string `json:"read"`
	}
	if !ok || json.Unmarshal(pc.Args, &args) != nil {
		return nil
	}
	fields := readFields(saved, name, args.Read)
	out := make([]*panels.ColumnShow, len(pc.Columns))
	offered := false
	for j, c := range pc.Columns {
		if f, ok := fieldLabelled(fields, c.Path); ok {
			cur := sources.ShowOf(f)
			if cur != sources.AsIs || rawNumbers(pv.Rows, j) {
				out[j] = &panels.ColumnShow{Source: name, Read: args.Read, Field: f.Label, Current: cur, Options: showOptions()}
				offered = true
			}
		}
	}
	if !offered {
		return nil
	}
	return out
}

// readFields is the saved values of one read of one source.
func readFields(saved []sources.Source, source, read string) []sources.Field {
	for _, src := range saved {
		if src.Name != source {
			continue
		}
		for _, rd := range src.Reads {
			if rd.Name == read {
				return rd.Fields
			}
		}
	}
	return nil
}

// fieldLabelled finds the value a table column reads: a row's key is its value's label.
func fieldLabelled(fields []sources.Field, label string) (sources.Field, bool) {
	for _, f := range fields {
		if f.Label == label {
			return f, true
		}
	}
	return sources.Field{}, false
}

func showOptions() []panels.ShowOption {
	out := make([]panels.ShowOption, len(sources.Shows))
	for i, sh := range sources.Shows {
		out[i] = panels.ShowOption{ID: sh.ID, Label: sh.Label}
	}
	return out
}

// rawNumbers is whether every filled cell of a column is a number and the largest is big enough to be a raw unit.
func rawNumbers(rows [][]string, col int) bool {
	big := false
	for _, r := range rows {
		if col >= len(r) || r[col] == "" {
			continue
		}
		n, err := strconv.ParseFloat(r[col], 64)
		if err != nil {
			return false
		}
		big = big || n >= rawFloor || n <= -rawFloor
	}
	return big
}
