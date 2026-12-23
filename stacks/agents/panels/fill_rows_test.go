package panels

import (
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestFillPath_AnObjectAroundOneListIsThatList(t *testing.T) {
	for name, c := range map[string]struct {
		pc           Piece
		answer, want string
	}{
		"one list":             {Piece{Kind: KindTable, Path: "a"}, `{"a":{"n":1,"items":[{"x":1}]}}`, "a.items"},
		"one list deeper":      {Piece{Kind: KindList, Path: "a"}, `{"a":{"b":{"items":[1]}}}`, "a.b.items"},
		"in the envelope":      {Piece{Kind: KindChart, Path: "b"}, `{"a":{"b":{"items":[1]}}}`, "a.b.items"},
		"a total of its rows":  {Piece{Kind: KindNumber, Total: TotalCount, Path: "a"}, `{"a":{"items":[1]}}`, "a.items"},
		"two lists":            {Piece{Kind: KindTable, Path: "a"}, `{"a":{"items":[1],"others":[2]}}`, "a"},
		"an empty other list":  {Piece{Kind: KindTable, Path: "a"}, `{"a":{"items":[1],"errors":[]}}`, "a"},
		"a key no path writes": {Piece{Kind: KindTable, Path: "a"}, `{"a":{"x.y":[1]}}`, "a"},
		"a list already":       {Piece{Kind: KindTable, Path: "a"}, `{"a":[{"items":[1]}]}`, "a"},
		"a text of an object":  {Piece{Kind: KindText, Path: "a"}, `{"a":{"items":[1]}}`, "a"},
	} {
		if got := FillPath(t.Context(), says(c.answer), c.pc); got.Path != c.want {
			t.Errorf("%s: %q, want %q", name, got.Path, c.want)
		}
	}
}

func TestFillParts_APathOfOneRowIsTheRowsKey(t *testing.T) {
	const answer = `{"rows":[{"name":"a","in":{"name":"b"},"0":7,"n":1},{"name":"c","n":2}]}`
	for path, want := range map[string]string{
		"rows[0].name": "name", "rows[*].n": "n", "1.name": "name", "[0].n": "n", "rows.n": "n", "name": "name", "in.name": "in.name", "0": "0",
		"other[0].name": "other[0].name", "artist.name": "artist.name", "rows[0].nothing": "rows[0].nothing",
	} {
		pc := FillParts(t.Context(), says(answer), Piece{Kind: KindTable, Path: "rows", Columns: []Column{{Label: "x", Path: path}}})
		if pc.Columns[0].Path != want {
			t.Errorf("column %s: %s, want %s", path, pc.Columns[0].Path, want)
		}
		pc = FillParts(t.Context(), says(answer), Piece{Kind: KindList, Path: "rows", Label: path, Value: path})
		if pc.Label != want || pc.Value != want {
			t.Errorf("list %s: %s %s, want %s", path, pc.Label, pc.Value, want)
		}
	}
	columns := []Column{{Label: "x", Path: "rows[0].name"}}
	FillParts(t.Context(), says(answer), Piece{Kind: KindTable, Path: "rows", Columns: columns})
	if columns[0].Path != "rows[0].name" {
		t.Error("the draft it was given is not written to")
	}
}

// A row drawn as its own JSON is no reading, whatever made the list.
func TestCheck_AListOfRecordsNeedsALabel(t *testing.T) {
	for answer, bad := range map[string]bool{`{"rows":[{"a":{"b":1}}]}`: true, `{"rows":["one"]}`: false, `{"rows":[]}`: false, `{"rows":[[1,2]]}`: true} {
		var p Panel
		if err := json.Unmarshal([]byte(`{"title":"x","pieces":[{"kind":"list","title":"y","tool":"t","path":"rows"}]}`), &p); err != nil {
			t.Fatal(err)
		}
		if got := Check(t.Context(), p, says(answer), time.Now()); (len(got) > 0) != bad {
			t.Errorf("%s: %+v", answer, got)
		}
	}
}

func TestCheck_NamesOnlyListsAPathCanReach(t *testing.T) {
	p := Panel{Title: "x", Pieces: []Piece{{Kind: KindList, Title: "y", Tool: "t", Path: "nowhere"}}}
	got := Check(t.Context(), p, says(`{"a":{"x.y":[1],"items":[2]},"b":[3]}`), time.Now())
	if len(got) != 1 || !strings.HasSuffix(got[0].Problem, `the answer has a list at "a.items", "b"`) {
		t.Errorf("%+v", got)
	}
	if got := Check(t.Context(), p, says(`{"a":{"x.y":[1]}}`), time.Now()); len(got) != 1 || strings.Contains(got[0].Problem, "has a list") {
		t.Errorf("%+v", got)
	}
}
