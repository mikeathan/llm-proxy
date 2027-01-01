package names_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"llm-proxy/internal/core/widgetsource"
)

const (
	isUndeclared = "a name that is declared nowhere"
	// told is the most faults that one repair is told of.
	told = 5
)

// The owner's volcano island stopped with "matMatBarrel is not defined", which the parser takes for a name from outside.
func TestAskCheck_ANameThatIsNowhereDeclared(t *testing.T) {
	cases := map[string]struct{ script, name, line string }{
		"a slip in a name":        {"const matBarrel = 1\nfunction f() {\n  g(matMatBarrel)\n}\nfunction g() {}\nf()", "matMatBarrel", "line 4"},
		"in a template":           {"const a = 1\nconst b = `${aa}`", "aa", "line 3"},
		"in shorthand":            {"const o = {\n  missing }", "missing", "line 3"},
		"only known in a block":   {"if (1) { const inner = 1 }\nconsole.log(inner)", "inner", "line"},
		"only a key and a member": {"const o = { total: 1 }\no.total = 2\nconsole.log(total)", "total", "line 4"},
		"only said in a text":     {"const s = 'lost'\nconsole.log(s)\nlost()", "lost", "line 4"},
		"a name with a dollar":    {"const a$ = 1\nconsole.log(\nb$)", "b$", "line 4"},
	}
	for name, c := range cases {
		got := widgetsource.Ask{Experiment: true}.Check("<script>\n" + c.script + "\n</script>")
		if !strings.Contains(got.Words, isUndeclared) || !strings.Contains(got.Words, c.line) || !strings.Contains(got.Quoted, `"`+c.name+`"`) {
			t.Errorf("%s: %+v", name, got)
		}
		if strings.Contains(got.Words, c.name) && name == "a slip in a name" {
			t.Errorf("the owner and the trace get fixed words alone: %q", got.Words)
		}
	}
}

// A false one costs another reply of the model, so whatever may give a name is taken for one that does.
func TestAskCheck_ANameThatMayComeFromElsewhere(t *testing.T) {
	for name, code := range map[string]string{
		"the browser's own":           `<script>requestAnimationFrame(() => new ResizeObserver(() => {})); console.log(Math.PI, undefined, NaN, innerWidth); function f() { return arguments.length }</script>`,
		"the library's":               `<script>const s = stage3d(document.body); fx.sky(s); new THREE.Group(); inputs.button('a', () => {}); onRestart(() => {}); stage2d; plot2d; widgetMemory</script>`,
		"set without a word":          `<script>total = 1; console.log(total); [left, right] = [1, 2]; console.log(left + right); for (item of []) console.log(item); ({ deep } = {}); console.log(deep)</script>`,
		"asked for first":             `<script>if (typeof helper !== 'undefined') helper()</script>`,
		"put on the window":           `<script>window.shared = 1; console.log(shared); globalThis['other'] = 2; console.log(other)</script>`,
		"put on the window as a lot":  `<script>Object.assign(window, makeAll()); function makeAll() { return {} } console.log(any)</script>`,
		"an element's id":             `<canvas id="box"></canvas><input name=speed><script>box.getContext('2d'); speed.value</script>`,
		"an id the script gives":      `<script>const el = document.createElement('p'); el.id = 'late'; document.body.append(el); late.textContent = ''; el.setAttribute('id', 'later'); later.remove()</script>`,
		"inside with":                 `<script>with (Math) { console.log(floor(PI)) }</script>`,
		"made by eval":                `<script>eval('var made = 1'); console.log(made)</script>`,
		"a function of a block":       `<script>if (1) { function inner() {} } inner()</script>`,
		"two scripts":                 `<script>const first = 1</script><script>console.log(first)</script>`,
		"used before it is there":     `<script>function f() { return late } var late = 1; f()</script>`,
		"words that are no variables": `<script>outer: for (const a of [1]) { continue outer } const o = { b: 1, get c() { return this.b } }; o?.d; class E { #f = 1; g = this.#f } new E(); /hhh/.test('iii') // jjj</script>`,
		"taken apart":                 `<script>const { a: { b }, ...rest } = { a: {} }; const f = ({ c = b }, [d]) => c + d; f(rest, []); try { f() } catch ({ message }) { console.log(message) }</script>`,
	} {
		if got := (widgetsource.Ask{Experiment: true}).Check(code); strings.Contains(got.Words, isUndeclared) {
			t.Errorf("%s: %q", name, got.Quoted)
		}
	}
}

// Each wrong name is told once, and no more of them than a repair has room for.
func TestAskCheck_ManyNamesThatAreNowhereDeclared(t *testing.T) {
	got := widgetsource.Ask{Experiment: true}.Check("<script>\nn1(); n1(); n2(); n3(); n4(); n5(); n6(); n7()\n</script>")
	if n := strings.Count(got.Words, isUndeclared); n != told {
		t.Errorf("told %d: %q", n, got.Words)
	}
}

// Scenes a model wrote, which run without an error in the browser (frontend/e2e/lab-scenes).
func TestAskCheck_NoSavedSceneHasANameThatIsNowhereDeclared(t *testing.T) {
	dir := os.Getenv("WIDGET_PAGES")
	if dir == "" {
		dir = filepath.Join("..", "..", "..", "..", "..", "frontend", "e2e", "fixtures", "lab-scenes")
	}
	pages, err := filepath.Glob(filepath.Join(dir, "*.html"))
	if err != nil || len(pages) == 0 {
		t.Fatalf("no scenes in %s: %v", dir, err)
	}
	for _, page := range pages {
		code, err := os.ReadFile(page)
		if err != nil {
			t.Fatal(err)
		}
		if got := (widgetsource.Ask{Experiment: true}).Check(string(code)); strings.Contains(got.Words, isUndeclared) {
			t.Errorf("%s: %q", filepath.Base(page), got.Quoted)
		}
	}
}
