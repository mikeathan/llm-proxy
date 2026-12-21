package scriptbuild

import (
	"bytes"
	"context"
	"encoding/json"
	"math"
	"strconv"
	"strings"

	"llm-proxy/internal/core/scriptsource"
)

// Field is one value a script is built to read (a script over MCP calls declares them): its label and the RFC 6901 JSON Pointers of every place it is
// read in the build's input. A field names places, never values.
type Field struct {
	Label string
	At    []string
}

// Bounds on a build's fields (the SDK holds the same numbers): four calls of eight fields, and the places one path may reach in a list.
const (
	MaxFields      = 32
	MaxFieldPlaces = 64
	// maxPointerBytes bounds one place.
	maxPointerBytes = 1024
	// maxLabelBytes bounds a label as the builder is told it.
	maxLabelBytes = 40
	// maxCheckRuns bounds the extra runs of one dependence check, its baseline included. Each runs jailed, under the build's own context and limits;
	// a field the budget does not reach counts as read, so running out never asks again.
	maxCheckRuns = 16
	// changesPerValue is how many changed values a field is tried with before the answer is taken not to depend on it.
	changesPerValue = 2
)

// cleanFields checks a request's fields against their bounds and makes each label one plain short line. ok is false for fields out of bounds.
func cleanFields(fields []Field) ([]Field, bool) {
	if len(fields) > MaxFields {
		return nil, false
	}
	out := make([]Field, 0, len(fields))
	for _, f := range fields {
		if len(f.At) == 0 || len(f.At) > MaxFieldPlaces {
			return nil, false
		}
		for _, p := range f.At {
			if len(p) > maxPointerBytes || !strings.HasPrefix(p, "/") {
				return nil, false
			}
		}
		out = append(out, Field{Label: head(cleanReason(f.Label), maxLabelBytes), At: append([]string(nil), f.At...)})
	}
	return out, true
}

// unreadError is a script whose answer does not depend on declared values while it repeats other values of the same answers; labels name them.
type unreadError struct{ labels []string }

func (e *unreadError) Error() string {
	return "the script's answer does not depend on " + strings.Join(e.labels, ", ")
}

// unread is the dependence check of a dry run that passed, for a build with declared fields. A field is flagged only when two things hold:
//   - the answer repeats a value of the same call's answer (the input's top-level key the field is under) that is not at a declared place, so the script
//     read something else of that answer; and
//   - the answer stays the same when the field's value changes (a boolean flipped, a number pushed far out either way, a text changed or emptied).
//
// A script that maps a value to words, rounds it, converts its unit, ranks or filters by it still answers differently for some change, so it is never
// flagged, and a flagged one only spends the build's one re-ask. The changed inputs go to the same jailed runner as the dry run and no value goes anywhere
// else. Every run after the first compares like with like: input decoded and written again by the same code.
func (s *Service) unread(ctx context.Context, def scriptsource.Def, input, out json.RawMessage, fields []Field) []string {
	doc, ok := decodeObject(input)
	if !ok {
		return nil
	}
	echoed := echoedAnswers(doc, decodeJSON(out), fields)
	if len(echoed) == 0 {
		return nil
	}
	c := check{s: s, ctx: ctx, def: def, input: input}
	if c.baseline, ok = c.run(doc); !ok {
		return nil
	}
	var labels []string
	for _, f := range fields {
		if echoed[answerOf(f)] && !c.depends(f) {
			labels = append(labels, f.Label)
		}
	}
	return labels
}

// check is one dependence check's runs: the budget they share and the answer every changed input is compared with.
type check struct {
	s        *Service
	ctx      context.Context
	def      scriptsource.Def
	input    json.RawMessage
	baseline json.RawMessage
	runs     int
}

// run runs the script on doc. ok is false when it did not print an answer, or when the budget or the build's time is spent.
func (c *check) run(doc any) (json.RawMessage, bool) {
	if c.runs >= maxCheckRuns || c.ctx.Err() != nil {
		return nil, false
	}
	c.runs++
	in, err := json.Marshal(doc)
	if err != nil {
		return nil, false
	}
	out, err := c.def.Apply(c.ctx, c.s.cfg.Runner, in)
	return out, err == nil
}

// depends says whether the answer moves with the field: true as soon as one change of its values changes the answer, stops the script or cannot be run
// (no budget or time left), and true when nothing could be tried (no value of a kind that can be changed), so a field is flagged only on evidence.
func (c *check) depends(f Field) bool {
	tried := false
	for k := range changesPerValue {
		doc, ok := decodeObject(c.input)
		if !ok || !changeAll(doc, f.At, k) {
			continue
		}
		tried = true
		out, ok := c.run(doc)
		if !ok || !bytes.Equal(out, c.baseline) {
			return true
		}
	}
	return !tried
}

// changeAll replaces the value at each place with its k-th change. It reports whether any was changed.
func changeAll(doc any, places []string, k int) bool {
	changed := false
	for _, p := range places {
		toks := pointerTokens(p)
		v, ok := valueAt(doc, toks)
		if !ok {
			continue
		}
		if nv, ok := changedValue(v, k); ok && setAt(doc, toks, nv) {
			changed = true
		}
	}
	return changed
}

// changedValue is the k-th change of a plain value, of the same JSON type so the recorded shape still fits: a boolean flipped; a number pushed far below
// and far above zero, past any threshold a script may compare it with; a text with words added, then emptied. ok is false when there is no k-th change.
func changedValue(v any, k int) (any, bool) {
	switch x := v.(type) {
	case bool:
		return !x, k == 0
	case json.Number:
		f, err := x.Float64()
		far := (math.Abs(f) + 1) * 1000
		if err != nil || math.IsInf(far, 0) || k > 1 {
			return nil, false
		}
		if k == 0 {
			far = -far
		}
		return json.Number(strconv.FormatFloat(far, 'f', -1, 64)), true
	case string:
		if k == 0 {
			return x + " (changed)", true
		}
		return "", k == 1 && x != ""
	}
	return nil, false
}

// echoedAnswers names the call answers (top-level keys of the input) of which the script's answer repeats a value found at no declared place, and that
// is no declared field's value either. Only texts and numbers count: a true or false repeats by chance.
func echoedAnswers(doc map[string]any, out any, fields []Field) map[string]bool {
	printed := map[string]bool{}
	walkScalars(out, "", func(_ string, text string) { printed[text] = true })
	declared, declaredValues := map[string]bool{}, map[string]bool{}
	for _, f := range fields {
		for _, p := range f.At {
			declared[p] = true
			if v, ok := valueAt(doc, pointerTokens(p)); ok {
				declaredValues[scalarText(v)] = true
			}
		}
	}
	echoed := map[string]bool{}
	for name, answer := range doc {
		walkScalars(answer, "/"+escapeToken(name), func(at, text string) {
			if printed[text] && !declared[at] && !declaredValues[text] {
				echoed[name] = true
			}
		})
	}
	return echoed
}

// walkScalars calls fn with the place and text of every text and number under v.
func walkScalars(v any, at string, fn func(at, text string)) {
	switch x := v.(type) {
	case map[string]any:
		for k, child := range x {
			walkScalars(child, at+"/"+escapeToken(k), fn)
		}
	case []any:
		for i, child := range x {
			walkScalars(child, at+"/"+strconv.Itoa(i), fn)
		}
	default:
		if text := scalarText(v); text != "" {
			fn(at, text)
		}
	}
}

// scalarText is a text or a number as one comparable text (a number by its value, so 21.0 and 21 are the same), "" for anything else or an empty text.
func scalarText(v any) string {
	switch x := v.(type) {
	case string:
		if x != "" {
			return "s:" + x
		}
	case json.Number:
		if f, err := x.Float64(); err == nil {
			return "n:" + strconv.FormatFloat(f, 'g', -1, 64)
		}
	}
	return ""
}

// answerOf is the top-level key of the input a field is under: the call whose answer holds it.
func answerOf(f Field) string {
	if len(f.At) == 0 {
		return ""
	}
	toks := pointerTokens(f.At[0])
	if len(toks) == 0 {
		return ""
	}
	return toks[0]
}

func decodeJSON(raw json.RawMessage) any {
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return nil
	}
	return v
}

func decodeObject(raw json.RawMessage) (map[string]any, bool) {
	m, ok := decodeJSON(raw).(map[string]any)
	return m, ok
}

// pointerTokens splits an RFC 6901 pointer into its unescaped tokens; "" is the whole document.
func pointerTokens(p string) []string {
	if p == "" {
		return nil
	}
	toks := strings.Split(strings.TrimPrefix(p, "/"), "/")
	for i, t := range toks {
		toks[i] = strings.ReplaceAll(strings.ReplaceAll(t, "~1", "/"), "~0", "~")
	}
	return toks
}

func escapeToken(t string) string {
	return strings.ReplaceAll(strings.ReplaceAll(t, "~", "~0"), "/", "~1")
}

// step takes one pointer token into an object or a list.
func step(v any, tok string) (any, bool) {
	switch x := v.(type) {
	case map[string]any:
		got, ok := x[tok]
		return got, ok
	case []any:
		i, err := strconv.Atoi(tok)
		if err != nil || i < 0 || i >= len(x) {
			return nil, false
		}
		return x[i], true
	}
	return nil, false
}

func valueAt(doc any, toks []string) (any, bool) {
	v := doc
	for _, t := range toks {
		var ok bool
		if v, ok = step(v, t); !ok {
			return nil, false
		}
	}
	return v, true
}

// setAt replaces the value at the place toks names; the whole document (no tokens) is never replaced.
func setAt(doc any, toks []string, nv any) bool {
	if len(toks) == 0 {
		return false
	}
	parent, ok := valueAt(doc, toks[:len(toks)-1])
	if !ok {
		return false
	}
	last := toks[len(toks)-1]
	switch x := parent.(type) {
	case map[string]any:
		x[last] = nv
		return true
	case []any:
		i, err := strconv.Atoi(last)
		if err != nil || i < 0 || i >= len(x) {
			return false
		}
		x[i] = nv
		return true
	}
	return false
}
