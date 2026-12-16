package sources

import (
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Date places (ADR-0146): a read's path may name a day the reader fills in when it reads, so a service that wants dates (Garmin's daily
// summaries) can be read for today without the model or the owner typing one. The set is closed and the value is always YYYY-MM-DD, so a
// filled path keeps its shape; the model still chooses only a read's name.
const (
	// datePrefix starts every date place, and no field label may start with it, so a date place is never taken for a {label} of ADR-0110.
	datePrefix = "date:"
	// maxDaysBack bounds {date:-N}.
	maxDaysBack = 31
	dateLayout  = "2006-01-02"
)

// datePlace is any {date:...} in a path; dateNames are the ones that mean a day.
var (
	datePlace = regexp.MustCompile(`\{date:([^{}]*)\}`)
	daysBack  = regexp.MustCompile(`^-([1-9][0-9]?)$`)
)

// dayOf is the day a date place names, counted from now in now's own time zone; ok is false for a name that is not one.
func dayOf(name string, now time.Time) (time.Time, bool) {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 12, 0, 0, 0, now.Location()) // noon, so a daylight-saving change never moves the day
	switch name {
	case "today":
		return today, true
	case "yesterday":
		return today.AddDate(0, 0, -1), true
	case "month_start":
		return time.Date(y, m, 1, 12, 0, 0, 0, now.Location()), true
	}
	if g := daysBack.FindStringSubmatch(name); g != nil {
		n, _ := strconv.Atoi(g[1])
		if n <= maxDaysBack {
			return today.AddDate(0, 0, -n), true
		}
	}
	return time.Time{}, false
}

// validateDates refuses a date place that names no day.
func validateDates(r Read) error {
	for _, m := range datePlace.FindAllStringSubmatch(r.Path, -1) {
		if _, ok := dayOf(m[1], time.Now()); !ok {
			return invalid("the read %q has {date:%s}: a date place is {date:today}, {date:yesterday}, {date:month_start} or {date:-N} with N from 1 to %d", r.Name, cutText(m[1], 20), maxDaysBack)
		}
	}
	return nil
}

// withoutDates is path with its date places taken out, so the {label} places of a chain are counted alone.
func withoutDates(path string) string { return datePlace.ReplaceAllString(path, "") }

// HasDates reports whether a read's path names a day.
func (r Read) HasDates() bool { return datePlace.MatchString(r.Path) }

// Asked is the path a read asks now, with every date place filled in by the reader's clock: what a test shows the owner. The key a source
// adds to the address is added only when the request is sent, so it is never in it.
func (r *Reader) Asked(rd Read) string { return fillDates(rd, r.now()).Path }

// fillDates is r with every date place in its path replaced by the day it names, counted from now. A name that is not a day is left as it is
// (Validate refuses it before any read).
func fillDates(r Read, now time.Time) Read {
	if !strings.Contains(r.Path, "{"+datePrefix) {
		return r
	}
	r.Path = datePlace.ReplaceAllStringFunc(r.Path, func(m string) string {
		day, ok := dayOf(datePlace.FindStringSubmatch(m)[1], now)
		if !ok {
			return m
		}
		return day.Format(dateLayout)
	})
	return r
}
