package pick

import (
	"fmt"
	"maps"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"
)

// Bounds on what a hint says, so a refusal stays short whatever the answer holds.
const (
	maxHintKeys  = 8
	maxHintNames = 8
	maxNameRunes = 40
)

// nameKeys are the keys that usually name the records of a list, tried in this order before any other key whose values are all different text.
var nameKeys = []string{"name", "n", "expose", "label", "key", "id", "kind", "type"}

// Hint says what a refusal should tell a model whose path reads nothing, from the answer's own keys and values (nothing is written ahead for one
// server): where the path stops resolving, the paths that do read a value, and the names of the records of a list. The words are the tool's, so a
// caller shows them as its answer and never as instructions.
type Hint struct {
	// Stops is where the path stops resolving and what is there: the keys of an object, the size of a list, an empty list.
	Stops string
	// Paths are paths that read a value and that the grammar accepts, best first.
	Paths []string
	// Names lists the names of the records of the list the path enters, when none carries the field's label.
	Names string
}

// Hints is the hint for a path that reads nothing in body, for the field called label. It is the zero Hint for a path that reads something, one that
// does not parse, or a limit of nothing. A record is found by its name (data[expose=battery]) before any position, because a server may order a list
// as it likes; a record that carries the label but holds no value is said to be empty and never swapped for another value.
func Hints(body any, wrong, label string, limit int) Hint {
	p, err := Parse(wrong)
	if err != nil || limit <= 0 {
		return Hint{}
	}
	if _, ok := p.Get(body); ok {
		return Hint{}
	}
	var h Hint
	if named, list, found := p.byName(body, label); found {
		if _, ok := named.Get(body); ok {
			h.Paths = append(h.Paths, named.render())
		} else {
			h.Stops = named.stopsAt(body)
		}
	} else if list != "" {
		h.Names = list
	}
	if h.Stops == "" && len(h.Paths) == 0 {
		h.Stops = p.stopsAt(body)
	}
	h.Paths = p.withSimilar(body, wrong, limit, h.Paths)
	if len(h.Paths) > limit {
		h.Paths = h.Paths[:limit]
	}
	return h
}

// withSimilar adds to paths the values Similar finds that go on from the part of p that resolves, a fan-out of p kept as one.
func (p Path) withSimilar(body any, wrong string, limit int, paths []string) []string {
	keep := p.resolvedPrefix(body)
	for _, s := range Similar(body, wrong, limit) {
		if !extends(s, keep) {
			continue
		}
		if alt := p.keepFanOut(s, body); !slices.Contains(paths, alt) {
			paths = append(paths, alt)
		}
	}
	return paths
}

// extends reports whether a suggested path goes on from the part of the wrong path that resolves, so a value from another place that merely ends the
// same way (the envelope's own status for an integration's status) or another record's reading (an empty record is never swapped for its neighbour's)
// is not offered. Nothing resolving at all accepts any suggestion.
func extends(suggested, resolved string) bool {
	if resolved == "" {
		return true
	}
	rest, ok := strings.CutPrefix(suggested, resolved)
	return ok && (rest == "" || rest[0] == '.' || rest[0] == '[')
}

// Misplaced catches a path that reads a value, but from the wrong record: a position into a list of named records whose record there is not the one
// the label names, while another record is. got is the name the position reads; fix is the path with that record named. Both are empty when the path
// is right, names its record already, or no record carries the label (then nothing is certain).
func Misplaced(body any, path, label string) (got, fix string) {
	p, err := Parse(path)
	if err != nil {
		return "", ""
	}
	v := body
	for i, s := range p.steps {
		if s.kind == stepIndex {
			if key, names, ok := recordNames(v, true); ok {
				if at, hit := namedAt(names, label); hit && at != s.index && s.index < len(names) {
					return names[s.index], p.swap(i, key, names[at]).render()
				}
			}
		}
		var ok bool
		if v, ok = firstOf(v, s); !ok {
			return "", ""
		}
	}
	return "", ""
}

// byName finds, in the part of p that resolves, a list of named records with one called label, and gives p with that record named. When no record
// carries the label but the list has names, list says them.
func (p Path) byName(body any, label string) (named Path, list string, found bool) {
	v := body
	for i, s := range p.steps {
		if s.kind == stepIndex {
			if key, names, ok := recordNames(v, false); ok {
				if at, hit := namedAt(names, label); hit {
					return p.swap(i, key, names[at]), "", true
				}
				if list == "" {
					list = namesText(p.prefix(i), key, names)
				}
			}
		}
		var ok bool
		if v, ok = firstOf(v, s); !ok {
			break
		}
	}
	return Path{}, list, false
}

// swap is p with the position step at i replaced by the record called name. A name the grammar cannot write leaves p as it was.
func (p Path) swap(i int, key, name string) Path {
	step, err := match(key, name)
	if err != nil {
		return p
	}
	steps := slices.Clone(p.steps)
	steps[i] = step
	return Path{steps: steps}
}

// keepFanOut turns the [0] a suggestion enters a list by into [*] where the wrong path fanned out over the same key, so "every resource" stays every
// one; a result that would read nothing is left as it was.
func (p Path) keepFanOut(suggested string, body any) string {
	sp, err := Parse(suggested)
	if err != nil || !p.HasAll() {
		return suggested
	}
	steps := slices.Clone(sp.steps)
	for i, s := range p.steps {
		if s.kind != stepAll || i == 0 || p.steps[i-1].kind != stepKey {
			continue
		}
		if j := listStepAfter(steps, p.steps[i-1].key); j >= 0 {
			steps[j] = step{kind: stepAll}
		}
	}
	out := Path{steps: steps}
	if _, ok := out.Get(body); !ok {
		return suggested
	}
	return out.render()
}

// listStepAfter is the position of the [0] that follows the key in steps, or -1.
func listStepAfter(steps []step, key string) int {
	for j := 1; j < len(steps); j++ {
		if steps[j].kind == stepIndex && steps[j].index == 0 && steps[j-1].kind == stepKey && steps[j-1].key == key {
			return j
		}
	}
	return -1
}

// resolvedPrefix is the longest part of p that resolves in body, "" when none does.
func (p Path) resolvedPrefix(body any) string {
	v := body
	for i, s := range p.steps {
		next, ok := firstOf(v, s)
		if !ok {
			return p.prefix(i)
		}
		v = next
	}
	return p.render()
}

// stopsAt says where p stops resolving in body, and what is there.
func (p Path) stopsAt(body any) string {
	v := body
	for i, s := range p.steps {
		next, ok := firstOf(v, s)
		if ok {
			v = next
			continue
		}
		return describeStop(p.prefix(i), v, s)
	}
	return ""
}

// firstOf takes one step, entering a [*] at its first item (only to see what is there).
func firstOf(v any, s step) (any, bool) {
	if s.kind != stepAll {
		return one(v, s)
	}
	list, ok := v.([]any)
	if !ok || len(list) == 0 {
		return nil, false
	}
	return list[0], true
}

// describeStop is the sentence for the step that found nothing at place, where v is.
func describeStop(place string, v any, s step) string {
	at := place
	if at == "" {
		at = "the answer"
	}
	switch x := v.(type) {
	case map[string]any:
		if s.kind == stepKey {
			return fmt.Sprintf("%s has the keys %s, not %q", at, keysText(x), s.key)
		}
		return fmt.Sprintf("%s is an object with the keys %s, not a list", at, keysText(x))
	case []any:
		return describeList(at, len(x), s)
	case nil:
		return at + " is null"
	}
	return at + " is a single value with nothing inside it"
}

// describeList is the sentence for a list that a step could not use.
func describeList(at string, n int, s step) string {
	switch {
	case n == 0:
		return at + " is an empty list: the answer held nothing there for what was asked"
	case s.kind == stepIndex:
		return fmt.Sprintf("%s has only %d items, so [%d] is past its end", at, n, s.index)
	case s.kind == stepMatch:
		return fmt.Sprintf("%s has %d items and none has %s=%s", at, n, s.key, s.text)
	}
	return fmt.Sprintf("%s is a list of %d items: write [n], [*] or [key=text] before going further", at, n)
}

// keysText is the keys of an object the grammar can name, sorted and bounded.
func keysText(m map[string]any) string {
	var keys []string
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if k == "" || utf8.RuneCountInString(k) > maxNameRunes || strings.ContainsAny(k, ".[]*=") {
			continue
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return "(none a path can name)"
	}
	more := len(keys) - maxHintKeys
	if more > 0 {
		keys = keys[:maxHintKeys]
	}
	out := strings.Join(keys, ", ")
	if more > 0 {
		out += fmt.Sprintf(" and %d more", more)
	}
	return out
}

// recordNames reads v as a list of at least two records that one key names, each by different text: the key and the names in order. With
// onlyNameKeys only a key that is usually a name counts, for a refusal of a path that does read a value, where a coincidence must not block a draft.
func recordNames(v any, onlyNameKeys bool) (key string, names []string, ok bool) {
	list, isList := v.([]any)
	if !isList || len(list) < 2 {
		return "", nil, false
	}
	first, isMap := list[0].(map[string]any)
	if !isMap {
		return "", nil, false
	}
	candidates := slices.Clone(nameKeys)
	for _, k := range slices.Sorted(maps.Keys(first)) {
		if !onlyNameKeys && !slices.Contains(candidates, k) {
			candidates = append(candidates, k)
		}
	}
	for _, k := range candidates {
		if names, ok = namesUnder(list, k); ok {
			return k, names, true
		}
	}
	return "", nil, false
}

// namesUnder is the text each item of list holds under key, when every item is a record with its own short text there.
func namesUnder(list []any, key string) ([]string, bool) {
	names := make([]string, 0, len(list))
	seen := map[string]bool{}
	for _, item := range list {
		m, isMap := item.(map[string]any)
		name, isText := "", false
		if isMap {
			name, isText = m[key].(string)
		}
		if !isText || name == "" || utf8.RuneCountInString(name) > maxNameRunes || seen[name] {
			return nil, false
		}
		seen[name] = true
		names = append(names, name)
	}
	return names, true
}

// namedAt is the position of the first name that is label, ignoring case and the dashes, underscores and spaces people write differently.
func namedAt(names []string, label string) (int, bool) {
	want := squash(label)
	if want == "" {
		return 0, false
	}
	i := slices.IndexFunc(names, func(n string) bool { return squash(n) == want })
	return i, i >= 0
}

func squash(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '-' || r == '_' || r == ' ' {
			return -1
		}
		return r
	}, strings.ToLower(s))
}

// namesText is the sentence listing the records of the list at place, bounded.
func namesText(place, key string, names []string) string {
	shown := names
	if len(shown) > maxHintNames {
		shown = shown[:maxHintNames]
	}
	out := fmt.Sprintf("the items of %s are named by %q: %s", place, key, strings.Join(shown, ", "))
	if len(names) > len(shown) {
		out += fmt.Sprintf(" and %d more", len(names)-len(shown))
	}
	return out + fmt.Sprintf("; pick one with [%s=name]", key)
}

// prefix is the path of the first n steps, "" for none.
func (p Path) prefix(n int) string { return Path{steps: p.steps[:n]}.render() }

// render writes the path in the grammar's own form.
func (p Path) render() string {
	var sb strings.Builder
	for i, s := range p.steps {
		switch s.kind {
		case stepKey:
			if i > 0 {
				sb.WriteByte('.')
			}
			sb.WriteString(s.key)
		case stepIndex:
			sb.WriteString("[" + strconv.Itoa(s.index) + "]")
		case stepAll:
			sb.WriteString("[*]")
		case stepMatch:
			sb.WriteString("[" + s.key + "=" + s.text + "]")
		}
	}
	return sb.String()
}
