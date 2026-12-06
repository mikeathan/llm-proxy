package memory

import (
	"context"
	"fmt"
	"strings"
)

// recallOverlapSlack is how many of the question's words a recalled fact may lack compared with the best match. A fact that
// shares one word where the best shares three is chance as often as topic ("come" in "comes back empty"), and recall counts
// every fact it returns as used. The best match always stays, so a question that shares one word with one fact still finds it
// (an absolute two-word rule lost K1, P2, P4, P5 and P7 of the eval's cases, measured offline 2026-12-06).
const recallOverlapSlack = 1

// RecallOverlap keeps the facts within recallOverlapSlack words of the best match, counting the query's terms each holds. A term
// holds when the index matches it, so stemming applies as it does in Search. The order of facts is kept.
func (s *Store) RecallOverlap(ctx context.Context, query string, facts []MemoryEntry) ([]MemoryEntry, error) {
	terms := strings.Fields(query)
	if len(facts) == 0 || len(terms) == 0 {
		return facts, nil
	}
	held := make(map[int64]int, len(facts))
	for _, t := range terms {
		rows, err := s.db.QueryContext(ctx, `SELECT rowid FROM memories_fts WHERE memories_fts MATCH ?`, `"`+t+`"`)
		if err != nil {
			return nil, fmt.Errorf("memory recall overlap: %w", err)
		}
		for rows.Next() {
			var id int64
			if err := rows.Scan(&id); err != nil {
				_ = rows.Close()
				return nil, fmt.Errorf("memory recall overlap: %w", err)
			}
			held[id]++
		}
		err = rows.Err()
		_ = rows.Close()
		if err != nil {
			return nil, fmt.Errorf("memory recall overlap: %w", err)
		}
	}
	best := 0
	for _, f := range facts {
		best = max(best, held[f.ID])
	}
	need := max(1, best-recallOverlapSlack)
	kept := make([]MemoryEntry, 0, len(facts))
	for _, f := range facts {
		if held[f.ID] >= need {
			kept = append(kept, f)
		}
	}
	return kept, nil
}
