package widgetsource

import (
	"strings"
	"testing"
)

// A script that cannot be parsed runs not at all, and no rule about words sees it: both globes of conv_20261225073336 were "ready" with one.
func TestAskCheck_AScriptThatCannotBeParsed(t *testing.T) {
	cases := map[string]struct{ code, line string }{
		"the globe":                  {"<p>Globe</p>\n<script>\nlet a = 1\nlet state = { yaw: 0, dragRx = 0 }\n</script>", "line 4"},
		"a colour with no quotes":    {"<script>\nconst c = {}\nc.fillStyle = #fff;\n</script>", "line 3"},
		"a bracket that is missing":  {"<script>\nfunction f() {\n  if (1) {\n}\n</script>", "line 5"},
		"the second script":          {"<script>let a = 1</script>\n<p>x</p>\n<script>\nlet b = {\n c = 1 }\n</script>", "line 5"},
		"one name in two scripts":    {"<script>let a = 1</script>\n<script>let a = 2</script>", "line 2"},
		"await outside a function":   {"<script>\nawait Promise.resolve()\n</script>", "line 2"},
		"return outside a function":  {"<script>\nconst a = 1\nif (a) return\n</script>", "line 3"},
		"a module":                   {"<script type=\"module\">\nlet a = { b = 1 }\n</script>", "line 2"},
		"a script that is not ended": {"<script>\nlet a = { b = 1 }\n", "line 2"},
	}
	for name, c := range cases {
		got := Ask{}.Check(c.code)
		if !strings.Contains(got.Words, cannotParse) || !strings.Contains(got.Words, c.line) {
			t.Errorf("%s: words = %q, want %s", name, got.Words, c.line)
		}
	}
}

func TestAskCheck_AScriptThatParses(t *testing.T) {
	for name, code := range map[string]string{
		"defaults in a pattern":   `<script>const f = ({ a = 1, b = 2 } = {}) => a + b; let { c = 3 } = {}</script>`,
		"newer syntax":            `<script>class A { #n = 1; static { A.x = 1 } get n() { return this.#n ?? 0 } } const s = [1].at(-1)?.x; let n = 1_000n ** 2n</script>`,
		"older syntax":            `<script>var a = 010; with (Math) { var b = PI } var c = "\07"; function f() {} function f() {}</script>`,
		"a return in a function":  `<script>(async () => { await 1; return 2 })()</script>`,
		"a pattern with comments": "<script>const a = /[/*]/.test('x'), b = /\\/\\//;\nlet c = 1</script>",
		"a comment that ends one": "<script>let a = 1 // done</script><script>let b = 2</script>",
		"a script of data":        `<script type="application/json">{ not: script</script><script>let a = 1</script>`,
		"one in a comment":        `<!-- <script>let a = {</script> --><p>x</p>`,
		"no script":               `<p>x</p>`,
		"one that is empty":       `<script></script>`,
	} {
		if got := (Ask{}).Check(code); strings.Contains(got.Words, cannotParse) {
			t.Errorf("%s: %q", name, got.Quoted)
		}
	}
}

// The builder is told what the parser says and shown the line; the owner and the log get fixed words and the number.
func TestAskCheck_WhatTheParserSaysIsForTheBuilder(t *testing.T) {
	got := Ask{}.Check("<script>\nlet state = { yaw: 0, dragRx = 0 }\n</script>")
	if cut := (Ask{}).Check("<script>\nlet a = [1,\n2\nlet b = 1\n</script>"); !strings.Contains(cut.Quoted, "2 ⏎ let b = 1") {
		t.Errorf("what is missing is at the end of the line before: %q", cut.Quoted)
	}
	if !strings.Contains(got.Quoted, "dragRx = 0") || !strings.Contains(got.Quoted, `"="`) || strings.Contains(got.Words, "dragRx") || strings.Contains(got.Words, `"="`) {
		t.Errorf("doubt = %+v", got)
	}
}

// Whatever a model writes, the parser ends: depth and length are bounded by MaxCodeBytes alone.
func TestAskCheck_ADeepScriptEnds(t *testing.T) {
	for _, open := range []string{"(", "[", "{a:", "!", "`${", "(a=>", "if(1)", "class A{static{"} {
		Ask{}.Check("<script>x=" + strings.Repeat(open, MaxCodeBytes/len(open)) + "</script>")
	}
}

// Code can parse and still be sure to fail: the Pause button of conv_20261225100325 set a const at every press, in the widget and again in its fix. The list
// is what the parser is sure of, whatever the widget is; a new version of it that renames one of them fails here.
func TestAskCheck_CodeThatParsesAndCannotWork(t *testing.T) {
	cases := map[string]struct{ script, problem, line string }{
		"a const that is set":            {"const paused = false\nb.addEventListener('click', () => {\n  paused = !paused\n})", alwaysThrows, "line 4"},
		"a const that is counted":        {"for (const i = 0; i < 3; i++) {}", alwaysThrows, "line 2"},
		"a const set through a pattern":  {"const [a] = [1];\n[a] = [2]", alwaysThrows, "line 3"},
		"a class named in its own key":   {"class A {\n [A.x] = 1 }", alwaysThrows, "line 3"},
		"a private method that is set":   {"class A { #m() {}\n f() { this.#m = 1 } }", alwaysThrows, "line 3"},
		"a delete of super":              {"class A extends B { f() { delete super.x } }", alwaysThrows, "line 2"},
		"a comparison with NaN":          {"let x = 1\nif (x === NaN) f()", neverRight, "line 3"},
		"a comparison with a new object": {"let x = 1\nif (x === {}) f()", neverRight, "line 3"},
		"a type there is not":            {"let x = 1\nif (typeof x === 'array') f()", neverRight, "line 3"},
		"a return on its own line":       {"function f() {\n return\n 1 }", neverRight, "line 3"},
		"a not before in":                {"let x = 1\nif (!x in {}) f()", neverRight, "line 3"},
	}
	for name, c := range cases {
		got := Ask{}.Check("<script>\n" + c.script + "\n</script>")
		if !strings.Contains(got.Words, c.problem+" ("+c.line+")") || strings.Contains(got.Words, cannotParse) {
			t.Errorf("%s: words = %q, want %s", name, got.Words, c.line)
		}
	}
}

func TestAskCheck_CodeThatOnlyLooksWrong(t *testing.T) {
	for name, script := range map[string]string{
		"an inner let of the same name": `const a = 1; { let a = 2; a = 3 }`,
		"an argument of the same name":  `const a = 1; function f(a) { a = 2 }`,
		"a const's field":               `const s = { n: 0 }; s.n++; const l = []; l[0] = 1`,
		"a const of each turn":          `for (const x of [1, 2]) { f(x) }`,
		"a key written twice":           `const s = { a: 1, a: 2 }`,
		"a case written twice":          `switch (f()) { case 1: break; case 1: break }`,
		"a comparison with minus zero":  `if (f() === -0) f()`,
		"this outside a function":       `this.a = 1`,
		"a return with no semicolon":    "function f(a) {\n if (a) return\n g()\n}",
	} {
		if got := (Ask{}).Check("<script>" + script + "</script>"); got.Words != "" {
			t.Errorf("%s: %q", name, got.Quoted)
		}
	}
}

// There is one repair, so every fault is told at once, each at its own line of the widget; a script full of them does not fill the model's window.
func TestAskCheck_TellsEveryFaultOfAScript(t *testing.T) {
	got := Ask{}.Check("<script>\nconst speed = 1\nspeed = 2\n</script>\n<p>x</p>\n<script>\nconst paused = 1\npaused = 2\n</script>")
	if !strings.Contains(got.Words, "line 3") || !strings.Contains(got.Words, "line 8") || !strings.Contains(got.Quoted, `line 8: paused = 2; the parser says: This assignment will throw because "paused" is a constant, which comes from line 7: const paused = 1`) {
		t.Errorf("doubt = %+v", got)
	}
	if strings.Contains(got.Words, "paused") || strings.Contains(got.Words, "speed") {
		t.Errorf("the owner and the log get fixed words: %q", got.Words)
	}
	if many := (Ask{}).Check("<script>const a = 1\n" + strings.Repeat("a = 2\n", 500) + "</script>"); strings.Count(many.Words, alwaysThrows) != maxFaults {
		t.Errorf("faults told = %d", strings.Count(many.Words, alwaysThrows))
	}
}
