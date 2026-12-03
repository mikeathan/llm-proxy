package findingsview

import (
	"fmt"
	"time"
)

// Source reads one audit's report. Reader satisfies it.
type Source interface {
	Read(workspaceID, automation string) (Report, error)
}

// Latest reads every audit of the workspace and keeps the one scanned last; ok is false when none has scanned. A store that cannot be read
// is an error: it must never read as a clean network.
func Latest(src Source, workspaceID string, audits []string) (Report, bool, error) {
	var best Report
	var bestAt time.Time
	found := false
	for _, name := range audits {
		rep, err := src.Read(workspaceID, name)
		if err != nil {
			return best, false, fmt.Errorf("failed to read the network audit result: %w", err)
		}
		at, perr := time.Parse(time.RFC3339, rep.ScannedAt)
		if !rep.Scanned || perr != nil {
			continue
		}
		if !found || at.After(bestAt) {
			best, bestAt, found = rep, at, true
		}
	}
	return best, found, nil
}

// NewOpen counts the findings that are new in this scan and still open: not accepted, and not found gone by a recheck since.
func (r Report) NewOpen() int {
	n := 0
	for _, f := range r.Findings {
		if f.New && !f.Accepted && f.VerifiedFixedAt == "" {
			n++
		}
	}
	return n
}
