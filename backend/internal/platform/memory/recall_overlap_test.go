package memory

import (
	"context"
	"testing"
)

// Recall OR-matches the question's words, so one shared word was enough to recall a fact: "12" in a date, "come" in
// "comes back empty". Live case on vertex, 2026-12-06 (v0.182.0): "What is 12 times 12?" recalled a sensor fact about
// "2026-12-05". A fact must be within one shared word of the best match.
func TestStoreRecallOverlap_KeepsFactsWithinOneWordOfTheBest(t *testing.T) {
	s := newTestStore(t)
	ctx := context.Background()
	seed := map[string]string{
		"sparse": "NodeHerder readings are sparse (reported in batches/on change), so time_scope \"2026-12-05 (Saturday)\" often comes back empty for slow sensors like attic and garden temperatures — use last_24_hours for the latest value.",
		"quirk":  "NodeHerder quirk: \"Attic smoke alarm\" in query_device resolves to the Attic alarm device instead; battery/linkquality metrics on the door sensors, garden sensor and Living room Dial currently return empty values.",
		"fuel":   "Fuel prices come from the forecourts near the home postcode.",
		"garden": "Garden temperature is shown on the Home dashboard garden panel.",
	}
	ids := map[string]int64{}
	for k, content := range seed {
		id, err := s.Insert(ctx, NewEntry{WorkspaceID: "ws", MemoryType: LongTerm, Title: k, Content: content, Source: "test"})
		if err != nil {
			t.Fatal(err)
		}
		ids[k] = id
	}
	recall := func(message string) map[int64]bool {
		q, err := s.RecallQueryFor(ctx, message)
		if err != nil {
			t.Fatal(err)
		}
		if q == "" {
			return map[int64]bool{}
		}
		found, err := s.Search(ctx, "ws", q, 9, SearchOption{SearchAllWorkspaces: true})
		if err != nil {
			t.Fatal(err)
		}
		kept, err := s.RecallOverlap(ctx, q, found)
		if err != nil {
			t.Fatal(err)
		}
		out := map[int64]bool{}
		for _, e := range kept {
			out[e.ID] = true
		}
		return out
	}
	// K1 of scripts/memory-search-eval.py: a question whose only matching fact shares one of its words must still find it. An
	// absolute two-word floor lost this and four more eval targets (K1, P2, P4, P5, P7), so the rule is relative to the best match.
	if _, err := s.Insert(ctx, NewEntry{WorkspaceID: "ws", MemoryType: LongTerm, Title: "logs", Content: "Log retention is 30 days.", Source: "test"}); err != nil {
		t.Fatal(err)
	}
	if got := recall("How long are logs kept?"); len(got) != 1 {
		t.Fatalf("the one fact that shares one word must stay: %v", got)
	}
	for _, tc := range []struct {
		name, message string
		want          []string
	}{
		{"a number shared with a date recalls nothing", "What is 12 times 12?", nil},
		{"one shared verb beside a three-word match is dropped", "Where do the fuel prices come from?", []string{"fuel"}},
		{"the garden facts that share the topic stay", "Where do I see my garden temperature?", []string{"garden", "sparse", "quirk"}},
		{"a one-word question keeps every fact with the word", "garden?", []string{"sparse", "quirk", "garden"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got := recall(tc.message)
			if len(got) != len(tc.want) {
				t.Fatalf("recall for %q = %v, want %v", tc.message, got, tc.want)
			}
			for _, w := range tc.want {
				if !got[ids[w]] {
					t.Errorf("recall for %q missing %s", tc.message, w)
				}
			}
		})
	}
}
