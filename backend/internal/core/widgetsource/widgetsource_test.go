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
		"a comparison in a script": {`<script>if (a<b && on = "x") {}</script>`, ""},
		"an inline handler":        {`<button class="x" onclick="go()">Go</button>`, "addEventListener"},
		"a remote script":          {`<script src="https://cdn.example/three.js"></script>`, "internet"},
		"a protocol-less image":    {`<img src=//evil.example/a.png>`, "internet"},
		"a css url":                {`<style>a{background:url('https://x.example/a')}</style>`, "internet"},
		"a module import":          {"<script>import { a } from './a.js'\n</script>", "imports"},
		"a fetch":                  {`<script>fetch('/x')</script>`, "network"},
		"storage":                  {`<script>localStorage.setItem('a',1)</script>`, "storage"},
		"a frame":                  {`<iframe srcdoc="x"></iframe>`, "another page"},
	}
	for name, c := range cases {
		got := Problem(c.code)
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: problem = %q, want %q in it", name, got, c.want)
		}
	}
}

func TestBuildPrompt_AChangeSendsTheWidgetAndAskToKeepTheRest(t *testing.T) {
	system, user := BuildPrompt("make the keys larger", "<b>old</b>\n")
	if system != SystemPrompt || !strings.Contains(user, "<b>old</b>") || !strings.Contains(user, "make the keys larger") || !strings.Contains(user, "Keep everything") {
		t.Errorf("user = %q", user)
	}
	if _, fresh := BuildPrompt("a calculator", ""); strings.Contains(fresh, "```") || !strings.Contains(fresh, "a calculator") {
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
	for _, class := range []string{"row", "grid", "card", "big", "muted", "primary"} {
		if !strings.Contains(SystemPrompt, class+" (") || !regexp.MustCompile(`\.`+class+`\b`).Match(css) {
			t.Errorf("class %q is not both promised and defined", class)
		}
	}
}
