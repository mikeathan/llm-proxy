// Package pick reads one value out of a decoded JSON answer by a short path: keys separated by dots, [n] for an item of a list and [*] for
// every item. It is the only way a source's fields and a panel's pieces say what to show, so the grammar stays closed: no expressions, no
// filters, nothing that runs.
package pick

import (
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// The bounds on a path.
const (
	MaxLen   = 200
	MaxSteps = 16
	// MaxIndex is the largest [n] a path may name.
	MaxIndex = 9999
)

// ErrInvalid starts every refusal of a path.
var ErrInvalid = errors.New("the path is not valid")

type stepKind int

const (
	stepKey stepKind = iota
	stepIndex
	stepAll
)

type step struct {
	kind  stepKind
	key   string
	index int
}

// Path is a parsed path. The zero Path is the whole answer.
type Path struct {
	raw   string
	steps []step
}

// String is the path as it was written.
func (p Path) String() string { return p.raw }

// Root reports whether the path names the whole answer.
func (p Path) Root() bool { return len(p.steps) == 0 }

// HasAll reports whether the path fans out over a list.
func (p Path) HasAll() bool {
	for _, s := range p.steps {
		if s.kind == stepAll {
			return true
		}
	}
	return false
}

func invalid(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrInvalid, fmt.Sprintf(format, a...))
}

// Parse reads a path. The empty path is the whole answer. A key is any run of characters other than a dot or a bracket.
func Parse(raw string) (Path, error) {
	if len(raw) > MaxLen {
		return Path{}, invalid("at most %d characters", MaxLen)
	}
	p := Path{raw: raw}
	rest := raw
	for rest != "" {
		var s step
		var err error
		s, rest, err = next(rest, len(p.steps) == 0)
		if err != nil {
			return Path{}, err
		}
		p.steps = append(p.steps, s)
		if len(p.steps) > MaxSteps {
			return Path{}, invalid("at most %d steps", MaxSteps)
		}
	}
	return p, nil
}

// next reads one step from the front of rest.
func next(rest string, first bool) (step, string, error) {
	if rest[0] == '[' {
		return bracket(rest)
	}
	if rest[0] == '.' {
		if first {
			return step{}, "", invalid("a path cannot start with a dot")
		}
		rest = rest[1:]
		if rest == "" || rest[0] == '.' || rest[0] == '[' {
			return step{}, "", invalid("a dot must be followed by a key")
		}
	}
	end := strings.IndexAny(rest, ".[]")
	if end < 0 {
		end = len(rest)
	}
	if end == 0 {
		return step{}, "", invalid("unexpected %q", rest[0])
	}
	return step{kind: stepKey, key: rest[:end]}, rest[end:], nil
}

// bracket reads [n] or [*].
func bracket(rest string) (step, string, error) {
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return step{}, "", invalid("a [ is not closed")
	}
	inner := rest[1:end]
	if inner == "*" {
		return step{kind: stepAll}, rest[end+1:], nil
	}
	n, err := strconv.Atoi(inner)
	if err != nil || n < 0 || n > MaxIndex || strings.TrimSpace(inner) != inner || (len(inner) > 1 && inner[0] == '0') {
		return step{}, "", invalid("[%s] must be a list position from 0 to %d, or *", inner, MaxIndex)
	}
	return step{kind: stepIndex, index: n}, rest[end+1:], nil
}

// Get reads the path from v, a value decoded from JSON (maps, lists, strings, numbers, booleans, nil). found is false when a key or a
// position is missing. A [*] step returns a list with one entry for each item the rest of the path was found in.
func (p Path) Get(v any) (any, bool) { return walk(v, p.steps) }

func walk(v any, steps []step) (any, bool) {
	for i, s := range steps {
		switch s.kind {
		case stepKey:
			m, ok := v.(map[string]any)
			if !ok {
				return nil, false
			}
			if v, ok = m[s.key]; !ok {
				return nil, false
			}
		case stepIndex:
			list, ok := v.([]any)
			if !ok || s.index >= len(list) {
				return nil, false
			}
			v = list[s.index]
		case stepAll:
			list, ok := v.([]any)
			if !ok {
				return nil, false
			}
			out := make([]any, 0, len(list))
			for _, item := range list {
				if got, ok := walk(item, steps[i+1:]); ok {
					out = append(out, got)
				}
			}
			return out, true
		}
	}
	return v, true
}
