package widgetsource

import (
	"strings"
	"testing"
)

// One caption of the widget that came with its sentences cut off (conv_20261223115156, 2026-12-23).
const cutCaption = `<svg viewBox="0 0 700 450"><text x="140" y="130" text-anchor="middle" fill="var(--muted)" font-size="12">Breaks the input text into subword pieces that the model can understand.</text></svg>`

func TestCheck_ALineOfSVGTextFitsItsDrawing(t *testing.T) {
	const long = "Repeatedly compares all tokens to each other and mixes information between them."
	cases := map[string]struct {
		code string
		cut  bool
	}{
		"past the left edge":          {cutCaption, true},
		"past the right edge":         {`<svg viewBox="0 0 400 100"><text x="20" y="20" font-size="14">` + long + `</text></svg>`, true},
		"ends at its place":           {`<svg viewBox="0 0 900 100"><text x="100" y="20" font-size="14" text-anchor="end">` + long + `</text></svg>`, true},
		"in a string of the script":   {"<script>el.innerHTML = `" + cutCaption + "`</script>", true},
		"a size in its style":         {`<svg viewBox="0 0 400 100"><text x="20" y="20" style="font-size: 14px">` + long + `</text></svg>`, true},
		"it fits":                     {`<svg viewBox="0 0 900 100"><text x="450" y="20" font-size="14" text-anchor="middle">` + long + `</text></svg>`, false},
		"a label":                     {`<svg viewBox="0 0 400 100"><text x="200" y="20" font-size="14" text-anchor="middle">Tokenizer</text></svg>`, false},
		"a drawing that starts below": {`<svg viewBox="-400 0 800 100"><text x="0" y="20" font-size="14" text-anchor="middle">` + long + `</text></svg>`, false},
		"entities are one letter":     {`<svg viewBox="0 0 100 100"><text x="5" y="20" font-size="14">` + strings.Repeat("&amp;", 10) + `</text></svg>`, false},
		"moved":                       {`<svg viewBox="0 0 400 100"><g transform="scale(.3)"><text x="20" y="20" font-size="14">` + long + `</text></g></svg>`, false},
		"in lines of its own":         {`<svg viewBox="0 0 400 100"><text x="20" y="20" font-size="14"><tspan x="20">` + long + `</tspan></text></svg>`, false},
		"squeezed to a length":        {`<svg viewBox="0 0 400 100"><text x="20" y="20" font-size="14" textLength="300">` + long + `</text></svg>`, false},
		"filled in by the script":     {`<script>s = '<svg viewBox="0 0 400 100"><text x="${x}" y="2" font-size="14">` + long + `</text><text x="20" font-size="14">${items.map((i) => i.name).join(" and then ").toUpperCase()}</text></svg>'</script>`, false},
		"a size it does not say":      {`<svg viewBox="0 0 400 100"><text x="20" y="20">` + long + `</text></svg>`, false},
		"a drawing with no box":       {`<svg width="400"><text x="20" y="20" font-size="14">` + long + `</text></svg>`, false},
		"a comment":                   {`<!-- ` + cutCaption + ` -->`, false},
	}
	for name, c := range cases {
		got := Ask{}.Check(c.code).Words
		if c.cut != strings.Contains(got, textPastDrawing) || !c.cut && got != "" {
			t.Errorf("%s: problem = %q, want cut %v", name, got, c.cut)
		}
	}
	if got := (Ask{}).Check("<p>\n</p>\n" + cutCaption); !strings.Contains(got.Words, "(line 3)") || strings.Contains(got.Words, "Breaks") || !strings.Contains(got.Quoted, "Breaks") {
		t.Errorf("the builder alone is shown the line: %+v", got)
	}
}
