package agents

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"llm-proxy-stacks/agents/panels"
	"llm-proxy-stacks/sdk"
)

// RouteWidgetChange starts a new build from a finished one that is not saved: the owner says what to change, or the page says where the widget stopped
// (ADR-0159). It is an ordinary signed-in write: it saves nothing, reads nothing and takes no code, only the id of the build whose code is changed.
const RouteWidgetChange = "/admin/api/widgets/change"

// RouteWidgetRetry builds a widget that failed once more, from what the draft kept of it: the same request over the same older code, for the same readings.
// An ordinary signed-in write as a change is, and it takes only the id of the build.
const RouteWidgetRetry = "/admin/api/widgets/retry"

// widgetErrors are the kinds of error a page may report. A widget's own words about an error are never passed on: one with readings could put a value in
// them (ADR-0160), so the builder is told the kind and the line of its own code.
var widgetErrors = []string{"Error", "TypeError", "ReferenceError", "RangeError", "SyntaxError", "URIError", "EvalError"}

// lookFaults are what a page may report of how a widget looks (widgetframe/shell.js measures it), and what the builder is told of each. As with an error only
// the names are taken, never where it is or what it says.
var lookFaults = []struct{ name, ask string }{
	{"cut", "some text is cut off at the side: let it wrap, give no box a fixed width"},
	{"overlap", "some text meets other text, its box's edge or a line: give each its own place, no box a fixed height"},
	{"tiny", "some text is too small: make it HTML text, SVG text shrinks"},
	{"faint", "some text has nearly the colour behind it: use var(--on-accent) on var(--accent), else var(--text)"},
	{"narrow", "words are broken into columns of letters: stack the boxes"},
	{"speck", "a drawing is a speck in its canvas's corner: scale it up and centre it"},
}

// maxFixLineRunes is the most of the failing line the builder is shown.
const maxFixLineRunes = 200

// widgetChange is what the route reads: the build, and one of a change in the owner's words, the error to fix and what is wrong with its look.
type widgetChange struct {
	Build  string `json:"build"`
	Change string `json:"change"`
	Error  *struct {
		Name string `json:"name"`
		// Line is the line of the widget's script, counted from 1, 0 when the browser did not say.
		Line int `json:"line"`
	} `json:"error"`
	// Look names what is wrong with how the widget looks (lookFaults).
	Look []string `json:"look"`
	// Readings are the card's, for their names and shapes only: they are checked when the widget is saved, and nothing is called for them here.
	Readings []panels.Piece `json:"readings"`
}

func (s *Stack) widgetChange(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var c widgetChange
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &c) != nil || c.Build == "" || len(c.Readings) > panels.MaxPieces {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build and what to change")
	}
	if t.host.Script == nil {
		return failure(http.StatusServiceUnavailable, "widgets cannot be built on this computer")
	}
	if s.w.settings(ctx).PanelsOff {
		return failure(http.StatusServiceUnavailable, errPanelsOff.Message)
	}
	build, refusal := s.readyWidget(ctx, t, c.Build)
	if refusal != nil {
		return *refusal
	}
	request, problem := c.request(build.Code)
	if problem != "" {
		return failure(http.StatusBadRequest, problem)
	}
	id, err := t.host.Script.StartBuild(ctx, stacksdk.ScriptBuildRequest{Kind: stacksdk.BuildWidget, Request: request, Previous: build.Code, Readings: shapesOf(c.Readings)})
	if err != nil {
		return buildRefused(err)
	}
	s.noteChange(c.Build, id, c.said(), request)
	return ok(map[string]string{"build": id})
}

func (s *Stack) widgetRetry(ctx context.Context, t *toolsState, req stacksdk.Request) stacksdk.Response {
	var c struct {
		Build string `json:"build"`
	}
	if len(req.Body) > maxBody || json.Unmarshal(req.Body, &c) != nil || c.Build == "" {
		return failure(http.StatusBadRequest, "the request must be a JSON object with the build")
	}
	if t.host.Script == nil {
		return failure(http.StatusServiceUnavailable, "widgets cannot be built on this computer")
	}
	if s.w.settings(ctx).PanelsOff {
		return failure(http.StatusServiceUnavailable, errPanelsOff.Message)
	}
	s.captureDrafts(ctx, t)
	k, found := s.draft(c.Build)
	switch {
	case !found:
		return failure(http.StatusNotFound, "that draft is gone: ask the assistant again")
	case k.state() != stateFailed:
		return failure(http.StatusConflict, "that widget did not fail")
	}
	older, problem := s.olderCode(ctx, k)
	if problem != "" {
		return failure(http.StatusConflict, problem)
	}
	id, err := t.host.Script.StartBuild(ctx, stacksdk.ScriptBuildRequest{Kind: stacksdk.BuildWidget, Request: cmp.Or(k.Asked, k.Request), Previous: older, Readings: shapesOf(k.Readings)})
	if err != nil {
		return buildRefused(err)
	}
	s.noteRetry(k, id)
	return ok(map[string]string{"build": id})
}

// olderCode is the code a failed draft was to change: the draft's before it, the saved widget's, or none for a new widget.
func (s *Stack) olderCode(ctx context.Context, k keptDraft) (code, problem string) {
	const gone = "the widget it was to change is no longer kept"
	if k.Before != "" {
		before, found := s.draft(k.Before)
		if !found || before.Code == "" {
			return "", gone
		}
		return before.Code, ""
	}
	if k.Replaces == "" {
		return "", ""
	}
	list := s.w.settings(ctx).Panels
	at := slices.IndexFunc(list, func(p panels.Panel) bool { return p.ID == k.Replaces && p.Widget != "" })
	if at < 0 {
		return "", gone
	}
	code, kept, err := s.widgets.code(list[at].Widget)
	if err != nil || !kept {
		return "", noWidget
	}
	return code, ""
}

// buildRefused is why a build did not start, in the core's own fixed sentence.
func buildRefused(err error) stacksdk.Response {
	switch stacksdk.CodeOf(err) {
	case stacksdk.CodeUnavailable:
		return failure(http.StatusConflict, "another build is running: try again when it is done")
	case stacksdk.CodeInvalid:
		return failure(http.StatusBadRequest, "this cannot be built")
	}
	return failure(http.StatusInternalServerError, "the build could not be started")
}

// said is the change in the words the card and the drafts list show; the page has its own for a fix.
func (c widgetChange) said() string {
	if c.Error != nil {
		return "fix the problem it reported"
	}
	if len(c.Look) > 0 {
		return "fix how it looks"
	}
	return stacksdk.CleanText(strings.TrimSpace(c.Change), stacksdk.MaxScriptRequestRunes)
}

// request is what the builder is asked, or why nothing is.
func (c widgetChange) request(code string) (request, problem string) {
	change := strings.TrimSpace(c.Change)
	switch {
	case c.Error == nil && len(c.Look) > 0:
		return lookRequest(c.Look)
	case c.Error == nil && change == "":
		return "", "say what to change"
	case utf8.RuneCountInString(change) > stacksdk.MaxScriptRequestRunes:
		return "", fmt.Sprintf("say it in at most %d characters", stacksdk.MaxScriptRequestRunes)
	case c.Error == nil:
		return change, ""
	case !slices.Contains(widgetErrors, c.Error.Name):
		return "", "that is not a kind of error a widget can have"
	}
	request = "find and fix what stops it. When it runs, the browser raises a " + c.Error.Name
	if line := scriptLine(code, c.Error.Line); line != "" {
		request += " at this line of its script: " + cutRunes(line, maxFixLineRunes)
	}
	return request, ""
}

// lookRequest asks for a widget that shows the same and is laid out again; a name that is not in the list refuses the whole.
func lookRequest(names []string) (request, problem string) {
	var asks []string
	for _, f := range lookFaults {
		if slices.Contains(names, f.name) {
			asks = append(asks, f.ask)
		}
	}
	if len(asks) != len(names) {
		return "", "that is not something a widget's look can have wrong"
	}
	return "fix how it looks, on a phone and on a wide card. Now " + strings.Join(asks, "; ") + ". Steps with words in boxes are a flow of cards. Keep what it says and does.", ""
}

var (
	scriptTag  = regexp.MustCompile(`(?is)<script\b([^>]*)>(.*?)</script\s*>`)
	scriptType = regexp.MustCompile(`(?i)\btype\s*=`)
	runnable   = regexp.MustCompile(`(?i)\btype\s*=\s*["']?[^"'\s>]*(?:javascript|module)`)
)

// scriptLine is one line of a widget's script, counted as the frame runs it (widgetframe/shell.js joins the scripts with a line that holds ";"); "" when
// there is no such line.
func scriptLine(code string, line int) string {
	var scripts []string
	for _, m := range scriptTag.FindAllStringSubmatch(code, -1) {
		if !scriptType.MatchString(m[1]) || runnable.MatchString(m[1]) {
			scripts = append(scripts, m[2])
		}
	}
	lines := strings.Split(strings.Join(scripts, "\n;\n"), "\n")
	if line < 1 || line > len(lines) {
		return ""
	}
	return strings.TrimSpace(lines[line-1])
}
