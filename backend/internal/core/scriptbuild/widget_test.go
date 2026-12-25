package scriptbuild

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/internal/platform/scriptrun"
	"llm-proxy/models"
)

const goodWidget = "<button id=\"go\">Go</button><script>document.getElementById('go').addEventListener('click',()=>{})</script>"

func fenced(code string) string { return "Here it is.\n```html\n" + code + "\n```\n" }

// replies answers each ask with the next text and records the user texts it was sent.
func replies(sent *[]string, texts ...string) Ask {
	return func(_ context.Context, _, user string) (string, error) {
		*sent = append(*sent, user)
		return texts[len(*sent)-1], nil
	}
}

func startWidget(t *testing.T, ask Ask, r Request) (*Service, string) {
	t.Helper()
	s := newService(ask, scriptrun.Result{}, &clock{t: time.Unix(0, 0)})
	t.Cleanup(s.Close)
	r.Kind = KindWidget
	id, err := s.StartWith(r)
	if err != nil {
		t.Fatal(err)
	}
	return s, id
}

func TestWidget_IsWrittenAndTakenAsAWidget(t *testing.T) {
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(goodWidget)), Request{Text: "a button"})
	v := waitFor(t, s, id, StateReady)
	if v.Kind != KindWidget || v.Code != goodWidget+"\n" || v.Detail != "" {
		t.Errorf("view = %+v", v)
	}
	if taken, ok := s.Take(id); !ok || taken.Kind != KindWidget || taken.Code != v.Code {
		t.Errorf("taken = %+v, %v", taken, ok)
	}
}

func TestWidget_AReplyThatWouldNotWorkIsAskedAgainOnce(t *testing.T) {
	bad := `<button onclick="go()">Go</button>`
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(bad), fenced(goodWidget)), Request{Text: "a button"})
	if v := waitFor(t, s, id, StateReady); v.Code != goodWidget+"\n" || v.Try != 2 {
		t.Errorf("view = %+v", v)
	}
	if len(sent) != 2 || !strings.Contains(sent[1], "addEventListener") || !strings.Contains(sent[1], bad) {
		t.Errorf("the second ask names the problem and the code: %q", sent)
	}

	sent = nil
	s, id = startWidget(t, replies(&sent, fenced(bad), fenced(bad)), Request{Text: "a button"})
	if v := waitFor(t, s, id, StateReady); !strings.HasPrefix(v.Detail, widgetMayFail) {
		t.Errorf("a widget still doubted is shown with what may not work: %+v", v)
	}
}

// Build d2778ecf94c113a492f49b67 lost 90 seconds and carried a warning over a comment.
func TestWidget_ACommentCostsNoSecondTry(t *testing.T) {
	code := "<script>\n// Since we can't use localStorage, we just update the internal state\nlet a = 1\n</script>"
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(code)), Request{Text: "a globe"})
	if v := waitFor(t, s, id, StateReady); v.Detail != "" || len(sent) != 1 {
		t.Errorf("view = %+v after %d asks", v, len(sent))
	}
}

func TestWidget_TheSecondTryIsShownTheLine(t *testing.T) {
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced("<script>\nlocalStorage.a = 1\n</script>"), fenced(goodWidget)), Request{Text: "a list"})
	waitFor(t, s, id, StateReady)
	if len(sent) != 2 || !strings.Contains(sent[1], "line 2: localStorage.a = 1") {
		t.Errorf("asks = %q", sent)
	}
}

// conv_20261225073336: a script no browser can parse was "ready", so the owner was the first to see that nothing of it ran.
func TestWidget_AScriptThatCannotBeParsedIsAskedAgain(t *testing.T) {
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced("<script>\nlet state = { yaw: 0, dragRx = 0 }\n</script>"), fenced(goodWidget)), Request{Text: "a globe"})
	if v := waitFor(t, s, id, StateReady); v.Try != 2 || v.Detail != "" || v.Code != goodWidget+"\n" {
		t.Errorf("view = %+v", v)
	}
	if len(sent) != 2 || !strings.Contains(sent[1], "line 2: let state = { yaw: 0, dragRx = 0 }") {
		t.Errorf("asks = %q", sent)
	}
}

// conv_20261225100325: Pause set a const, Fix it was pressed, and the "fixed" widget was ready with the same fault.
func TestWidget_AFixThatKeepsTheFaultIsAskedAgain(t *testing.T) {
	const faulty = "<script>\nconst paused = false\nfunction go() { paused = !paused }\n</script>"
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(faulty), fenced(goodWidget)), Request{Text: "find and fix what stops it", Previous: faulty})
	if v := waitFor(t, s, id, StateReady); v.Try != 2 || v.Detail != "" || v.Code != goodWidget+"\n" {
		t.Errorf("view = %+v", v)
	}
	for i, user := range sent {
		if !strings.Contains(user, `"paused" is a constant`) {
			t.Errorf("ask %d does not give the reason: %q", i+1, user)
		}
	}
}

func TestWidget_Failures(t *testing.T) {
	cases := map[string]struct {
		replies []string
		want    Failure
	}{
		"no widget twice":  {[]string{"I would love to.", "Sure."}, FailureNoScript},
		"cannot":           {[]string{"CANNOT: it needs live prices"}, FailureCannot},
		"too long twice":   {[]string{fenced("<p>" + strings.Repeat("a", widgetsource.MaxCodeBytes)), fenced("<p>" + strings.Repeat("a", widgetsource.MaxCodeBytes))}, FailureNoScript},
		"a script instead": {[]string{"```python\nprint(1)\n```", "```python\nprint(1)\n```"}, FailureNoScript},
	}
	for name, c := range cases {
		t.Run(name, func(t *testing.T) {
			var sent []string
			s, id := startWidget(t, replies(&sent, c.replies...), Request{Text: "a widget"})
			v := waitFor(t, s, id, StateFailed)
			if v.Failure != c.want || strings.Contains(v.Sentence, "script") || v.Sentence == "" {
				t.Errorf("failure %q, sentence %q", v.Failure, v.Sentence)
			}
		})
	}
	s, id := startWidget(t, func(context.Context, string, string) (string, error) { return "", errors.New("down") }, Request{Text: "x"})
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureModel {
		t.Errorf("failure = %q", v.Failure)
	}
}

func TestWidget_AChangeIsToldTheOlderCode(t *testing.T) {
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(goodWidget)), Request{Text: "larger", Previous: "<b>older</b>"})
	waitFor(t, s, id, StateReady)
	if !strings.Contains(sent[0], "<b>older</b>") {
		t.Errorf("the builder was not told the widget it changes: %q", sent[0])
	}
}

func TestStartWith_HoldsEachKindToItsOwnInputs(t *testing.T) {
	s := newService(answer("x"), scriptrun.Result{}, &clock{t: time.Unix(0, 0)})
	defer s.Close()
	for name, r := range map[string]Request{
		"a widget over data":      {Kind: KindWidget, Text: "x", Input: json.RawMessage(`{}`)},
		"a widget, too much code": {Kind: KindWidget, Text: "x", Previous: strings.Repeat("a", widgetsource.MaxCodeBytes+1)},
		"a widget, no request":    {Kind: KindWidget},
		"a widget, 9 readings":    {Kind: KindWidget, Text: "x", Readings: make([]widgetsource.Reading, widgetsource.MaxReadings+1)},
		"a script with readings":  {Text: "x", Input: json.RawMessage(`{}`), Readings: make([]widgetsource.Reading, 1)},
		"a script, too much code": {Text: "x", Input: json.RawMessage(`{}`), Previous: strings.Repeat("a", scriptsource.MaxCodeBytes+1)},
		"an unknown kind":         {Kind: "page", Text: "x"},
	} {
		if _, err := s.StartWith(r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v", name, err)
		}
	}
}

func TestWidget_OneThatIgnoresItsReadingsIsAskedAgain(t *testing.T) {
	var sent []string
	reads := "<script>addEventListener('readings',(e)=>{})</script>"
	s, id := startWidget(t, replies(&sent, fenced(goodWidget), fenced(reads)), Request{Text: "a gauge", Readings: []widgetsource.Reading{{Name: "CPU", Kind: "number"}}})
	if v := waitFor(t, s, id, StateReady); v.Code != reads+"\n" || v.Try != 2 {
		t.Fatalf("view = %+v", v)
	}
	if !strings.Contains(sent[0], `"CPU": number`) || !strings.Contains(sent[1], "never uses its readings") {
		t.Errorf("asks = %q", sent)
	}
}

// A widget too large to be written again in the model's window is not "try again in a moment": the build says what the matter is, and the call is told how
// long the answer will be, so that it can refuse at once.
func TestWidget_AChangeThatDoesNotFitTheWindowSaysSo(t *testing.T) {
	var needs int
	ask := func(ctx context.Context, _, _ string) (string, error) {
		needs = CallFrom(ctx).AnswerBytes
		return "", ErrTooLong
	}
	s, id := startWidget(t, ask, Request{Text: "make it red", Previous: goodWidget})
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureTooLong || !strings.Contains(v.Sentence, "widget") || !strings.Contains(v.Sentence, "larger window") {
		t.Errorf("view = %+v", v)
	}
	if needs != len(goodWidget) {
		t.Errorf("the call was told %d bytes, want %d", needs, len(goodWidget))
	}
}

// The second try of a change is sent the last reply, which holds the whole widget, and not the older code as well: a small window has no room for both.
func TestWidget_TheSecondTryOfAChangeLeavesTheOldCodeOut(t *testing.T) {
	const old = "<p>the older one</p>"
	bad := `<button onclick="go()">Go</button>`
	var sent []string
	s, id := startWidget(t, replies(&sent, fenced(bad), fenced(goodWidget)), Request{Text: "make it red", Previous: old})
	waitFor(t, s, id, StateReady)
	if len(sent) != 2 || !strings.Contains(sent[0], old) || strings.Contains(sent[1], old) || !strings.Contains(sent[1], bad) || !strings.Contains(sent[1], "make it red") {
		t.Errorf("asks = %q", sent)
	}
}

// A draft is changed from its card, with no chat to name a model: the one that wrote it writes the change too, so no other local model is loaded for it.
func TestWidget_AChangeOfADraftIsWrittenByTheModelThatWroteIt(t *testing.T) {
	var used []string
	ask := func(ctx context.Context, _, _ string) (string, error) {
		used = append(used, models.GetModelOverride(ctx))
		return fenced(goodWidget), nil
	}
	s, id := startWidget(t, ask, Request{Text: "a button", Model: "chat-model"})
	first := waitFor(t, s, id, StateReady)
	second, err := s.StartWith(Request{Kind: KindWidget, Text: "make it red", Previous: first.Code})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, s, second, StateReady)
	if len(used) != 2 || used[1] != "chat-model" {
		t.Errorf("models = %q, want the same twice", used)
	}
}
