package scriptsource

import (
	"strings"
	"testing"
)

// The builder is told the request and the shape, and never a value of the data; the shape is built from the data, so this holds the two together.
func TestBuildPromptHoldsTheShapeAndNoValue(t *testing.T) {
	doc := `{"items":[{"name":"top-secret-name","qty":424242}]}`
	shape, err := ShapeOf(docs(doc)...)
	if err != nil {
		t.Fatal(err)
	}
	system, user := BuildPrompt("total the quantities", shape)
	for _, v := range []string{"top-secret-name", "424242"} {
		if strings.Contains(system, v) || strings.Contains(user, v) {
			t.Fatalf("a value of the data reached the prompt: %q", v)
		}
	}
	if !strings.Contains(user, "total the quantities") || !strings.Contains(user, `"qty"`) || !strings.Contains(system, CannotPrefix) {
		t.Fatalf("the prompt lacks the request, the shape or the way to refuse:\n%s", user)
	}
}
