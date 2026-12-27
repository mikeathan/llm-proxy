package scriptbuild

import (
	"context"
	"strings"
	"testing"

	"llm-proxy/models"
)

// Every question a build puts to the model counts, also one whose reply was of no use, by the provider's own count.
func TestUse_IsTheSumOfEveryQuestion(t *testing.T) {
	asked := 0
	s, id := startExperiment(t, func(ctx context.Context, _, _ string) (string, error) {
		asked++
		tell := ProgressFrom(ctx)
		tell(Update{Model: "real-model"})
		tell(Update{Used: &models.TokenUsage{PromptTokens: 1000, CompletionTokens: 50}})
		if asked == 1 {
			return "Gladly!", nil
		}
		return fenced(goodWidget), nil
	}, Request{Text: "a globe", Model: "asked-for"})
	v, _ := s.Wait(context.Background(), id)
	want := models.BuildUse{Model: "real-model", PromptTokens: 2000, CompletionTokens: 100}
	if v.State != StateReady || v.Use == nil || *v.Use != want {
		t.Errorf("use = %+v, want %+v (%s)", v.Use, want, v.State)
	}
}

// A call that is stopped brings no count, and its tokens were spent all the same: they are worked out from what was written, and said to be.
func TestUse_IsWorkedOutForACallThatWasStopped(t *testing.T) {
	thinking := make(chan struct{})
	s, id := startExperiment(t, func(ctx context.Context, _, _ string) (string, error) {
		tell := ProgressFrom(ctx)
		tell(Update{Model: "m"})
		tell(Update{Reasoning: 4000})
		close(thinking)
		<-ctx.Done()
		return "", ctx.Err()
	}, Request{Text: "a fractal", Purpose: models.LabCode})
	<-thinking
	if v, _ := s.Get(id); v.Stage != StageThinking || v.Tokens != 1000 {
		t.Errorf("while it thinks: %s, %d tokens", v.Stage, v.Tokens)
	}
	s.Cancel(id)
	v, _ := s.Wait(context.Background(), id)
	if v.Failure != FailureCancelled || v.Use == nil || !v.Use.Estimated || v.Use.Model != "m" || v.Use.CompletionTokens != 1000 || v.Use.PromptTokens < 1000 {
		t.Errorf("use = %+v (%s)", v.Use, v.Failure)
	}
}

// Nothing was spent on a question that no model has read.
func TestUse_IsNoneWhenNoModelAnswered(t *testing.T) {
	for _, why := range []error{ErrNoModel, ErrTooLong, ErrRefused} {
		s, id := startExperiment(t, func(ctx context.Context, _, _ string) (string, error) {
			ProgressFrom(ctx)(Update{Model: "m"})
			return "", why
		}, Request{Text: "a globe"})
		if v, _ := s.Wait(context.Background(), id); v.Use != nil {
			t.Errorf("%v: use = %+v", why, v.Use)
		}
	}
}

// Code to read and run needs little thought: a fractal was thought about for 116,000 characters and never written (2026-12-27).
func TestExperiment_CodeIsNotThoughtAboutForEver(t *testing.T) {
	for purpose, limited := range map[models.LabPurpose]bool{models.LabCode: true, models.LabScene: false, models.LabExplain: false, models.LabAuto: false} {
		var limits []int
		var told string
		s, id := startExperiment(t, func(ctx context.Context, _, user string) (string, error) {
			limits = append(limits, CallFrom(ctx).Thinking)
			if len(limits) == 1 {
				return "", &Unfinished{Why: ErrThought, Thinking: 70000}
			}
			told = user
			return fenced(goodWidget), nil
		}, Request{Text: "a fractal", Purpose: purpose})
		if v, _ := s.Wait(context.Background(), id); v.State != StateReady {
			t.Fatalf("%q: %+v", purpose, v)
		}
		if len(limits) != 2 || (limits[0] > 0) != limited || limits[1] != 0 || !strings.Contains(told, "Think only briefly") {
			t.Errorf("%q: limits %v, told %q", purpose, limits, told)
		}
	}
}

// The model that answers is on the running build's view, and stays between two questions.
func TestARunningBuildSaysWhichModelWritesIt(t *testing.T) {
	s := New(Config{Ask: func(context.Context, string, string) (string, error) { return "", nil }, Runner: runnerFake{}})
	b := &build{view: View{ID: "b", State: StateBuilding}}
	s.builds["b"] = b
	s.progress(b, Update{Model: "glm"})
	s.addUse(b, 0, "", nil)
	if v, _ := s.Get("b"); v.Model != "glm" {
		t.Fatalf("model = %q", v.Model)
	}
}
