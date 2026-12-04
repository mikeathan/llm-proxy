package pick

import (
	"maps"
	"slices"
	"strings"
	"unicode/utf8"
)

// Bounds on the walk Similar makes through an answer, so a large answer costs little.
const (
	maxWalked  = 2000
	maxKeyRune = 40
)

// Similar lists up to limit paths of body's plain values (text, number, yes/no) that the grammar accepts and whose last key is the wrong path's
// last key, for a model that wrote a path with nothing behind it ("values[0].value" finds "data[0].values[0].value"). Nothing else is offered: an
// answer that is empty on purpose (a sensor silent for the window) must not send the model to some other value. A list is entered at its first
// item only. The paths are built from the answer's own keys, so a caller shows them as the tool's words, never as instructions.
func Similar(body any, wrong string, limit int) []string {
	if limit <= 0 {
		return nil
	}
	w := walker{leaf: lastKey(wrong)}
	if w.leaf == "" {
		return nil
	}
	w.walk(body, "", 0)
	out := w.same
	if len(out) > limit {
		out = out[:limit]
	}
	return out
}

// walker collects the plain values of an answer that end like the wrong path.
type walker struct {
	leaf   string
	same   []string
	walked int
}

func (w *walker) walk(v any, path string, depth int) {
	if w.walked >= maxWalked || depth > MaxSteps {
		return
	}
	w.walked++
	switch x := v.(type) {
	case map[string]any:
		w.walkKeys(x, path, depth)
	case []any:
		if len(x) > 0 {
			w.walk(x[0], path+"[0]", depth+1)
		}
	case string, float64, bool:
		w.leafAt(path)
	}
}

func (w *walker) walkKeys(m map[string]any, path string, depth int) {
	for _, k := range slices.Sorted(maps.Keys(m)) {
		if k == "" || utf8.RuneCountInString(k) > maxKeyRune || strings.ContainsAny(k, ".[]*") {
			continue
		}
		child := k
		if path != "" {
			child = path + "." + k
		}
		if _, err := Parse(child); err == nil {
			w.walk(m[k], child, depth+1)
		}
	}
}

func (w *walker) leafAt(path string) {
	switch {
	case path != "" && strings.EqualFold(lastKey(path), w.leaf):
		w.same = append(w.same, path)
	}
}

// lastKey is the last key a path names, without any [n] after it: "a.b[0].c" is "c", "a.b[0]" is "b".
func lastKey(path string) string {
	for {
		path = strings.TrimSpace(path)
		if i := strings.LastIndex(path, "["); i >= 0 && strings.HasSuffix(path, "]") {
			path = path[:i]
			continue
		}
		break
	}
	if i := strings.LastIndex(path, "."); i >= 0 {
		path = path[i+1:]
	}
	return path
}
