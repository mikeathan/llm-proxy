package scriptbuild

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"llm-proxy/internal/platform/scriptrun"
)

// The reply is read in pieces while it grows, a reader that left goes on where it was, and another reply starts afresh once it has some text.
func TestWritten_GoesOnFromWhereTheReaderWas(t *testing.T) {
	step, seen := make(chan string), make(chan struct{})
	n := 0
	s, id := startExperiment(t, func(ctx context.Context, _, _ string) (string, error) {
		n++
		if n == 2 {
			seen <- struct{}{}
		}
		for text := range step {
			if text == "" {
				break
			}
			_ = CallFrom(ctx).Watch(text)
			seen <- struct{}{}
		}
		if n == 1 {
			return "", &Unfinished{Why: ErrCutOff, Answer: "<p>é, cut"}
		}
		return fenced(goodWidget), nil
	}, Request{Text: "a globe"})
	write := func(text string) { step <- text; <-seen }

	if w := s.Written(id, 0, 0); w != (Written{}) {
		t.Errorf("before a word: %+v", w)
	}
	write("<p>")
	if w := s.Written(id, 0, 0); w != (Written{Reply: 1, Next: 3, Text: "<p>"}) {
		t.Errorf("the first piece: %+v", w)
	}
	write("<p>é")
	if w := s.Written(id, 1, 3); w != (Written{Reply: 1, From: 3, Next: 5, Text: "é"}) {
		t.Errorf("the next piece: %+v", w)
	}
	for name, from := range map[string]int{"inside a letter": 4, "past the end": 99, "before the start": -1} {
		if w := s.Written(id, 1, from); w.From != 0 || w.Text != "<p>é" {
			t.Errorf("%s: %+v", name, w)
		}
	}
	step <- ""
	<-seen // the second question is put; the first reply stays, whole, until there is another
	if w := s.Written(id, 1, 5); w.Reply != 1 || w.Text != ", cut" {
		t.Errorf("between two replies: %+v", w)
	}
	write("<b>")
	if w := s.Written(id, 1, 5); w != (Written{Reply: 2, Next: 3, Text: "<b>"}) {
		t.Errorf("another reply: %+v", w)
	}
	step <- ""
	if v, _ := s.Wait(context.Background(), id); v.State != StateReady {
		t.Fatalf("view = %+v", v)
	}
	if w := s.Written(id, 0, 0); w.Text != "" {
		t.Errorf("kept after the build: %+v", w)
	}
}

// A script's model has seen the shape of the owner's data, and a widget's the names of its readings: of those only counts are told.
func TestWritten_IsForAnExperimentOnly(t *testing.T) {
	for _, r := range []Request{{Kind: KindWidget, Text: "a clock"}, {Text: "a sum", Input: json.RawMessage(`{"a":1}`)}} {
		watched, done := make(chan struct{}), make(chan struct{})
		s := newService(func(ctx context.Context, _, _ string) (string, error) {
			_ = CallFrom(ctx).Watch("secret")
			close(watched)
			<-done
			return "", errors.New("over")
		}, scriptrun.Result{}, &clock{t: time.Unix(0, 0)})
		id, err := s.StartWith(r)
		if err != nil {
			t.Fatal(err)
		}
		<-watched
		if w := s.Written(id, 0, 0); w != (Written{}) {
			t.Errorf("kind %q: %+v", r.Kind, w)
		}
		s.Cancel(id)
		close(done)
		s.Close()
	}
}
