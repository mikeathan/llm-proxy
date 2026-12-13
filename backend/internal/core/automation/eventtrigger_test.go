package automation

import (
	"errors"
	"testing"
	"time"

	"llm-proxy/models"
)

func TestParseAfter(t *testing.T) {
	cases := []struct{ in, name, outcome string }{
		{"nightly", "nightly", afterCompleted},
		{"nightly:failed", "nightly", afterFailed},
		{" nightly : any ", "nightly", afterAny},
		{"report:2026", "report:2026", afterCompleted},
		{"a:b:any", "a:b", afterAny},
	}
	for _, c := range cases {
		name, outcome, err := ParseAfter(c.in)
		if err != nil {
			t.Fatalf("%q: %v", c.in, err)
		}
		if name != c.name || outcome != c.outcome {
			t.Errorf("%q = (%q, %q), want (%q, %q)", c.in, name, outcome, c.name, c.outcome)
		}
	}
	for _, bad := range []string{"", "  ", ":failed"} {
		if _, _, err := ParseAfter(bad); !errors.Is(err, ErrAfterNeedsName) {
			t.Errorf("%q: err = %v, want ErrAfterNeedsName", bad, err)
		}
	}
}

func TestNew_EventTriggers(t *testing.T) {
	ok := []models.TriggerConfig{
		{Type: models.TriggerAfter, Value: "nightly:failed"},
		{Type: models.TriggerFile, Value: "inbox/*.pdf"},
		{Type: models.TriggerFile, Value: "inbox"},
		{Type: models.TriggerWatch, Value: "https://example.com/changelog", Every: "30m"},
	}
	for _, cfg := range ok {
		tr, err := New(cfg)
		if err != nil {
			t.Fatalf("%+v: %v", cfg, err)
		}
		if tr.Type() != cfg.Type || tr.ShouldRun(time.Time{}, time.Now()) || !tr.NextRun(time.Now()).IsZero() {
			t.Errorf("%+v: an event trigger never asks to run on a clock", cfg)
		}
	}
	bad := []struct {
		cfg  models.TriggerConfig
		want error
	}{
		{models.TriggerConfig{Type: models.TriggerAfter}, ErrAfterNeedsName},
		{models.TriggerConfig{Type: models.TriggerFile, Value: "/etc/passwd"}, ErrFileGlobUnsafe},
		{models.TriggerConfig{Type: models.TriggerFile, Value: "../outside/*"}, ErrFileGlobUnsafe},
		{models.TriggerConfig{Type: models.TriggerFile, Value: "in/../../x"}, ErrFileGlobUnsafe},
		{models.TriggerConfig{Type: models.TriggerFile, Value: "inbox/[a"}, ErrFileGlobBad},
		{models.TriggerConfig{Type: models.TriggerFile}, ErrFileGlobUnsafe},
		{models.TriggerConfig{Type: models.TriggerWatch, Value: "http://example.com", Every: "30m"}, ErrWatchNeedsHTTPS},
		{models.TriggerConfig{Type: models.TriggerWatch, Value: "https://example.com", Every: "1m"}, ErrWatchEveryTooLow},
	}
	for _, c := range bad {
		if _, err := New(c.cfg); !errors.Is(err, c.want) {
			t.Errorf("%+v: err = %v, want %v", c.cfg, err, c.want)
		}
	}
	if _, err := New(models.TriggerConfig{Type: models.TriggerWatch, Value: "https://example.com"}); err == nil {
		t.Error("a watch without 'every' is refused")
	}
}

func TestTriggerEveryAndSkipIfBusyForEventTriggers(t *testing.T) {
	w, err := New(models.TriggerConfig{Type: models.TriggerWatch, Value: "https://example.com", Every: "30m"})
	if err != nil {
		t.Fatal(err)
	}
	if got := TriggerEvery(w); got != "30m0s" {
		t.Errorf("TriggerEvery = %q", got)
	}
	m, _ := New(models.TriggerConfig{Type: models.TriggerManual})
	if TriggerEvery(m) != "" {
		t.Error("only a watch has an interval")
	}
	d := newLaneDispatcher(t, newRecordingExecutor("done", nil))
	f, _ := New(models.TriggerConfig{Type: models.TriggerFile, Value: "inbox/*"})
	if d.skipIfBusy(&AutomationEntry{Trigger: f, SkipIfBusy: true}) {
		t.Error("an event is not disposable: a busy lane queues it instead of dropping it")
	}
	if !d.skipIfBusy(&AutomationEntry{Trigger: m, SkipIfBusy: true}) {
		t.Error("a clock fire still honours skip_if_busy")
	}
}
