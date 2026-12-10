package memory

import "testing"

func TestSanitiseFTSQuery(t *testing.T) {
	cases := map[string]string{
		"":                       "",
		"   ":                    "",
		"hello":                  `"hello"`,
		"hello   world":          `"hello" OR "world"`,
		`foo"bar (baz) AND:qux*`: `"foo" OR "bar" OR "baz" OR "AND" OR "qux"`,
		"the step of run":        "the step of run", // only stop words: the cleaned text is kept, unquoted
		"fix the parser":         `"fix" OR "parser"`,
		"  a  b-c  ":             `"b" OR "c"`,
		"naïve café":             `"na" OR "ve" OR "caf"`,
		"!!!":                    "",
		"under_score 42":         `"under" OR "score" OR "42"`,
	}
	for in, want := range cases {
		if got := sanitiseFTSQuery(in); got != want {
			t.Errorf("sanitiseFTSQuery(%q) = %q, want %q", in, got, want)
		}
	}
}
