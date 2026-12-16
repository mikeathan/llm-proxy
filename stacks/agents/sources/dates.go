package sources

import (
	"fmt"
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

	// Epoch places (ADR-0149): {epoch:now} and {epoch:-N<unit>} are whole seconds since 1970, for a service that wants a time range as numbers
	// (Blueair's telemetry). Like a date they are filled by the reader, never typed by the model, and always digits.
	epochPrefix = "epoch:"
	// authPrefix starts a sign-in value place, {auth:name}: a plain result of a source's sign-in steps (steps.go).
	authPrefix = "auth:"
)

// placePrefixes start the places the reader fills itself. No field label may start with one, so none is taken for a {label} of ADR-0110.
var placePrefixes = []string{datePrefix, epochPrefix, authPrefix}

// datePlace is any {date:...} in a path; dateNames are the ones that mean a day.
var (
	datePlace  = regexp.MustCompile(`\{date:([^{}]*)\}`)
	daysBack   = regexp.MustCompile(`^-([1-9][0-9]?)$`)
	epochPlace = regexp.MustCompile(`\{epoch:([^{}]*)\}`)
	epochBack  = regexp.MustCompile(`^-([1-9][0-9]{0,3})([mhd])$`)
	authPlace  = regexp.MustCompile(`\{auth:([^{}]*)\}`)
	// readerPlace is any place the reader fills itself, so a chain counts its {label} places without them.
	readerPlace = regexp.MustCompile(`\{(?:date|epoch|auth):[^{}]*\}`)
)

// epochUnits are the units of {epoch:-N<unit>} and the most N each allows: a day of minutes, a week of hours, a month of days.
var epochUnits = map[string]struct {
	size time.Duration
	most int
}{"m": {time.Minute, 1440}, "h": {time.Hour, 168}, "d": {24 * time.Hour, 31}}

// epochOf is the time an epoch place names, in whole seconds since 1970; ok is false for a name that is not one.
func epochOf(name string, now time.Time) (int64, bool) {
	if name == "now" {
		return now.Unix(), true
	}
	g := epochBack.FindStringSubmatch(name)
	if g == nil {
		return 0, false
	}
	n, _ := strconv.Atoi(g[1])
	unit := epochUnits[g[2]]
	if n > unit.most {
		return 0, false
	}
	return now.Add(-time.Duration(n) * unit.size).Unix(), true
}

// readerLabel reports whether a label is one of the reader's own places (a date, an epoch, a sign-in value), not a value of another read.
func readerLabel(label string) bool {
	for _, p := range placePrefixes {
		if strings.HasPrefix(label, p) {
			return true
		}
	}
	return false
}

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

// validateDates refuses a date or epoch place, in the path or the body, that names no time.
func validateDates(r Read) error {
	text := r.Path + r.Body
	for _, m := range datePlace.FindAllStringSubmatch(text, -1) {
		if _, ok := dayOf(m[1], time.Now()); !ok {
			return invalid("the read %q has {date:%s}: a date place is {date:today}, {date:yesterday}, {date:month_start} or {date:-N} with N from 1 to %d", r.Name, cutText(m[1], 20), maxDaysBack)
		}
	}
	for _, m := range epochPlace.FindAllStringSubmatch(text, -1) {
		if _, ok := epochOf(m[1], time.Now()); !ok {
			return invalid("the read %q has {epoch:%s}: an epoch place is {epoch:now} or {epoch:-N} with m (up to 1440), h (up to 168) or d (up to 31), such as {epoch:-1h}", r.Name, cutText(m[1], 20))
		}
	}
	return nil
}

// withoutDates is text with the reader's own places taken out, so the {label} places of a chain are counted alone.
func withoutDates(text string) string { return readerPlace.ReplaceAllString(text, "") }

// authNames are the sign-in values a read's path and body name.
func authNames(r Read) []string {
	var out []string
	for _, m := range authPlace.FindAllStringSubmatch(r.Path+r.Body, -1) {
		out = append(out, m[1])
	}
	return out
}

// HasDates reports whether a read's path names a day.
func (r Read) HasDates() bool { return datePlace.MatchString(r.Path) }

// Asked is the path a read asks now, with every date and epoch place filled in by the reader's clock: what a test shows the owner. A sign-in
// value and the key a source adds to the address are filled only when the request is sent, so they are never in it.
func (r *Reader) Asked(rd Read) string { return fillEpochs(fillDates(rd, r.now()), r.now()).Path }

// fillDates is r with every date place in its path and body replaced by the day it names, counted from now. A name that is not a day is left
// as it is (Validate refuses it before any read).
func fillDates(r Read, now time.Time) Read {
	fill := func(m string) string {
		day, ok := dayOf(datePlace.FindStringSubmatch(m)[1], now)
		if !ok {
			return m
		}
		return day.Format(dateLayout)
	}
	r.Path = datePlace.ReplaceAllStringFunc(r.Path, fill)
	r.Body = datePlace.ReplaceAllStringFunc(r.Body, fill)
	return r
}

// fillEpochs is r with every epoch place filled in. It runs only as the request is made, never before a reading's cache key is taken: a key that
// held the second would never match, and every refresh would ask the service again.
func fillEpochs(r Read, now time.Time) Read {
	fill := func(m string) string {
		at, ok := epochOf(epochPlace.FindStringSubmatch(m)[1], now)
		if !ok {
			return m
		}
		return strconv.FormatInt(at, 10)
	}
	r.Path = epochPlace.ReplaceAllStringFunc(r.Path, fill)
	r.Body = epochPlace.ReplaceAllStringFunc(r.Body, fill)
	return r
}

// fillAuth is r with every {auth:name} filled from the sign-in's plain values. A name the sign-in did not give is ErrChainValue: the values
// are checked as an address value (safeValue) when the sign-in keeps them, so one can never reshape the path or leave its JSON string.
func fillAuth(r Read, values map[string]string) (Read, error) {
	var missing string
	fill := func(m string) string {
		v, ok := values[authPlace.FindStringSubmatch(m)[1]]
		if !ok && missing == "" {
			missing = m
		}
		return v
	}
	r.Path = authPlace.ReplaceAllStringFunc(r.Path, fill)
	r.Body = authPlace.ReplaceAllStringFunc(r.Body, fill)
	if missing != "" {
		return Read{}, fmt.Errorf("%w (%s)", ErrChainValue, missing)
	}
	return r, nil
}
