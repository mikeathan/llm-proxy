package scriptbuild

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"llm-proxy/internal/core/widgetsource"
	"llm-proxy/internal/platform/scriptrun"
	"llm-proxy/models"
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
	}, Request{Text: "a globe", Purpose: models.LabExplain})
	v, ok := s.Wait(context.Background(), id)
	if !ok || v.State != StateReady || v.Kind != KindExperiment || v.Code != goodWidget+"\n" {
		t.Fatalf("view = %+v, %v", v, ok)
	}
	if call.Limit() != experimentTimeout || (Call{}).Limit() != BuildTimeout {
		t.Errorf("time for a call = %v", call.Limit())
	}
	if system != widgetsource.ExperimentPrompt(models.LabExplain) || call.Output != experimentOutput {
		t.Errorf("output = %d, own prompt = %v", call.Output, system == widgetsource.ExperimentPrompt(models.LabExplain))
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
		"too much code": {Text: "x", Previous: strings.Repeat("a", widgetsource.MaxExperimentBytes+1)},
		"readings":      {Text: "x", Readings: make([]widgetsource.Reading, 1)},
		"no purpose":    {Text: "x", Purpose: "poem"},
	} {
		r.Kind = KindExperiment
		if _, err := s.StartWith(r); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	if _, err := s.StartWith(Request{Kind: KindWidget, Text: "x", Purpose: models.LabScene}); !errors.Is(err, ErrInvalid) {
		t.Errorf("a widget with a purpose: %v", err)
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

// A first reply that was all thinking is asked for again with the whole request: told to write a smaller one, a model dropped what the owner had asked for.
func TestExperiment_AskedAgainKeepsWhatWasAskedFor(t *testing.T) {
	var users []string
	s, id := startExperiment(t, func(_ context.Context, _, user string) (string, error) {
		users = append(users, user)
		if len(users) == 1 {
			return "", &Unfinished{Why: ErrThought, Thinking: 9}
		}
		return fenced(goodWidget), nil
	}, Request{Text: "a realistic volcano"})
	if v, _ := s.Wait(context.Background(), id); v.State != StateReady || len(users) != 2 {
		t.Fatalf("view = %+v after %d asks", v, len(users))
	}
	if again := users[1]; !strings.Contains(again, "a realistic volcano") || !strings.Contains(again, "Keep everything the request asks for") || strings.Contains(again, "smaller") || strings.Contains(again, "..") {
		t.Errorf("asked again with %q", again)
	}
}

func TestExperiment_MayBeLongerThanAWidget(t *testing.T) {
	page := "<p>" + strings.Repeat("a", widgetsource.MaxCodeBytes) + "</p>"
	s, id := startExperiment(t, func(context.Context, string, string) (string, error) { return fenced(page), nil }, Request{Text: "a city"})
	if v, _ := s.Wait(context.Background(), id); v.State != StateReady || len(v.Code) < len(page) {
		t.Errorf("state = %s, %d bytes", v.State, len(v.Code))
	}
}
