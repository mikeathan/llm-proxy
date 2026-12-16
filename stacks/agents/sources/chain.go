package sources

import (
	"errors"
	"fmt"
	"math"
	"regexp"
	"strconv"
	"strings"
)

// A read that follows another (ADR-0110): its path holds {label} places, filled from the values another read of the same source picked. It
// gives most of what a script of tool calls would, without running anything the owner or a model wrote: one step, one source, one host, and
// a value is text or a plain number of limited characters, never a list or an object.
const (
	// maxPlaces bounds the {label} places of one path.
	maxPlaces = 4
)

// ErrChainValue is a value the read before it did not give in a form that can sit in an address.
var ErrChainValue = errors.New("this read follows another, and the value it needs from it is missing, a list or an object, or has characters that cannot sit in an address")

// place is a {label} in a path: braces around a field's label, which holds none of the characters that shape an address.
var place = regexp.MustCompile(`\{([^{}/?&=#\\ ]{1,60})\}`)

// bodyPlace is a {label} in a POST body (ADR-0149): stricter than a path's, with no quote, colon, comma or bracket, so a JSON object in the body
// ({"r":["sensors"]}) is never taken for one. A value fills it only inside a JSON string: safeValue has no quote or backslash to leave it.
var bodyPlace = regexp.MustCompile(`\{([^{}"\[\]:,/?&=#\\ ]{1,60})\}`)

// safeValue is what may be put into an address: letters, digits and . _ ~ -, up to 128 of them, so it can never change the path's shape.
var safeValue = regexp.MustCompile(`^[A-Za-z0-9._~-]{1,128}$`)

// places lists the labels a read asks for in its path and its body, without the reader's own places (a date, an epoch, a sign-in value).
func places(r Read) []string {
	var out []string
	for _, m := range place.FindAllStringSubmatch(withoutDates(r.Path), -1) {
		out = append(out, m[1])
	}
	for _, m := range bodyPlace.FindAllStringSubmatch(withoutDates(r.Body), -1) {
		out = append(out, m[1])
	}
	return out
}

// validateChain checks a read's From against the others: the places in its path, the read it follows and the labels it takes.
func validateChain(reads []Read, r Read, labels []string) error {
	switch {
	case r.From == "" && len(labels) > 0:
		return invalid("the read %q has {%s} in its path or body but follows no read: choose the read it takes the value from", r.Name, labels[0])
	case r.From != "" && len(labels) == 0:
		return invalid("the read %q follows %q but has no {value} in its path or body to fill", r.Name, r.From)
	case r.From == "":
		return nil
	case len(labels) > maxPlaces:
		return invalid("a path takes at most %d values from the read before it", maxPlaces)
	case r.From == r.Name:
		return invalid("the read %q cannot follow itself", r.Name)
	}
	from := readNamed(reads, r.From)
	switch {
	case from == nil:
		return invalid("the read %q follows %q, which is not a read of this source", r.Name, r.From)
	case from.From != "":
		return invalid("a read can follow one read only: %q already follows %q", r.From, from.From)
	}
	for _, l := range labels {
		if !hasLabel(from.Fields, l) {
			return invalid("the read %q needs {%s}, but %q picks no value with that label", r.Name, l, r.From)
		}
	}
	return nil
}

func readNamed(reads []Read, name string) *Read {
	for i := range reads {
		if reads[i].Name == name {
			return &reads[i]
		}
	}
	return nil
}

func hasLabel(fields []Field, label string) bool {
	for _, f := range fields {
		if f.Label == label {
			return true
		}
	}
	return false
}

// probePath is a chained path with each place replaced, so the usual address check can run on its shape.
func probePath(path string) string { return place.ReplaceAllString(path, "x") }

// resolve is the read with its places filled from what read gave for the read it follows. The copy follows nothing, so it is read like any
// other and kept under its own address.
func resolve(s Source, rd Read, read func(Read) (Reading, error)) (Read, error) {
	src, ok := s.ReadNamed(rd.From)
	if !ok {
		return Read{}, ErrNoRead
	}
	reading, err := read(src)
	if err != nil {
		return Read{}, err
	}
	var bad string
	fill := func(m string) string {
		label := m[1 : len(m)-1]
		if readerLabel(label) {
			return m // the reader fills its own places when the request is made
		}
		text, ok := plainText(valueOf(reading, label))
		if !ok && bad == "" {
			bad = label
		}
		return text
	}
	rd.Path = place.ReplaceAllStringFunc(rd.Path, fill)
	rd.Body = bodyPlace.ReplaceAllStringFunc(rd.Body, fill)
	if bad != "" {
		return Read{}, fmt.Errorf("%w (%s)", ErrChainValue, bad)
	}
	rd.From = ""
	return rd, nil
}

func valueOf(r Reading, label string) any {
	for _, v := range r.Values {
		if v.Label == label && !v.Missing {
			return v.Value
		}
	}
	return nil
}

// plainText is a value as it may sit in an address: a string or a whole number, of the characters safeValue allows.
func plainText(v any) (string, bool) {
	var text string
	switch x := v.(type) {
	case string:
		text = x
	case float64:
		if x != math.Trunc(x) || math.Abs(x) >= 1e15 {
			return "", false
		}
		text = strconv.FormatFloat(x, 'f', -1, 64)
	default:
		return "", false
	}
	if !safeValue.MatchString(text) || strings.Trim(text, ".") == "" {
		return "", false
	}
	return text, true
}
