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
