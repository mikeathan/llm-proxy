package agents

import (
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestUsage_AnItemUnusedForAMonthIsIdleUntilKept(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.flushUsage(t.Context()) // the first look starts the clock
	if _, out := call(t, s, http.MethodGet, RouteKeep, ""); len(out["items"].([]any)) != 0 {
		t.Fatalf("a new item is not idle: %v", out)
	}
	s.now = func() time.Time { return now.Add(31 * 24 * time.Hour) }
	_, out := call(t, s, http.MethodGet, RouteKeep, "")
	items := out["items"].([]any)
	if len(items) != 1 || items[0].(map[string]any)["name"] != "a" || items[0].(map[string]any)["idle_days"].(float64) < 31 {
		t.Fatalf("idle: %v", out)
	}
	if got := s.setupItems(s.toolsNow(), s.settingsNow(t.Context())); got[0].IdleDays < 31 {
		t.Errorf("check_setup shows it too: %+v", got)
	}
	if status, _ := call(t, s, http.MethodPost, RouteKeep, `{"kind":"source","name":"a","keep":true}`); status != http.StatusOK {
		t.Fatalf("keep: %d", status)
	}
	if got := s.setupItems(s.toolsNow(), s.settingsNow(t.Context())); got[0].IdleDays != 0 {
		t.Errorf("a kept item is never idle: %+v", got)
	}
	if !strings.Contains(string(h.files[UsageFile]), "pinned") {
		t.Error("the choice is written at once")
	}
	if status, _ := call(t, s, http.MethodPost, RouteKeep, `{"kind":"source","name":"nope","keep":true}`); status != http.StatusNotFound {
		t.Errorf("only saved items can be kept: %d", status)
	}
}

func TestUsage_AUseResetsTheClockAndIsWrittenOnTheTimer(t *testing.T) {
	ts, _ := jsonServer(t, `{"ads_blocked_today":1}`)
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	now := time.Now()
	s.now = func() time.Time { return now }
	s.flushUsage(t.Context())
	s.now = func() time.Time { return now.Add(40 * 24 * time.Hour) }
	if res, err := s.CallDynamic(t.Context(), "source__a", []byte(`{"read":"summary"}`)); err != nil || res.IsError {
		t.Fatalf("read: %v %+v", err, res)
	}
	if got := s.setupItems(s.toolsNow(), s.settingsNow(t.Context())); got[0].IdleDays != 0 {
		t.Errorf("a use resets the clock: %+v", got)
	}
	before := string(h.files[UsageFile])
	s.flushUsage(t.Context())
	if after := string(h.files[UsageFile]); after == before || !strings.Contains(after, `"count":1`) {
		t.Errorf("the timer writes the count: %s", after)
	}
}

func TestUsage_ARemovedItemIsForgotten(t *testing.T) {
	ts, _ := jsonServer(t, "{}")
	s, h := startedStack(t)
	call(t, s, http.MethodPost, RouteSources, `{"name":"a","url":"`+ts.URL+`","reads":[`+summaryRead+`]}`)
	s.flushUsage(t.Context())
	call(t, s, http.MethodDelete, RouteSources+"?name=a", "")
	s.flushUsage(t.Context())
	if strings.Contains(string(h.files[UsageFile]), "source/a") {
		t.Errorf("the file does not grow with what was removed: %s", h.files[UsageFile])
	}
}
