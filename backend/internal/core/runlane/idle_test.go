package runlane

import (
	"context"
	"testing"
	"time"
)

func ended(ctx context.Context) bool {
	select {
	case <-ctx.Done():
		return true
	case <-time.After(time.Second):
		return false
	}
}

// The idle hold is the lowest user of the local model: it is given only when nobody uses or waits for it, and it ends
// as soon as anybody asks, whatever the preemption setting says.
func TestClaimIdle(t *testing.T) {
	job := func(done chan struct{}) Job {
		return Job{Key: "ws/job", LaneKey: LaneLocal, Kind: KindAutomation, Run: func(context.Context) error { <-done; return nil }}
	}

	t.Run("a job starts at once and ends the hold, with preemption off", func(t *testing.T) {
		s := newStarted(t, 1, 1, false)
		hold, release, ok := s.ClaimIdle()
		if !ok {
			t.Fatal("an idle lane refused the hold")
		}
		defer release()
		done := make(chan struct{})
		defer close(done)
		sub, err := s.Submit(job(done))
		if err != nil || sub.Disposition != DispositionStarted {
			t.Fatalf("Submit = %+v, %v; the hold must not make a job wait", sub, err)
		}
		if !ended(hold) {
			t.Fatal("the hold goes on beside a job")
		}
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("a second hold was given while a job runs")
		}
	})
	t.Run("a chat ends the hold", func(t *testing.T) {
		s := newStarted(t, 1, 1, false)
		hold, release, _ := s.ClaimIdle()
		defer release()
		_, chatDone, err := s.ClaimInteractive(context.Background(), LaneLocal, "ws", "m")
		if err != nil || !ended(hold) {
			t.Fatalf("chat: %v, hold ended %v", err, hold.Err())
		}
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("a hold was given under a chat")
		}
		chatDone()
		if _, again, ok := s.ClaimIdle(); !ok {
			t.Fatal("no hold after the chat ended")
		} else {
			again()
		}
	})
	t.Run("an outside caller ends the hold and keeps the next one away", func(t *testing.T) {
		s := newStarted(t, 1, 1, true)
		hold, release, _ := s.ClaimIdle()
		defer release()
		callerDone, err := s.WaitForModel(context.Background(), ModelClaim{Requested: "m", Key: "inbound:1"})
		if err != nil || !ended(hold) {
			t.Fatalf("caller: %v, hold %v", err, hold.Err())
		}
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("a hold was given under an outside caller")
		}
		callerDone()
	})
	t.Run("work on a cloud model leaves it alone", func(t *testing.T) {
		s := newStarted(t, 1, 1, true)
		hold, release, _ := s.ClaimIdle()
		defer release()
		_, chatDone, err := s.ClaimInteractive(context.Background(), LaneCloud, "ws", "m")
		if err != nil {
			t.Fatal(err)
		}
		defer chatDone()
		if hold.Err() != nil {
			t.Fatal("a cloud chat ended the hold")
		}
	})
	t.Run("one hold at a time, and none before the start or after the end", func(t *testing.T) {
		s := New(Limits{Local: 1, Cloud: 1}, true)
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("a hold before Start")
		}
		s.Start(context.Background())
		hold, release, _ := s.ClaimIdle()
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("two holds at once")
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		if err := s.Close(ctx); err != nil || !ended(hold) {
			t.Fatalf("Close = %v, hold %v", err, hold.Err())
		}
		release()
		if _, _, ok := s.ClaimIdle(); ok {
			t.Fatal("a hold after Close")
		}
	})
}
