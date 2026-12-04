package sources

import (
	"encoding/json"
	"fmt"
	"strings"
	"testing"
)

// jellyfinBody is an answer shaped like Jellyfin's: an item with no rating or runtime has no such key at all (vertex, 2026-12-04).
func jellyfinBody(n int, unrated map[int]bool) map[string]any {
	items := make([]any, n)
	for i := range items {
		it := map[string]any{"Name": fmt.Sprintf("Movie %d", i), "ProductionYear": 2000.0 + float64(i)}
		if !unrated[i] {
			it["CommunityRating"] = float64(i) / 10
		}
		items[i] = it
	}
	return map[string]any{"Items": items, "TotalRecordCount": float64(n)}
}

var movieFields = []Field{
	{Label: "Title", Path: "Items[*].Name"}, {Label: "Year", Path: "Items[*].ProductionYear"},
	{Label: "Rating", Path: "Items[*].CommunityRating"}, {Label: "Total", Path: "TotalRecordCount"},
}

func readingOf(body any, fields []Field) Reading {
	r := Reading{Source: "jf", Read: "movies", Body: body}
	for _, f := range fields {
		r.Values = append(r.Values, pickValue(body, f))
	}
	r.Rows = buildRows(body, fields, r.Values)
	return r
}

func TestRows_AMissingValueStaysInItsRow(t *testing.T) {
	r := readingOf(jellyfinBody(5, map[int]bool{1: true}), movieFields)
	text := r.ToolText(20000) // the chat's text
	var out struct {
		Rows   []map[string]any `json:"rows"`
		Values []Value          `json:"values"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) != 5 {
		t.Fatalf("one row for each item: %s", text)
	}
	if v, present := out.Rows[1]["Rating"]; !present || v != nil {
		t.Errorf("the unrated movie keeps its row with a null rating: %v", out.Rows[1])
	}
	if out.Rows[2]["Title"] != "Movie 2" || out.Rows[2]["Rating"] != 0.2 {
		t.Errorf("a later row is still its own movie's: %v", out.Rows[2])
	}
	if len(out.Values) != 1 || out.Values[0].Label != "Total" { // the chat's text: no copy of the listed fields beside the rows
		t.Errorf("a field outside the list stays a value: %v", out.Values)
	}
	if !strings.Contains(text, `"Title":"Movie 0","Year":2000,"Rating":0`) {
		t.Errorf("a row keeps the read's order of fields: %s", text)
	}
}

// A panel reads a source without the chat's limit and walks the text with paths such as values[0].value: every field must stay under values,
// as saved panels have it, and rows ride beside them (a panel can walk rows[*].Title and never lose its place).
func TestRows_APanelStillFindsEveryFieldUnderValues(t *testing.T) {
	r := readingOf(jellyfinBody(5, map[int]bool{1: true}), movieFields)
	var out struct {
		Rows   []map[string]any `json:"rows"`
		Values []Value          `json:"values"`
	}
	if err := json.Unmarshal([]byte(r.ToolText(0)), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Values) != len(movieFields) || out.Values[0].Label != "Title" || len(out.Values[0].Value.([]any)) != 5 || len(out.Values[2].Value.([]any)) != 4 {
		t.Errorf("a panel keeps the values of every field as the picker gave them: %v", out.Values)
	}
	if len(out.Rows) != 5 {
		t.Errorf("rows ride beside the values: %d", len(out.Rows))
	}
}

func TestRows_ACutKeepsWholeRows(t *testing.T) {
	r := readingOf(jellyfinBody(400, map[int]bool{3: true, 200: true}), movieFields)
	text, cut := r.Fit(3000)
	if !cut || len(text) > 3000 {
		t.Fatalf("the answer is cut to fit: cut=%v len=%d", cut, len(text))
	}
	var out struct {
		Rows  []map[string]any `json:"rows"`
		Shown string           `json:"shown"`
		Note  string           `json:"note"`
	}
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Rows) == 0 || len(out.Rows) >= 400 || !strings.Contains(out.Shown, fmt.Sprintf("%d of 400 items of rows", len(out.Rows))) {
		t.Errorf("shown says how many rows are kept: %d, %q", len(out.Rows), out.Shown)
	}
	for i, row := range out.Rows {
		if row["Title"] != fmt.Sprintf("Movie %d", i) || len(row) != 3 {
			t.Fatalf("every kept row is whole and in place: %d %v", i, row)
		}
	}
	if out.Note == "" {
		t.Error("a cut answer says what to do next")
	}
}

func TestRows_NotMadeWhenTheFieldsDoNotShareAList(t *testing.T) {
	body := map[string]any{"Items": []any{map[string]any{"Name": "a"}}, "Other": []any{map[string]any{"Name": "b"}}, "TotalRecordCount": 1.0}
	for name, fields := range map[string][]Field{
		"one field of a list": {{Label: "Title", Path: "Items[*].Name"}, {Label: "Total", Path: "TotalRecordCount"}},
		"two lists":           {{Label: "A", Path: "Items[*].Name"}, {Label: "B", Path: "Other[*].Name"}},
		"a nested list":       {{Label: "A", Path: "Items[*].Tags[*].Name"}, {Label: "B", Path: "Items[*].Tags[*].Id"}},
		"a position, not [*]": {{Label: "A", Path: "Items[0].Name"}, {Label: "B", Path: "Items[0].Id"}},
	} {
		if r := readingOf(body, fields); r.Rows != nil {
			t.Errorf("%s: no rows expected, got %v", name, r.Rows)
		}
	}
}

func TestRows_TwoFieldsWithOneLabelKeepBothValues(t *testing.T) {
	fields := []Field{{Label: "Value", Path: "Items[*].Name"}, {Label: "Value", Path: "Items[*].ProductionYear"}}
	text := readingOf(jellyfinBody(1, nil), fields).ToolText(20000)
	if !strings.Contains(text, `"rows":[{"Value":"Movie 0","Value 2":2000}]`) {
		t.Errorf("a repeated label is numbered so no key is lost: %s", text)
	}
}

func TestRows_UnitsRideBesideTheRows(t *testing.T) {
	fields := []Field{{Label: "Title", Path: "Items[*].Name"}, {Label: "Runtime", Path: "Items[*].ProductionYear", Unit: "films"}, {Label: "Length", Path: "Items[*].ProductionYear", Unit: "ticks"}}
	text := readingOf(jellyfinBody(2, nil), fields).ToolText(20000)
	if !strings.Contains(text, `"units":{"Length":"s","Runtime":"films"}`) {
		t.Errorf("a field's unit is kept, a time or a size as the seconds or bytes it was read in: %s", text)
	}
}
