package widgetsource

import (
	"strings"
	"testing"
)

func TestCheckFindsAConstUsedBeforeItsLine(t *testing.T) {
	for name, script := range map[string]string{
		// The owner's locomotive (2026-12-29): the water tower used the brass before it was made, so no engine and no lighting.
		"in a function called where it stands": "(function tower() {\n  add(brass)\n})();\nconst brass = 1",
		"in an arrow called where it stands":   ";(() => { for (const y of [1]) { add(y, brass) } })()\nconst brass = 1",
		"at the top":                           "add(brass)\nlet brass = 1",
		"in a block":                           "if (ready) {\n  add(brass)\n}\nconst brass = 1",
		"a class":                              "new Engine()\nclass Engine {}",
	} {
		got := Ask{}.Check("<script>\n" + script + "\n</script>")
		if !strings.Contains(got.Words, "fails whenever it runs") || !strings.Contains(got.Quoted, "before the line that declares it") {
			t.Errorf("%s: %q", name, got.Quoted)
		}
	}
}

func TestCheckLeavesWhatRunsLater(t *testing.T) {
	for name, script := range map[string]string{
		"declared first":           "const brass = 1\n(function () { add(brass) })()",
		"in a function for later":  "function draw() { add(brass) }\nconst brass = 1\ndraw()",
		"in a handler":             "stage.onFrame((dt) => { brass.turn(dt) })\nconst brass = 1",
		"in a handler inside":      "(() => { onRestart(() => { add(brass) }) })()\nconst brass = 1",
		"in a method":              "const engine = { run() { add(brass) } }\nconst brass = 1",
		"in a short arrow":         "onStep(() => add(brass))\nconst brass = 1",
		"a key and a member":       "add({ brass: 2 }, looks.brass)\nconst brass = 1",
		"its own of the same name": "(function () { const brass = 2; add(brass) })()\nconst brass = 1",
		"a name handed in":         "(function (brass) { add(brass) })(2)\nconst brass = 1",
		"a name taken apart":       "for (const [brass, z] of spots) add(brass)\nconst brass = 1",
		"in words and comments":    "say('brass') // brass\nconst brass = 1",
		"var":                      "add(brass)\nvar brass = 1",
		"after an await":           "(async () => { await ready; add(brass) })()\nconst brass = 1",
		"braces in a pattern":      "const open = /\\{/\nadd(brass)\nconst brass = 1",
	} {
		if got := (Ask{}).Check("<script>\n" + script + "\n</script>"); strings.Contains(got.Quoted, "declares it") {
			t.Errorf("%s: %q", name, got.Quoted)
		}
	}
}
