package app

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"llm-proxy/internal/core/chat"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/stackport"
	"llm-proxy/internal/platform/logging"
)

// A model that did not answer in time is told apart from one that failed: the owner needs to know whether to wait, shrink the batch or fix a key.
func TestStackModelCause_ATimeoutIsNamed(t *testing.T) {
	slowTransport := &proxy.TransportError{Class: "timeout", Err: errors.New("net/http: timeout awaiting response headers")}
	for name, in := range map[string]error{
		"gateway header timeout": slowTransport,
		"wrapped":                fmt.Errorf("chat: %w", slowTransport),
		"call deadline":          context.DeadlineExceeded,
	} {
		if got := stackModelCause("m", in); !errors.Is(got, stackport.ErrModelSlow) {
			t.Errorf("%s: cause = %v, want ErrModelSlow", name, got)
		}
	}
	reset := &proxy.TransportError{Class: "connection-reset", Err: errors.New("reset")}
	if got := stackModelCause("m", reset); !errors.Is(got, stackport.ErrModelFailed) {
		t.Errorf("a reset connection stays a plain failure, got %v", got)
	}
}

// warnCapture records the fields of every Warn, over the no-op logger.
type warnCapture struct {
	logging.Logger
	lines []string
}

func (w *warnCapture) Warn(msg string, args ...any) {
	w.lines = append(w.lines, fmt.Sprint(append([]any{msg}, args...)...))
}

// A call that timed out names how much it had written as answer and as thinking in the journal line the owner reads, so the next failure says
// whether the model was thinking or writing (the sentence the stack is told does not change).
func TestStackModelCause_ATimeoutLogsWhatTheModelWrote(t *testing.T) {
	w := &warnCapture{Logger: logging.NewNopLogger()}
	logging.SetGlobalLogger(w)
	t.Cleanup(func() { logging.SetGlobalLogger(logging.NewNopLogger()) })
	got := stackModelCause("m", &chat.UnfinishedError{Err: context.DeadlineExceeded, Answer: strings.Repeat("a", 4200), ReasoningChars: 90})
	if !errors.Is(got, stackport.ErrModelSlow) {
		t.Fatalf("cause = %v, want ErrModelSlow", got)
	}
	if len(w.lines) != 1 || !strings.Contains(w.lines[0], "content_chars4200") || !strings.Contains(w.lines[0], "reasoning_chars90") {
		t.Errorf("log = %v, want the character counts", w.lines)
	}
}

func TestRefusesPicture(t *testing.T) {
	for _, c := range []struct {
		err  error
		want bool
	}{
		{&proxy.LLMHTTPError{StatusCode: 400}, true},
		{modelCallFailed("m", &proxy.LLMHTTPError{StatusCode: 500}), true},
		{&proxy.LLMHTTPError{StatusCode: 401}, false},
		{&proxy.LLMHTTPError{StatusCode: 429}, false},
		{&proxy.LLMHTTPError{StatusCode: 503}, false},
		{context.DeadlineExceeded, false},
		{nil, false},
	} {
		if got := refusesPicture(c.err); got != c.want {
			t.Errorf("%v: %v, want %v", c.err, got, c.want)
		}
	}
	if pictureAddress(nil) != "" || pictureAddress([]byte{0}) != "data:image/jpeg;base64,AA==" {
		t.Error("a picture's address")
	}
}
