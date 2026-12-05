package reminders

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"
)

// fakeFollowUp records the ids the stack fired and answers each with err (nil when unset).
type fakeFollowUp struct {
	mu    sync.Mutex
	fired []string
	err   error
}

func (f *fakeFollowUp) Fire(_ context.Context, ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.fired = append(f.fired, ref)
	return f.err
}

func (f *fakeFollowUp) all() []string {
	f.mu.Lock()
	defer f.mu.Unlock()
	return append([]string(nil), f.fired...)
}

func (f *fakeFollowUp) setErr(err error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.err = err
}

func timerRig(t *testing.T) (*rig, *fakeFollowUp) {
	t.Helper()
	r := newRig(t)
	fu := &fakeFollowUp{}
	r.svc.cfg.FollowUp = fu
	return r, fu
}

func TestTimerFiresOnceByIDAtItsTime(t *testing.T) {
	r, fu := timerRig(t)
	r.start(t)
	if err := r.svc.SetTimer(context.Background(), "f-1", r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "timer armed", r.clock.armed)
	r.clock.Advance(time.Hour)
	eventually(t, "timer fired", func() bool { return len(fu.all()) == 1 })
	if got := fu.all(); got[0] != "f-1" {
		t.Fatalf("fired %v, want [f-1]", got)
	}
	r.clock.Advance(time.Hour)
	time.Sleep(20 * time.Millisecond)
	if n := len(fu.all()); n != 1 {
		t.Fatalf("a settled timer fired again: %d fires", n)
	}
	if due, _ := r.store.DueTimers(context.Background(), r.clock.Now().Add(24*time.Hour)); len(due) != 0 {
		t.Fatalf("timer row kept after it settled: %v", due)
	}
}

func TestCancelledTimerNeverFires(t *testing.T) {
	r, fu := timerRig(t)
	r.start(t)
	ctx := context.Background()
	if err := r.svc.SetTimer(ctx, "f-2", r.clock.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.CancelTimer(ctx, "f-2"); err != nil {
		t.Fatal(err)
	}
	r.clock.Advance(2 * time.Hour)
	time.Sleep(20 * time.Millisecond)
	if got := fu.all(); len(got) != 0 {
		t.Fatalf("cancelled timer fired: %v", got)
	}
}

func TestTimerAskedAgainAfterTheCoreCouldNotTakeIt(t *testing.T) {
	r, fu := timerRig(t)
	fu.setErr(stacksdk.Errorf(stacksdk.CodeUnavailable, "busy"))
	r.start(t)
	ctx := context.Background()
	if err := r.svc.SetTimer(ctx, "f-3", r.clock.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "timer armed", r.clock.armed)
	r.clock.Advance(time.Minute)
	eventually(t, "first try", func() bool { return len(fu.all()) == 1 })
	fu.setErr(nil)
	eventually(t, "re-armed", r.clock.armed)
	r.clock.Advance(timerRetryDelay)
	eventually(t, "second try", func() bool { return len(fu.all()) == 2 })
}

func TestTimerDroppedWhenTheCoreHasNoSuchFollowUp(t *testing.T) {
	r, fu := timerRig(t)
	fu.setErr(stacksdk.Errorf(stacksdk.CodeNotFound, "no such follow-up"))
	r.start(t)
	if err := r.svc.SetTimer(context.Background(), "f-4", r.clock.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	eventually(t, "timer armed", r.clock.armed)
	r.clock.Advance(time.Minute)
	eventually(t, "fired", func() bool { return len(fu.all()) == 1 })
	r.clock.Advance(timerRetryDelay * 2)
	time.Sleep(20 * time.Millisecond)
	if n := len(fu.all()); n != 1 {
		t.Fatalf("a timer the core does not know was tried again: %d", n)
	}
}

func TestTimerRefIsAShortToken(t *testing.T) {
	r, _ := timerRig(t)
	for _, bad := range []string{"", "has space", "a/b", string(make([]byte, 41))} {
		if err := r.svc.SetTimer(context.Background(), bad, r.clock.Now().Add(time.Hour)); !errors.Is(err, ErrInvalid) {
			t.Errorf("SetTimer(%q) = %v, want ErrInvalid", bad, err)
		}
	}
}

func TestTimersWaitWhileTheModuleIsOff(t *testing.T) {
	r, fu := timerRig(t)
	on := false
	r.svc.cfg.Enabled = func() bool { return on }
	if err := r.svc.SetTimer(context.Background(), "f-5", r.clock.Now().Add(time.Minute)); !errors.Is(err, ErrOff) {
		t.Fatalf("SetTimer while off = %v, want ErrOff", err)
	}
	on = true
	if err := r.svc.SetTimer(context.Background(), "f-5", r.clock.Now().Add(time.Minute)); err != nil {
		t.Fatal(err)
	}
	on = false
	r.svc.processDue(context.Background())
	r.clock.Advance(time.Hour)
	r.svc.processDue(context.Background())
	if got := fu.all(); len(got) != 0 {
		t.Fatalf("fired while off: %v", got)
	}
}

func TestTimerToolsHoldAndDropATimerAndAskNoText(t *testing.T) {
	e := newEnv(t, "")
	at := e.clock.Now().Add(time.Hour).Format(time.RFC3339)
	if _, err := e.tool(ToolTimerSet, TimerArgs{Ref: "f-9", At: at}); err != nil {
		t.Fatalf("timer set: %v", err)
	}
	if _, err := e.tool(ToolTimerSet, TimerArgs{Ref: "f-9", At: "tomorrow"}); err == nil {
		t.Fatal("a time that is not RFC 3339 was accepted")
	}
	if _, err := e.tool(ToolTimerCancel, TimerArgs{Ref: "f-9"}); err != nil {
		t.Fatalf("timer cancel: %v", err)
	}
	e.clock.Advance(2 * time.Hour)
	time.Sleep(20 * time.Millisecond)
	if got := e.follow.all(); len(got) != 0 {
		t.Fatalf("a cancelled timer fired: %v", got)
	}
	if status, body := e.do("GET", RouteList, "", nil); status != 200 || len(body) == 0 {
		t.Fatalf("list: %d %v", status, body)
	}
}
