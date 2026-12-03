package sources

import (
	"encoding/json"
	"fmt"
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
	return map[string]any{"Name": fmt.Sprintf("Movie %d", i), "Id": strings.Repeat("a", 32), "MediaStreams": streams}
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
			want: []string{"of 50 items of Items", stacksdk.ProposeSourceTool, "do not fetch this address another way", "Items[*].Name"},
			check: func(t *testing.T, out map[string]any) {
				answer := out["answer"].(map[string]any)
				kept := answer["Items"].([]any)
				if len(kept) == 0 || len(kept) == 50 || answer["TotalRecordCount"] != 50.0 {
					t.Errorf("kept %d items, total %v", len(kept), answer["TotalRecordCount"])
				}
				if !strings.HasPrefix(out["shown"].(string), fmt.Sprint(len(kept))+" of 50") {
					t.Errorf("shown names what was kept: %v", out["shown"])
				}
			}},
		{name: "a picked list is shortened the same way", reading: Reading{Source: "jf", Read: "names", Values: []Value{{Label: "Names", Value: names}, {Label: "Total", Value: 2000.0}}}, limit: 3000,
			want: []string{"of 2000 items of Names"}},
		{name: "an answer with no list names its keys", reading: Reading{Source: "jf", Read: "info", Body: wide}, limit: 3000,
			want: []string{"no list to shorten", "key000"}},
		{name: "a long text keeps its start", reading: Reading{Source: "jf", Read: "log", Body: strings.Repeat("line\n", 5000)}, limit: 3000,
			want: []string{"only its start is shown", "line"}},
		{name: "no limit means the stack's own bound", reading: Reading{Source: "jf", Read: "movies", Body: map[string]any{"Items": items}}, limit: 0,
			check: func(t *testing.T, out map[string]any) {
				if out["note"] != nil {
					t.Errorf("50 movies fit in %d bytes: %v", maxRawBytes, out["shown"])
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
