package agents

import (
	"encoding/json"
	"testing"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/agents/sources"
)

func TestColumnShows_OnlyARawNumberOfASavedSourceOffersIt(t *testing.T) {
	saved := []sources.Source{{Name: "jellyfin", Reads: []sources.Read{{Name: "movies", Fields: []sources.Field{{Label: "Title"}, {Label: "Year"}, {Label: "Runtime"}}}}}}
	pc := panels.Piece{Kind: panels.KindTable, Tool: "source__jellyfin", Args: json.RawMessage(`{"read":"movies"}`),
		Columns: []panels.Column{{Label: "Title", Path: "Title"}, {Label: "Year", Path: "Year"}, {Label: "Min", Path: "Runtime"}}}
	pv := panels.PieceView{Rows: [][]string{{"Alien", "2024", "71418880000"}, {"Collection", "2001", ""}}}
	got := columnShows(pc, pv, saved)
	if len(got) != 3 || got[0] != nil || got[1] != nil || got[2] == nil {
		t.Fatalf("only Runtime offers it: %+v", got)
	}
	if got[2].Source != "jellyfin" || got[2].Read != "movies" || got[2].Field != "Runtime" || got[2].Current != sources.AsIs || len(got[2].Options) != len(sources.Shows) {
		t.Errorf("column = %+v", got[2])
	}
	saved[0].Reads[0].Fields[2].Unit, saved[0].Reads[0].Fields[2].Divide = "min", 600000000
	pv.Rows[0][2] = "119"
	if got := columnShows(pc, pv, saved); got[2] == nil || got[2].Current != "min-from-ticks" {
		t.Errorf("a converted column keeps the menu so it can be changed back: %+v", got)
	}
	pc.Tool = "mcp__x__y"
	if columnShows(pc, pv, saved) != nil {
		t.Error("a table of an MCP tool offers nothing")
	}
}
