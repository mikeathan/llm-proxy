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

// The frame's words for how a widget looks are four names; the builder is asked in the server's own sentences (ADR-0160).
func TestWidgetChange_ALookIsAskedForInFixedWords(t *testing.T) {
	s, _, fs := startedWithWidget(t)
	if status, out := call(t, s, http.MethodPost, RouteWidgetChange, `{"build":"b1","look":["faint","cut"]}`); status != http.StatusOK {
		t.Fatalf("%d %v", status, out)
	}
	got := fs.started[0]
	if !strings.Contains(got.Request, "cut off") || !strings.Contains(got.Request, "--on-accent") || strings.Contains(got.Request, "too small") || got.Previous != calcCode {
		t.Errorf("started = %+v", got)
	}
	all := make([]string, 0, len(lookFaults))
	for _, f := range lookFaults {
		all = append(all, f.name)
	}
	if request, problem := lookRequest(all); problem != "" || len(request) > stacksdk.MaxScriptRequestRunes {
		t.Errorf("all of them fit a request: %d %q", len(request), problem)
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
		"an unknown look":    {`{"build":"b1","look":["cut","the CPU is 42"]}`, http.StatusBadRequest},
		"a look told twice":  {`{"build":"b1","look":["cut","cut"]}`, http.StatusBadRequest},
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

// A retry asks the builder exactly what was asked before, over the same older code, and takes the failed one's place.
func TestWidgetRetry_AsksTheSameAgain(t *testing.T) {
	for name, tc := range map[string]struct {
		failed   keptDraft
		request  string
		previous string
	}{
		"a new widget": {keptDraft{widgetCard: widgetCard{Build: "b9", Title: "Globe", Request: "a globe"}}, "a globe", ""},
		"a change":     {keptDraft{widgetCard: widgetCard{Build: "b9", Title: "Globe", Request: "a globe"}, Change: "fix", Asked: "fix line 3", Before: "b0"}, "fix line 3", calcCode},
	} {
		t.Run(name, func(t *testing.T) {
			s, _, fs := startedWithScript(t)
			s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "b0"}, Code: calcCode})
			tc.failed.Sentence = "The model never finished."
			s.noteDraft(tc.failed)
			status, out := call(t, s, http.MethodPost, RouteWidgetRetry, `{"build":"b9"}`)
			if status != http.StatusOK || out["build"] != "b1" {
				t.Fatalf("retry: %d %v", status, out)
			}
			if got := fs.started[0]; got.Request != tc.request || got.Previous != tc.previous || got.Kind != stacksdk.BuildWidget {
				t.Errorf("started = %+v", got)
			}
			if _, kept := s.draft("b9"); kept {
				t.Error("the failed one is still listed")
			}
			if k, ok := s.draft("b1"); !ok || k.state() != stateBuilding || k.Before != tc.failed.Before || k.Title != "Globe" {
				t.Errorf("draft = %+v", k)
			}
		})
	}
}

func TestWidgetRetry_Refusals(t *testing.T) {
	s, _, _ := startedWithScript(t)
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "good"}, Code: calcCode})
	s.noteDraft(keptDraft{widgetCard: widgetCard{Build: "orphan"}, Before: "gone", Sentence: "no"})
	for body, want := range map[string]int{
		`{}`: http.StatusBadRequest, `{"build":"nope"}`: http.StatusNotFound, `{"build":"good"}`: http.StatusConflict, `{"build":"orphan"}`: http.StatusConflict,
	} {
		if status, out := call(t, s, http.MethodPost, RouteWidgetRetry, body); status != want {
			t.Errorf("%s: %d %v, want %d", body, status, out, want)
		}
	}
}
