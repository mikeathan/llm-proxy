package handlers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/followup"
)

type fakeFollowUps struct {
	recs      []followup.Record
	cancelErr error
	snoozeErr error
	gotMin    time.Duration
}

func (f *fakeFollowUps) ListAll(context.Context) ([]followup.Record, error) { return f.recs, nil }
func (f *fakeFollowUps) Cancel(context.Context, string) error               { return f.cancelErr }
func (f *fakeFollowUps) Snooze(_ context.Context, id string, d time.Duration) (followup.Record, error) {
	f.gotMin = d
	return followup.Record{ID: id, Status: followup.StatusOpen}, f.snoozeErr
}

func followUpMux(c FollowUpControl) *http.ServeMux {
	h := NewFollowUpHandlers(func() FollowUpControl { return c })
	mux := http.NewServeMux()
	mux.HandleFunc("GET /f", h.List)
	mux.HandleFunc("POST /f/{id}/cancel", h.Cancel)
	mux.HandleFunc("POST /f/{id}/snooze", h.Snooze)
	return mux
}

func doFollowUp(mux *http.ServeMux, method, path, body string) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	mux.ServeHTTP(w, req)
	return w
}

func TestFollowUpHandlers_ListShowsTheNoteAndTheAnswer(t *testing.T) {
	f := &fakeFollowUps{recs: []followup.Record{{ID: "a", Task: "check", Status: followup.StatusDone, Result: "shipped", FinishedAt: time.Now()}}}
	w := doFollowUp(followUpMux(f), "GET", "/f", "")
	if w.Code != 200 || !strings.Contains(w.Body.String(), "shipped") || !strings.Contains(w.Body.String(), "finished_at") {
		t.Fatalf("list = %d %s", w.Code, w.Body.String())
	}
}

func TestFollowUpHandlers_SnoozeRangeAndErrors(t *testing.T) {
	f := &fakeFollowUps{}
	mux := followUpMux(f)
	for _, body := range []string{`{"minutes":0}`, `{"minutes":1441}`} {
		if w := doFollowUp(mux, "POST", "/f/a/snooze", body); w.Code != 400 {
			t.Fatalf("%s = %d, want 400", body, w.Code)
		}
	}
	if w := doFollowUp(mux, "POST", "/f/a/snooze", `{"minutes":60}`); w.Code != 200 || f.gotMin != time.Hour {
		t.Fatalf("snooze = %d %v", w.Code, f.gotMin)
	}
	f.cancelErr = followup.ErrNotOpen
	if w := doFollowUp(mux, "POST", "/f/a/cancel", ""); w.Code != 409 {
		t.Fatalf("not open = %d, want 409", w.Code)
	}
	f.cancelErr = followup.ErrNotFound
	if w := doFollowUp(mux, "POST", "/f/a/cancel", ""); w.Code != 404 {
		t.Fatalf("not found = %d, want 404", w.Code)
	}
}

func TestFollowUpHandlers_UnavailableAnswers503(t *testing.T) {
	if w := doFollowUp(followUpMux(nil), "GET", "/f", ""); w.Code != 503 {
		t.Fatalf("nil service = %d, want 503", w.Code)
	}
}
