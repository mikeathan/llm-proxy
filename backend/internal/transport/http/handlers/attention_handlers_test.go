package handlers

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/attention"
)

type fakeAttention struct{ st attention.Status }

func (f fakeAttention) Status() attention.Status { return f.st }

func getHeld(c AttentionView) *httptest.ResponseRecorder {
	h := NewAttentionHandlers(func() AttentionView { return c })
	w := httptest.NewRecorder()
	h.Held(w, httptest.NewRequest(http.MethodGet, "/admin/api/attention/held", nil))
	return w
}

func TestAttentionHeldListsWhatWaitsForTheDigest(t *testing.T) {
	at := time.Date(2026, 12, 12, 23, 30, 0, 0, time.UTC)
	w := getHeld(fakeAttention{attention.Status{Enabled: true, DigestAt: "08:00", Held: []attention.HeldNotice{
		{Source: "agent", Topic: "backup", Body: "Backup finished", Connector: "telegram", ByName: true, Reason: "quiet_hours", At: at, Count: 2},
	}}})
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	var got struct {
		Enabled  bool   `json:"enabled"`
		DigestAt string `json:"digest_at"`
		Items    []struct {
			Source    string    `json:"source"`
			Topic     string    `json:"topic"`
			Body      string    `json:"body"`
			Connector string    `json:"connector"`
			ByName    bool      `json:"by_name"`
			Reason    string    `json:"reason"`
			HeldAt    time.Time `json:"held_at"`
			Count     int       `json:"count"`
		} `json:"items"`
	}
	if err := json.Unmarshal(w.Body.Bytes(), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Enabled || got.DigestAt != "08:00" || len(got.Items) != 1 {
		t.Fatalf("%+v", got)
	}
	it := got.Items[0]
	if it.Body != "Backup finished" || it.Connector != "telegram" || !it.ByName || it.Count != 2 || !it.HeldAt.Equal(at) || it.Reason != "quiet_hours" || it.Source != "agent" {
		t.Fatalf("%+v", it)
	}
}

// An empty list is [] and not null: the page reads its length.
func TestAttentionHeldEmptyIsAnEmptyList(t *testing.T) {
	w := getHeld(fakeAttention{attention.Status{DigestAt: "08:00", Held: []attention.HeldNotice{}}})
	var raw map[string]json.RawMessage
	if err := json.Unmarshal(w.Body.Bytes(), &raw); err != nil {
		t.Fatal(err)
	}
	if string(raw["items"]) != "[]" || string(raw["enabled"]) != "false" {
		t.Fatalf("%s", w.Body.String())
	}
}

// No service (the saved state could not be read) answers like an off policy: an empty list, not an error.
func TestAttentionHeldWithNoServiceIsOffAndEmpty(t *testing.T) {
	h := NewAttentionHandlers(func() AttentionView { return nil })
	w := httptest.NewRecorder()
	h.Held(w, httptest.NewRequest(http.MethodGet, "/x", nil))
	if w.Code != http.StatusOK || w.Body.String() == "" {
		t.Fatalf("%d %s", w.Code, w.Body.String())
	}
	var raw map[string]json.RawMessage
	_ = json.Unmarshal(w.Body.Bytes(), &raw)
	if string(raw["items"]) != "[]" || string(raw["enabled"]) != "false" {
		t.Fatalf("%s", w.Body.String())
	}
}

func TestAttentionHeldShowsARunningMuteAndOmitsNone(t *testing.T) {
	until := time.Date(2026, 6, 10, 14, 0, 0, 0, time.UTC)
	var got struct {
		MutedUntil *time.Time `json:"muted_until"`
	}
	if err := json.Unmarshal(getHeld(fakeAttention{attention.Status{Enabled: true, DigestAt: "08:00", MutedUntil: until}}).Body.Bytes(), &got); err != nil || got.MutedUntil == nil || !got.MutedUntil.Equal(until) {
		t.Fatalf("muted_until = %v (%v)", got.MutedUntil, err)
	}
	if body := getHeld(fakeAttention{attention.Status{Enabled: true, DigestAt: "08:00"}}).Body.String(); strings.Contains(body, "muted_until") {
		t.Fatalf("no mute, no field: %s", body)
	}
}

func TestAttentionHeldShowsTheQuietHoursEndOnlyInsideThem(t *testing.T) {
	until := time.Date(2026, 6, 11, 7, 30, 0, 0, time.UTC)
	var got struct {
		QuietUntil *time.Time `json:"quiet_until"`
	}
	if err := json.Unmarshal(getHeld(fakeAttention{attention.Status{Enabled: true, DigestAt: "08:00", QuietUntil: until}}).Body.Bytes(), &got); err != nil || got.QuietUntil == nil || !got.QuietUntil.Equal(until) {
		t.Fatalf("quiet_until = %v (%v)", got.QuietUntil, err)
	}
	if body := getHeld(fakeAttention{attention.Status{Enabled: true, DigestAt: "08:00"}}).Body.String(); strings.Contains(body, "quiet_until") {
		t.Fatalf("outside quiet hours, no field: %s", body)
	}
}
