package pick

import "testing"

// How other tools write a path; a model that knows those writes them here too.
func TestForeign_ReadsTheOtherWaysToWriteAPath(t *testing.T) {
	for raw, want := range map[string]string{
		"/answer/items": "answer.items", "/a/0/b": "a[0].b", "/a~1b/c": "a/b.c", "answer/items": "answer.items", "/name": "name",
		"$.answer.items": "answer.items", "$[0].name": "[0].name", "$": "", "$['a']['b c']": "a.b c", `$.a["b"]`: "a.b",
		".answer.items": "answer.items", ".items[]": "items[*]", ".items[].name": "items[*].name", "items[].name": "items[*].name",
	} {
		if got, ok := Foreign(raw); !ok || got != want {
			t.Errorf("%s: %q %v, want %q", raw, got, ok, want)
		}
	}
	for _, raw := range []string{"answer.items", "", "a[0]", "/", "//", "/a//b", "$..name", "..a", "/a.b/c", "a[", "$[?(@.x)]", "items | length"} {
		if got, ok := Foreign(raw); ok {
			t.Errorf("%q is no other way to write one path, got %q", raw, got)
		}
	}
}
