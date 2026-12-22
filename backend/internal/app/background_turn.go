package app

import (
	"context"
	"sync"
	"time"

	"llm-proxy/internal/core/runlane"
	"llm-proxy/internal/platform/logging"
)

// How long a stack's background model call stands back for the owner's own use of the models on this computer (ADR-0071).
const (
	// backgroundQuiet is how long another local model must have been unused before a background call may unload it: long enough to cover the gap
	// between two messages of a chat, whose next message otherwise pays for loading the model and reading the whole conversation again (about 48 s).
	backgroundQuiet = 5 * time.Minute
	// backgroundPatience is the most a call is held. After it, calls go ahead for as long again, so an edition of many calls is held once.
	backgroundPatience = 10 * time.Minute
	backgroundPoll     = 5 * time.Second
)

// backgroundTurn holds a background call back while the owner is using a local model. It is a courtesy and not a lock: a chat that starts after the
// call was let go still runs beside it.
type backgroundTurn struct {
	// busy says whether a chat, a job, a build or a caller of the API is using a model on this computer now.
	busy func() bool
	// otherLastUsed is when the loaded local model was last used, if it is another one than the call needs; the zero time otherwise.
	otherLastUsed func() time.Time
	now           func() time.Time
	sleep         func(ctx context.Context, d time.Duration) error

	mu sync.Mutex
	// freeUntil is the end of the time in which calls are not held, because one has already waited as long as it may.
	freeUntil time.Time
}

// wait returns when the call may go ahead: at once when nothing is in its way, and after backgroundPatience whatever is. ownerWaits says the owner asked
// for this answer and is looking at the screen: it is then held only for a run that is really going. The only error is the caller's own end.
func (t *backgroundTurn) wait(ctx context.Context, ownerWaits bool) error {
	start := t.now()
	if t.isFree(start) {
		return nil
	}
	for t.inTheWay(ownerWaits) {
		if t.now().Sub(start) >= backgroundPatience {
			t.free(t.now().Add(backgroundPatience))
			break
		}
		if err := t.sleep(ctx, backgroundPoll); err != nil {
			return err
		}
	}
	if held := t.now().Sub(start); held >= backgroundPoll {
		logging.Info("background model call waited for the owner's use of the local model", "seconds", int(held.Seconds()))
	}
	return nil
}

func (t *backgroundTurn) inTheWay(ownerWaits bool) bool {
	return t.busy() || !ownerWaits && t.now().Sub(t.otherLastUsed()) < backgroundQuiet
}

func (t *backgroundTurn) isFree(now time.Time) bool {
	t.mu.Lock()
	defer t.mu.Unlock()
	return now.Before(t.freeUntil)
}

func (t *backgroundTurn) free(until time.Time) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.freeUntil = until
}

func sleepCtx(ctx context.Context, d time.Duration) error {
	timer := time.NewTimer(d)
	defer timer.Stop()
	select {
	case <-timer.C:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// newBackgroundTurn makes the turn one stack's model calls take.
func (s *AppServices) newBackgroundTurn() *backgroundTurn {
	return &backgroundTurn{busy: s.localModelsBusy, now: time.Now, sleep: sleepCtx, otherLastUsed: func() time.Time {
		wanted, _ := s.SelectModels()
		return s.otherLocalModelLastUsed(wanted)
	}}
}

// localModelsBusy reports whether anything admitted is using a model on this computer: a chat, a job, a script build, or a caller of the API.
func (s *AppServices) localModelsBusy() bool {
	if s.runLane == nil {
		return false
	}
	snap := s.runLane.Snapshot()
	for _, lane := range snap.Lanes {
		if lane.Lane == runlane.LaneLocal && lane.Running > 0 {
			return true
		}
	}
	return len(snap.ModelHolders) > 0
}

// otherLocalModelLastUsed is when the loaded local model was last used, when it is not the wanted one.
func (s *AppServices) otherLocalModelLastUsed(wanted string) time.Time {
	if s.Runtime == nil {
		return time.Time{}
	}
	active := s.Runtime.ActiveInfo()
	if active == nil || active.Name == wanted || !s.modelIsLocal(active.Name) {
		return time.Time{}
	}
	if active.Started.After(active.LastUsed) {
		return active.Started
	}
	return active.LastUsed
}
