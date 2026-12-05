package reminders

import (
	"context"
	"errors"
	"fmt"
	"time"

	"llm-proxy-stacks/sdk"
)

// timerRetryDelay is how long a timer waits before the core is asked again, after the core said it could not take the follow-up now.
const timerRetryDelay = time.Minute

// A timer is a time and an id the core gave (ADR-0117): the stack holds no task, no text and no run. When the time comes it tells the core the id
// through the followup port and drops the timer once the core has settled it. Timers live in their own table, so they never show in the reminder
// lists, count toward the open limit or send a message.

// timer is one row of the timers table.
type timer struct {
	Ref    string
	FireAt time.Time
}

// validRef says whether ref is a short plain token the core could have made: letters, digits, dash and underscore.
func validRef(ref string) bool {
	if ref == "" || len(ref) > stacksdk.MaxFollowUpRef {
		return false
	}
	for _, r := range ref {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '-', r == '_':
		default:
			return false
		}
	}
	return true
}

// SetTimer stores a timer, or moves the one with the same ref, then wakes the loop. Refused while the module is off.
func (s *Service) SetTimer(ctx context.Context, ref string, at time.Time) error {
	if !s.on() {
		return ErrOff
	}
	if !validRef(ref) {
		return fmt.Errorf("%w: a follow-up timer id is letters, digits, dash and underscore, at most %d long", ErrInvalid, stacksdk.MaxFollowUpRef)
	}
	if err := s.store.SetTimer(ctx, ref, at); err != nil {
		return err
	}
	s.poke()
	return nil
}

// CancelTimer removes a timer; one that is not there is already cancelled.
func (s *Service) CancelTimer(ctx context.Context, ref string) error {
	if !validRef(ref) {
		return fmt.Errorf("%w: a follow-up timer id is letters, digits, dash and underscore, at most %d long", ErrInvalid, stacksdk.MaxFollowUpRef)
	}
	if err := s.store.DeleteTimer(ctx, ref); err != nil {
		return err
	}
	s.poke()
	return nil
}

// processTimers tells the core about every timer that is due. A timer the core settled (nil, or no such follow-up) is dropped; one the core could
// not take now is held back for timerRetryDelay and asked again. Without a followup port nothing fires and the timers wait.
func (s *Service) processTimers(ctx context.Context) {
	if s.cfg.FollowUp == nil {
		return
	}
	due, err := s.store.DueTimers(ctx, s.clock.Now())
	if err != nil {
		if ctx.Err() == nil {
			s.log(stacksdk.LevelWarn, "reminders: timer query failed", "error", err.Error())
		}
		return
	}
	for _, t := range due {
		if ctx.Err() != nil {
			return
		}
		now := s.clock.Now()
		if until, ok := s.timerHeld[t.Ref]; ok {
			if now.Before(until) {
				continue
			}
			delete(s.timerHeld, t.Ref)
		}
		s.fireTimer(ctx, t, now)
	}
}

func (s *Service) fireTimer(ctx context.Context, t timer, now time.Time) {
	fireCtx, cancel := context.WithTimeout(ctx, deliverTimeout)
	defer cancel()
	err := s.cfg.FollowUp.Fire(fireCtx, t.Ref)
	var coded *stacksdk.Error
	switch {
	case err == nil, errors.As(err, &coded) && coded.Code == stacksdk.CodeNotFound:
		if derr := s.store.DeleteTimer(ctx, t.Ref); derr != nil {
			s.timerHeld[t.Ref] = now.Add(timerRetryDelay)
			s.log(stacksdk.LevelWarn, "reminders: timer could not be dropped", "error", derr.Error())
		}
	default:
		s.timerHeld[t.Ref] = now.Add(timerRetryDelay)
		s.log(stacksdk.LevelWarn, "reminders: follow-up not taken, will ask again", "error", err.Error())
	}
}

// nextTimer is the time of the earliest timer, or false when there is none or nothing can fire it. A held timer is not due before its hold ends.
func (s *Service) nextTimer(ctx context.Context) (time.Time, bool) {
	if s.cfg.FollowUp == nil {
		return time.Time{}, false
	}
	all, err := s.store.ListTimers(ctx)
	if err != nil || len(all) == 0 {
		return time.Time{}, false
	}
	next := time.Time{}
	for _, t := range all {
		at := t.FireAt
		if until, ok := s.timerHeld[t.Ref]; ok && until.After(at) {
			at = until
		}
		if next.IsZero() || at.Before(next) {
			next = at
		}
	}
	return next, true
}
