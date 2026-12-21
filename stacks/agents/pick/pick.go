// Package pick reads one value out of a decoded JSON answer by a short path: keys separated by dots, [n] for an item of a list, [*] for
// every item and [key=text] for the first item whose key holds that text (a list of named records, such as SenML's {"n":"fanspeed","v":37};
// ADR-0149). It is the only way a source's fields and a panel's pieces say what to show, so the grammar stays closed: no expressions, no
// filters beyond that one equality, nothing that runs.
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
	stepMatch
)

type step struct {
	kind  stepKind
	key   string
	index int
	// text is what a [key=text] step looks for, compared with the item's value as JSON writes it.
	text string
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

// bracket reads [n], [*] or [key=text].
func bracket(rest string) (step, string, error) {
	end := strings.IndexByte(rest, ']')
	if end < 0 {
		return step{}, "", invalid("a [ is not closed")
	}
	inner := rest[1:end]
	if inner == "*" {
		return step{kind: stepAll}, rest[end+1:], nil
	}
	if key, text, ok := strings.Cut(inner, "="); ok {
		s, err := match(key, text)
		return s, rest[end+1:], err
	}
	n, err := strconv.Atoi(inner)
	if err != nil || n < 0 || n > MaxIndex || strings.TrimSpace(inner) != inner || (len(inner) > 1 && inner[0] == '0') {
		return step{}, "", invalid("[%s] must be a list position from 0 to %d, or *", inner, MaxIndex)
	}
	return step{kind: stepIndex, index: n}, rest[end+1:], nil
}

// match reads the inside of [key=text]: neither empty, no spaces at their ends, no [ ] = in either and no dot in the key (the text may hold
// one: pm2.5, 0.5).
func match(key, text string) (step, error) {
	plain := func(t, not string) bool { return t != "" && strings.TrimSpace(t) == t && !strings.ContainsAny(t, not) }
	if !plain(key, ".[]=") || !plain(text, "[]=") {
		return step{}, invalid("[%s=%s] must be a key and the text an item holds there, such as [n=fanspeed]", key, text)
	}
	return step{kind: stepMatch, key: key, text: text}, nil
}

// holds reports whether v, read from JSON, is written as text: a string as itself, a number as JSON writes it (37, 0.5), true or false.
func holds(v any, text string) bool {
	switch x := v.(type) {
	case string:
		return x == text
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64) == text
	case bool:
		return strconv.FormatBool(x) == text
	}
	return false
}

// firstMatch is the first item of v, a list, that is an object whose key holds text.
func firstMatch(v any, s step) (any, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	for _, item := range list {
		if m, ok := item.(map[string]any); ok && holds(m[s.key], s.text) {
			return item, true
		}
	}
	return nil, false
}

// Get reads the path from v, a value decoded from JSON (maps, lists, strings, numbers, booleans, nil). found is false when a key or a
// position is missing. A [*] step returns a list with one entry for each item the rest of the path was found in.
func (p Path) Get(v any) (any, bool) { return walk(v, p.steps) }

func walk(v any, steps []step) (any, bool) {
	for i, s := range steps {
		if s.kind == stepAll {
			return walkAll(v, steps[i+1:])
		}
		var ok bool
		if v, ok = one(v, s); !ok {
			return nil, false
		}
	}
	return v, true
}

// one takes a single step that names one value: a key, a position or the first item with a name.
func one(v any, s step) (any, bool) {
	switch s.kind {
	case stepKey:
		m, ok := v.(map[string]any)
		if !ok {
			return nil, false
		}
		got, ok := m[s.key]
		return got, ok
	case stepIndex:
		list, ok := v.([]any)
		if !ok || s.index >= len(list) {
			return nil, false
		}
		return list[s.index], true
	case stepMatch:
		return firstMatch(v, s)
	}
	return nil, false
}

// walkAll is a [*] step: a list with one entry for each item the rest of the path was found in.
func walkAll(v any, rest []step) (any, bool) {
	list, ok := v.([]any)
	if !ok {
		return nil, false
	}
	out := make([]any, 0, len(list))
	for _, item := range list {
		if got, ok := walk(item, rest); ok {
			out = append(out, got)
		}
	}
	return out, true
}

// Subscripts writes the path as the Python subscripts that read it from the top of a document (["data"][0]["value"]), for a builder that writes Python:
// a key is always quoted, so it never reads as a name of the script's own. [*] and [key=text] have no subscript, so they say what they read. A text a
// number or true/false is written as could be either in the data (holds matches both), so it is told both ways.
func (p Path) Subscripts() string {
	var sb strings.Builder
	for _, s := range p.steps {
		switch s.kind {
		case stepKey:
			sb.WriteString("[" + strconv.Quote(s.key) + "]")
		case stepIndex:
			sb.WriteString("[" + strconv.Itoa(s.index) + "]")
		case stepAll:
			sb.WriteString("[every item]")
		case stepMatch:
			sb.WriteString("[the item whose " + strconv.Quote(s.key) + " is " + matchText(s.text) + "]")
		}
	}
	return sb.String()
}

// matchText is the text a [key=text] step looks for, as a script compares it: quoted, and also bare when the data may hold it as a number or a boolean.
func matchText(text string) string {
	if _, err := strconv.ParseFloat(text, 64); err == nil || text == "true" || text == "false" {
		return text + " or " + strconv.Quote(text)
	}
	return strconv.Quote(text)
}

// Places names, as RFC 6901 JSON Pointers relative to v, every value the path reads in v: one for a plain path, one for each item a [*] step reached, at
// most limit. A path that reads nothing has none. It lets a check outside this package find and change those values without a copy of the grammar.
func (p Path) Places(v any, limit int) []string {
	var out []string
	places(v, p.steps, "", limit, &out)
	return out
}

func places(v any, steps []step, at string, limit int, out *[]string) {
	if len(*out) >= limit {
		return
	}
	if len(steps) == 0 {
		*out = append(*out, at)
		return
	}
	s := steps[0]
	if s.kind == stepAll {
		list, _ := v.([]any)
		for i, item := range list {
			places(item, steps[1:], at+"/"+strconv.Itoa(i), limit, out)
		}
		return
	}
	next, token, ok := oneAt(v, s)
	if ok {
		places(next, steps[1:], at+"/"+token, limit, out)
	}
}

// oneAt is one for a step that names one value, with the pointer token of where it was found.
func oneAt(v any, s step) (any, string, bool) {
	switch s.kind {
	case stepKey:
		got, ok := one(v, s)
		return got, strings.NewReplacer("~", "~0", "/", "~1").Replace(s.key), ok
	case stepIndex:
		got, ok := one(v, s)
		return got, strconv.Itoa(s.index), ok
	case stepMatch:
		list, _ := v.([]any)
		for i, item := range list {
			if m, ok := item.(map[string]any); ok && holds(m[s.key], s.text) {
				return item, strconv.Itoa(i), true
			}
		}
	}
	return nil, "", false
}
