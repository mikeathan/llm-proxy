// Package attention decides whether a proactive message reaches the owner now or waits for the digest (plan attention-policy,
// ADR-0137). The engine here is pure: it reads a config, two counters and the clock, and answers deliver or hold.
package attention

import (
	"strconv"
	"strings"
	"time"
)

// Urgency is how much a message may interrupt. Only the system and approvals mark a message urgent (decision D2).
type Urgency string

const (
	UrgencyLow    Urgency = "low"
	UrgencyNormal Urgency = "normal"
	UrgencyUrgent Urgency = "urgent"
)

// Verdict is the engine's answer.
type Verdict string

const (
	Deliver Verdict = "deliver"
	Hold    Verdict = "hold"
)

// The reasons a message is held, in the words the digest and the log use.
const (
	ReasonQuiet    = "quiet hours"
	ReasonBudget   = "daily limit"
	ReasonLow      = "low priority"
	ReasonNightCap = "night limit"
	ReasonMuted    = "muted"
)

// Config is the owner's policy. Enabled false (the shipped state) means every message is delivered at once, as before the policy existed.
type Config struct {
	Enabled bool
	// QuietStart and QuietEnd are "HH:MM" on the owner's clock; the window wraps midnight when the start is later than the end, and equal
	// values mean no quiet hours.
	QuietStart, QuietEnd string
	// Budget is how many messages reach the owner in a local day before normal ones wait for the digest.
	Budget int
	// DigestAt is "HH:MM" on the owner's clock.
	DigestAt string
	// UrgentCap is how many urgent messages may pass a single night's quiet hours.
	UrgentCap int
	// Timezone is an IANA name; empty reads as UTC.
	Timezone string
}

// Defaults of the plan (decision D1), used for any field left empty or zero once the policy is on.
const (
	defaultQuietStart = "22:00"
	defaultQuietEnd   = "07:30"
	defaultBudget     = 6
	defaultDigestAt   = "08:00"
	defaultUrgentCap  = 2
)

// Effective returns the config with the plan's defaults in every empty field.
func (c Config) Effective() Config {
	if c.QuietStart == "" {
		c.QuietStart = defaultQuietStart
	}
	if c.QuietEnd == "" {
		c.QuietEnd = defaultQuietEnd
	}
	if c.Budget <= 0 {
		c.Budget = defaultBudget
	}
	if c.DigestAt == "" {
		c.DigestAt = defaultDigestAt
	}
	if c.UrgentCap <= 0 {
		c.UrgentCap = defaultUrgentCap
	}
	if c.Timezone == "" {
		c.Timezone = "UTC"
	}
	return c
}

// Location is the owner's zone; an unknown name reads as UTC (the settings save refuses one, so this only guards a hand-edited file).
func (c Config) Location() *time.Location {
	if loc, err := time.LoadLocation(c.Effective().Timezone); err == nil {
		return loc
	}
	return time.UTC
}

// ParseClock reads "HH:MM" as minutes after midnight.
func ParseClock(s string) (int, bool) {
	h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
	if !ok {
		return 0, false
	}
	hh, err1 := strconv.Atoi(h)
	mm, err2 := strconv.Atoi(m)
	if err1 != nil || err2 != nil || hh < 0 || hh > 23 || mm < 0 || mm > 59 || len(m) != 2 {
		return 0, false
	}
	return hh*60 + mm, true
}

func clockOr(s, fallback string) int {
	if v, ok := ParseClock(s); ok {
		return v
	}
	v, _ := ParseClock(fallback)
	return v
}

func minuteOfDay(t time.Time) int { return t.Hour()*60 + t.Minute() }

// InQuiet reports whether now is inside the quiet hours, read on the owner's wall clock.
func InQuiet(cfg Config, now time.Time) bool {
	cfg = cfg.Effective()
	start, end := clockOr(cfg.QuietStart, defaultQuietStart), clockOr(cfg.QuietEnd, defaultQuietEnd)
	m := minuteOfDay(now.In(cfg.Location()))
	switch {
	case start == end:
		return false
	case start < end:
		return m >= start && m < end
	default:
		return m >= start || m < end
	}
}

// QuietEnds is when the quiet hours that now sits inside end, on the owner's wall clock; ok is false outside them (and when there are none). It is the
// time the Reminders glance says a night message waits until.
func QuietEnds(cfg Config, now time.Time) (end time.Time, ok bool) {
	cfg = cfg.Effective()
	if !InQuiet(cfg, now) {
		return time.Time{}, false
	}
	endMin := clockOr(cfg.QuietEnd, defaultQuietEnd)
	local := now.In(cfg.Location())
	day := time.Date(local.Year(), local.Month(), local.Day(), endMin/60, endMin%60, 0, 0, cfg.Location())
	if !day.After(local) {
		day = time.Date(local.Year(), local.Month(), local.Day()+1, endMin/60, endMin%60, 0, 0, cfg.Location())
	}
	return day, true
}

// DayKey names the owner's local day, the span the budget counts over.
func DayKey(cfg Config, now time.Time) string {
	return now.In(cfg.Location()).Format("2006-01-02")
}

// NightKey names the night a moment belongs to: the local date on which that night's quiet hours began, so 23:30 and 03:00 share a key.
func NightKey(cfg Config, now time.Time) string {
	cfg = cfg.Effective()
	local := now.In(cfg.Location())
	start, end := clockOr(cfg.QuietStart, defaultQuietStart), clockOr(cfg.QuietEnd, defaultQuietEnd)
	if start > end && minuteOfDay(local) < end {
		local = local.AddDate(0, 0, -1)
	}
	return local.Format("2006-01-02")
}

// Counters are what the engine needs to know of the day so far.
type Counters struct {
	// Delivered is how many messages reached the owner in the current local day.
	Delivered int
	// UrgentNight is how many urgent messages passed in the current night's quiet hours.
	UrgentNight int
	// Muted is true while the owner has muted normal messages (/mute); urgent ones still pass.
	Muted bool
}

// Decision is the engine's verdict and, for a hold, why.
type Decision struct {
	Verdict Verdict
	Reason  string
}

// Decide applies the plan's rules in order. An urgency it does not know reads as normal.
func Decide(cfg Config, c Counters, u Urgency, now time.Time) Decision {
	cfg = cfg.Effective()
	quiet := InQuiet(cfg, now)
	switch u {
	case UrgencyLow:
		return Decision{Hold, ReasonLow}
	case UrgencyUrgent:
		if quiet && c.UrgentNight >= cfg.UrgentCap {
			return Decision{Hold, ReasonNightCap}
		}
		return Decision{Verdict: Deliver}
	}
	if c.Muted {
		return Decision{Hold, ReasonMuted}
	}
	if quiet {
		return Decision{Hold, ReasonQuiet}
	}
	if c.Delivered >= cfg.Budget {
		return Decision{Hold, ReasonBudget}
	}
	return Decision{Verdict: Deliver}
}
