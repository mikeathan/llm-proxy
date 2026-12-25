package widgetsource

import (
	"os"
	"regexp"
	"strings"
	"testing"
)

func TestProblem(t *testing.T) {
	cases := map[string]struct {
		code string
		want string // a word of the problem, "" for none
	}{
		"a plain widget":           {`<style>b{color:var(--text)}</style><button id="go">Go</button><script>document.getElementById('go').addEventListener('click',()=>{})</script>`, ""},
		"an svg namespace is fine": {`<svg xmlns="http://www.w3.org/2000/svg"><use href="#a"/></svg><script>document.createElementNS('http://www.w3.org/2000/svg','path')</script>`, ""},
		"a data image is fine":     {`<img src="data:image/png;base64,AA==" alt="">`, ""},
		"an address in the words":  {`<p>Docs are at https://example.com</p>`, ""},
		"words with on":            {`<p>carbon = "x"</p><input name="on" value="1">`, ""},
		"a comparison in a script": {`<script>if (a<b && (on = "x")) {}</script>`, ""},
		"an inline handler":        {`<button class="x" onclick="go()">Go</button>`, "addEventListener"},
		"a remote script":          {`<script src="https://cdn.example/three.js"></script>`, "internet"},
		"a protocol-less image":    {`<img src=//evil.example/a.png>`, "internet"},
		"a css url":                {`<style>a{background:url('https://x.example/a')}</style>`, "internet"},
		"a module import":          {"<script>import { a } from './a.js'\n</script>", "imports"},
		"a fetch":                  {`<script>fetch('/x')</script>`, "network"},
		"storage":                  {`<script>localStorage.setItem('a',1)</script>`, "storage"},
		"document.write":           {`<script>document.write("<b>1</b>")</script>`, "build elements"},
		"a frame":                  {`<iframe srcdoc="x"></iframe>`, "another page"},
		// The widget that was doubted for a comment (build d2778ecf94c113a492f49b67, 2026-12-22): it says it does not use storage.
		"a line comment":           {"<script>\n// Since we can't use localStorage, we just update the internal state\nlet a = 1\n</script>", ""},
		"a block comment":          {"<script>/* no fetch(x)\n and no document.write( */ let a = 1</script>", ""},
		"a style comment":          {"<style>/* @import nothing, url(//x) */ b{}</style>", ""},
		"a markup comment":         {`<!-- <iframe> would be blocked --><b>1</b>`, ""},
		"after a comment":          {"<script>// it's kept\nlocalStorage.a = 1</script>", "storage"},
		"an address in a string":   {`<script>const i = new Image(); i.src = "https://x.example/a.png"; localStorage.a</script>`, "storage"},
		"a string is no comment":   {`<script>const u = "https://x.example"; fetch(u)</script>`, "network"},
		"a pattern is no comment":  {`<script>const r = /https?:\/\//; fetch(r)</script>`, "network"},
		"a template is no comment": {"<script>const u = `a\n//b`; fetch(u)</script>", "network"},
		"slashes in the markup":    {`<p>a // b</p><img src="//x.example/a.png">`, "internet"},
		"a script that ends":       {`<script>// done</script><iframe></iframe>`, "another page"},
		"an alert":                 {"<script>function go() {\n  alert('Tokens: ' + n)\n}</script>", "alert, confirm or prompt"},
		"an alert of the window":   {`<script>window.alert(msg)</script>`, "alert, confirm or prompt"},
		"a question":               {`<script>if (!confirm('Clear all?')) return</script>`, "alert, confirm or prompt"},
		"a prompt for a name":      {`<script>const name = prompt("Name?")</script>`, "alert, confirm or prompt"},
		"an alert in an arrow":     {`<script>b.onclick = () => alert(1)</script>`, "alert, confirm or prompt"},
		"an alert after else":      {`<script>if (a) b(); else alert(1)</script>`, "alert, confirm or prompt"},
		"a colour as code":         {"<script>\n  ctx.fillStyle = var(--text);</script>", "colour in the script"},
		"a colour kept as code":    {`<script>const ink = var(--text)</script>`, "colour in the script"},
		"a colour a canvas skips":  {`<script>ctx.strokeStyle='var(--accent)'</script>`, "colour in the script"},
		"a colour of a style":      {`<style>p { color: var(--text) }</style><i style="color:var(--bad)"></i><svg><path stroke=var(--line)></svg><script>p.style.color = 'var(--good)'</script>`, ""},
		"a colour asked for":       {`<script>ctx.fillStyle = getComputedStyle(document.documentElement).getPropertyValue('--text')</script>`, ""},
		"the word in a text":       {"<p>3 alert(s)</p><script>p.textContent = `${n} alert(s), confirm (or not)`</script>", ""},
		"a name that ends in it":   {`<script>showAlert(1); box.confirm(2); my_prompt(3)</script>`, ""},
		"its own confirm":          {`<script>function confirm(text) { ask.textContent = text }; confirm('Clear?')</script>`, ""},
		"its own method":           {"<script>const ui = {\n  prompt(text) { p.textContent = text },\n}</script>", ""},
		"its own alert":            {`<script>const alert = (t) => { p.textContent = t }; alert('done')</script>`, ""},
		"an alert in a comment":    {"<script>// no alert() here: \n// alert('x')\n</script>", ""},
	}
	for name, c := range cases {
		got := Ask{}.Check(c.code).Words
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: problem = %q, want %q in it", name, got, c.want)
		}
	}
}

func TestPrompt_AChangeSendsTheWidgetAndAskToKeepTheRest(t *testing.T) {
	system, user := Ask{Request: "make the keys larger", Previous: "<b>old</b>\n"}.Prompt()
	if system != SystemPrompt || !strings.Contains(user, "<b>old</b>") || !strings.Contains(user, "make the keys larger") || !strings.Contains(user, "Keep everything") {
		t.Errorf("user = %q", user)
	}
	if _, fresh := (Ask{Request: "a calculator"}).Prompt(); strings.Contains(fresh, "```") || !strings.Contains(fresh, "a calculator") {
		t.Errorf("a new widget's text = %q", fresh)
	}
}

// The prompt promises colours and classes; the frame's stylesheet has to define every one, or a widget is drawn without them.
func TestSystemPrompt_NamesOnlyWhatTheFrameDefines(t *testing.T) {
	css, err := os.ReadFile("../../transport/http/widgetframe/shell.css")
	if err != nil {
		t.Fatal(err)
	}
	for _, v := range regexp.MustCompile(`var\((--[a-z-]+)\)`).FindAllStringSubmatch(SystemPrompt, -1) {
		if !strings.Contains(string(css), v[1]+":") {
			t.Errorf("the frame does not define %s", v[1])
		}
	}
	for _, class := range []string{"row", "grid", "flow", "card", "big", "muted", "primary"} {
		if !strings.Contains(SystemPrompt, class+" (") || !regexp.MustCompile(`\.`+class+`\b`).Match(css) {
			t.Errorf("class %q is not both promised and defined", class)
		}
	}
}

// The builder learns what each reading is called and its shape, once per kind, exactly as the script has to look it up.
func TestPrompt_NamesTheReadingsAndTheirShapes(t *testing.T) {
	ask := Ask{Request: "a gauge", Readings: []Reading{
		{Name: `CPU "core" temperature`, Kind: "number", Unit: "°C"}, {Name: "GPU", Kind: "number"}, {Name: "Discs", Kind: "table", Columns: []string{"Disc", "Free\nspace"}},
	}}
	_, user := ask.Prompt()
	for _, want := range []string{`- "CPU \"core\" temperature": number, the service's unit is °C`, `- "GPU": number` + "\n", "columns Disc | Free space", "{ text, number, unit }", "numbers:", `addEventListener('readings'`, "missing: true"} {
		if !strings.Contains(user, want) {
			t.Errorf("the prompt lacks %q:\n%s", want, user)
		}
	}
	if strings.Count(user, shapes["number"]) != 1 || strings.Contains(user, shapes["chart"]) {
		t.Errorf("a shape is told once, and only for a kind it has:\n%s", user)
	}
	if _, again := ask.Repair("<b>x</b>", "it is broken"); !strings.Contains(again, `"GPU"`) || !strings.Contains(again, "it is broken") {
		t.Errorf("the second try is told them too:\n%s", again)
	}
	if _, plain := (Ask{Request: "a clock"}).Prompt(); strings.Contains(plain, "reading") {
		t.Errorf("a widget with none hears nothing of readings:\n%s", plain)
	}
}

func TestAskProblem_AWidgetThatIgnoresItsReadings(t *testing.T) {
	given := Ask{Request: "x", Readings: []Reading{{Name: "a", Kind: "number"}}}
	if got := given.Check("<b>1</b>").Words; got != ignoresReadings {
		t.Errorf("problem = %q", got)
	}
	if got := given.Check(`<b onclick="x()">1</b>`).Words; !strings.Contains(got, "addEventListener") || !strings.Contains(got, ignoresReadings) {
		t.Errorf("both problems are told: %q", got)
	}
	if got := given.Check(`<script>addEventListener('readings',(e)=>{})</script>`).Words; got != "" {
		t.Errorf("problem = %q", got)
	}
	if got := (Ask{Request: "x"}).Check("<b>1</b>").Words; got != "" {
		t.Errorf("a widget with none: %q", got)
	}
}

// A comment about the readings is not a listener for them.
func TestAskCheck_ACommentAboutReadingsIsNotAListener(t *testing.T) {
	given := Ask{Request: "x", Readings: []Reading{{Name: "a", Kind: "number"}}}
	if got := given.Check("<script>// the readings come here\n</script>").Words; got != ignoresReadings {
		t.Errorf("problem = %q", got)
	}
}

// The builder is shown the line it has to change; the owner and the log are told only which one.
func TestAskCheck_QuotesTheLineForTheBuilderOnly(t *testing.T) {
	got := Ask{}.Check("<script>\n// no localStorage here\nconst a = localStorage.getItem('a')\n</script>")
	if !strings.Contains(got.Quoted, "line 3: const a = localStorage.getItem('a')") || !strings.Contains(got.Words, "(line 3)") || strings.Contains(got.Words, "getItem") {
		t.Errorf("doubt = %+v", got)
	}
	long := Ask{}.Check("<script>" + strings.Repeat("é", 5000) + ";localStorage.a=1;" + strings.Repeat("b", 5000) + "</script>")
	if !strings.Contains(long.Quoted, "localStorage") || len(long.Quoted) > 700 {
		t.Errorf("a long line is cut around the place: %d bytes", len(long.Quoted))
	}
}

// Blanking keeps every byte and line where it was, whatever the code is cut off in.
func TestBlankComments_KeepsPlaces(t *testing.T) {
	for _, code := range []string{"<!-- a\nb", "<script>/* a\n", "<script>'", "<script>`${", "<script>\\", "<style>/*x*/a{}</style>/*y*/", "<script", "<script>// é\nx</script>"} {
		got := blankComments(code)
		if len(got) != len(code) || strings.Count(got, "\n") != strings.Count(code, "\n") {
			t.Errorf("%q became %q", code, got)
		}
	}
	if got := blankComments("<style>/*x*/a{}</style>/*y*/"); got != "<style>     a{}</style>/*y*/" {
		t.Errorf("markup has no such comment: %q", got)
	}
}

// The page builds each kind's entry (frontend/src/domain/widgets.ts); what the builder is told of it has to be what the page sends.
func TestShapes_AreTheOnesThePageSends(t *testing.T) {
	src, err := os.ReadFile("../../../../frontend/src/domain/widgets.ts")
	if err != nil {
		t.Fatal(err)
	}
	for kind, shape := range shapes {
		at := regexp.MustCompile(`case '` + kind + `':\s*return \{([^\n]*)\}\n`).FindSubmatch(src)
		if at == nil {
			t.Errorf("the page has no entry for %q", kind)
			continue
		}
		for _, field := range regexp.MustCompile(`[{,] (\w+)`).FindAllStringSubmatch(strings.SplitAfterN(shape, "}", 2)[0], -1) {
			if !regexp.MustCompile(`\b` + field[1] + `\b`).Match(at[1]) {
				t.Errorf("%s: the builder is told of %q and the page does not send it: %s", kind, field[1], at[1])
			}
		}
	}
}

// Only a widget that is given nothing may keep something, and what it is told to call is what the frame defines.
func TestPrompt_OnlyAWidgetWithNoReadingsIsToldItMayKeepSomething(t *testing.T) {
	shell, err := os.ReadFile("../../transport/http/widgetframe/shell.js")
	if err != nil || !strings.Contains(string(shell), "'widgetMemory'") {
		t.Fatalf("the frame does not define widgetMemory: %v", err)
	}
	if _, plain := (Ask{Request: "a list"}).Prompt(); !strings.Contains(plain, "widgetMemory.save") {
		t.Errorf("a widget with none is told how to keep something:\n%s", plain)
	}
	if _, given := (Ask{Request: "a gauge", Readings: []Reading{{Name: "CPU", Kind: "number"}}}).Prompt(); strings.Contains(given, "widgetMemory") || !strings.Contains(given, "nothing can be kept") {
		t.Errorf("a widget with readings is told it may keep nothing:\n%s", given)
	}
}

// Fix it can say only the kind of error and the line, and the model that wrote the fault guessed at the reason (conv_20261225100325). What the check knows of
// the code a change starts from is told with any change, whatever was asked.
func TestPrompt_AChangeIsToldWhatIsWrongWithTheCodeItStartsFrom(t *testing.T) {
	const faulty = "<script>\nconst paused = false\nfunction go() { paused = !paused }\n</script>"
	for _, request := range []string{"find and fix what stops it. When it runs, the browser raises a TypeError", "make it red"} {
		if _, user := (Ask{Request: request, Previous: faulty}).Prompt(); !strings.Contains(user, `"paused" is a constant`) || !strings.Contains(user, "line 3") {
			t.Errorf("%q: the builder is not told the reason:\n%s", request, user)
		}
	}
	// What the change asks for is not in the older code yet, and that is no fault of it.
	if _, user := (Ask{Request: "add a slider for the speed", Previous: "<p>sound</p>"}).Prompt(); strings.Contains(user, alsoFix) {
		t.Errorf("a sound widget has nothing to be told:\n%s", user)
	}
}
