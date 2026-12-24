package runlane

import "context"

// The idle hold.
//
// A measurement of a local model is worth doing only while nobody wants the model. It is not a job: it has no place in
// the queue, takes no slot from anyone and is never waited for. ClaimIdle gives it the local model when nothing runs,
// is queued or waits there, and the first admission that comes (a job, a chat, an outside caller) cancels it, whatever
// preempt_automations says. The admission itself goes on at once; the model manager waits for the measured server to
// exit before it starts the one that was asked for.

// ClaimIdle holds the local model until somebody else asks for it. The returned context ends then; release gives the
// hold back and may be called more than once. ok is false when the model is in use or wanted.
func (s *Scheduler) ClaimIdle() (hold context.Context, release func(), ok bool) {
	s.gateMu.Lock()
	defer s.gateMu.Unlock()
	if s.gateClosed || len(s.waiters) > 0 || !s.started.Load() {
		return nil, nil, false
	}
	return s.lanes[LaneLocal].claimIdle()
}

func (l *lane) claimIdle() (context.Context, func(), bool) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.closed || l.idleCancel != nil || len(l.running)+len(l.queue)+len(l.waiters) > 0 {
		return nil, nil, false
	}
	l.s.mu.Lock()
	root := l.s.rootCtx
	l.s.mu.Unlock()
	hold, cancel := context.WithCancel(root)
	l.idleCancel, l.idleHold = cancel, hold
	return hold, func() { l.releaseIdle(hold) }, true
}

func (l *lane) releaseIdle(hold context.Context) {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.idleHold == hold {
		l.endIdleLocked()
	}
}

func (l *lane) endIdle() {
	l.mu.Lock()
	defer l.mu.Unlock()
	l.endIdleLocked()
}

// endIdleLocked ends the hold, if there is one. Every admission to the lane calls it. Callers must hold mu.
func (l *lane) endIdleLocked() {
	if l.idleCancel != nil {
		l.idleCancel()
		l.idleCancel, l.idleHold = nil, nil
	}
}
