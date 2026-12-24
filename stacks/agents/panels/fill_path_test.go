package panels

import (
	"strings"
	"testing"
)

func TestFillPath_FindsThePathInsideTheAnswersEnvelope(t *testing.T) {
	const body = `{"source":"s","answer":{"items":[{"name":"a","deep":{"n":1}}],"disk":{"free":3,"name":"x"},"net":{"name":"y"}}}`
	for name, c := range map[string]struct{ path, want string }{
		"inside the envelope":        {"items", "answer.items"},
		"an item of it":              {"items[0].name", "answer.items[0].name"},
		"each of them":               {"items[*].name", "answer.items[*].name"},
		"two levels down":            {"free", "answer.disk.free"},
		"a path that reads is as is": {"answer.items", "answer.items"},
		"two places end so":          {"name", "name"},
		"only inside a list":         {"n", "n"},
		"nowhere":                    {"films", "films"},
		"no path":                    {"", ""},
		"no path at all":             {"a[[", "a[["},
	} {
		if got := FillPath(t.Context(), says(body), Piece{Kind: KindNumber, Path: c.path}); got.Path != c.want {
			t.Errorf("%s: %q, want %q", name, got.Path, c.want)
		}
	}
}

func TestFillColumns_SaysWhyThereAreNone(t *testing.T) {
	for name, c := range map[string]struct{ body, path, columns, problem string }{
		"the rows' keys":       {`{"rows":[{"b":1,"name":"x"}]}`, "rows", "name b", ""},
		"nothing at the path":  {`{"rows":[{"b":1}]}`, "films", "", `the answer has nothing at "films"; it has: rows`},
		"no list":              {`{"rows":7}`, "rows", "", `the answer at "rows" is not a list`},
		"an empty list":        {`{"rows":[]}`, "rows", "", `the list at "rows" is empty now, so its columns must be named`},
		"rows without a value": {`{"rows":[[1],[2]]}`, "rows", "", `the rows at "rows" have no keys to make columns of: use a list`},
	} {
		got, problem := FillColumns(t.Context(), says(c.body), Piece{Kind: KindTable, Path: c.path})
		var cols []string
		for _, col := range got.Columns {
			cols = append(cols, col.Path)
		}
		if strings.Join(cols, " ") != c.columns || problem != c.problem {
			t.Errorf("%s: %v %q", name, cols, problem)
		}
	}
}

// conv_20261223201436: a table of condition, temperature and rain_chance with no path. Only the hours have all three.
func TestFillPath_ATableWithoutAPathReadsTheOneListWithItsColumns(t *testing.T) {
	const weather = `{"days":[{"date":"d","condition":"rain","high":9}],"hours":[{"time":"t","condition":"rain","temperature":8}]}`
	table := func(cols ...string) Piece {
		pc := Piece{Kind: KindTable, Tool: "x"}
		for _, c := range cols {
			pc.Columns = append(pc.Columns, Column{Label: c, Path: c})
		}
		return pc
	}
	for name, c := range map[string]struct {
		answer string
		pc     Piece
		want   string
	}{
		"one list has them":     {weather, table("condition", "temperature"), "hours"},
		"both lists have it":    {weather, table("condition"), ""},
		"none has all of them":  {weather, table("high", "temperature"), ""},
		"the answer is a list":  {`[{"condition":"rain"}]`, table("condition"), ""},
		"a list with no rows":   {`{"hours":[]}`, table("condition"), ""},
		"a table names nothing": {weather, table(), ""},
	} {
		if got := FillPath(t.Context(), says(c.answer), c.pc).Path; got != c.want {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
