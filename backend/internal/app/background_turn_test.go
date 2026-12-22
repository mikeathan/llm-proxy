package app

import (
	"context"
	"errors"
	"testing"
	"time"

	"llm-proxy/internal/core/llm"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/testing/mocks"
	"llm-proxy/models"
)

// turnRig is a background turn over a clock that moves only when the turn sleeps.
type turnRig struct {
	now   time.Time
	slept time.Duration
	busy  func(now time.Time) bool
	other func(now time.Time) time.Time
	turn  *backgroundTurn
}

func newTurnRig() *turnRig {
	r := &turnRig{now: time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)}
	r.busy = func(time.Time) bool { return false }
	r.other = func(time.Time) time.Time { return time.Time{} }
	r.turn = &backgroundTurn{
		now:           func() time.Time { return r.now },
		busy:          func() bool { return r.busy(r.now) },
		otherLastUsed: func() time.Time { return r.other(r.now) },
		sleep: func(ctx context.Context, d time.Duration) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			r.now, r.slept = r.now.Add(d), r.slept+d
			return nil
		},
	}
	return r
}

func TestBackgroundTurn_AFreeComputerIsUsedAtOnce(t *testing.T) {
	r := newTurnRig()
	if err := r.turn.wait(context.Background(), false); err != nil || r.slept != 0 {
		t.Fatalf("waited %v, err %v; want no wait", r.slept, err)
	}
}

// Two requests at once share one context window on a local server, so a background call does not join a chat or a build that is running.
func TestBackgroundTurn_WaitsWhileARunHoldsTheLocalLane(t *testing.T) {
	for _, ownerWaits := range []bool{false, true} {
		r := newTurnRig()
		until := r.now.Add(40 * time.Second)
		r.busy = func(now time.Time) bool { return now.Before(until) }
		if err := r.turn.wait(context.Background(), ownerWaits); err != nil {
			t.Fatal(err)
		}
		if r.slept < 40*time.Second || r.slept > 40*time.Second+backgroundPoll {
			t.Errorf("owner waits %v: slept %v, want about 40s", ownerWaits, r.slept)
		}
	}
}

// Between two messages of a chat its model stays loaded: a background call that needs another one waits until the chat has been quiet for a while.
func TestBackgroundTurn_LeavesAModelTheOwnerJustUsedLoaded(t *testing.T) {
	r := newTurnRig()
	used := r.now.Add(-time.Minute)
	r.other = func(time.Time) time.Time { return used }
	if err := r.turn.wait(context.Background(), false); err != nil {
		t.Fatal(err)
	}
	if want := backgroundQuiet - time.Minute; r.slept < want || r.slept > want+backgroundPoll {
		t.Errorf("slept %v, want about %v", r.slept, want)
	}
}

// Someone who pressed "check now" is looking at the screen: the call does not wait for a quiet model, only for a run that is really going.
func TestBackgroundTurn_AnOwnerWhoIsWaitingIsNotHeldForAQuietModel(t *testing.T) {
	r := newTurnRig()
	r.other = func(now time.Time) time.Time { return now }
	if err := r.turn.wait(context.Background(), true); err != nil || r.slept != 0 {
		t.Fatalf("waited %v, err %v; want no wait", r.slept, err)
	}
}

// A day of chatting must not starve the Newsroom, and an edition of many calls is held once, not once for each call.
func TestBackgroundTurn_GivesUpWaitingOnceForABurstOfCalls(t *testing.T) {
	r := newTurnRig()
	r.other = func(now time.Time) time.Time { return now }
	for range 5 {
		if err := r.turn.wait(context.Background(), false); err != nil {
			t.Fatal(err)
		}
	}
	if r.slept < backgroundPatience || r.slept > backgroundPatience+backgroundPoll {
		t.Errorf("five calls slept %v in all, want one wait of about %v", r.slept, backgroundPatience)
	}
	r.now = r.now.Add(backgroundPatience + time.Second)
	before := r.slept
	if err := r.turn.wait(context.Background(), false); err != nil || r.slept == before {
		t.Errorf("a later call did not wait again (err %v)", err)
	}
}

func TestBackgroundTurn_EndsWithTheCaller(t *testing.T) {
	r := newTurnRig()
	r.busy = func(time.Time) bool { return true }
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := r.turn.wait(ctx, false); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want the caller's own end", err)
	}
}

// The loaded model is in the way only when it is another local one than the call would ask.
func TestOtherLocalModelLastUsed(t *testing.T) {
	used := time.Date(2026, 12, 22, 9, 0, 0, 0, time.UTC)
	local := func(name string) models.ModelConfig {
		return models.ModelConfig{Name: name, WorkloadClass: models.WorkloadLocal}
	}
	catalogue := []models.ModelConfig{local("chat"), local("news"), {Name: "cloud", WorkloadClass: models.WorkloadCloud}}
	for name, c := range map[string]struct {
		active *llm.ActiveModelInfo
		want   time.Time
	}{
		"nothing loaded":            {nil, time.Time{}},
		"another local model":       {&llm.ActiveModelInfo{Name: "chat", LastUsed: used}, used},
		"another one, just loading": {&llm.ActiveModelInfo{Name: "chat", Started: used}, used},
		"the model it would ask":    {&llm.ActiveModelInfo{Name: "news", LastUsed: used}, time.Time{}},
		"a cloud model":             {&llm.ActiveModelInfo{Name: "cloud", LastUsed: used}, time.Time{}},
	} {
		s := AppServices{Runtime: &mocks.MockManager{
			ListModelsFunc: func() []models.ModelConfig { return catalogue },
			ActiveInfoFunc: func() *llm.ActiveModelInfo { return c.active },
		}}
		if got := s.otherLocalModelLastUsed("news"); !got.Equal(c.want) {
			t.Errorf("%s: last used = %v, want %v", name, got, c.want)
		}
	}
}

func TestLocalModelsBusy_FollowsTheLocalLane(t *testing.T) {
	lane := buildTestLane(t, true)
	s := AppServices{runLane: lane}
	if s.localModelsBusy() {
		t.Fatal("busy with nothing running")
	}
	_, release, err := lane.ClaimInteractive(context.Background(), runlane.LaneLocal, "ws", "m")
	if err != nil {
		t.Fatal(err)
	}
	if !s.localModelsBusy() {
		t.Error("not busy while a chat holds the lane")
	}
	release()
}
