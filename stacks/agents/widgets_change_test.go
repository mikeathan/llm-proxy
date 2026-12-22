package agents

import (
	"net/http"
	"strings"
	"testing"

	"llm-proxy-stacks/sdk"
)

const brokenCode = "<p id=\"out\"></p><script>\nconst out = document.getElementById('out')\nout.missing()\n</script>\n"

func TestWidgetChange_StartsABuildFromTheDraftsOwnCode(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	status, out := call(t, s, http.MethodPost, RouteWidgetChange, `{"build":"b1","change":" make it red ","code":"<b>mine</b>","readings":[`+totalReading+`]}`)
	if status != http.StatusOK || out["build"] != "b1" {
		t.Fatalf("%d %v", status, out)
	}
	got := fs.started[0]
	if got.Kind != stacksdk.BuildWidget || got.Request != "make it red" || got.Previous != calcCode {
		t.Errorf("the builder gets the draft's code and the owner's words, and no code from the request: %+v", got)
	}
	if len(got.Readings) != 1 || got.Readings[0].Name == "" {
		t.Errorf("the readings' names go along: %+v", got.Readings)
	}
	if len(fs.taken) != 0 || keptCodes(t, s) != 0 {
		t.Error("nothing is saved, and the older draft is kept to go back to")
	}
}

// The builder is told the kind of the error and the line of its own code, never the widget's words about it: those could hold a reading (ADR-0160).
func TestWidgetChange_AFixNamesTheErrorAndTheLineAndNothingElse(t *testing.T) {
	s, _, fs := startedWithScript(t)
	fs.ready(brokenCode)
	if status, out := call(t, s, http.MethodPost, RouteWidgetChange, `{"build":"b1","error":{"name":"TypeError","line":3,"text":"secret 42"}}`); status != http.StatusOK {
		t.Fatalf("%d %v", status, out)
	}
	if got := fs.started[0].Request; !strings.Contains(got, "TypeError") || !strings.HasSuffix(got, "out.missing()") || strings.Contains(got, "42") {
		t.Errorf("request = %q", got)
	}
	if status, _ := call(t, s, http.MethodPost, RouteWidgetChange, `{"build":"b1","error":{"name":"Error","line":999}}`); status != http.StatusOK || strings.Contains(fs.started[1].Request, "line") {
		t.Errorf("a line that is not there is not named: %d %q", status, fs.started[1].Request)
	}
}

func TestWidgetChange_Refusals(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	for name, c := range map[string]struct {
		body string
		want int
	}{
		"nothing to change":  {`{"build":"b1","change":"  "}`, http.StatusBadRequest},
		"no build":           {`{"change":"x"}`, http.StatusBadRequest},
		"a forgotten build":  {`{"build":"gone","change":"x"}`, http.StatusNotFound},
		"too many words":     {`{"build":"b1","change":"` + strings.Repeat("a", 601) + `"}`, http.StatusBadRequest},
		"an unknown error":   {`{"build":"b1","error":{"name":"the CPU is 42","line":1}}`, http.StatusBadRequest},
		"not a JSON request": {`x`, http.StatusBadRequest},
	} {
		if status, out := call(t, s, http.MethodPost, RouteWidgetChange, c.body); status != c.want {
			t.Errorf("%s: %d %v, want %d", name, status, out, c.want)
		}
	}
	fs.buildErr = stacksdk.Errorf(stacksdk.CodeUnavailable, "busy")
	if status, _ := call(t, s, http.MethodPost, RouteWidgetChange, `{"build":"b1","change":"x"}`); status != http.StatusConflict {
		t.Errorf("while another build runs: %d", status)
	}
	if len(fs.started) != 0 {
		t.Errorf("a refused change starts nothing: %+v", fs.started)
	}
}

func TestScriptLine_CountsLinesAsTheFrameDoes(t *testing.T) {
	code := "<script>a\nb</script><script type=\"text/plain\">no</script><p>x</p><script type=\"module\">c</script>"
	for line, want := range map[int]string{1: "a", 2: "b", 3: ";", 4: "c", 5: "", 0: ""} {
		if got := scriptLine(code, line); got != want {
			t.Errorf("line %d = %q, want %q", line, got, want)
		}
	}
}
