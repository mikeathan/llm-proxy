package panels

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
	"time"
)

// drawnOf is one piece drawn from an answer, as a refresh draws it.
func drawnOf(t *testing.T, pc Piece, answer string) PieceView {
	t.Helper()
	pc.Tool, pc.Title = tool, "x"
	if err := (Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{pc}}).Validate(offered); err != nil {
		t.Fatalf("%+v: %v", pc, err)
	}
	v := Resolve(t.Context(), Panel{Pieces: []Piece{pc}}, says(answer), time.Now()).Pieces[0]
	if _, err := json.Marshal(v); err != nil {
		t.Fatalf("a view must always be written: %v", err)
	}
	return v
}

func firstCells(v PieceView) string {
	var out []string
	for _, r := range v.Rows {
		out = append(out, r[0])
	}
	for _, it := range v.Items {
		out = append(out, it.Label)
	}
	return strings.Join(out, " ")
}

func TestSort_OrdersRowsByWhatTheirValuesAre(t *testing.T) {
	for name, c := range map[string]struct {
		rows, sort, want, note string
		top                    int
	}{
		"smallest first":             {rows: `[{"n":"a","v":3},{"n":"b","v":1},{"n":"c","v":2}]`, sort: "v", want: "b c a"},
		"largest first":              {rows: `[{"n":"a","v":3},{"n":"b","v":1},{"n":"c","v":2}]`, sort: "-v", want: "a c b"},
		"numbers written as text":    {rows: `[{"n":"a","v":"9"},{"n":"b","v":"10"},{"n":"c","v":"N/A"}]`, sort: "-v", want: "b a c", note: "1 of 3 rows has nothing to sort by and is last."},
		"titles that hold a number":  {rows: `[{"n":"M"},{"n":"1917"},{"n":"alien"},{"n":"300"}]`, sort: "n", want: "1917 300 alien M"},
		"titles, last first":         {rows: `[{"n":"M"},{"n":"1917"},{"n":"alien"}]`, sort: "-n", want: "M alien 1917"},
		"times with other offsets":   {rows: `[{"n":"a","v":"2026-10-25T02:30:00+01:00"},{"n":"b","v":"2026-10-25T02:10:00Z"}]`, sort: "-v", want: "b a"},
		"ties keep their order":      {rows: `[{"n":"a","v":1},{"n":"b","v":2},{"n":"c","v":1},{"n":"d","v":2}]`, sort: "-v", want: "b d a c"},
		"nothing sorts as smallest":  {rows: `[{"n":"a","v":null},{"n":"b"},{"n":"c","v":-5},{"n":"d","v":""}]`, sort: "v", want: "c a b d", note: "3 of 4 rows have nothing to sort by and are last."},
		"text among numbers is last": {rows: `[{"n":"a","v":"many"},{"n":"b","v":1},{"n":"c","v":2}]`, sort: "-v", want: "c b a", note: "1 of 3 rows has nothing to sort by and is last."},
		"only the first":             {rows: `[{"n":"a","v":3},{"n":"b","v":1},{"n":"c","v":2}]`, sort: "-v", top: 2, want: "a c"},
		"more than there are":        {rows: `[{"n":"a","v":3},{"n":"b","v":1}]`, sort: "v", top: 50, want: "b a"},
		"the first as they came":     {rows: `[{"n":"c"},{"n":"a"},{"n":"b"}]`, top: 2, want: "c a", note: "The first 2 of 3 rows, in the order they came."},
		"a value inside the row":     {rows: `[{"n":"a","d":{"v":1}},{"n":"b","d":{"v":2}}]`, sort: "-d.v", want: "b a"},
		"no rows":                    {rows: `[]`, sort: "-v", top: 5, want: ""},
	} {
		table := Piece{Kind: KindTable, Path: "rows", Columns: []Column{{Label: "N", Path: "n"}}, Sort: c.sort, Top: c.top}
		list := Piece{Kind: KindList, Path: "rows", Label: "n", Sort: c.sort, Top: c.top}
		for _, pc := range []Piece{table, list} {
			v := drawnOf(t, pc, `{"rows":`+c.rows+`}`)
			if got := firstCells(v); got != c.want || v.Problem != "" || v.Note != c.note || v.More != 0 {
				t.Errorf("%s, %s: %q (note %q, problem %q, more %d), want %q (note %q)", name, pc.Kind, got, v.Note, v.Problem, v.More, c.want, c.note)
			}
		}
	}
}

func TestSort_ReachesEveryKindOfList(t *testing.T) {
	v := drawnOf(t, Piece{Kind: KindChart, Path: "rows", X: "n", Value: "v", Sort: "-v", Top: 2}, `{"rows":[{"n":"a","v":3},{"n":"b","v":1},{"n":"c","v":9}]}`)
	if len(v.Points) != 2 || v.Points[0].X != "c" || v.Points[1].X != "a" {
		t.Errorf("chart: %+v", v.Points)
	}
	if v := drawnOf(t, Piece{Kind: KindList, Sort: "-value", Top: 2}, `[3,10,7]`); firstCells(v) != "10 7" {
		t.Errorf("a list of plain numbers is sorted by its items: %+v", v)
	}
	// The whole list is ranked, not the part a card has room for.
	rows := make([]map[string]int, MaxTableRows+20)
	for i := range rows {
		rows[i] = map[string]int{"n": i}
	}
	raw, _ := json.Marshal(rows)
	if v := drawnOf(t, Piece{Kind: KindTable, Columns: []Column{{Label: "N", Path: "n"}}, Sort: "-n", Top: 1}, string(raw)); firstCells(v) != "519" {
		t.Errorf("the largest is in the rows a table cuts: %+v", v.Rows)
	}
	if v := drawnOf(t, Piece{Kind: KindTable, Columns: []Column{{Label: "N", Path: "n"}}, Sort: "-n"}, string(raw)); v.More != 20 {
		t.Errorf("a sorted table still says what it left out: %d", v.More)
	}
}

func TestSort_LeavesTheAnswerAsItWas(t *testing.T) {
	rows := Piece{Kind: KindTable, Title: "a", Tool: tool, Path: "rows", Columns: []Column{{Label: "N", Path: "n"}}}
	ranked := rows
	ranked.Sort = "-n"
	v := Resolve(t.Context(), Panel{Pieces: []Piece{ranked, rows}}, says(`{"rows":[{"n":1},{"n":2}]}`), time.Now())
	if firstCells(v.Pieces[0]) != "2 1" || firstCells(v.Pieces[1]) != "1 2" {
		t.Errorf("two pieces share one answer: %+v", v.Pieces)
	}
}

func TestTotal_CountsWhatTheRowsHoldAndSaysWhatIsLeftOut(t *testing.T) {
	const rows = `{"rows":[{"n":"a","v":4},{"n":"b","v":"6"},{"n":"c","v":null},{"n":"d"},{"n":"e","v":"12 films"}]}`
	const left = "3 of 5 rows have no number and are left out."
	num := func(f float64) *float64 { return &f }
	for name, c := range map[string]struct {
		piece     Piece
		answer    string
		want      *float64
		note, prb string
	}{
		"sum":                  {piece: Piece{Total: TotalSum, Value: "v"}, answer: rows, want: num(10), note: left},
		"average":              {piece: Piece{Total: TotalAvg, Value: "v"}, answer: rows, want: num(5), note: left},
		"smallest":             {piece: Piece{Total: TotalMin, Value: "v"}, answer: rows, want: num(4), note: left},
		"largest":              {piece: Piece{Total: TotalMax, Value: "v"}, answer: rows, want: num(6), note: left},
		"count is of the rows": {piece: Piece{Total: TotalCount}, answer: rows, want: num(5)},
		"below zero":           {piece: Piece{Total: TotalMax, Value: "v"}, answer: `{"rows":[{"v":-3},{"v":-1}]}`, want: num(-1)},
		"decimals add up":      {piece: Piece{Total: TotalSum, Value: "v"}, answer: `{"rows":[{"v":0.1},{"v":0.2}]}`, want: num(0.3)},
		"of the largest two":   {piece: Piece{Total: TotalSum, Value: "v", Sort: "-v", Top: 2}, answer: `{"rows":[{"v":1},{"v":5},{"v":3}]}`, want: num(8), note: "Of the first 2 of 3 rows."},
		"sum of no rows":       {piece: Piece{Total: TotalSum, Value: "v"}, answer: `{"rows":[]}`, want: num(0)},
		"count of no rows":     {piece: Piece{Total: TotalCount}, answer: `{"rows":[]}`, want: num(0)},
		"average of no rows":   {piece: Piece{Total: TotalAvg, Value: "v"}, answer: `{"rows":[]}`, note: "The list is empty."},
		"no row has a number":  {piece: Piece{Total: TotalSum, Value: "w"}, answer: rows, prb: `no row has a number at "w"; the rows have the keys n, v`},
		"not a list":           {piece: Piece{Total: TotalSum, Value: "v"}, answer: `{"rows":7}`, prb: `the answer at "rows" is not a list`},
		"too large to write":   {piece: Piece{Total: TotalSum, Value: "v"}, answer: `{"rows":[{"v":1e308},{"v":1e308}]}`, prb: "the total is too large to show"},
		"two units":            {piece: Piece{Total: TotalSum, Value: "value"}, answer: `{"rows":[{"value":1,"unit":"GB"},{"value":900,"unit":"MB"}]}`, prb: "the rows are in different units (GB, MB), so they have no total"},
	} {
		c.piece.Kind, c.piece.Path = KindNumber, "rows"
		v := drawnOf(t, c.piece, c.answer)
		same := v.Number == nil && c.want == nil || v.Number != nil && c.want != nil && *v.Number == *c.want
		if !same || v.Note != c.note || v.Problem != c.prb {
			t.Errorf("%s: number %v note %q problem %q", name, v.Number, v.Note, v.Problem)
		}
	}
	if v := drawnOf(t, Piece{Kind: KindNumber, Total: TotalSum}, `[1,2,3.5]`); v.Number == nil || *v.Number != 6.5 {
		t.Errorf("a list of plain numbers: %+v", v)
	}
}

func TestTotal_HasTheUnitOfWhatItAdds(t *testing.T) {
	total := func(kind Total, unit string) Piece {
		return Piece{Kind: KindNumber, Path: "rows", Value: "size", Total: kind, Unit: unit}
	}
	for name, c := range map[string]struct {
		piece       Piece
		answer      string
		value, unit string
	}{
		"the piece's":       {total(TotalSum, "GB"), `{"rows":[{"size":900},{"size":600}]}`, "1.5 TB", ""},
		"the answer's wins": {total(TotalSum, "GB"), `{"units":{"size":"MB"},"rows":[{"size":900},{"size":600}]}`, "1.5 GB", ""},
		"the rows' own":     {Piece{Kind: KindNumber, Path: "rows", Value: "value", Total: TotalSum}, `{"rows":[{"value":900,"unit":"MB"},{"value":600,"unit":"MB"}]}`, "1.5 GB", ""},
		"a count has none":  {total(TotalCount, "GB"), `{"units":{"size":"MB"},"rows":[{"size":900}]}`, "", ""},
		"any other unit":    {total(TotalMax, "°C"), `{"rows":[{"size":9}]}`, "", "°C"},
	} {
		if v := drawnOf(t, c.piece, c.answer); v.Value != c.value || v.Unit != c.unit || v.Problem != "" {
			t.Errorf("%s: %+v", name, v)
		}
	}
}

func TestSort_RowsInTwoUnitsAreNotRanked(t *testing.T) {
	pc := Piece{Kind: KindTable, Path: "rows", Columns: []Column{{Label: "V", Path: "value"}}, Sort: "-value"}
	if v := drawnOf(t, pc, `{"rows":[{"value":900,"unit":"MB"},{"value":2,"unit":"GB"}]}`); !strings.Contains(v.Problem, "different units (GB, MB)") {
		t.Errorf("900 MB is not more than 2 GB: %+v", v)
	}
}

func TestCheck_ASortNoRowHasIsRefusedWithTheKeysThereAre(t *testing.T) {
	pc := Piece{Kind: KindTable, Title: "x", Tool: tool, Path: "rows", Columns: []Column{{Label: "N", Path: "n"}}, Sort: "-plays", Top: 5}
	got := Check(t.Context(), Panel{Pieces: []Piece{pc}}, says(`{"rows":[{"n":"a","play_count":3}]}`), time.Now())
	if len(got) != 1 || got[0].Problem != `no row has anything at "plays" to sort by; the rows have the keys n, play_count` {
		t.Errorf("%+v", got)
	}
	if got := Check(t.Context(), Panel{Pieces: []Piece{pc}}, says(`{"rows":[]}`), time.Now()); len(got) != 0 {
		t.Errorf("a list that is empty now may be full later: %+v", got)
	}
}

func TestValidate_SortTopAndTotalOnlyWhereTheyMeanSomething(t *testing.T) {
	cols := []Column{{Label: "N", Path: "n"}}
	for name, c := range map[string]struct {
		piece Piece
		want  string
	}{
		"a total of a table":      {Piece{Kind: KindTable, Columns: cols, Total: TotalSum}, "only a number"},
		"a sorted text":           {Piece{Kind: KindText, Sort: "n"}, "sort and top"},
		"a sorted plain number":   {Piece{Kind: KindNumber, Sort: "n"}, "sort and top"},
		"an unknown total":        {Piece{Kind: KindNumber, Total: "median"}, "sum, avg, min, max, count"},
		"too many":                {Piece{Kind: KindTable, Columns: cols, Top: MaxTop + 1}, "1 to 50"},
		"below none":              {Piece{Kind: KindTable, Columns: cols, Top: -1}, "1 to 50"},
		"a sort that is no path":  {Piece{Kind: KindTable, Columns: cols, Sort: "-a[["}, "a[["},
		"a sort by nothing":       {Piece{Kind: KindTable, Columns: cols, Sort: "-"}, "sort"},
		"a total that is no path": {Piece{Kind: KindNumber, Total: TotalSum, Value: "a[["}, "a[["},
	} {
		c.piece.Title, c.piece.Tool = "x", tool
		err := Panel{ID: "x", Title: "x", Every: 60, Pieces: []Piece{c.piece}}.Validate(offered)
		if err == nil || !strings.Contains(err.Error(), c.want) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// A panel saved before there was a sort is written and read as it was.
func TestPiece_WithoutTheNewFieldsIsWrittenAsBefore(t *testing.T) {
	raw, err := json.Marshal(Piece{Kind: KindNumber, Title: "a", Tool: "t", Path: "n"})
	if err != nil || string(raw) != `{"kind":"number","title":"a","tool":"t","path":"n"}` {
		t.Errorf("%s %v", raw, err)
	}
	if !slices.Equal(Totals, []Total{TotalSum, TotalAvg, TotalMin, TotalMax, TotalCount}) {
		t.Error("the totals a model may name")
	}
}
