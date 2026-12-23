package scriptbuild

import (
	"errors"

	"llm-proxy/internal/core/scriptsource"
)

// Why a watched reply was ended before the model said it was done.
var (
	// errRepeats: the model writes the same text over and over.
	errRepeats = errors.New("the model was repeating itself")
	// errOversize: the code is longer than may be kept, and still open.
	errOversize = errors.New("the code grew past the longest that is kept")
)

const (
	// repeatTail is how much of the end of a reply is judged for repetition; a loop is repeatCycles exact turns of one text, together repeatLeast bytes or
	// more. Exact and long, because code repeats by nature: a table of rows that differ in one number is not a loop.
	repeatTail   = 8 << 10
	repeatLeast  = 4 << 10
	repeatCycles = 4
)

// watchFor makes the watcher of one reply (chat.Completer.Watch): it ends a reply that loops and one whose code is too long to keep, which are otherwise only
// ended by the token or time limit, minutes later. A reply that writes on after a finished block is left alone: a model whose thinking lands in its answer
// writes drafts first, some of them 20 KB before the real code, and nothing in the text tells the two apart while it is being written.
func watchFor(f format) func(answer string) error {
	return func(answer string) error {
		if repeats(answer) {
			return errRepeats
		}
		if scriptsource.OpenBlockBytes(answer) > f.maxCode {
			return errOversize
		}
		return nil
	}
}

// repeats says whether a text ends in a loop. It finds the shortest period of every ending of the text at once: the prefix function of the reversed tail.
func repeats(text string) bool {
	tail := text[max(0, len(text)-repeatTail):]
	n := len(tail)
	if n < repeatLeast {
		return false
	}
	at := func(i int) byte { return tail[n-1-i] }
	border := make([]int, n)
	for i := 1; i < n; i++ {
		k := border[i-1]
		for k > 0 && at(i) != at(k) {
			k = border[k-1]
		}
		if at(i) == at(k) {
			k++
		}
		border[i] = k
		if length := i + 1; length >= repeatLeast && length >= repeatCycles*(length-k) {
			return true
		}
	}
	return false
}
