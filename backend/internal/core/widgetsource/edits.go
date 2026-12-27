package widgetsource

import (
	"slices"
	"strings"

	"llm-proxy/internal/core/scriptsource"
)

// A change of an experiment may be answered with the places that change (ADR-0205): 30 KB written again for one colour took minutes, and lost things on the way
// that nobody asked to change. An edit is taken only when its old lines stand in the page exactly once, to the letter; there is no guessing at what was meant,
// and an answer with one that does not fit is asked for again as the whole page.

const (
	editOld  = "<<<<<<< SEARCH"
	editTurn = "======="
	editEnd  = ">>>>>>> REPLACE"
)

// editHelp tells how a change may be answered; %s is the noun.
const editHelp = `Keep everything the change does not touch. Reply in the shorter of two ways:
- With the places that change, when that is less than half of it: one fenced code block marked edit, with one part for each place, and nothing after it:
` + "```edit" + `
` + editOld + `
the lines as they are now
` + editTurn + `
the lines in their place
` + editEnd + `
` + "```" + `
  The lines under SEARCH are whole lines, copied to the letter with their spaces, and stand in the %[1]s only once: take a line more where they would not. To add something, repeat the line beside it in both halves. To take lines away, leave the second half empty.
- Else with the whole %[1]s in one fenced code block marked html, and nothing after it.
`

// ParseChange reads the answer to a change of base: its edits done to it, or else a whole page.
func ParseChange(base string) func(text string) scriptsource.Parsed {
	return func(text string) scriptsource.Parsed {
		edits, has := readEdits(text)
		if !has {
			return scriptsource.ParseMarkupReply(text)
		}
		code, ok := applyEdits(base, edits)
		if !ok {
			return scriptsource.Parsed{Kind: scriptsource.ReplyMalformed, Edits: true}
		}
		return scriptsource.Parsed{Kind: scriptsource.ReplyCode, Code: code, Edits: true}
	}
}

type edit struct{ old, next []string }

// readEdits is the edits of an answer, and whether it has any. One that is not finished leaves none that can be used.
func readEdits(text string) ([]edit, bool) {
	var edits []edit
	var now *edit
	has, turned := false, false
	for line := range strings.SplitSeq(strings.ReplaceAll(text, "\r\n", "\n"), "\n") {
		mark := strings.TrimRight(line, " \t")
		switch {
		case mark == editOld:
			if now != nil {
				return nil, true
			}
			now, has, turned = &edit{}, true, false
		case now == nil:
		case mark == editTurn && !turned:
			turned = true
		case mark == editEnd && turned:
			edits, now = append(edits, *now), nil
		case turned:
			now.next = append(now.next, line)
		default:
			now.old = append(now.old, line)
		}
	}
	if now != nil {
		return nil, true
	}
	return edits, has
}

// applyEdits does the edits one after another; false when one does not fit, or nothing is changed by them.
func applyEdits(base string, edits []edit) (string, bool) {
	lines := strings.Split(base, "\n")
	for _, e := range edits {
		at, ok := onlyPlace(lines, e.old)
		if !ok {
			return "", false
		}
		lines = slices.Replace(lines, at, at+len(e.old), e.next...)
	}
	code := strings.Join(lines, "\n")
	return code, code != base && strings.TrimSpace(code) != ""
}

// onlyPlace is where the lines stand, false when that is nowhere or in more than one place.
func onlyPlace(lines, old []string) (int, bool) {
	if strings.TrimSpace(strings.Join(old, "")) == "" {
		return 0, false
	}
	found := -1
	for i := 0; i+len(old) <= len(lines); i++ {
		if !slices.Equal(lines[i:i+len(old)], old) {
			continue
		}
		if found >= 0 {
			return 0, false
		}
		found = i
	}
	return found, found >= 0
}
