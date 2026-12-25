package scriptbuild

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/internal/platform/scriptrun"
)

func startExperiment(t *testing.T, ask Ask, r Request) (*Service, string) {
	t.Helper()
	s := newService(ask, scriptrun.Result{}, &clock{t: time.Unix(0, 0)})
	t.Cleanup(s.Close)
	r.Kind = KindExperiment
	id, err := s.StartWith(r)
	if err != nil {
		t.Fatal(err)
	}
	return s, id
}

// An experiment goes the widget's way through the service, with its own prompt, words and room to write; never the script's.
func TestExperiment_IsWrittenWithItsOwnPromptAndRoom(t *testing.T) {
	var call Call
	var system string
	s, id := startExperiment(t, func(ctx context.Context, sys, _ string) (string, error) {
		call, system = CallFrom(ctx), sys
		return fenced(goodWidget), nil
	}, Request{Text: "a globe"})
	v, ok := s.Wait(context.Background(), id)
	if !ok || v.State != StateReady || v.Kind != KindExperiment || v.Code != goodWidget+"\n" {
		t.Fatalf("view = %+v, %v", v, ok)
	}
	if call.Limit() != experimentTimeout || (Call{}).Limit() != BuildTimeout {
		t.Errorf("time for a call = %v", call.Limit())
	}
	if system != widgetsource.ExperimentPrompt || call.Output != experimentOutput {
		t.Errorf("output = %d, own prompt = %v", call.Output, system == widgetsource.ExperimentPrompt)
	}
}

func TestExperiment_FailsInItsOwnWords(t *testing.T) {
	s, id := startExperiment(t, func(context.Context, string, string) (string, error) { return "", ErrNoModel }, Request{Text: "a globe"})
	if v, _ := s.Wait(context.Background(), id); v.State != StateFailed || !strings.Contains(v.Sentence, "experiments") {
		t.Errorf("view = %+v", v)
	}
}

func TestExperiment_Bounds(t *testing.T) {
	s := newService(nil, scriptrun.Result{}, &clock{t: time.Unix(0, 0)})
	defer s.Close()
	for name, r := range map[string]Request{
		"no request":    {},
		"too long":      {Text: strings.Repeat("a", MaxExperimentRunes+1)},
		"too much code": {Text: "x", Previous: strings.Repeat("a", widgetsource.MaxCodeBytes+1)},
		"readings":      {Text: "x", Readings: make([]widgetsource.Reading, 1)},
	} {
		r.Kind = KindExperiment
		if _, err := s.StartWith(r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
}

func TestExperiment_ARequestMayBeLongerThanAWidgets(t *testing.T) {
	_, id := startExperiment(t, func(context.Context, string, string) (string, error) { return fenced(goodWidget), nil }, Request{Text: strings.Repeat("a", MaxExperimentRunes)})
	if id == "" {
		t.Error("no build")
	}
}

func TestWait_EndsWithItsContextAndKnowsNoOtherBuild(t *testing.T) {
	hold := make(chan struct{})
	defer close(hold)
	s, id := startExperiment(t, func(ctx context.Context, _, _ string) (string, error) {
		select {
		case <-hold:
		case <-ctx.Done():
		}
		return "", ctx.Err()
	}, Request{Text: "a globe"})
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, ok := s.Wait(ctx, id); ok {
		t.Error("a wait that was ended reports a view")
	}
	if _, ok := s.Wait(context.Background(), "none"); ok {
		t.Error("a build that is not there was found")
	}
}
