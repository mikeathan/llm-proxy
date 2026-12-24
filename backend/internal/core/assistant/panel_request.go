package assistant

import (
	"slices"
	"strings"
	"unicode"
)

// What a message asks for is read from the owner's words alone, never from a model's: whether it orders a new panel or board, and not a change of one.

var (
	// askingWords open a request and say nothing of what is wanted.
	askingWords = []string{"hi", "hello", "hey", "please", "ok", "okay", "now", "and", "then", "so", "can", "could", "would", "will", "you", "i", "i'd", "we", "we'd", "let's", "lets", "to", "just", "also"}
	wishWords   = []string{"want", "need", "like", "have", "see"}
	makeWords   = []string{"make", "create", "build", "add", "draft", "design", "generate", "give", "put", "set", "show"}
	placeWords  = []string{"add", "put", "show"}
	articles    = []string{"a", "an", "another", "new", "one", "some"}
	definites   = []string{"the", "my", "our", "your", "this", "that", "these", "those", "its", "his", "her", "their"}
	joinWords   = []string{"to", "on", "onto", "of", "in", "into", "from", "for", "with", "at", "by"}
	panelNouns  = []string{"panel", "panels", "dashboard", "dashboards", "board", "boards"}
)

// asksForPanel says whether a message orders a new panel: "make a panel with …", "I want a board of …", "add the weather to my dashboard".
func asksForPanel(message string) bool {
	return slices.ContainsFunc(strings.FieldsFunc(message, func(r rune) bool { return strings.ContainsRune(".!?\n;", r) }), sentenceAsksForPanel)
}

func sentenceAsksForPanel(sentence string) bool {
	words := requestWords(sentence)
	for len(words) > 0 && slices.Contains(askingWords, words[0]) {
		words = words[1:]
	}
	noun := slices.IndexFunc(words, func(w string) bool { return slices.Contains(panelNouns, w) })
	if noun < 1 {
		return false
	}
	verb := words[0]
	switch {
	case slices.Contains(articles, verb): // "a panel with the weather"
		return newNoun(words[:noun])
	case slices.Contains(wishWords, verb), slices.Contains(makeWords, verb):
		return newNoun(words[1:noun]) || slices.Contains(placeWords, verb) && placedOn(words, noun)
	}
	return false
}

// asksForLess says whether a message orders fewer things to be shown: "show only the temperature". Of what, the chat before it says.
func asksForLess(message string) bool {
	words := requestWords(message)
	only := slices.ContainsFunc(words, func(w string) bool { return w == "only" || w == "just" })
	for len(words) > 0 && slices.Contains(askingWords, words[0]) {
		words = words[1:]
	}
	return only && len(words) > 0 && (words[0] == "only" || words[0] == "keep" || words[0] == "display" || slices.Contains(makeWords, words[0]) || slices.Contains(wishWords, words[0]))
}

// requestWords is the words of a message in lower case.
func requestWords(message string) []string {
	return strings.FieldsFunc(strings.ToLower(strings.ReplaceAll(message, "’", "'")), func(r rune) bool {
		return !unicode.IsLetter(r) && !unicode.IsNumber(r) && r != '\''
	})
}

// newNoun says whether the words before a noun make it a new thing: an article, or nothing between the order and what is ordered ("make me weather panels").
func newNoun(before []string) bool {
	for _, w := range slices.Backward(before) {
		switch {
		case slices.Contains(articles, w):
			return true
		case slices.Contains(definites, w), slices.Contains(joinWords, w):
			return false
		}
	}
	return true
}

// placedOn says whether something is put on the dashboard itself: "add the weather to my dashboard", and not "put the weather panel first on my dashboard".
func placedOn(words []string, noun int) bool {
	if !strings.HasPrefix(words[noun], "dashboard") {
		return false
	}
	at := noun - 1
	if at > 0 && slices.Contains(definites, words[at]) {
		at--
	}
	return at > 1 && slices.Contains([]string{"to", "on", "onto"}, words[at]) &&
		!slices.ContainsFunc(words[noun+1:], func(w string) bool { return slices.Contains(panelNouns, w) })
}
