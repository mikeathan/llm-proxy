package agents

import (
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/agents/panels"
)

// A service that stops answering for a refresh leaves the card on its last good reading with the time it was read, and a service that
// refuses the key does not: only the owner can fix that, so it shows.
func TestPanelView_AServiceThatDidNotAnswerKeepsTheLastGoodReading(t *testing.T) {
	var status atomic.Int32
	status.Store(200)
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if code := int(status.Load()); code != 200 {
			http.Error(w, "no", code)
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
	tools := s.toolsNow()
	p := panels.Panel{ID: "p1", Title: "Router", Every: 60, Pieces: []panels.Piece{{Kind: panels.KindNumber, Title: "Blocked", Tool: "source__router", Args: []byte(`{"read":"summary"}`), Path: "values[0].value"}}}.Normalize()

	good := s.panelView(t.Context(), tools, p, true)
	if good.Pieces[0].Number == nil || *good.Pieces[0].Number != 1234 {
		t.Fatalf("setup: %+v", good.Pieces[0])
	}
	then := clock
	status.Store(503)
	clock = clock.Add(12 * time.Minute)
	blip := s.panelView(t.Context(), tools, p, true)
	got := blip.Pieces[0]
	if got.Problem != "" || got.Number == nil || *got.Number != 1234 || got.Kept == "" || !got.KeptAt.Equal(then) {
		t.Fatalf("a 503 keeps the last good reading and when it was read: %+v", got)
	}
	status.Store(401)
	clock = clock.Add(12 * time.Minute)
	if refused := s.panelView(t.Context(), tools, p, true).Pieces[0]; refused.Problem == "" {
		t.Fatalf("a refused key must show, not hide behind an old reading: %+v", refused)
	}
}

func TestPanelsList_AFailedReadOfTheSettingsIsAnErrorNotAnEmptyList(t *testing.T) {
	s, h, _ := startedWithScript(t)
	if status, out := call(t, s, http.MethodPost, RoutePanels, `{"id":"p","title":"P","pieces":[{"kind":"number","title":"T","tool":"source__router","path":"ads_blocked_today"}]}`); status != http.StatusCreated {
		t.Fatalf("panel: %d %v", status, out)
	}
	h.mu.Lock()
	h.loadFails = true
	h.mu.Unlock()
	if status, out := call(t, s, http.MethodGet, RoutePanels, ""); status == http.StatusOK {
		t.Fatalf("a panel list that could not be read must not answer 200: %v", out)
	}
	h.mu.Lock()
	h.loadFails = false
	h.mu.Unlock()
	if status, out := call(t, s, http.MethodGet, RoutePanels, ""); status != http.StatusOK || len(out["panels"].([]any)) != 1 {
		t.Fatalf("read again: %d %v", status, out)
	}
}
