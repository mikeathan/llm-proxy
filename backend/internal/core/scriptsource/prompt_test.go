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
	if _, bare := BuildPromptFor("rank", "", `{}`); strings.Contains(bare, "About this data") {
		t.Errorf("no hint, no heading: %q", bare)
	}
	if sys, _ := BuildPromptFor("rank", hint, `{}`); sys != SystemPrompt {
		t.Errorf("the measured system prompt is untouched")
	}
	if got := CleanHint(strings.Repeat("é", 2000) + "\n\x00x"); len(got) > MaxHintBytes || strings.ContainsAny(got, "\n\x00") {
		t.Errorf("a hint is one clean capped line: %d", len(got))
	}
}

// The unit rule is for requests about a size or a duration. Told to every builder it was taken as something to print, and a stack list came back
// with a file size and a date span the owner never asked for.
func TestUnitRuleIsToldOnlyWhenTheRequestIsAboutASizeOrADuration(t *testing.T) {
	for _, req := range []string{"List each stack as a table with two columns: the stack Name and its state", "rank the top 5 movies by play count"} {
		if _, user := BuildPromptFor(req, "", `{}`); strings.Contains(user, "_bytes") || strings.Contains(user, "_seconds") {
			t.Errorf("%q was told the unit rule:\n%s", req, user)
		}
	}
	for _, req := range []string{"Rank the 5 largest storage items by size", "how long was each run", "total bytes per app", "average duration in minutes"} {
		if _, user := BuildPromptFor(req, "", `{}`); !strings.Contains(user, "_bytes") || !strings.Contains(user, "_seconds") {
			t.Errorf("%q was not told the unit rule", req)
		}
	}
}

// Without the unit rule the builder is still told to print only what was asked, so nothing else lands in the answer.
func TestPromptsAskForOnlyWhatTheRequestNames(t *testing.T) {
	if _, user := BuildPromptFor("list the names", "", `{}`); !strings.Contains(user, onlyAsked) {
		t.Errorf("the prompt does not say to print only what was asked:\n%s", user)
	}
}

func TestBuildPrompt_TellsTheBuilderWhatAPanelCanDraw(t *testing.T) {
	_, user := BuildPromptFor("rank the items", "", "{}")
	if !strings.Contains(user, drawRule) {
		t.Errorf("the user text must say what a panel draws:\n%s", user)
	}
}

func TestRedrawPrompt_SaysTheScriptRanAndWhatWasWrongWithItsAnswer(t *testing.T) {
	system, user := RedrawPromptFor("rank", "", "{}", "print(1)\n", "it printed nothing drawable")
	if system != SystemPrompt || !strings.Contains(user, redrawIntro) || !strings.Contains(user, "print(1)") || !strings.Contains(user, "it printed nothing drawable") || strings.Contains(user, "crashed") {
		t.Errorf("%s", user)
	}
}

// A script over MCP calls is told where each value the request needs is, from the top of the input (stacks/agents callsHint): four calls of eight fields
// make a note of about 2 KB, so the cap holds one whole, and its heading claims no author (the note is the stack's, a read's description the owner's).
func TestPromptsKeepANoteOfWhereEveryValueIsWhole(t *testing.T) {
	note := strings.Repeat(`value at ["call"]["data"][0]["values"][0]["value"]; `, 37)
	if len(note) < 1900 || len(note) > MaxHintBytes {
		t.Fatalf("the fixture is %d bytes", len(note))
	}
	_, user := BuildPromptFor("list them", note, `{}`)
	if !strings.Contains(user, "About this data: "+strings.TrimSpace(note)+"\n") {
		t.Errorf("the whole note is in the user text, under a heading that names no author: %q", user)
	}
}
