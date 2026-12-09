package sources

import "testing"

// A post the news search indexed as a profile or a repost carries no words to judge: its title is a name or a handle, and the link leads to a page, not a post.
func TestHasNoText(t *testing.T) {
	for title, want := range map[string]bool{
		"Alex Kaplan (@alexkaplan0) on X":             true,
		"Tom Brow (@_tombrow)":                        true,
		"Reposts by zara (@zaara_ai)":                 true,
		"https://t.co/MDvx6nCgds":                     true,
		"kosta4a":                                     true,
		"OrcDev":                                      true,
		"Opus 5 is out":                               false,
		"Anthropic cut Claude Code's system prompt":   false,
		"GitHub (@github) announced a new model on X": false,
		"": true,
	} {
		if got := HasNoText(Item{Title: title, Publisher: "X"}); got != want {
			t.Errorf("%q: HasNoText = %v, want %v", title, got, want)
		}
	}
	// Outside X a one-word headline is a headline.
	if HasNoText(Item{Title: "Gemini", Publisher: "Reuters"}) {
		t.Error("a one-word headline from another publisher was called empty")
	}
	// A body with words is text whatever the title is.
	if HasNoText(Item{Title: "kai", Text: "A new model was released today."}) {
		t.Error("an item with body text was called empty")
	}
}
