package assistant

import (
	"strings"
	"unicode"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
)

// A fact the model answers from its index line (SPEC-004 §4.2) is never fetched, so neither memory_search nor injection
// counts it, and the stale sweep (SPEC-004 §9) would propose a fact that is in daily use. The only evidence left is the
// answer itself: if it carries distinctive words that only that line has, and that nothing else in the run (question, recalled
// block, tool results) supplied, the model read the line. A wrong match keeps a fact out of the sweep, which hides stale
// facts; a miss proposes a fact in use, which the owner can Keep. The first build credited on one shared word and on text
// past the line's clip, and over-credited on vertex (docs/learnings/memory.md, 2026-12-06), so the rule is strict.

// indexCreditMinLetters is the shortest word that counts; a number counts from two digits.
const indexCreditMinLetters = 4

// indexCreditStopWords are common words long enough to count that a line may hold alone.
var indexCreditStopWords = map[string]bool{
	"that": true, "this": true, "with": true, "from": true, "have": true, "will": true, "when": true, "then": true,
	"than": true, "they": true, "their": true, "there": true, "which": true, "while": true, "where": true, "about": true,
	"after": true, "before": true, "every": true, "each": true, "into": true, "over": true, "only": true, "also": true,
	"some": true, "such": true, "does": true, "been": true, "were": true, "what": true, "your": true, "using": true,
	"should": true, "would": true, "could": true, "because": true, "other": true, "more": true, "most": true, "just": true,
}

func indexCreditWords(text string) map[string]bool {
	out := map[string]bool{}
	for _, w := range strings.FieldsFunc(strings.ToLower(text), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) }) {
		out[w] = true
	}
	return out
}

func isDistinctiveWord(w string) bool {
	if indexCreditStopWords[w] {
		return false
	}
	digits := 0
	for _, r := range w {
		if unicode.IsDigit(r) {
			digits++
		}
	}
	if digits == len([]rune(w)) {
		return digits >= 2
	}
	return len([]rune(w)) >= indexCreditMinLetters
}

// indexCreditNeed is how many of its own distinctive words a line must see in the answer: two, or all of them when the line
// has fewer than two. One shared common word ("sensor", "minutes") is not evidence that the model read the line (live case
// 2026-12-06, docs/learnings/memory.md).
const indexCreditNeed = 2

// evidenceText is every word the answer could have taken from somewhere other than an index line: the question, the
// recalled block (those facts are already counted by recall), the tool results of the run, and the rest of the request:
// the system prompt and the tool descriptions, whose words ("dashboard", "panel") the model uses without any memory.
func evidenceText(question, recallBlock, toolText string, history []proxy.Message) string {
	var b strings.Builder
	b.WriteString(question)
	b.WriteByte('\n')
	b.WriteString(recallBlock)
	b.WriteByte('\n')
	b.WriteString(toolText)
	for _, m := range history {
		// The stored system message is the plain head: the index lines are added to the request copy only.
		if m.Role == proxy.ToolRole || m.Role == proxy.SystemRole {
			b.WriteByte('\n')
			b.WriteString(m.Content)
		}
	}
	return b.String()
}

// answeredIndexFacts returns the index facts whose line the answer used. It reads the line as the model saw it
// (clipIndexLine, the same text renderIndexSection put in the prompt) and counts the distinctive words that no other line
// holds, that the evidence text (see evidenceText) lacks, and that the answer carries; a line needs indexCreditNeed of
// them, or all of its own when it has fewer.
func answeredIndexFacts(index []memory.MemoryEntry, seen, answer string) []memory.MemoryEntry {
	if len(index) == 0 || strings.TrimSpace(answer) == "" {
		return nil
	}
	lineWords := make([]map[string]bool, len(index))
	holders := map[string]int{} // word -> how many lines hold it
	for i, e := range index {
		lineWords[i] = indexCreditWords(clipIndexLine(factText(e)))
		for w := range lineWords[i] {
			holders[w]++
		}
	}
	known, said := indexCreditWords(seen), indexCreditWords(answer)
	var used []memory.MemoryEntry
	for i, e := range index {
		own, hit := lineEvidence(lineWords[i], holders, known, said)
		if hit > 0 && hit >= min(indexCreditNeed, own) {
			used = append(used, e)
		}
	}
	return used
}

// lineEvidence counts a line's own distinctive words (held by no other line) and how many of them only the answer supplied.
func lineEvidence(words map[string]bool, holders map[string]int, known, said map[string]bool) (own, hit int) {
	for w := range words {
		if holders[w] != 1 || !isDistinctiveWord(w) {
			continue
		}
		own++
		if !known[w] && said[w] {
			hit++
		}
	}
	return own, hit
}

// noteToolText adds the names and descriptions of tools the run has not carried before: the list grows mid-run (a guide
// tool opens a server's tools), and the words of a later tool are the model's vocabulary too.
func (a *Agent) noteToolText(tools []proxy.Tool) {
	if a.runS == nil {
		return
	}
	var b strings.Builder
	b.WriteString(a.runS.prompt.toolText)
	for _, t := range tools {
		if strings.Contains(a.runS.prompt.toolText, "\n"+t.Function.Name+" ") || strings.HasPrefix(a.runS.prompt.toolText, t.Function.Name+" ") {
			continue
		}
		b.WriteString(t.Function.Name)
		b.WriteByte(' ')
		b.WriteString(t.Function.Description)
		b.WriteByte('\n')
	}
	a.runS.prompt.toolText = b.String()
}

// creditIndexAnswer counts the index facts the run's final answer read as used (in memory only, like every usage count).
func (a *Agent) creditIndexAnswer(answer string) {
	if a.runS == nil || a.deps.MemoryStore == nil || len(a.runS.prompt.indexShown) == 0 || a.runS.prompt.recallAnchor == "" {
		return
	}
	seen := evidenceText(a.runS.prompt.recallAnchor, a.runS.prompt.memoryChanges+"\n"+a.runS.prompt.recallBlock, a.runS.prompt.toolText, a.runS.history)
	if used := answeredIndexFacts(a.runS.prompt.indexShown, seen, answer); len(used) > 0 {
		a.deps.MemoryStore.RecordSearched(used)
	}
}
