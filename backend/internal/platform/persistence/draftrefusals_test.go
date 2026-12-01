package persistence

import (
	"fmt"
	"testing"
	"time"
)

func TestDraftRefusals_CountPerToolAndKindPerWorkspace(t *testing.T) {
	mgr := newBaselineManager(t)
	if got, err := mgr.ReadDraftRefusals("ws"); err != nil || len(got) != 0 {
		t.Fatalf("none yet: %v, %v", got, err)
	}
	at := time.Date(2026, 12, 1, 2, 0, 0, 0, time.UTC)
	for i := 0; i < 3; i++ {
		if err := mgr.RecordDraftRefusal("ws", "radio_digest", "tool_off", at.Add(time.Duration(i)*time.Hour)); err != nil {
			t.Fatal(err)
		}
	}
	_ = mgr.RecordDraftRefusal("ws", "", "schedule", at)
	got, err := mgr.ReadDraftRefusals("ws")
	if err != nil || len(got) != 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	if got[0].Tool != "radio_digest" || got[0].Count != 3 || !got[0].Last.Equal(at.Add(2*time.Hour)) {
		t.Errorf("the most refused comes first with its last time: %+v", got[0])
	}
	if other, _ := mgr.ReadDraftRefusals("other"); len(other) != 0 {
		t.Errorf("another workspace must not see them: %+v", other)
	}
}

func TestDraftRefusals_TheFileIsBounded(t *testing.T) {
	mgr := newBaselineManager(t)
	at := time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	for i := 0; i < maxDraftRefusalRows+20; i++ {
		if err := mgr.RecordDraftRefusal("ws", fmt.Sprintf("tool_%d", i), "tool_unknown", at.Add(time.Duration(i)*time.Minute)); err != nil {
			t.Fatal(err)
		}
	}
	got, _ := mgr.ReadDraftRefusals("ws")
	if len(got) != maxDraftRefusalRows {
		t.Errorf("rows = %d, want %d", len(got), maxDraftRefusalRows)
	}
}
