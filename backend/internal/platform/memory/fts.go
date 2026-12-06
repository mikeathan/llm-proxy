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

// sanitiseFTSQuery removes characters that would cause FTS MATCH syntax errors.
// Splits on whitespace and joins terms with OR so that any matching word
// returns a result (default AND semantics are too restrictive for search).
func sanitiseFTSQuery(q string) string {
	var b strings.Builder
	b.Grow(len(q))
	inSpace := false
	for _, r := range q {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == ' ' {
			if r == ' ' {
				if !inSpace {
					b.WriteRune(' ')
					inSpace = true
				}
			} else {
				b.WriteRune(r)
				inSpace = false
			}
		} else {
			if !inSpace {
				b.WriteRune(' ')
				inSpace = true
			}
		}
	}
	cleaned := strings.TrimSpace(b.String())
	if cleaned == "" {
		return cleaned
	}

	terms := strings.Fields(cleaned)
	filtered := make([]string, 0, len(terms))
	for _, t := range terms {
		if !isFTSStopWord(t) {
			filtered = append(filtered, t)
		}
	}
	if len(filtered) == 0 {
		return cleaned
	}

	quoted := make([]string, len(filtered))
	for i, t := range filtered {
		quoted[i] = `"` + t + `"`
	}
	return strings.Join(quoted, " OR ")
}
