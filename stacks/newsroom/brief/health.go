package brief

import (
	"slices"
	"time"

	"llm-proxy-stacks/newsroom/sources"
)

// SourceHealth is how one source of a topic did when it was last read, so the owner sees a source that stopped or fell behind without opening a log.
type SourceHealth struct {
	Name   string       `json:"name"`
	Kind   sources.Kind `json:"kind"`
	ReadAt time.Time    `json:"read_at"`
	// Newest is when the newest item it ever gave was posted; zero while it gave none with a time.
	Newest time.Time `json:"newest,omitzero"`
	// Items is how many items the last read gave.
	Items int `json:"items"`
	// Problem is why the last read failed, and FailingSince the first of the failed reads in a row. Both are empty after a read that worked.
	Problem      string    `json:"problem,omitempty"`
	FailingSince time.Time `json:"failing_since,omitzero"`
}

// Collection is what one collection of a topic read: the items, one sentence for each source that failed, and how every source did.
type Collection struct {
	Items    []sources.Item
	Problems []string
	Sources  []SourceHealth
}

// carryHealth continues each source's record from the read before: since when it fails, and the newest item it gave. A source the topic no longer reads goes.
func carryHealth(before, now []SourceHealth) []SourceHealth {
	out := slices.Clone(now)
	for i := range out {
		h := &out[i]
		if h.Problem != "" {
			h.FailingSince = h.ReadAt
		}
		j := slices.IndexFunc(before, func(b SourceHealth) bool { return b.Name == h.Name && b.Kind == h.Kind })
		if j < 0 {
			continue
		}
		if h.Problem != "" && !before[j].FailingSince.IsZero() {
			h.FailingSince = before[j].FailingSince
		}
		if before[j].Newest.After(h.Newest) {
			h.Newest = before[j].Newest
		}
	}
	return out
}
