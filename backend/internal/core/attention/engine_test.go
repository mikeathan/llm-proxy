package attention

import (
	"testing"
	"time"
)

func at(t *testing.T, zone, ts string) time.Time {
	t.Helper()
	loc, err := time.LoadLocation(zone)
	if err != nil {
		t.Fatal(err)
	}
	v, err := time.ParseInLocation("2006-01-02 15:04", ts, loc)
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestEffectiveFillsThePlanDefaults(t *testing.T) {
	c := Config{Enabled: true}.Effective()
	if c.QuietStart != "22:00" || c.QuietEnd != "07:30" || c.Budget != 6 || c.DigestAt != "08:00" || c.UrgentCap != 2 || c.Timezone != "UTC" {
		t.Fatalf("defaults: %+v", c)
	}
	own := Config{Enabled: true, QuietStart: "23:00", Budget: 3, Timezone: "Europe/London"}.Effective()
	if own.QuietStart != "23:00" || own.Budget != 3 || own.Timezone != "Europe/London" {
		t.Fatalf("own values overwritten: %+v", own)
	}
}

func TestInQuietHours(t *testing.T) {
	cfg := Config{Enabled: true, Timezone: "Europe/London"}.Effective() // 22:00 to 07:30, wraps midnight
	cases := []struct {
		when string
		want bool
	}{
		{"2026-06-10 21:59", false}, {"2026-06-10 22:00", true}, {"2026-06-10 23:59", true},
		{"2026-06-11 00:00", true}, {"2026-06-11 07:29", true}, {"2026-06-11 07:30", false}, {"2026-06-11 12:00", false},
	}
	for _, c := range cases {
		if got := InQuiet(cfg, at(t, "Europe/London", c.when)); got != c.want {
			t.Errorf("%s: got %v, want %v", c.when, got, c.want)
		}
	}
}

func TestQuietWindowWithinOneDayAndEmptyWindow(t *testing.T) {
	same := Config{Enabled: true, QuietStart: "13:00", QuietEnd: "14:00"}.Effective()
	if !InQuiet(same, at(t, "UTC", "2026-06-10 13:30")) || InQuiet(same, at(t, "UTC", "2026-06-10 14:00")) || InQuiet(same, at(t, "UTC", "2026-06-10 12:59")) {
		t.Fatal("a same-day window is [start, end)")
	}
	none := Config{Enabled: true, QuietStart: "09:00", QuietEnd: "09:00"}.Effective()
	if InQuiet(none, at(t, "UTC", "2026-06-10 09:00")) || InQuiet(none, at(t, "UTC", "2026-06-10 23:00")) {
		t.Fatal("start equal to end means no quiet hours")
	}
}

// The quiet window is read on the owner's wall clock, so it still starts at 22:00 on the night the clocks change.
func TestQuietHoursFollowTheWallClockAcrossDST(t *testing.T) {
	cfg := Config{Enabled: true, Timezone: "Europe/London"}.Effective()
	if InQuiet(cfg, at(t, "Europe/London", "2026-03-28 21:59")) || !InQuiet(cfg, at(t, "Europe/London", "2026-03-28 22:00")) {
		t.Fatal("wrong start on the night before the change")
	}
	// 2026-03-29 01:00 UTC is 02:00 BST: the clock skipped an hour inside the window.
	if !InQuiet(cfg, time.Date(2026, 3, 29, 1, 30, 0, 0, time.UTC)) {
		t.Fatal("inside the window after the change")
	}
	if InQuiet(cfg, time.Date(2026, 3, 29, 6, 30, 0, 0, time.UTC)) { // 07:30 BST
		t.Fatal("07:30 BST is the end of the window")
	}
}

func TestNightAndDayKeys(t *testing.T) {
	cfg := Config{Enabled: true, Timezone: "Europe/London"}.Effective()
	if DayKey(cfg, at(t, "Europe/London", "2026-06-10 23:30")) != "2026-06-10" || DayKey(cfg, at(t, "Europe/London", "2026-06-11 00:10")) != "2026-06-11" {
		t.Fatal("day key follows the local date")
	}
	// 23:30 and 03:00 belong to the same night: the one that began on the 10th.
	if NightKey(cfg, at(t, "Europe/London", "2026-06-10 23:30")) != NightKey(cfg, at(t, "Europe/London", "2026-06-11 03:00")) {
		t.Fatal("one night, one key")
	}
	if NightKey(cfg, at(t, "Europe/London", "2026-06-11 03:00")) == NightKey(cfg, at(t, "Europe/London", "2026-06-12 03:00")) {
		t.Fatal("two nights, two keys")
	}
}

func TestDecideTable(t *testing.T) {
	cfg := Config{Enabled: true, Timezone: "UTC", Budget: 2, UrgentCap: 1}.Effective()
	day, night := at(t, "UTC", "2026-06-10 12:00"), at(t, "UTC", "2026-06-10 23:00")
	cases := []struct {
		name string
		u    Urgency
		c    Counters
		now  time.Time
		want Verdict
		why  string
	}{
		{"normal by day", UrgencyNormal, Counters{}, day, Deliver, ""},
		{"normal in quiet hours", UrgencyNormal, Counters{}, night, Hold, ReasonQuiet},
		{"normal over the budget", UrgencyNormal, Counters{Delivered: 2}, day, Hold, ReasonBudget},
		{"normal just under the budget", UrgencyNormal, Counters{Delivered: 1}, day, Deliver, ""},
		{"low is always digested", UrgencyLow, Counters{}, day, Hold, ReasonLow},
		{"urgent passes quiet hours", UrgencyUrgent, Counters{}, night, Deliver, ""},
		{"urgent passes the budget", UrgencyUrgent, Counters{Delivered: 9}, day, Deliver, ""},
		{"urgent is capped at night", UrgencyUrgent, Counters{UrgentNight: 1}, night, Hold, ReasonNightCap},
		{"the night cap does not apply by day", UrgencyUrgent, Counters{UrgentNight: 5}, day, Deliver, ""},
		{"normal while muted", UrgencyNormal, Counters{Muted: true}, day, Hold, ReasonMuted},
		{"urgent passes a mute", UrgencyUrgent, Counters{Muted: true}, day, Deliver, ""},
		{"an unknown urgency reads as normal", Urgency("odd"), Counters{}, night, Hold, ReasonQuiet},
	}
	for _, c := range cases {
		got := Decide(cfg, c.c, c.u, c.now)
		if got.Verdict != c.want || got.Reason != c.why {
			t.Errorf("%s: got %+v, want %s %q", c.name, got, c.want, c.why)
		}
	}
}

func TestQuietEndsIsTheNextEndOfTheWindowOnlyWhileInsideIt(t *testing.T) {
	cfg := Config{Enabled: true, Timezone: "Europe/Berlin"} // 22:00 to 07:30 by default
	cases := []struct {
		now  string
		want string // "" = not in quiet hours
	}{
		{"2026-12-12 23:15", "2026-12-13 07:30"}, // before midnight: ends tomorrow morning
		{"2026-12-13 03:00", "2026-12-13 07:30"}, // after midnight: ends this morning
		{"2026-12-13 07:30", ""},                 // the end is outside the window
		{"2026-12-13 12:00", ""},
	}
	for _, c := range cases {
		got, ok := QuietEnds(cfg, at(t, "Europe/Berlin", c.now))
		if c.want == "" {
			if ok {
				t.Errorf("%s: not in quiet hours, got %v", c.now, got)
			}
			continue
		}
		if !ok || !got.Equal(at(t, "Europe/Berlin", c.want)) {
			t.Errorf("%s: QuietEnds = %v, %v; want %s", c.now, got, ok, c.want)
		}
	}
	if _, ok := QuietEnds(Config{QuietStart: "08:00", QuietEnd: "08:00"}, time.Now()); ok {
		t.Error("equal start and end mean no quiet hours")
	}
}
