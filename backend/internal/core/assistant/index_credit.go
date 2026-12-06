package assistant

import (
	"strings"
	"unicode"

	"llm-proxy/internal/platform/memory"
)

// A fact the model answers from its index line (SPEC-004 §4.2) is never fetched, so neither memory_search nor injection
// counts it, and the stale sweep (SPEC-004 §9) would propose a fact that is in daily use. The only evidence left is the
// answer itself: if it carries a word that only that line has and the question did not, the model read the line. The rule
// errs the safe way: a wrong match only keeps a fact out of the sweep.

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

// answeredIndexFacts returns the index facts whose line the answer used: the answer holds a distinctive word of the line that
// the question lacks and no other line in the index holds.
func answeredIndexFacts(index []memory.MemoryEntry, question, answer string) []memory.MemoryEntry {
	if len(index) == 0 || strings.TrimSpace(answer) == "" {
		return nil
	}
	lineWords := make([]map[string]bool, len(index))
	holders := map[string]int{} // word -> how many lines hold it
	for i, e := range index {
		lineWords[i] = indexCreditWords(factText(e))
		for w := range lineWords[i] {
			holders[w]++
		}
	}
	asked, said := indexCreditWords(question), indexCreditWords(answer)
	var used []memory.MemoryEntry
	for i, e := range index {
		for w := range lineWords[i] {
			if holders[w] == 1 && !asked[w] && said[w] && isDistinctiveWord(w) {
				used = append(used, e)
				break
			}
		}
	}
	return used
}

// creditIndexAnswer counts the index facts the run's final answer read as used (in memory only, like every usage count).
func (a *Agent) creditIndexAnswer(answer string) {
	if a.runS == nil || a.deps.MemoryStore == nil || len(a.runS.prompt.indexShown) == 0 || a.runS.prompt.recallAnchor == "" {
		return
	}
	if used := answeredIndexFacts(a.runS.prompt.indexShown, a.runS.prompt.recallAnchor, answer); len(used) > 0 {
		a.deps.MemoryStore.RecordSearched(used)
	}
}
