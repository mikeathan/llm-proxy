package widgetsource

import (
	"strings"
	"testing"
)

func TestNamesTheLibraryLacks(t *testing.T) {
	// What the scripts use and do not make are elements, which a page has by their ids.
	var made strings.Builder
	for _, id := range strings.Fields("v a go grow label list make mesh other say sea") {
		made.WriteString("<i id=\"" + id + "\"></i>")
	}
	page := func(script string) string { return made.String() + "\n<script>\n" + script + "\n</script>" }
	const stage = "const stage = stage3d(document.getElementById('v'), { height: 500 })\n"
	for name, c := range map[string]struct {
		script string
		// want is a part of what the builder is told; empty for a page that is right.
		want string
	}{
		"a property of the stage that is none":   {stage + "sea.wave('left', 3, stage.size / 2)", "stage.size (line 4"},
		"what the stage has":                     {stage + "stage.scene.add(mesh); stage.onFrame(() => {}); stage.fly([1, 2, 3])", ""},
		"the page's own property":                {stage + "stage.title = 'x'; label(stage.title)", ""},
		"asked for before it is used":            {stage + "if (stage.size) grow(stage.size); const w = stage.width ?? 4", ""},
		"an optional access":                     {stage + "stage.size?.toFixed(2)", ""},
		"a compared property is no assignment":   {stage + "if (stage.size === 3) go()", "stage.size"},
		"deeper levels are not looked at":        {stage + "stage.controls.size = 3; const a = other.stage.size", ""},
		"a name given anew":                      {"let stage = stage3d(a)\nstage = { size: 3 }\ngo(stage.size)", ""},
		"a parameter of the same name":           {stage + "const f = (stage) => stage.size", ""},
		"a bare parameter of the same name":      {stage + "list.map(stage => stage.size)", ""},
		"one declared twice":                     {stage + "function g() { const stage = { size: 1 }; return stage.size }", ""},
		"in a comment":                           {stage + "// stage.size is none", ""},
		"in a text":                              {stage + "say('stage.size is none')", ""},
		"an effect that is none":                 {stage + "fx.volcano(stage)", "fx.volcano (line 4"},
		"an effect of its own":                   {stage + "fx.mine = () => {}; fx.mine()", ""},
		"an effect's method that is none":        {stage + "const sea = fx.water(stage, { size: 40 })\nsea.ripple(1, 2)", "sea.ripple (line 5"},
		"an effect's methods":                    {stage + "const sea = fx.water(stage)\nconst air = fx.weather(stage)\nsea.push(1, 1, 1, 1); air.lightning = 1; air.strike()", ""},
		"an input that is none":                  {"inputs.dropdown('Kind', [])", "inputs.dropdown"},
		"inputs of the page's own":               {"const inputs = {}\ninputs.first.focus()", ""},
		"a canvas method on the pen":             {"const flat = stage2d(v)\nflat.draw((g) => { g.beginPath() })", "g.beginPath"},
		"what the pen has":                       {"const flat = stage2d(v)\nflat.draw(g => { g.line([[0, 0], [1, 1]]); g.ctx.beginPath() })", ""},
		"a pen whose name is something else too": {"const flat = stage2d(v)\nflat.draw((g) => { g.line([]) })\nconst paint = (g) => g.beginPath()", ""},
		"a draw of something else":               {"const box = make()\nbox.draw((g) => { g.beginPath() })", ""},
	} {
		t.Run(name, func(t *testing.T) {
			got := Ask{Experiment: true, Request: "x"}.Check(page(c.script))
			if c.want == "" && got.Words != "" {
				t.Errorf("doubted a page that is right: %s", got.Quoted)
			}
			if c.want != "" && !strings.Contains(got.Quoted, c.want) {
				t.Errorf("want %q in %q", c.want, got.Quoted)
			}
		})
	}
}

func TestNamesAreToldWithWhatThereIs(t *testing.T) {
	got := Ask{Experiment: true}.Check("<script>\nconst stage = stage3d(v)\nstage.resize()\n</script>")
	if !strings.Contains(got.Quoted, "it has: camera, controls") || strings.Contains(got.Words, "resize") {
		t.Errorf("the builder is told what there is, the owner only core words: %+v", got)
	}
	if got := (Ask{}).Check("<script>\nconst stage = stage3d(v)\nstage.resize()\n</script>"); got.Words != "" {
		t.Errorf("a widget has no library: %+v", got)
	}
}
