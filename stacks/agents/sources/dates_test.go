package sources

import (
	"context"
	"testing"
	"time"
)

func TestDayOf(t *testing.T) {
	london, err := time.LoadLocation("Europe/London")
	if err != nil {
		t.Skip("no time zone data")
	}
	cases := []struct {
		name string
		now  time.Time
		want string
	}{
		{"today", time.Date(2026, 12, 15, 23, 59, 0, 0, london), "2026-12-15"},
		{"today", time.Date(2026, 12, 16, 0, 1, 0, 0, london), "2026-12-16"},
		{"yesterday", time.Date(2026, 1, 1, 0, 1, 0, 0, london), "2025-12-31"},
		{"-6", time.Date(2026, 12, 15, 9, 0, 0, 0, london), "2026-12-09"},
		{"-31", time.Date(2026, 3, 31, 9, 0, 0, 0, london), "2026-02-28"},
		{"month_start", time.Date(2026, 12, 15, 9, 0, 0, 0, london), "2026-12-01"},
		// The clocks go forward on 29 March 2026: the day before is still one day back.
		{"yesterday", time.Date(2026, 3, 30, 0, 30, 0, 0, london), "2026-03-29"},
		{"-1", time.Date(2026, 3, 29, 23, 30, 0, 0, london), "2026-03-28"},
	}
	for _, c := range cases {
		day, ok := dayOf(c.name, c.now)
		if !ok || day.Format(dateLayout) != c.want {
			t.Errorf("dayOf(%q, %s) = %s, %v; want %s", c.name, c.now, day.Format(dateLayout), ok, c.want)
		}
	}
	for _, bad := range []string{"", "tomorrow", "-0", "-32", "+1", "-1-1", "today "} {
		if _, ok := dayOf(bad, time.Now()); ok {
			t.Errorf("dayOf(%q) named a day", bad)
		}
	}
}

func TestValidate_DatePlaces(t *testing.T) {
	src := func(path string, fields ...Field) Source {
		return Source{Name: "a", URL: "https://example.com", Enabled: true, Reads: []Read{{Name: "main", Path: path, Fields: fields}}}
	}
	if err := src("/x?start={date:-6}&end={date:today}").Validate(); err != nil {
		t.Fatalf("date places refused: %v", err)
	}
	if err := src("/hrv/{date:yesterday}").Validate(); err != nil {
		t.Fatalf("a date place in the path refused: %v", err)
	}
	for _, bad := range []string{"/x?d={date:tomorrow}", "/x?d={date:-40}", "/x?d={date:}"} {
		if err := src(bad).Validate(); err == nil {
			t.Errorf("%s accepted", bad)
		}
	}
	if err := src("/x", Field{Label: "date:today", Path: "a"}).Validate(); err == nil {
		t.Error("a field label that looks like a date place was accepted")
	}
}

// A read with a date is read again on a new day: the filled path is part of what the reading is kept under.
func TestRead_ADateReadIsReadAgainOnANewDay(t *testing.T) {
	srv, hits := serve(t, `{"n":1}`, nil)
	c := &clock{t: time.Date(2026, 12, 15, 23, 59, 50, 0, time.Local)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	s := Source{Name: "a", URL: srv.URL, Enabled: true, Reads: one("/d?day={date:today}", Field{Label: "N", Path: "n"})}
	for range 2 {
		if _, err := r.Read(context.Background(), s, "main"); err != nil {
			t.Fatal(err)
		}
	}
	c.t = c.t.Add(20 * time.Second) // the next day, well inside 30 s of the last read
	if _, err := r.Read(context.Background(), s, "main"); err != nil {
		t.Fatal(err)
	}
	if hits.Load() != 2 {
		t.Fatalf("hits %d, want 2: one a day", hits.Load())
	}
}

// A source's floor keeps a reading longer than the reader's own 30 s.
func TestRead_ASourceFloorKeepsTheReading(t *testing.T) {
	srv, hits := serve(t, `{"n":1}`, nil)
	c := &clock{t: time.Date(2026, 12, 15, 9, 0, 0, 0, time.UTC)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	s := Source{Name: "a", URL: srv.URL, Enabled: true, Every: 900, Reads: one("/x", Field{Label: "N", Path: "n"})}
	if err := s.Validate(); err != nil {
		t.Fatal(err)
	}
	for _, step := range []time.Duration{0, 5 * time.Minute, 9 * time.Minute, 2 * time.Minute} {
		c.t = c.t.Add(step)
		if _, err := r.Read(context.Background(), s, "main"); err != nil {
			t.Fatal(err)
		}
	}
	if hits.Load() != 2 {
		t.Fatalf("hits %d, want 2 (at 0 and at 16 minutes)", hits.Load())
	}
	for _, every := range []int{10, MaxEvery + 1} {
		s.Every = every
		if err := s.Validate(); err == nil {
			t.Errorf("every %d accepted", every)
		}
	}
}

func TestRead_AskedFillsTheDatePlaces(t *testing.T) {
	c := &clock{t: time.Date(2026, 12, 16, 9, 0, 0, 0, time.Local)}
	r := NewReader(plainHTTP{}, openPlain, c.now)
	rd := Read{Name: "week", Path: "/daily?start={date:-6}&end={date:today}"}
	if got, want := r.Asked(rd), "/daily?start=2026-12-10&end=2026-12-16"; got != want {
		t.Fatalf("Asked = %q, want %q", got, want)
	}
}

func TestEpochOf(t *testing.T) {
	now := time.Date(2026, 12, 16, 9, 0, 0, 0, time.UTC)
	cases := map[string]int64{"now": now.Unix(), "-1h": now.Unix() - 3600, "-90m": now.Unix() - 5400, "-7d": now.Unix() - 7*86400, "-168h": now.Unix() - 168*3600}
	for name, want := range cases {
		if got, ok := epochOf(name, now); !ok || got != want {
			t.Errorf("epochOf(%q) = %d %v, want %d", name, got, ok, want)
		}
	}
	for _, bad := range []string{"", "today", "-0h", "-1441m", "-169h", "-32d", "+1h", "-1w", "-01h", "now "} {
		if _, ok := epochOf(bad, now); ok {
			t.Errorf("epochOf(%q) named a time", bad)
		}
	}
}

func TestValidate_EpochPlacesAndPrefixedLabels(t *testing.T) {
	src := func(path string, fields ...Field) Source {
		return Source{Name: "a", URL: "https://example.com", Enabled: true, Reads: []Read{{Name: "main", Path: path, Fields: fields}}}
	}
	if err := src("/x?from={epoch:-1h}&to={epoch:now}").Validate(); err != nil {
		t.Fatalf("epoch places refused: %v", err)
	}
	if err := src("/x?from={epoch:yesterday}").Validate(); err == nil {
		t.Error("an epoch place that names no time was accepted")
	}
	for _, label := range []string{"epoch:now", "auth:user_id"} {
		if err := src("/x", Field{Label: label, Path: "a"}).Validate(); err == nil {
			t.Errorf("the label %q looks like a place and was accepted", label)
		}
	}
	if err := src("/c/{auth:user_id}/x").Validate(); err == nil {
		t.Error("an auth place on a source that does not sign in with steps was accepted")
	}
}
