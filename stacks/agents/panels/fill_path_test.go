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
