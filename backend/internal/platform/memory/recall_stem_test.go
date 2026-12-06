package memory

import (
	"context"
	"testing"
)

// The index stems words (porter): "one" becomes "on", which is in every fact that says "on screen" or "on change". A chat
// question that merely holds "one" must not recall those facts (live case on vertex, 2026-12-06: "What is a wiki, in one
// sentence?" recalled two garden-sensor facts and counted them as used).
func TestStoreRecallQuery_DropsWordsThatStemToAStopWord(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seed := map[string]string{
		"garden":   "Garden temperature is shown on the Home dashboard, which refreshes on screen rather than in chat.",
		"readings": "Sensor readings are sparse (reported on change), so ask for the last 24 hours.",
		"fuel":     "Nearest forecourts are RONTEC Woodbank and Tesco Abbeydale.",
	}
	ids := map[string]int64{}
	for k, content := range seed {
		id, err := s.Insert(ctx, NewEntry{WorkspaceID: "ws", MemoryType: LongTerm, Title: k, Content: content, Source: "test"})
		if err != nil {
			t.Fatal(err)
		}
		ids[k] = id
	}
	recall := func(message string) []int64 {
		q, err := s.RecallQueryFor(ctx, message)
		if err != nil {
			t.Fatal(err)
		}
		if q == "" {
			return nil
		}
		got, err := s.Search(ctx, "ws", q, 3, SearchOption{SearchAllWorkspaces: true})
		if err != nil {
			t.Fatal(err)
		}
		var out []int64
		for _, e := range got {
			out = append(out, e.ID)
		}
		return out
	}
	for _, tc := range []struct {
		name, message string
		want          []int64
	}{
		{"generic question with 'one' recalls nothing", "What is a wiki, in one sentence?", nil},
		{"plural 'ones' stems to the same stop word", "Which ones are broken?", nil},
		{"a topical single word still recalls", "Which forecourts are near my house?", []int64{ids["fuel"]}},
		{"a topical word beside 'one' still recalls", "Tell me one thing about the garden", []int64{ids["garden"]}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := recall(tc.message)
			if len(got) != len(tc.want) || (len(got) > 0 && got[0] != tc.want[0]) {
				t.Errorf("recall for %q = %v, want %v", tc.message, got, tc.want)
			}
		})
	}
}
