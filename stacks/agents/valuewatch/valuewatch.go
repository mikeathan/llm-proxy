// Package valuewatch is the judgement of a value watch (ADR-0110): one number that a source's read picks, a line the owner draws, and the fixed
// words said when the number crosses it. It holds no clock, no network and no storage: the Agents stack reads the value, keeps the state and
// sends the message. A watch alerts when the value crosses the line and not again until it has crossed back, so a value that stays over the
// line says one thing once.
package valuewatch

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strings"
	"unicode/utf8"
)

// Bounds. A check is never more often than every MinEvery seconds and there are at most MaxWatches, so what the watches ask of the services,
// the network and the owner's phone is bounded whatever is saved.
const (
	MaxWatches = 20
	MinEvery   = 300
	MaxEvery   = 86400
	maxLabel   = 60
	// FailuresBeforeAlert is how many reads in a row must fail before the owner is told once that the watch is blind.
	FailuresBeforeAlert = 3
)

// CorePrefix starts the Source of a watch on a core read (not a saved source): no saved source's name can start with it.
const CorePrefix = "@"

// Op is the line's kind.
type Op string

// The kinds of line.
const (
	OpAbove   Op = "above"
	OpBelow   Op = "below"
	OpChanges Op = "changes"
	// OpMoves fires when the value moved by more than Value percent since the look before (not since a start or a day: a slow drift never fires).
	OpMoves Op = "moves"
)

// ErrInvalid starts every refusal of a watch.
var ErrInvalid = errors.New("the watch is not valid")

var idPattern = regexp.MustCompile(`^[a-z][a-z0-9-]{0,23}$`)

// Watch is one value watch: which source, read and picked value to look at, the line, how often, and whether it is on. Value is in the unit the
// reading is shown in (seconds for a time, bytes for a size, the field's own unit otherwise).
type Watch struct {
	ID     string `json:"id"`
	Label  string `json:"label"`
	Source string `json:"source"`
	Read   string `json:"read"`
	// Field is the path of the picked value in the read's answer (not its label, which the owner may rename).
	Field   string  `json:"field"`
	Op      Op      `json:"op"`
	Value   float64 `json:"value,omitempty"`
	Every   int     `json:"every"`
	Enabled bool    `json:"enabled"`
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Normalize trims what the owner typed and sets the default period.
func (w Watch) Normalize() Watch {
	w.ID = strings.TrimSpace(w.ID)
	w.Label = strings.Join(strings.Fields(w.Label), " ")
	w.Source, w.Read, w.Field = strings.TrimSpace(w.Source), strings.TrimSpace(w.Read), strings.TrimSpace(w.Field)
	if w.Every == 0 {
		w.Every = 900
	}
	return w
}

// Validate checks every part of a watch that does not need the source.
func (w Watch) Validate() error {
	if err := w.validateNames(); err != nil {
		return err
	}
	if w.Source == "" || w.Read == "" || w.Field == "" {
		return invalid("a watch names a source, one of its reads and one of that read's values")
	}
	if err := w.validateLine(); err != nil {
		return err
	}
	if w.Every < MinEvery || w.Every > MaxEvery {
		return invalid("a watch looks every %d to %d seconds (5 minutes to a day)", MinEvery, MaxEvery)
	}
	return nil
}

// validateLine checks the line: its kind and its number.
func (w Watch) validateLine() error {
	switch {
	case w.Op != OpAbove && w.Op != OpBelow && w.Op != OpChanges && w.Op != OpMoves:
		return invalid("the line is above, below, changes or moves")
	case math.IsNaN(w.Value) || math.IsInf(w.Value, 0):
		return invalid("the line is not a number")
	case w.Op == OpMoves && w.Value <= 0:
		return invalid("a watch for a move needs a percent above 0")
	}
	return nil
}

// validateNames checks the watch's own name and label.
func (w Watch) validateNames() error {
	switch {
	case !idPattern.MatchString(w.ID):
		return invalid("the name must be lower-case letters, digits and hyphens, start with a letter and be at most 24 characters")
	case w.Label == "" || utf8.RuneCountInString(w.Label) > maxLabel:
		return invalid("the label is 1 to %d characters", maxLabel)
	case strings.ContainsFunc(w.Label, func(r rune) bool { return r < ' ' || r == 0x7f }):
		return invalid("the label holds a control character")
	}
	return nil
}

// State is what is kept between looks: whether the line is crossed now, the last value, and how many reads in a row failed.
type State struct {
	Tripped  bool     `json:"tripped,omitempty"`
	Last     *float64 `json:"last,omitempty"`
	Failures int      `json:"failures,omitempty"`
	// Blind is set once the owner was told the watch cannot read its source, so the telling happens once until a read works again.
	Blind bool `json:"blind,omitempty"`
}

// Judge says whether the value v calls for a message, and the state after it. A first look at a "changes" watch only notes the value.
func Judge(w Watch, prev State, v float64) (fire bool, next State) {
	next = State{Last: &v}
	switch w.Op {
	case OpAbove:
		next.Tripped = v > w.Value
		fire = next.Tripped && !prev.Tripped
	case OpBelow:
		next.Tripped = v < w.Value
		fire = next.Tripped && !prev.Tripped
	case OpChanges:
		fire = prev.Last != nil && *prev.Last != v
	case OpMoves:
		fire = prev.Last != nil && *prev.Last != 0 && movedPercent(*prev.Last, v) > w.Value
	}
	return fire, next
}

// movedPercent is how far v is from the earlier value was in percent of that earlier value (always positive); the earlier value is never 0.
func movedPercent(was, v float64) float64 { return math.Abs(v-was) / math.Abs(was) * 100 }

// Failed is the state after a read that did not give a number, and whether the owner is to be told the watch is blind now.
func Failed(prev State) (next State, tell bool) {
	next = prev
	next.Failures++
	if next.Failures >= FailuresBeforeAlert && !next.Blind {
		next.Blind, tell = true, true
	}
	return next, tell
}

// Message is the sentence for a crossing, in fixed words around the owner's label and numbers the stack formatted itself: nothing the service
// said is in it. show writes a number the way the owner sees it.
func Message(w Watch, prev State, v float64, show func(float64) string) string {
	switch w.Op {
	case OpAbove:
		return fmt.Sprintf("%s: %s is above %s.", w.Label, show(v), show(w.Value))
	case OpBelow:
		return fmt.Sprintf("%s: %s is below %s.", w.Label, show(v), show(w.Value))
	}
	if w.Op == OpMoves && prev.Last != nil && *prev.Last != 0 {
		way := "up"
		if v < *prev.Last {
			way = "down"
		}
		return fmt.Sprintf("%s moved from %s to %s (%s %s%%).", w.Label, show(*prev.Last), show(v), way, show(math.Round(movedPercent(*prev.Last, v)*10)/10))
	}
	was := "nothing"
	if prev.Last != nil {
		was = show(*prev.Last)
	}
	return fmt.Sprintf("%s changed from %s to %s.", w.Label, was, show(v))
}

// BlindMessage is the one sentence said when a watch has failed FailuresBeforeAlert reads in a row.
func BlindMessage(w Watch) string {
	if strings.HasPrefix(w.Source, CorePrefix) {
		return fmt.Sprintf("%s: the watch could not read this computer's use %d times in a row, so it is not watching.", w.Label, FailuresBeforeAlert)
	}
	return fmt.Sprintf("%s: the watch could not read %s %d times in a row, so it is not watching. Check the source under Agents, Tools.", w.Label, w.Source, FailuresBeforeAlert)
}
