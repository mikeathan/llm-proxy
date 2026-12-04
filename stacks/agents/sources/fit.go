package sources

import (
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"llm-proxy-stacks/agents/pick"
	"llm-proxy-stacks/sdk"
)

// The reading as the model reads it, fitted to what the chat keeps. A chat keeps a few thousand characters of a tool's answer and cuts the
// rest out of the middle, so an answer that does not fit is shortened here instead: the longest list keeps as many whole items as fit and
// says how many it left out, and an answer with no list to shorten is replaced by its top-level keys. Each shortened answer carries a note
// that tells the model what to do next, because "cut here" alone sent it looking for the data another way (learnings/mcp.md, 2026-12-03).

const (
	// fitMargin is room kept under the chat's limit: the core decodes the answer and writes it again, which can respell a number.
	fitMargin = 64
	// minFit is the smallest limit fitted to; a smaller one still gets the header and the note.
	minFit = 512
	// maxShapeKeys bounds the keys named when an answer has no list to shorten.
	maxShapeKeys = 40
	// maxPickExamples bounds the value paths a cut list suggests.
	maxPickExamples = 12
	// maxCutSample is the most items of a list shown when it did not fit. A cut list is a sample, not an answer: with a screenful of rows the
	// model wrote a table of the rest from memory (vertex conv chk_a, 2026-12-04), so it sees a few rows, the count and the paths to pick.
	maxCutSample = 5
	// maxPlainRunes is the longest text a field may have to be offered as a pick.
	maxPlainRunes = 100
)

// redraftAdvice ends every note: the way to a smaller answer is a read that picks values, never another route to the address.
const redraftAdvice = "Say in one line why the list could not be shown, and fix it with " + stacksdk.ProposeSourceTool + ": a read of the same name that picks only " +
	"the values the question needs (for a list, <list>[*].<field>, taken from pick_examples). " + stacksdk.DraftFixRule + " Do not fetch this address another way."

// The notes a shortened answer carries.
const (
	listCutNote  = "The answer was too large for this chat, so only a sample of its first items is shown, which is not the list: never write the rest of it from memory or call the sample the list (see shown; pick_examples are paths this list's own fields allow). " + redraftAdvice
	shapeCutNote = "The answer was too large for this chat and has no list to shorten, so only its top-level keys are shown. " + redraftAdvice
	textCutNote  = "The answer was too large for this chat, so only its start is shown. " + redraftAdvice
)

// listSlot is where the longest list of a reading is: a picked value (value >= 0), a key of the answer, or the answer itself (key "").
type listSlot struct {
	value int
	key   string
	rows  bool // the items are the rows of a Reading (rows.go)
	items []any
}

// listed are the values the model reads beside the rows: all of them, or the ones that are not in the rows.
func (r Reading) listed() []Value {
	if r.Rows != nil && !r.keepValues {
		return r.Rows.Rest
	}
	return r.Values
}

// ToolText is the reading as the model reads it: the fields, or the answer when the read picks none, within limit characters (the chat's
// limit from stacksdk.ResultChars; zero or less means maxRawBytes).
func (r Reading) ToolText(limit int) string {
	text, _ := r.Fit(limit)
	return text
}

// Fit is ToolText and whether the answer had to be shortened, so a caller can remember that a read needs picked values.
func (r Reading) Fit(limit int) (string, bool) {
	r.keepValues = limit <= 0
	if limit <= 0 || limit > maxRawBytes {
		limit = maxRawBytes
	}
	limit = max(limit-fitMargin, minFit)
	if text, ok := encodeWithin(r.whole(), limit); ok {
		return text, false
	}
	if slot, ok := r.longestList(); ok {
		if text, ok := r.fitList(slot, limit); ok {
			return text, true
		}
	}
	if s, ok := r.Body.(string); ok && r.Values == nil {
		return r.fitText(s, limit), true
	}
	return r.shape(limit), true
}

func (r Reading) header() map[string]any {
	return map[string]any{"source": r.Source, "read": r.Read, "fetched_at": r.FetchedAt.UTC().Format(time.RFC3339)}
}

func (r Reading) whole() map[string]any {
	out := r.header()
	switch {
	case r.Rows != nil:
		out["rows"] = r.Rows.Items
		if vals := r.listed(); len(vals) > 0 {
			out["values"] = vals
		}
		if len(r.Rows.Units) > 0 {
			out["units"] = r.Rows.Units
		}
	case r.Values != nil:
		out["values"] = r.Values
	default:
		out["answer"] = r.Body
	}
	return out
}

// encodeWithin writes v as JSON and reports whether it is within limit characters.
func encodeWithin(v any, limit int) (string, bool) {
	b, err := json.Marshal(v)
	if err != nil {
		return `{"error":"the answer could not be written"}`, true
	}
	return string(b), len(b) <= limit
}

// longestList finds the list with the most items among the picked values, or in the answer itself and its top-level keys.
func (r Reading) longestList() (listSlot, bool) {
	best := listSlot{value: -1}
	consider := func(s listSlot) {
		if len(s.items) > len(best.items) {
			best = s
		}
	}
	if r.Values != nil {
		if r.Rows != nil {
			consider(listSlot{value: -1, rows: true, items: r.Rows.Items})
		}
		for i, v := range r.listed() {
			if items, ok := v.Value.([]any); ok {
				consider(listSlot{value: i, items: items})
			}
		}
		return best, len(best.items) > 0
	}
	switch body := r.Body.(type) {
	case []any:
		consider(listSlot{value: -1, items: body})
	case map[string]any:
		for _, k := range slices.Sorted(maps.Keys(body)) {
			if items, ok := body[k].([]any); ok {
				consider(listSlot{value: -1, key: k, items: items})
			}
		}
	}
	return best, len(best.items) > 0
}

// withFirst is the reading with the slot's list cut to its first n items, saying so.
func (r Reading) withFirst(s listSlot, n int) map[string]any {
	out := r.whole()
	part := s.items[:n]
	switch {
	case s.rows:
		out["rows"] = part
	case s.value >= 0:
		values := slices.Clone(r.listed())
		values[s.value].Value = part
		out["values"] = values
	case s.key == "":
		out["answer"] = part
	default:
		answer := maps.Clone(r.Body.(map[string]any))
		answer[s.key] = part
		out["answer"] = answer
	}
	out["shown"] = fmt.Sprintf("%d of %d items%s", n, len(s.items), slotName(r, s))
	if picks := pickExamples(s); len(picks) > 0 {
		out["pick_examples"] = picks
	}
	out["note"] = listCutNote
	return out
}

// pickExamples are value paths the owner could pick from the list, built from the plain fields (text, number, yes/no) of its first item, so
// a model that offers to redraft the read names real paths of this source and not a guess. The fields a person reads a list by (a name, a
// title, a label, a year or date, a status) come first, and then the rest in key order, because an item can have dozens of fields and a
// fixed count taken in key order would miss the ones that matter. A path the picker would refuse (a key with a dot or a bracket) is left
// out. Only a list of the answer is covered: a list the read already picked has no path to build on here.
func pickExamples(s listSlot) []string {
	if s.value >= 0 || s.rows || len(s.items) == 0 {
		return nil
	}
	first, ok := s.items[0].(map[string]any)
	if !ok {
		return nil
	}
	prefix := s.key + "[*]."
	var keys []string
	for _, k := range slices.Sorted(maps.Keys(first)) {
		if plainField(first[k]) {
			keys = append(keys, k)
		}
	}
	slices.SortStableFunc(keys, func(a, b string) int { return pickRank(a) - pickRank(b) })
	var out []string
	for _, k := range keys {
		if _, err := pick.Parse(prefix + k); err != nil {
			continue
		}
		out = append(out, prefix+k)
		if len(out) == maxPickExamples {
			break
		}
	}
	return out
}

// plainField is a value a list line can show: short text, a number or yes/no. Long text is a description or a file path, not a label.
func plainField(v any) bool {
	switch x := v.(type) {
	case string:
		return utf8.RuneCountInString(x) <= maxPlainRunes
	case float64, bool:
		return true
	}
	return false
}

// labelWords are what a person reads a list by; a key containing one ranks first.
var labelWords = []string{"name", "title", "label", "year", "date", "status"}

func pickRank(key string) int {
	k := strings.ToLower(key)
	for _, w := range labelWords {
		if strings.Contains(k, w) {
			return 0
		}
	}
	return 1
}

func slotName(r Reading, s listSlot) string {
	switch {
	case s.rows:
		return " of rows"
	case s.value >= 0:
		return " of " + r.listed()[s.value].Label
	case s.key != "":
		return " of " + s.key
	}
	return ""
}

// fitList keeps the most whole items of the slot's list that fit, up to maxCutSample, by halving; false when not even none fits.
func (r Reading) fitList(s listSlot, limit int) (string, bool) {
	text, ok := encodeWithin(r.withFirst(s, 0), limit)
	if !ok {
		return "", false
	}
	lo, hi := 0, min(len(s.items)-1, maxCutSample) // the whole list did not fit
	for lo < hi {
		mid := (lo + hi + 1) / 2
		if t, fits := encodeWithin(r.withFirst(s, mid), limit); fits {
			lo, text = mid, t
		} else {
			hi = mid - 1
		}
	}
	return text, true
}

// fitText keeps the start of a text answer that fits.
func (r Reading) fitText(s string, limit int) string {
	out := r.header()
	out["note"] = textCutNote
	room := limit - len(mustEncode(out)) - len(`,"answer":""`)
	out["answer"] = cutBytes(s, room)
	for {
		if text, ok := encodeWithin(out, limit); ok || room <= 0 {
			return text
		}
		room /= 2 // escapes made it longer than its bytes
		out["answer"] = cutBytes(s, room)
	}
}

// shape names the answer's top-level keys in place of an answer too large to send and with no list to shorten.
func (r Reading) shape(limit int) string {
	out := r.header()
	out["note"] = shapeCutNote
	keys := []string{}
	if body, ok := r.Body.(map[string]any); ok && r.Values == nil {
		keys = slices.Sorted(maps.Keys(body))
	}
	for _, v := range r.Values {
		keys = append(keys, v.Label)
	}
	for n := min(len(keys), maxShapeKeys); n >= 0; n /= 2 {
		out["keys"] = keys[:n]
		if text, ok := encodeWithin(out, limit); ok || n == 0 {
			return text
		}
	}
	return mustEncode(out)
}

func mustEncode(v any) string {
	text, _ := encodeWithin(v, 0)
	return text
}

// cutBytes keeps at most n bytes of s, on a character boundary.
func cutBytes(s string, n int) string {
	if n <= 0 {
		return ""
	}
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
