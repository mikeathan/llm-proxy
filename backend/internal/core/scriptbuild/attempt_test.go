package scriptbuild

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/platform/scriptrun"
)

// told is one ask as the model call saw it.
type told struct {
	user string
	call Call
}

// outcomes answers each ask with the next result and records what it was asked.
func outcomes(sent *[]told, results ...any) Ask {
	return func(ctx context.Context, _, user string) (string, error) {
		*sent = append(*sent, told{user, CallFrom(ctx)})
		switch r := results[len(*sent)-1].(type) {
		case error:
			return "", r
		case string:
			return r, nil
		}
		panic("a result is a reply or an error")
	}
}

func unfinished(why error, answer string) error { return &Unfinished{Why: why, Answer: answer} }

// Build of conv_20261223075237: 25,202 characters with no end lost the whole widget and was reported as a model that could not answer.
func TestAsk_AReplyThatNeverEndsIsAskedForAgainInOtherWords(t *testing.T) {
	half := "```html\n<p>half"
	for name, tc := range map[string]struct {
		why  error
		says string
	}{
		"out of time":   {ErrSlow, "took too long"},
		"token limit":   {ErrCutOff, "far too long"},
		"a loop":        {errRepeats, "same text over and over"},
		"over the size": {errOversize, "far too long"},
		"only thinking": {ErrThought, "all thinking"},
	} {
		t.Run(name, func(t *testing.T) {
			var sent []told
			s, id := startWidget(t, outcomes(&sent, unfinished(tc.why, half), fenced(goodWidget)), Request{Text: "a globe"})
			if v := waitFor(t, s, id, StateReady); v.Code != goodWidget+"\n" {
				t.Fatalf("view = %+v", v)
			}
			again := sent[1]
			if !strings.Contains(again.user, tc.says) || !strings.Contains(again.user, widgetSmaller) || !strings.Contains(again.user, "a globe") {
				t.Errorf("the second ask = %q", again.user)
			}
			if again.call.Temperature <= sent[0].call.Temperature || sent[0].call.Watch == nil || again.call.Watch == nil {
				t.Errorf("calls = %+v then %+v", sent[0].call, again.call)
			}
		})
	}
}

// A change is answered with the whole widget again, so it cannot be asked to be small.
func TestAsk_AChangeIsNotAskedToBeSmall(t *testing.T) {
	var sent []told
	s, id := startWidget(t, outcomes(&sent, unfinished(ErrCutOff, ""), fenced(goodWidget)), Request{Text: "red", Previous: "<b>x</b>"})
	waitFor(t, s, id, StateReady)
	if strings.Contains(sent[1].user, widgetSmaller) || !strings.Contains(sent[1].user, changeSmaller) {
		t.Errorf("the second ask = %q", sent[1].user)
	}
}

// Code that is whole is used however the reply ended.
func TestAsk_WholeCodeInAnUnfinishedReplyIsUsed(t *testing.T) {
	for _, why := range []error{ErrSlow, ErrCutOff, ErrBroken, errSettled, errRepeats} {
		var sent []told
		s, id := startWidget(t, outcomes(&sent, unfinished(why, fenced(goodWidget)+"\nNow let me explain")), Request{Text: "a globe"})
		if v := waitFor(t, s, id, StateReady); v.Code != goodWidget+"\n" || len(sent) != 1 {
			t.Errorf("%v: view = %+v after %d asks", why, v, len(sent))
		}
	}
}

// A model that said it was done wrote all of its code, whether or not it closed the block; one that was cut off did not.
func TestAsk_AForgottenLastFenceIsForgivenOnlyWhenTheModelWasDone(t *testing.T) {
	open := "```html\n" + goodWidget
	var sent []told
	s, id := startWidget(t, outcomes(&sent, open), Request{Text: "a button"})
	if v := waitFor(t, s, id, StateReady); v.Code != goodWidget+"\n" {
		t.Errorf("view = %+v", v)
	}
	sent = nil
	s, id = startWidget(t, outcomes(&sent, unfinished(ErrCutOff, open), unfinished(ErrCutOff, open)), Request{Text: "a button"})
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureUnfinished {
		t.Errorf("view = %+v", v)
	}
}

// Each cause has its own reason and sentence; the ones asking again cannot help are asked once.
func TestAsk_EachCauseHasItsOwnReason(t *testing.T) {
	down := errors.New("secret provider words")
	for name, tc := range map[string]struct {
		err  error
		want Failure
		asks int
	}{
		"slow":         {ErrSlow, FailureTimeout, 2},
		"cut off":      {ErrCutOff, FailureUnfinished, 2},
		"broken":       {ErrBroken, FailureBroken, 2},
		"down":         {down, FailureModel, 2},
		"refused":      {ErrRefused, FailureRefused, 1},
		"rate limited": {ErrRateLimited, FailureRateLimited, 1},
		"no room":      {ErrTooLong, FailureTooLong, 1},
		"no model":     {ErrNoModel, FailureNoModel, 1},
	} {
		for _, kind := range []Kind{KindWidget, KindScript} {
			var sent []told
			r := Request{Kind: kind, Text: "x"}
			if kind == KindScript {
				r.Input = []byte(goodInput)
			}
			s := New(Config{Ask: outcomes(&sent, tc.err, tc.err), Runner: runnerFake{}})
			id, err := s.StartWith(r)
			if err != nil {
				t.Fatal(err)
			}
			v := waitFor(t, s, id, StateFailed)
			s.Close()
			if v.Failure != tc.want || v.Sentence == "" || strings.Contains(v.Sentence+v.Detail, "secret") || len(sent) != tc.asks {
				t.Errorf("%s, kind %q: %q (%s) after %d asks, want %q after %d", name, kind, v.Failure, v.Sentence, len(sent), tc.want, tc.asks)
			}
			if tc.want == FailureBroken && strings.Contains(sent[1].user, "last reply") {
				t.Errorf("a broken connection is not the model's to put right: %q", sent[1].user)
			}
		}
	}
}

func TestAsk_AnUnfinishedReplySaysHowFarItGotAndIsTraced(t *testing.T) {
	loop := "```html\n" + strings.Repeat("<br>\n", 1000)
	var sent []told
	var lines []string
	s := New(Config{Ask: outcomes(&sent, unfinished(ErrSlow, loop), unfinished(errRepeats, loop)), Runner: runnerFake{},
		Trace: func(msg string, f ...string) { lines = append(lines, msg+" "+strings.Join(f, " ")) }})
	defer s.Close()
	id, _ := s.StartWith(Request{Kind: KindWidget, Text: "a globe"})
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureUnfinished || !strings.Contains(v.Detail, "5008 characters") || !strings.Contains(v.Detail, "repeating itself") {
		t.Errorf("view = %+v", v)
	}
	if len(lines) != 2 || !strings.Contains(lines[0], ErrSlow.Error()) || !strings.Contains(lines[1], errRepeats.Error()) || !strings.Contains(lines[1], "tail <br>") {
		t.Errorf("trace = %q", lines)
	}
}

// What the owner cancels is gone, even when the reply already held a whole widget.
func TestAsk_ACancelledBuildKeepsNothing(t *testing.T) {
	asked := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) {
		close(asked)
		<-ctx.Done()
		return "", unfinished(ctx.Err(), fenced(goodWidget))
	}
	s, id := startWidget(t, ask, Request{Text: "x"})
	<-asked
	s.Cancel(id)
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureCancelled || v.Code != "" {
		t.Errorf("view = %+v", v)
	}
}

// A script that ends in a runaway is asked for again too: both kinds share one policy.
func TestAsk_AScriptIsHeldToTheSamePolicy(t *testing.T) {
	var sent []told
	s := newService(outcomes(&sent, unfinished(errRepeats, "```python\nx"), "```python\nprint(1)\n```"), scriptrun.Result{Stdout: []byte(`{"n":1}`)}, &clock{})
	defer s.Close()
	id, _ := s.Start("total", []byte(goodInput))
	if waitFor(t, s, id, StateReady); !strings.Contains(sent[1].user, scriptFormat.smaller) {
		t.Errorf("the second ask = %q", sent[1].user)
	}
}
