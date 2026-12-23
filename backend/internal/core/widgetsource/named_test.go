package widgetsource

import (
	"strings"
	"testing"
)

// The request and the markup of the widget that came without its text box (conv_20261223101015, 2026-12-23), cut down.
const (
	pipelineRequest = `Interactive LLM pipeline visualiser with 3 stages left to right. Top: text input + preset dropdown ("The cat sat", "Hello world"). Stage 1: token boxes with IDs.`
	pipelineCode    = `<label for="p">Preset:</label><select id="p"><option>The cat sat</option></select><button id="run">Process</button><script>run.addEventListener('click', process)</script>`
)

func TestCheck_AControlTheRequestNamesIsThere(t *testing.T) {
	cases := map[string]struct{ request, code, want string }{
		"the text box left out":         {pipelineRequest, pipelineCode, "no text box"},
		"with its text box":             {pipelineRequest, `<input id="t">` + pipelineCode, ""},
		"with a text box from script":   {pipelineRequest, pipelineCode + `<script>document.createElement('textarea')</script>`, ""},
		"a slider is no text box":       {"a text box and a slider", `<input type="range">`, "no text box"},
		"what the user types":           {"the user types text and sees tokens", `<b>x</b>`, "no text box"},
		"typed without a field":         {"a game where you type the falling letters", `<script>addEventListener('keydown', hit)</script>`, ""},
		"no slider":                     {"a globe with a slider for its speed", `<canvas></canvas>`, "no slider"},
		"a slider":                      {"a globe with a slider for its speed", `<input type=range>`, ""},
		"a slider drawn by hand":        {"a slider for the speed", `<div class="slider"></div>`, ""},
		"no list":                       {"a drop-down of cities", `<input>`, "no dropdown"},
		"no box to tick":                {"a list with checkboxes", `<ul></ul>`, "no checkbox"},
		"both are told":                 {"a text box and a slider", `<b>x</b>`, "no slider"},
		"one it must not have":          {"a clock without a slider, no text box and no big dropdown", `<b>x</b>`, ""},
		"one in place of another":       {"buttons instead of a dropdown", `<button>a</button>`, ""},
		"either will do":                {"pick the speed with a slider or a dropdown", `<button>a</button>`, ""},
		"a comment is no control":       {"a text box", `<!-- <input> here --><b>x</b>`, "no text box"},
		"other words with them":         {"all types of trees, and the type a tree has", `<b>x</b>`, ""},
		"no control named":              {"a clock", `<b>x</b>`, ""},
		"asked for once, refused after": {"a text box; no text box for the name", `<b>x</b>`, "no text box"},
	}
	for name, c := range cases {
		got := Ask{Request: c.request}.Check(c.code).Words
		if (c.want == "") != (got == "") || !strings.Contains(got, c.want) {
			t.Errorf("%s: problem = %q, want %q in it", name, got, c.want)
		}
	}
}

// A change says what differs ("move the slider down", "drop the text box"), so its words do not list what the widget has.
func TestCheck_AChangeIsNotHeldToTheControlsItNames(t *testing.T) {
	if got := (Ask{Request: "remove the text box", Previous: "<input>"}).Check("<b>x</b>").Words; got != "" {
		t.Errorf("problem = %q", got)
	}
}
