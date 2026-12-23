package panels

import (
	"fmt"
	"strings"
	"testing"
)

func rankOutline(pieces []Piece) string {
	var out []string
	for _, p := range pieces {
		line := outline([]Piece{p})
		if p.Sort != "" || p.Top != 0 {
			line += fmt.Sprintf(" sort=%s top=%d", p.Sort, p.Top)
		}
		if p.Total != "" {
			line += fmt.Sprintf(" %s(%s) %s", p.Total, p.Value, p.Unit)
		}
		out = append(out, line)
	}
	return strings.Join(out, "\n")
}

const twoLists = `{"source":"s","films":[{"name":"a","play_count":3,"size_gb":1.5},{"name":"b","play_count":9,"size_gb":2}],"genres":[{"name":"g"}],"count":2}`

func TestCompose_RanksAndTotalsByTheNameOfAKey(t *testing.T) {
	const table = "table Films @films |name |play_count |size_gb"
	for name, c := range map[string]struct {
		answer, want, note, problem string
		r                           Recipe
	}{
		"the list that has the key": {r: Recipe{Sort: "-play_count", Top: 5}, want: table + " sort=-play_count top=5"},
		"named as a person would":   {r: Recipe{Sort: "-Play count", Top: 5}, want: table + " sort=-play_count top=5"},
		"smallest first":            {r: Recipe{Sort: "play_count"}, want: table + " sort=play_count top=0"},
		"only some columns":         {r: Recipe{Sort: "-play_count", Show: []string{"play_count"}}, want: "table Films @films |name |play_count sort=-play_count top=0"},
		"the first of every list":   {r: Recipe{Top: 1}, want: table + " sort= top=1\ntable Genres @genres |name sort= top=1"},
		"a sum of the named value":  {r: Recipe{Total: TotalSum, Show: []string{"size_gb"}}, want: "number Total size @films sum(size_gb) GB"},
		"two of them":               {r: Recipe{Total: TotalAvg, Show: []string{"size", "play_count"}}, want: "number Average size @films avg(size_gb) GB\nnumber Average play count @films avg(play_count) "},
		"how many rows":             {r: Recipe{Total: TotalCount, Show: []string{"films"}}, want: "number Number of films @films count() "},
		"a ranking with its total": {r: Recipe{Sort: "-size_gb", Top: 1, Total: TotalSum, Show: []string{"size_gb"}},
			want: "table Films @films |name |size_gb sort=-size_gb top=1\nnumber Total size @films sum(size_gb) GB", note: "The total is of all the rows, not only the first 1."},
		"the only number there is": {answer: `[{"name":"a","size_mb":3},{"name":"b","size_mb":4}]`, r: Recipe{Total: TotalSum}, want: "number Total size @ sum(size_mb) MB"},
		"a list of plain numbers":  {answer: `{"loads":[3,1,2]}`, r: Recipe{Total: TotalMax}, want: "number Largest loads @loads max() "},
		"a source's one picked list": {answer: `{"values":[{"label":"Sizes","value":[3,1,2],"unit":"GB"}]}`, r: Recipe{Sort: "-value", Top: 2},
			want: "list Sizes @values[0].value sort=-value top=2"},
		"a source's picked values": {answer: `{"values":[{"label":"A","value":3,"unit":"GB"},{"label":"B","value":4,"unit":"GB"}]}`, r: Recipe{Total: TotalSum},
			want: "number Total value @values sum(value) "},

		"two lists have it": {answer: `{"films":[{"size":1}],"music":[{"size":2}]}`, r: Recipe{Total: TotalSum, Show: []string{"size"}},
			want: "number Total films size @films sum(size) \nnumber Total music size @music sum(size) "},
		"a number is only a number": {r: Recipe{Piece: Piece{Kind: KindNumber}, Sort: "-size", Top: 1, Total: TotalSum, Show: []string{"size"}},
			want: "number Total size, first 1 @films sort=-size_gb top=1 sum(size_gb) GB"},

		"a name it lacks is no other one": {answer: `[{"name":"a","year":1990}]`, r: Recipe{Total: TotalSum, Show: []string{"weight"}},
			problem: `its rows have no number called "weight"; they have numbers at: year`},
		"a text is no other number": {answer: `[{"name":"a","year":1990}]`, r: Recipe{Total: TotalSum, Show: []string{"name"}},
			problem: `its rows have no number called "name"; they have numbers at: year`},
		"a list it lacks is not another": {answer: `{"items":[{"name":"a"}]}`, r: Recipe{Total: TotalCount, Show: []string{"horror"}},
			problem: `its answer has no list called "horror"; it has: items`},
		"no row has it":            {r: Recipe{Sort: "-plays"}, problem: `no list of its answer has "plays" in its rows; they have: films: name, play_count, size_gb; genres: name`},
		"several could be meant":   {r: Recipe{Total: TotalSum}, problem: "say in show which value to total; its rows have numbers at: play_count, size_gb"},
		"several lists to count":   {r: Recipe{Total: TotalCount}, problem: "say in show which list to count; its answer has: films, genres"},
		"text has no sum":          {r: Recipe{Total: TotalSum, Show: []string{"name"}}, problem: `its rows have no number called "name"; they have numbers at: play_count, size_gb`},
		"there is no list":         {answer: `{"cpu":3}`, r: Recipe{Sort: "-cpu"}, problem: "its answer has no list with rows, so there is nothing to sort, cut or total"},
		"two keys that read alike": {answer: `[{"play_count":1,"playCount":2}]`, r: Recipe{Sort: "-play count"}, problem: `no list of its answer has "play count" in its rows; they have: playCount, play_count`},
	} {
		if c.answer == "" {
			c.answer = twoLists
		}
		c.r.Piece.Tool = "t"
		b := Compose(t.Context(), says(c.answer), c.r)
		if got := rankOutline(b.Pieces); got != c.want || strings.Join(b.Notes, " ") != c.note {
			t.Errorf("%s:\ngot\n%s\nwant\n%s\nnotes %q problem %q", name, got, c.want, b.Notes, b.Problem)
		}
		if (c.problem == "") != (b.Problem == "") || c.problem != "" && !sameWords(b.Problem, c.problem) {
			t.Errorf("%s: problem %q, want %q", name, b.Problem, c.problem)
		}
	}
}

func sameWords(a, b string) bool {
	return strings.Join(strings.Fields(a), " ") == strings.Join(strings.Fields(b), " ")
}

// A value named in show that cannot be added up is said, beside the ones that can.
func TestCompose_ATotalSaysWhatItLeftOut(t *testing.T) {
	b := Compose(t.Context(), says(twoLists), Recipe{Piece: Piece{Tool: "t"}, Total: TotalSum, Show: []string{"name", "size_gb", "colour"}})
	if got := rankOutline(b.Pieces); got != "number Total size @films sum(size_gb) GB" || strings.Join(b.Notes, " ") != "No total of name: it holds no numbers." || strings.Join(b.Missing, " ") != "colour" {
		t.Errorf("%s %q %q", got, b.Notes, b.Missing)
	}
}

// The value a ranking is by is shown even in rows with more keys than a table has columns.
func TestCompose_TheRankedValueIsAlwaysAColumn(t *testing.T) {
	b := Compose(t.Context(), says(`[{"a":1,"b":1,"c":1,"d":1,"e":1,"f":1,"g":1,"h":1,"zz":2}]`), Recipe{Piece: Piece{Tool: "t"}, Sort: "-zz"})
	if len(b.Pieces) != 1 || len(b.Pieces[0].Columns) != maxColumns || b.Pieces[0].Columns[maxColumns-1].Path != "zz" {
		t.Errorf("%s %s", rankOutline(b.Pieces), b.Problem)
	}
}

func TestCompose_ASourcesPickedListIsShownByItsLabel(t *testing.T) {
	b := Compose(t.Context(), says(`{"values":[{"label":"Titles","value":["a","b"]},{"label":"Films","value":2}]}`), Recipe{Piece: Piece{Tool: "t"}})
	if got := outline(b.Pieces); got != "number Films @values[1].value\nlist Titles @values[0].value" {
		t.Errorf("%s %s", got, b.Problem)
	}
}

func TestFillChart_OneColumnIsItsValueAndMoreAreNot(t *testing.T) {
	const hours = `{"hours":[{"time":"1","sky":"rain","rain":2,"wind":3}]}`
	chart := func(value string, cols ...string) Piece {
		pc := Piece{Kind: KindChart, Path: "hours", X: "time", Value: value}
		for _, c := range cols {
			pc.Columns = append(pc.Columns, Column{Label: c, Path: c})
		}
		return pc
	}
	for name, c := range map[string]struct {
		piece  Piece
		answer string
		value  string
	}{
		"its one column":           {chart("", "rain"), hours, "rain"},
		"the value it has":         {chart("wind", "rain"), hours, "wind"},
		"the only number":          {chart(""), `{"hours":[{"time":"1","sky":"rain","rain":2}]}`, "rain"},
		"its x is not the value":   {Piece{Kind: KindChart, Path: "hours", X: "at"}, `{"hours":[{"at":1,"rain":2}]}`, "rain"},
		"two columns":              {chart("", "rain", "wind"), hours, ""},
		"two numbers, none chosen": {chart(""), hours, ""},
	} {
		got, problem := FillChart(t.Context(), says(c.answer), c.piece)
		if got.Value != c.value || (problem == "") != (c.value != "") {
			t.Errorf("%s: value %q problem %q", name, got.Value, problem)
		}
		if got.Value != "" && len(got.Columns) != 0 {
			t.Errorf("%s: a chart keeps no columns", name)
		}
		if problem != "" && !strings.Contains(problem, `"value"`) || problem != "" && !strings.Contains(problem, "rain, wind") {
			t.Errorf("%s: the refusal says what to write: %s", name, problem)
		}
	}
}

func TestFillRank_SettlesOnlyWhatCanMeanOneThing(t *testing.T) {
	for name, c := range map[string]struct{ in, want Piece }{
		"a loose sort":           {Piece{Kind: KindTable, Path: "films", Sort: "-Play count"}, Piece{Kind: KindTable, Path: "films", Sort: "-play_count"}},
		"each of the items":      {Piece{Kind: KindNumber, Path: "films[*].size_gb", Total: TotalSum}, Piece{Kind: KindNumber, Path: "films", Value: "size_gb", Total: TotalSum, Unit: "GB"}},
		"its own unit stays":     {Piece{Kind: KindNumber, Path: "films", Value: "size", Total: TotalMax, Unit: "GiB"}, Piece{Kind: KindNumber, Path: "films", Value: "size_gb", Total: TotalMax, Unit: "GiB"}},
		"a key no row has stays": {Piece{Kind: KindTable, Path: "films", Sort: "-plays"}, Piece{Kind: KindTable, Path: "films", Sort: "-plays"}},
		"a count has no value":   {Piece{Kind: KindNumber, Path: "films", Total: TotalCount}, Piece{Kind: KindNumber, Path: "films", Total: TotalCount}},
	} {
		if got := FillRank(t.Context(), says(twoLists), c.in); rankOutline([]Piece{got}) != rankOutline([]Piece{c.want}) || got.Unit != c.want.Unit {
			t.Errorf("%s: %+v", name, got)
		}
	}
}
