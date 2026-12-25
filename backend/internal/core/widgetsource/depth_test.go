package widgetsource

import (
	"strings"
	"testing"
)

// Only a widget with depth is told how to draw it, at the first ask and at the repair; the help knows no shape, so it serves them all.
func TestPrompt_OnlyADrawingWithDepthIsToldHowToPlaceAPoint(t *testing.T) {
	for request, want := range map[string]bool{
		"a rotating 3D globe":               true,
		"a wireframe cube":                  true,
		"a 3-d view of the planets":         true,
		"a three-dimensional bar chart":     true,
		"make it a real sphere":             true,
		"a wireframe of my login page":      false,
		"a pomodoro timer":                  false,
		"a global sales table for 3 days":   false,
		"a converter from cubic metres":     false,
		"a diagram of the build, id a3d9f0": false,
	} {
		ask := Ask{Request: request}
		_, first := ask.Prompt()
		_, again := ask.Repair("<b>x</b>", "it is broken")
		if strings.Contains(first, depthHelp) != want || strings.Contains(again, depthHelp) != want {
			t.Errorf("%q: told at first %v, at the repair %v, want %v", request, strings.Contains(first, depthHelp), strings.Contains(again, depthHelp), want)
		}
	}
	for _, shape := range []string{"globe", "sphere", "latitude", "cube"} {
		if strings.Contains(strings.ToLower(depthHelp), shape) {
			t.Errorf("the help names one shape: %q", shape)
		}
	}
}

// What the help tells a model to copy is code the check takes.
func TestDepthHelp_IsCodeThatParses(t *testing.T) {
	from, to := strings.Index(depthHelp, "const reach"), strings.Index(depthHelp, "\n}\n")
	if from < 0 || to < from {
		t.Fatal("the help holds no code")
	}
	code := "<script>const cx = 1, cy = 1, W = 2, H = 2, points = [[1, 0, 0]]\n" + depthHelp[from:to+2] + "\nplace([1, 0, 0], 0, 0)</script>"
	if got := (Ask{}).Check(code); got.Words != "" {
		t.Errorf("doubt = %q", got.Quoted)
	}
}
