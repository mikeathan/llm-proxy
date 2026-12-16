package sources

import (
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// movie is one item shaped like Jellyfin's, heavy with media streams, so a handful fill a chat's limit (vertex, 2026-12-03).
func movie(i int) map[string]any {
	streams := make([]any, 12)
	for s := range streams {
		streams[s] = map[string]any{"Codec": "subrip", "Language": "eng", "LocalizedDefault": "Default", "Index": s, "IsExternal": false}
	}
	item := map[string]any{"Name": fmt.Sprintf("Movie %d", i), "ProductionYear": 2000.0 + float64(i), "Id": strings.Repeat("a", 32), "MediaStreams": streams,
		"Overview": strings.Repeat("a long synopsis ", 8), "Path": "x", "odd.key": "dot", "a[0]": "bracket"}
	// A real item has dozens of plain fields; those sorting before the useful ones must not crowd them out.
	for _, k := range []string{"CanDelete", "CanDownload", "Container", "CriticRating", "DateLike", "DisplayPreferencesId", "Etag", "HasSubtitles", "IsFolder", "LocationType", "MediaType", "PlayAccessKind", "SortKey", "Type"} {
		item[k] = true
	}
	return item
}

func TestToolText_FitsTheChat(t *testing.T) {
	items := make([]any, 50)
	for i := range items {
		items[i] = movie(i)
	}
	names := make([]any, 2000)
	for i := range names {
		names[i] = fmt.Sprintf("A long movie title number %d", i)
	}
	wide := map[string]any{}
	for i := range 200 {
		wide[fmt.Sprintf("key%03d", i)] = strings.Repeat("x", 40)
	}
	at := time.Date(2026, 12, 3, 16, 31, 0, 0, time.UTC)
	cases := []struct {
		name    string
		reading Reading
		limit   int
		want    []string // in the text
		check   func(t *testing.T, out map[string]any)
	}{
		{name: "small answers go whole", reading: Reading{Source: "jf", Read: "counts", Body: map[string]any{"MovieCount": 12.0}}, limit: 3000,
			check: func(t *testing.T, out map[string]any) {
				if out["note"] != nil || out["answer"].(map[string]any)["MovieCount"] != 12.0 {
					t.Errorf("a small answer is unchanged: %v", out)
				}
			}},
		{name: "a large list keeps whole items and its count", reading: Reading{Source: "jf", Read: "movies", Body: map[string]any{"Items": items, "TotalRecordCount": 50.0}}, limit: 3000,
			want: []string{"of 50 items of Items", stacksdk.ProposeSourceTool, "Do not fetch this address another way", "pick_examples", stacksdk.DraftFixRule},
			check: func(t *testing.T, out map[string]any) {
				answer := out["answer"].(map[string]any)
				kept := answer["Items"].([]any)
				if len(kept) == 0 || len(kept) == 50 || answer["TotalRecordCount"] != 50.0 {
					t.Errorf("kept %d items, total %v", len(kept), answer["TotalRecordCount"])
				}
				if !strings.HasPrefix(out["shown"].(string), fmt.Sprint(len(kept))+" of 50") {
					t.Errorf("shown names what was kept: %v", out["shown"])
				}
				// The paths to pick come from the items' own plain fields, so the model's offer is exact for any source; a nested list is no pick.
				examples, _ := out["pick_examples"].([]any)
				for _, want := range []any{"Items[*].Name", "Items[*].ProductionYear"} {
					if !slices.Contains(examples, want) {
						t.Errorf("pick_examples lacks %v (labels rank first, past the fields that sort before them): %v", want, examples)
					}
				}
				for _, bad := range []any{"Items[*].MediaStreams", "Items[*].Overview", "Items[*].odd.key", "Items[*].a[0]"} {
					if slices.Contains(examples, bad) {
						t.Errorf("pick_examples offers %v, which is no plain field or no valid path: %v", bad, examples)
					}
				}
				if len(examples) > maxPickExamples {
					t.Errorf("too many examples: %d", len(examples))
				}
			}},
		{name: "a picked list is shortened the same way", reading: Reading{Source: "jf", Read: "names", Values: []Value{{Label: "Names", Value: names}, {Label: "Total", Value: 2000.0}}}, limit: 3000,
			want: []string{"of 2000 items of Names"}},
		{name: "an answer with no list names its keys", reading: Reading{Source: "jf", Read: "info", Body: wide}, limit: 3000,
			want: []string{"no list to shorten", "key000"}},
		{name: "a long text keeps its start", reading: Reading{Source: "jf", Read: "log", Body: strings.Repeat("line\n", 5000)}, limit: 3000,
			want: []string{"only its start is shown", "line"}},
		{name: "no limit means the stack's own bound", reading: Reading{Source: "jf", Read: "movies", Body: map[string]any{"Items": items[:30]}}, limit: 0,
			check: func(t *testing.T, out map[string]any) {
				if out["note"] != nil {
					t.Errorf("30 movies fit in %d bytes: %v", maxRawBytes, out["shown"])
				}
			}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			tc.reading.FetchedAt = at
			text := tc.reading.ToolText(tc.limit)
			if tc.limit > 0 && len(text) > tc.limit {
				t.Fatalf("%d characters, limit %d", len(text), tc.limit)
			}
			var out map[string]any
			if err := json.Unmarshal([]byte(text), &out); err != nil {
				t.Fatalf("the answer is always whole JSON: %v\n%s", err, text)
			}
			for _, w := range tc.want {
				if !strings.Contains(text, w) {
					t.Errorf("missing %q in %s", w, text)
				}
			}
			if tc.check != nil {
				tc.check(t, out)
			}
		})
	}
}

// A cut list is a sample: the model wrote the rest of a 99-film list from memory when it saw 27 rows (vertex, 2026-12-04), so a big window does not
// show more than maxCutSample items either, and the count and the note say it is not the list.
func TestToolText_ACutListIsASample(t *testing.T) {
	items := make([]any, 99)
	for i := range items {
		items[i] = movie(i)
	}
	text := (Reading{Source: "jf", Read: "movies", FetchedAt: time.Now(), Body: map[string]any{"Items": items}}).ToolText(60000)
	var out map[string]any
	if err := json.Unmarshal([]byte(text), &out); err != nil {
		t.Fatal(err)
	}
	if got := len(out["answer"].(map[string]any)["Items"].([]any)); got == 0 || got > maxCutSample {
		t.Errorf("a cut list shows %d items, want 1 to %d", got, maxCutSample)
	}
	if !strings.HasPrefix(out["shown"].(string), fmt.Sprint(maxCutSample)+" of 99") || !strings.Contains(out["note"].(string), "never write the rest of it from memory") {
		t.Errorf("shown and note: %v / %v", out["shown"], out["note"])
	}
}

// Fit says whether the answer was cut, so a caller can remember that a read needs picked values.
func TestReading_FitSaysWhetherItCut(t *testing.T) {
	items := make([]any, 50)
	for i := range items {
		items[i] = movie(i)
	}
	big := Reading{Source: "jf", Read: "movies", Body: map[string]any{"Items": items}}
	if _, cut := big.Fit(3000); !cut {
		t.Error("a large answer is cut")
	}
	if text, cut := big.Fit(3000); text != big.ToolText(3000) || !cut {
		t.Error("ToolText is the text Fit gives")
	}
	if _, cut := (Reading{Source: "jf", Read: "n", Body: map[string]any{"N": 1.0}}).Fit(3000); cut {
		t.Error("a small answer is not cut")
	}
}

// The cut-answer notes and the missing-read advice draft in the same reply, never after a yes (ADR-0106).
func TestNotes_DraftWithoutAskingFirst(t *testing.T) {
	if !strings.Contains(noReadFits, "asks this service for something") {
		t.Errorf("the missing-read rule is for this service's questions only, or it drafts for an unrelated one: %q", noReadFits)
	}
	for name, text := range map[string]string{"list": listCutNote, "shape": shapeCutNote, "text": textCutNote, "no read fits": noReadFits} {
		if !strings.Contains(text, stacksdk.DraftFixRule) || strings.Contains(text, "says yes") {
			t.Errorf("%s note must carry the shared draft rule and not wait for a yes: %q", name, text)
		}
	}
}

// A card reads the whole answer beside the picked values, so a piece can point into it (ADR-0147); the chat's text never carries it.
func TestReading_CardTextKeepsTheAnswer(t *testing.T) {
	days := make([]any, 7)
	for i := range days {
		days[i] = map[string]any{"calendarDate": fmt.Sprintf("2026-12-%02d", 10+i), "totalSteps": float64(1000 * i), "note": strings.Repeat("x", 12*1024)}
	}
	picked := Reading{Source: "garmin", Read: "week", Body: days, Values: []Value{{Label: "Steps", Value: 6000.0}}}

	var card map[string]any
	if err := json.Unmarshal([]byte(picked.CardText()), &card); err != nil {
		t.Fatalf("card text is not JSON: %v", err)
	}
	if got, _ := card["answer"].([]any); len(got) != 7 {
		t.Fatalf("card text answer = %v items, want the whole list of 7 (it is over the chat's 64 KiB bound)", len(got))
	}
	if vals, _ := card["values"].([]any); len(vals) != 1 {
		t.Fatalf("card text values = %v, want the picked value kept", card["values"])
	}
	if chat := picked.ToolText(0); strings.Contains(chat, `"answer"`) {
		t.Fatalf("the chat's text of a read with picked values carries the answer: %.120s", chat)
	}
}
