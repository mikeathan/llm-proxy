package app

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"llm-proxy/internal/core/attention"
)

func TestAttentionStore(t *testing.T) {
	path := filepath.Join(t.TempDir(), attentionFile)
	st := &attentionStore{path: path}

	got, err := st.Load()
	if err != nil || got.Delivered != 0 || len(got.Held) != 0 {
		t.Fatalf("a missing file is an empty state: %+v, %v", got, err)
	}

	want := attention.State{Day: "2026-06-10", Delivered: 3, Night: "2026-06-10", UrgentNight: 1,
		Held: []attention.HeldNotice{{Source: "agent", Body: "x", Reason: attention.ReasonQuiet, At: time.Date(2026, 6, 10, 23, 0, 0, 0, time.UTC), Count: 2, ByName: true, Connector: "tg"}}}
	if err := st.Save(want); err != nil {
		t.Fatal(err)
	}
	got, err = st.Load()
	if err != nil || got.Delivered != 3 || len(got.Held) != 1 || got.Held[0].Count != 2 || !got.Held[0].ByName || got.Held[0].Connector != "tg" {
		t.Fatalf("round trip: %+v, %v", got, err)
	}

	if err := os.WriteFile(path, []byte("{not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := st.Load(); err == nil {
		t.Fatal("a damaged file must be an error, never read as an empty state")
	}
}
