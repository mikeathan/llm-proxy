package findingsview

import (
	"errors"
	"testing"
)

type reports map[string]Report

func (r reports) Read(_, automation string) (Report, error) {
	rep, ok := r[automation]
	if !ok {
		return Report{}, errors.New("unreadable")
	}
	return rep, nil
}

// The latest audit is the one scanned last; one never scanned is skipped, and an unreadable store is an error, never a clean network.
func TestLatest_KeepsTheAuditScannedLast(t *testing.T) {
	src := reports{
		"home":  {Scanned: true, ScannedAt: "2026-12-02T02:00:00Z", DevicesUp: 1},
		"lab":   {Scanned: true, ScannedAt: "2026-12-03T02:00:00Z", DevicesUp: 2},
		"fresh": {Scanned: false},
	}
	rep, ok, err := Latest(src, "ws", []string{"home", "lab", "fresh"})
	if err != nil || !ok || rep.DevicesUp != 2 {
		t.Fatalf("latest = %+v ok=%v err=%v", rep, ok, err)
	}
	if _, _, err := Latest(src, "ws", []string{"missing"}); err == nil {
		t.Fatal("an unreadable audit must be an error")
	}
	if _, ok, _ := Latest(src, "ws", []string{"fresh"}); ok {
		t.Fatal("nothing scanned is not a report")
	}
}

// A new finding counts while it is open: not accepted and not found gone by a recheck.
func TestReport_NewOpen(t *testing.T) {
	r := Report{Findings: []Finding{{New: true}, {New: true, Accepted: true}, {New: true, VerifiedFixedAt: "2026-12-03T03:00:00Z"}, {}}}
	if got := r.NewOpen(); got != 1 {
		t.Fatalf("new open = %d", got)
	}
}
