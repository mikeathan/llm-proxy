package sources

import (
	"strings"
	"unicode"
	"unicode/utf8"
)

// HasWord says whether text holds the word (or phrase) as a word of its own, both already in lower case: "art" is in "modern art" and "arts", never in
// "startup". A number may follow, so "qwen" is in "qwen4". For a script that inflects or joins its words (anything but Latin letters) a word start is
// enough, and one written without spaces (Chinese, Japanese, Thai) is found anywhere.
func HasWord(text, word string) bool {
	if word == "" {
		return false
	}
	last, _ := utf8.DecodeLastRuneInString(word)
	first, _ := utf8.DecodeRuneInString(word)
	if unicode.In(first, unicode.Han, unicode.Hiragana, unicode.Katakana, unicode.Thai) {
		return strings.Contains(text, word)
	}
	for from := 0; ; {
		i := strings.Index(text[from:], word)
		if i < 0 {
			return false
		}
		start, end := from+i, from+i+len(word)
		before, _ := utf8.DecodeLastRuneInString(text[:start])
		if (start == 0 || !wordRune(first) || !wordRune(before)) && wordEnds(text[end:], last) {
			return true
		}
		_, size := utf8.DecodeRuneInString(text[start:])
		from = start + size
	}
}

// HasAnyWord says whether text holds one of the words (HasWord).
func HasAnyWord(text string, words []string) bool {
	for _, w := range words {
		if HasWord(text, w) {
			return true
		}
	}
	return false
}

func wordRune(r rune) bool { return unicode.IsLetter(r) || unicode.IsNumber(r) }

// wordEnds says whether a word whose last rune was last may stop before rest: at anything but a letter, or before a plural "s" or "es".
func wordEnds(rest string, last rune) bool {
	if !unicode.IsLetter(last) || !unicode.Is(unicode.Latin, last) {
		return true
	}
	for _, ending := range []string{"", "s", "es"} {
		if after, ok := strings.CutPrefix(rest, ending); ok {
			if r, _ := utf8.DecodeRuneInString(after); after == "" || !unicode.IsLetter(r) {
				return true
			}
		}
	}
	return false
}
