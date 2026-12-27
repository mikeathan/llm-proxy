package widgetsource

import (
	"strings"
	"testing"

	"llm-proxy/internal/core/scriptsource"
)

func change(parts ...string) string {
	return "```edit\n" + strings.Join(parts, "\n") + "\n```\n"
}

func part(old, next string) string {
	return editOld + "\n" + old + "\n" + editTurn + "\n" + next + "\n" + editEnd
}

func TestParseChange(t *testing.T) {
	const base = "<p>a</p>\n<script>\nlet x = 1\nlet y = 10\n  go(x)\ngo(x)\ngo(x)\n</script>"
	for name, c := range map[string]struct {
		reply, want string // want is empty for an answer that is not taken
	}{
		"one place":                           {change(part("let x = 1", "let x = 2")), strings.Replace(base, "x = 1", "x = 2", 1)},
		"two places":                          {change(part("let x = 1", "let x = 2"), part("<p>a</p>", "<p>b</p>\n<p>c</p>")), "<p>b</p>\n<p>c</p>\n<script>\nlet x = 2\nlet y = 10\n  go(x)\ngo(x)\ngo(x)\n</script>"},
		"a block for each":                    {change(part("let x = 1", "let x = 2")) + "and\n" + change(part("let y = 10", "let y = 3")), "<p>a</p>\n<script>\nlet x = 2\nlet y = 3\n  go(x)\ngo(x)\ngo(x)\n</script>"},
		"lines taken away":                    {change(editOld + "\nlet y = 10\n" + editTurn + "\n" + editEnd), "<p>a</p>\n<script>\nlet x = 1\n  go(x)\ngo(x)\ngo(x)\n</script>"},
		"the line ends of another system":     {strings.ReplaceAll(change(part("let x = 1", "let x = 2")), "\n", "\r\n"), strings.Replace(base, "x = 1", "x = 2", 1)},
		"a whole page":                        {"```html\n<p>new</p>\n```", "<p>new</p>\n"},
		"lines that stand twice":              {change(part("go(x)", "go(y)")), ""},
		"lines that are not there":            {change(part("let z = 1", "let z = 2")), ""},
		"a part of a line":                    {change(part("let y = 1", "let y = 2")), ""},
		"other spaces":                        {change(part("    go(x)", "go(y)")), ""},
		"one that fits and one that does not": {change(part("let x = 1", "let x = 2"), part("nowhere", "x")), ""},
		"nothing to look for":                 {change(part("", "x")), ""},
		"nothing changed":                     {change(part("let x = 1", "let x = 1")), ""},
		"an edit that never ends":             {change(part("let x = 1", "let x = 2"), editOld+"\nlet y = 10\n"+editTurn), ""},
		"one inside another":                  {change(editOld + "\nlet x = 1\n" + part("let y = 10", "let y = 2")), ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := ParseChange(base)(c.reply)
			if c.want == "" && got.Kind != scriptsource.ReplyMalformed {
				t.Errorf("taken: %+v", got)
			}
			if c.want != "" && (got.Kind != scriptsource.ReplyCode || got.Code != c.want) {
				t.Errorf("got %+v, want %q", got, c.want)
			}
		})
	}
	if got := ParseChange(base)("CANNOT: it needs the internet"); got.Kind != scriptsource.ReplyCannot {
		t.Errorf("a cannot = %+v", got)
	}
}

func TestOnlyAnExperimentIsChangedByEdits(t *testing.T) {
	ask := Ask{Request: "red", Previous: "<p>x</p>", Experiment: true}
	_, user := ask.Prompt()
	_, repair := ask.Repair("<p>y</p>", "it is broken")
	for _, text := range []string{user, repair} {
		if !strings.Contains(text, editOld) || !strings.Contains(text, "whole experiment") {
			t.Errorf("not told of edits: %q", text)
		}
	}
	ask.Experiment = false
	_, user = ask.Prompt()
	_, repair = ask.Repair("<p>y</p>", "it is broken")
	if strings.Contains(user+repair, editOld) {
		t.Error("a widget is told of edits")
	}
}
