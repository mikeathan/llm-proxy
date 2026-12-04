// Package units knows the units a service's number can be in, so a card shows a length of time or a size the way a person reads it
// (1h 29m, 4.7 GB) and nobody picks a conversion (ADR-0109). A source field names the unit the service sends; the reading is kept in the
// base unit of its kind (seconds, bytes) and drawn by Format.
package units

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Kind is what a unit measures.
type Kind int

const (
	// Other is any unit this package does not know: a number with that label, as it is.
	Other Kind = iota
	// Duration is measured in seconds once read.
	Duration
	// Size is measured in bytes once read.
	Size
)

type unit struct {
	kind   Kind
	factor float64 // of the base unit: seconds for a duration, bytes for a size
}

// known lists the units, by lower-case name. A tick is a .NET tick (100 nanoseconds), which is how Jellyfin counts a runtime.
var known = map[string]unit{
	"ticks": {Duration, 1e-7}, "tick": {Duration, 1e-7},
	"ns": {Duration, 1e-9}, "us": {Duration, 1e-6}, "ms": {Duration, 1e-3},
	"s": {Duration, 1}, "sec": {Duration, 1}, "secs": {Duration, 1}, "seconds": {Duration, 1},
	"min": {Duration, 60}, "mins": {Duration, 60}, "minutes": {Duration, 60},
	"h": {Duration, 3600}, "hr": {Duration, 3600}, "hours": {Duration, 3600},
	"d": {Duration, 86400}, "days": {Duration, 86400},
	"b": {Size, 1}, "bytes": {Size, 1},
	"kb": {Size, 1e3}, "mb": {Size, 1e6}, "gb": {Size, 1e9}, "tb": {Size, 1e12},
}

func lookup(name string) (unit, bool) {
	u, ok := known[strings.ToLower(strings.TrimSpace(name))]
	return u, ok
}

// Known is whether name is a unit this package reads (a duration or a size).
func Known(name string) bool {
	_, ok := lookup(name)
	return ok
}

// Base is the unit a reading in name is kept in: "s" for a duration, "B" for a size, name itself for any other unit.
func Base(name string) string {
	switch u, _ := lookup(name); u.kind {
	case Duration:
		return "s"
	case Size:
		return "B"
	}
	return name
}

// ToBase turns a number in name into the base unit of its kind; a number in an unknown unit is returned as it is.
func ToBase(n float64, name string) float64 {
	if u, ok := lookup(name); ok {
		return n * u.factor
	}
	return n
}

// Format writes a number in name the way a person reads it, and whether name is a unit it knows: false leaves the number and its label to
// the caller. A duration shows its two largest parts (1h 29m, 29m 54s, 45s); a size one decimal in the largest unit that fits (4.7 GB).
func Format(n float64, name string) (string, bool) {
	u, ok := lookup(name)
	if !ok || math.IsNaN(n) || math.IsInf(n, 0) {
		return "", false
	}
	base := n * u.factor
	if u.kind == Duration {
		return duration(base), true
	}
	return size(base), true
}

func duration(sec float64) string {
	if sec < 0 {
		return "-" + duration(-sec)
	}
	if sec < 1 {
		return fmt.Sprintf("%dms", int(math.Round(sec*1000)))
	}
	total := int64(math.Round(sec))
	d, h, m, s := total/86400, total%86400/3600, total%3600/60, total%60
	switch {
	case d > 0:
		return parts(d, "d", h, "h")
	case h > 0:
		return parts(h, "h", m, "m")
	case m > 0:
		return parts(m, "m", s, "s")
	}
	return strconv.FormatInt(s, 10) + "s"
}

// parts writes a larger and a smaller part, and leaves the smaller out when it is zero.
func parts(big int64, bigUnit string, small int64, smallUnit string) string {
	if small == 0 {
		return strconv.FormatInt(big, 10) + bigUnit
	}
	return fmt.Sprintf("%d%s %d%s", big, bigUnit, small, smallUnit)
}

func size(b float64) string {
	if b < 0 {
		return "-" + size(-b)
	}
	names := []string{"B", "KB", "MB", "GB", "TB"}
	i := 0
	for b >= 1000 && i < len(names)-1 {
		b /= 1000
		i++
	}
	if i == 0 {
		return strconv.FormatFloat(math.Round(b), 'f', 0, 64) + " B"
	}
	return strings.TrimSuffix(strconv.FormatFloat(b, 'f', 1, 64), ".0") + " " + names[i]
}
