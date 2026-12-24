package sources

import "testing"

func TestHasWord(t *testing.T) {
	for _, c := range []struct {
		text, word string
		want       bool
	}{
		{"startup raises 5m", "art", false}, {"modern art sale", "art", true}, {"the arts council", "art", true}, {"broadcom ships a chip", "ad", false},
		{"minister said no", "ai", false}, {"openai's ai: a review", "ai", true}, {"about qwen4", "qwen", true}, {"turkey's vote", "turkey", true},
		{"start with art", "art", true}, {"c++ 26 is out", "c++", true}, {"open source models", "open source", true}, {"open sourced", "open source", false},
		{"στην ελλάδας", "ελλάδα", true}, {"新しい人工知能の話", "人工知能", true}, {"anything", "", false}, {"boxes", "box", true},
	} {
		if got := HasWord(c.text, c.word); got != c.want {
			t.Errorf("HasWord(%q, %q) = %v", c.text, c.word, got)
		}
	}
}
