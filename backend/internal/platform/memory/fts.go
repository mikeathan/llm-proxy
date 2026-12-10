package memory

import "strings"

// isFTSStopWord returns true for words that are common in task-file structure
// headings but carry no semantic value for FTS5 content search. Filtering them
// out improves BM25 ranking of task-relevant memory entries.
func isFTSStopWord(w string) bool { return ftsStopWords[w] }

var ftsStopWords = map[string]bool{
	"step": true, "task": true, "run": true, "use": true, "check": true, "the": true, "a": true, "an": true,
	"and": true, "or": true, "to": true, "in": true, "of": true, "for": true, "with": true, "on": true, "by": true,
	"at": true, "is": true, "be": true, "do": true, "not": true, "are": true, "was": true, "will": true, "can": true,
}

// ftsWordChar reports whether r may appear in an FTS term: ASCII letters and digits. Everything else separates terms.
func ftsWordChar(r rune) bool {
	return (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9')
}

// sanitiseFTSQuery removes characters that would cause FTS MATCH syntax errors.
// Splits on whitespace and joins terms with OR so that any matching word
// returns a result (default AND semantics are too restrictive for search).
func sanitiseFTSQuery(q string) string {
	// Any run of non-word characters (spaces, punctuation, FTS operators) is one separator.
	terms := strings.FieldsFunc(q, func(r rune) bool { return !ftsWordChar(r) })
	if len(terms) == 0 {
		return ""
	}
	cleaned := strings.Join(terms, " ")

	filtered := make([]string, 0, len(terms))
	for _, t := range terms {
		if !isFTSStopWord(t) {
			filtered = append(filtered, `"`+t+`"`)
		}
	}
	if len(filtered) == 0 {
		return cleaned // only stop words: keep them rather than search for nothing
	}
	return strings.Join(filtered, " OR ")
}
