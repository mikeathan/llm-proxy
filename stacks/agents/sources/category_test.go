package sources

import "testing"

// A source's category is one of a fixed set, or empty (shown with Other): the screen groups the list by it, and a typed word never becomes a heading.
func TestValidate_Category(t *testing.T) {
	base := Source{Name: "a", URL: "http://x", Reads: one("/a")}
	for _, c := range append([]string{""}, Categories...) {
		s := base
		s.Category = c
		if err := s.Validate(); err != nil {
			t.Errorf("%q refused: %v", c, err)
		}
	}
	for _, c := range []string{"sports", "Health", " media"} {
		s := base
		s.Category = c
		if err := s.Validate(); err == nil {
			t.Errorf("%q accepted", c)
		}
	}
}
