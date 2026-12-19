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

// The second try tells the builder what crashed and holds the script and the shape, and still no value of the data.
func TestRepairPromptHoldsTheScriptAndTheCrashAndNoValue(t *testing.T) {
	doc := `{"items":[{"name":"top-secret-name","qty":424242}]}`
	shape, err := ShapeOf(docs(doc)...)
	if err != nil {
		t.Fatal(err)
	}
	system, user := RepairPrompt("total the quantities", shape, "print(it['qty'])\n", "it crashed: KeyError on line 1: print(it['qty'])")
	for _, v := range []string{"top-secret-name", "424242"} {
		if strings.Contains(system, v) || strings.Contains(user, v) {
			t.Fatalf("a value of the data reached the repair prompt: %q", v)
		}
	}
	for _, want := range []string{"total the quantities", `"qty"`, "print(it['qty'])", "KeyError on line 1", "```python"} {
		if !strings.Contains(user, want) {
			t.Fatalf("the repair prompt lacks %q:\n%s", want, user)
		}
	}
	if system != SystemPrompt {
		t.Fatal("the repair changed the system prompt")
	}
}

// The data is messier than its shape: the builder is told so, because a script that indexed a key some entries lack crashed on the owner's movies.
func TestSystemPromptWarnsThatDataHasMissingAndNullValues(t *testing.T) {
	for _, want := range []string{".get(", "null", "none included"} {
		if !strings.Contains(SystemPrompt, want) {
			t.Fatalf("the system prompt lacks %q", want)
		}
	}
}

func TestPromptsCarryTheReadsOwnWordsWhenThereAreAny(t *testing.T) {
	hint := "Every movie with its file size in bytes. The read picks: Title = Items[*].Name; Size = Items[*].MediaSources[*].Size"
	_, user := BuildPromptFor("rank the 5 largest", hint, `{"Items": []}`)
	if !strings.Contains(user, "Items[*].MediaSources[*].Size") || !strings.Contains(user, "rank the 5 largest") {
		t.Errorf("the owner's description of the read is in the user text: %q", user)
	}
	if _, repair := RepairPromptFor("rank", hint, `{}`, "print(1)", "it crashed"); !strings.Contains(repair, "MediaSources[*].Size") {
		t.Errorf("the second try keeps it: %q", repair)
	}
	if _, bare := BuildPromptFor("rank", "", `{}`); strings.Contains(bare, "The owner describes") {
		t.Errorf("no hint, no heading: %q", bare)
	}
	if sys, _ := BuildPromptFor("rank", hint, `{}`); sys != SystemPrompt {
		t.Errorf("the measured system prompt is untouched")
	}
	if got := CleanHint(strings.Repeat("é", 2000) + "\n\x00x"); len(got) > MaxHintBytes || strings.ContainsAny(got, "\n\x00") {
		t.Errorf("a hint is one clean capped line: %d", len(got))
	}
}
