package agents

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"
)

// A read that worked and now gets a 404 is listed as moved, so the source's screen can offer to find it again; a read that never worked is not.
func TestSources_AMovedReadIsListedForTheScreen(t *testing.T) {
	var moved atomic.Bool
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if moved.Load() {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ads_blocked_today":1234}`))
	}))
	t.Cleanup(ts.Close)
	s, _ := startedStack(t)
	if status, _ := call(t, s, http.MethodPost, RouteSources, `{"name":"router","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`); status != http.StatusCreated {
		t.Fatalf("add: %d", status)
	}
	clock := time.Date(2026, 12, 5, 9, 0, 0, 0, time.UTC)
	s.now = func() time.Time { return clock }
	read := func() {
		t.Helper()
		if _, err := s.CallDynamic(t.Context(), "source__router", json.RawMessage(`{"read":"summary"}`)); err != nil {
			t.Fatal(err)
		}
	}
	listed := func() []any {
		t.Helper()
		_, out := call(t, s, http.MethodGet, RouteSources, "")
		list := out["sources"].([]any)
		m, _ := list[0].(map[string]any)["moved"].([]any)
		return m
	}
	read()
	if got := listed(); len(got) != 0 {
		t.Fatalf("moved = %v before anything failed", got)
	}
	moved.Store(true)
	clock = clock.Add(time.Hour)
	read() // the failure is the tool's answer, not a Go error
	if got := listed(); len(got) != 1 || got[0] != "summary" {
		t.Fatalf("moved = %v, want [summary]", got)
	}
}
