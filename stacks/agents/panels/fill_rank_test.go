package panels

import (
	"strings"
	"testing"
)

// A rank column is dropped only when rows were seen without one: an empty list or a tool that failed says nothing about its rows.
func TestDropRank_OnlyWhereTheRowsShowThereIsNone(t *testing.T) {
	columns := []Column{{Label: "Rank", Path: "rank"}, {Label: "Film", Path: "name"}}
	for name, c := range map[string]struct {
		body, sort string
		dropped    bool
	}{
		"no row has one":   {`{"items":[{"name":"a","n":2},{"name":"b","n":1}]}`, "-n", true},
		"one row has one":  {`{"items":[{"name":"a","n":2},{"name":"b","n":1,"rank":4}]}`, "-n", false},
		"no rows now":      {`{"items":[]}`, "-n", false},
		"no list there":    {`{"films":3}`, "-n", false},
		"rows in no order": {`{"items":[{"name":"a","n":2}]}`, "", false},
	} {
		got, note := DropRank(t.Context(), says(c.body), Piece{Kind: KindTable, Path: "items", Sort: c.sort, Columns: columns})
		if dropped := len(got.Columns) == 1; dropped != c.dropped || dropped != (note != "") {
			t.Errorf("%s: %+v %q", name, got.Columns, note)
		}
	}
	// A column that is missing under any other name is the draft's fault to hear about, not ours to hide.
	other := Piece{Kind: KindTable, Path: "items", Sort: "-n", Columns: []Column{{Label: "Year", Path: "year"}, {Label: "Film", Path: "name"}}}
	if got, note := DropRank(t.Context(), says(`{"items":[{"name":"a","n":2}]}`), other); len(got.Columns) != 2 || note != "" {
		t.Errorf("%+v %q", got.Columns, note)
	}
}

func TestFillEnd_ATopSaysWhichEndItKeeps(t *testing.T) {
	for name, c := range map[string]struct {
		sort, want string
		top        int
		refused    bool
	}{
		"largest":            {"-n", "-n", 5, false},
		"smallest":           {"+n", "n", 5, false},
		"not said":           {"n", "n", 5, true},
		"all rows in order":  {"n", "n", 0, false},
		"a top as they came": {"", "", 5, false},
	} {
		got, problem := FillEnd(Piece{Sort: c.sort, Top: c.top})
		if got.Sort != c.want || (problem != "") != c.refused || c.refused && !strings.Contains(problem, `"-n" for the largest first or "+n" for the smallest`) {
			t.Errorf("%s: %q %q", name, got.Sort, problem)
		}
	}
}
