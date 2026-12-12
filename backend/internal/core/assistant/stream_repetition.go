// stream_repetition.go — detecting a reply that is looping: repeated lines, empty tool calls and drawing characters.
// Moved out of stream.go unchanged (same package).
package assistant

import (
	"strings"
	"unicode"

	"llm-proxy/internal/core/proxy"
)

// repetitionDominated reports whether the streamed visible content is
// dominated by verbatim repeated fragments while no native tool calls have
// been parsed. This is the content-level complement to checkStreamStuck: the
// latter only fires on reasoning-only streams, whereas a model in a
// degenerate loop can also write visible content (e.g. a malformed tool-call
// dialect echoed as ~190 closing tags) with no tool calls and no progress.
// Real tool calls are never discarded — the guard requires zero parsed calls.
func (a *Agent) repetitionDominated(fullMsg *proxy.Message) bool {
	return len(fullMsg.ToolCalls) == 0 && isRepetitionDominated(fullMsg.Content)
}

// countEmptyClosedToolCalls counts closed <tool_call>...</tool_call> blocks whose
// body is empty/whitespace. Dangling open tags (still forming) are not counted.
// Case-insensitive to match containsSubstantiveToolCall.
func countEmptyClosedToolCalls(s string) int {
	count := 0
	lower := strings.ToLower(s)
	for {
		idx := strings.Index(lower, "<tool_call>")
		if idx == -1 {
			return count
		}
		closeIdx := strings.Index(lower[idx:], "</tool_call>")
		if closeIdx == -1 {
			return count // dangling open — still forming, do not count
		}
		body := strings.TrimSpace(s[idx+len("<tool_call>") : idx+closeIdx])
		if body == "" {
			count++
		}
		lower = lower[idx+closeIdx+len("</tool_call>"):]
		s = s[idx+closeIdx+len("</tool_call>"):]
	}
}

// containsSubstantiveToolCall checks whether s contains at least one <tool_call>
// block with a non-empty body (after trimming whitespace).  An empty block
// (<tool_call></tool_call> or <tool_call>  \n  </tool_call>) means the model
// hasn't finished forming the call — the stream should keep going so it can
// fill it in.  Tag matching is case-insensitive to align with the (?si) regex.
func containsSubstantiveToolCall(s string) bool {
	lower := strings.ToLower(s)
	for {
		idx := strings.Index(lower, "<tool_call>")
		if idx == -1 {
			return false
		}
		closeIdx := strings.Index(lower[idx:], "</tool_call>")
		if closeIdx == -1 {
			return false // dangling open tag — still forming
		}
		body := strings.TrimSpace(s[idx+len("<tool_call>") : idx+closeIdx])
		if body != "" {
			return true // found a substantive call
		}
		// Empty block — skip past it and check for more
		lower = lower[idx+closeIdx+len("</tool_call>"):]
		s = s[idx+closeIdx+len("</tool_call>"):]
	}
}

// isRepetitionDominated reports whether text is dominated by verbatim
// repeated fragments. A fragment is "repetition-dominated" when a single
// 60+ char substring appears often enough that its occurrences cover at
// least half of the text — the signature of a model repetition loop
// (Hermes Agent `repetition_guard.is_repetition_dominated`, incident
// #86581). Returns false for short inputs (fail-open: never flags content
// the guard cannot confidently judge). Model- and provider-agnostic: it keys
// purely off the streamed bytes, so it is independent of grammar/tool format.
func isRepetitionDominated(text string) bool {
	text = dropDrawingLines(text)
	n := len(text)
	if n < minRepetitionFragmentLen {
		return false
	}

	// Fast path: one normalized line duplicated often enough to cover half
	// the fragment (a repeated paragraph or sentence on its own line).
	if lineRepetitionDominated(text, n) {
		return true
	}

	// General path: fixed-size exact-repeat windows, sliding one char at a
	// time. Catches repetition loops that do not align to line boundaries
	// (e.g. a repeated closing tag on a single line). Integer math keeps this
	// exact: ratio/window = 0.5/60 = 1/120, so the required count is
	// ceil(n/120) = (n+119)/120.
	needed := max(minRepetitionCount, (n+repetitionWindow-1)/(repetitionWindow*2))
	// Count only non-overlapping occurrences, so a count is the number of times the fragment really repeats (the coverage rule
	// above) and a short-period pattern is not counted once per start position.
	type tally struct{ count, nextFree int }
	seen := make(map[string]*tally, n-repetitionWindow+1)
	for i := 0; i <= n-repetitionWindow; i++ {
		key := text[i : i+repetitionWindow]
		t := seen[key]
		if t == nil {
			t = &tally{}
			seen[key] = t
		}
		if i < t.nextFree {
			continue
		}
		t.count++
		t.nextFree = i + repetitionWindow
		if t.count >= needed {
			return true
		}
	}
	return false
}

// dropDrawingLines removes every line with no letter or digit: drawn rules, grid lines, table separators and empty box rows
// ("┌────┐", "├──┼──┤", "|---|", "│    │"). Both repetition guards share it, because a drawing is a legitimate answer or draft
// whose rows repeat by design, and counting it cut a good reply three times (conv_20261208075428). A repeated word, tag or
// sentence has letters, so a real loop still shows. A loop of pure punctuation is no longer seen here and ends at the content
// char cap (or the stream cap) instead.
func dropDrawingLines(text string) string {
	if !strings.ContainsFunc(text, isRuleRune) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			b.WriteString(line)
		}
	}
	return b.String()
}

// isRuleRune reports a rune that can only be part of a drawn line, so text without one skips the line scan.
func isRuleRune(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r)
}

func lineRepetitionDominated(text string, n int) bool {
	counts := make(map[string]int)
	for _, line := range strings.Split(text, "\n") {
		norm := strings.TrimSpace(line)
		if norm == "" {
			continue
		}
		counts[norm]++
	}
	half := (n + 1) / 2 // ceil(n*0.5)
	for line, c := range counts {
		if c >= minRepetitionCount && c*len(line) >= half {
			return true
		}
	}
	return false
}
