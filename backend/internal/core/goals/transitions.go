package goals

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"
)

// Action is something the owner does to a goal from the screen.
type Action string

// The actions. Each is a row of the transitions table: no other change of state is allowed (typed ErrNotNow).
const (
	ActionPause   Action = "pause"
	ActionResume  Action = "resume"
	ActionAbandon Action = "abandon"
	ActionConfirm Action = "confirm" // "yes, it is done"
	ActionReopen  Action = "reopen"  // "not yet": back to work
	ActionApprove Action = "approve" // a proposal becomes a goal
	ActionDismiss Action = "dismiss" // a proposal is declined
)

// transition is one allowed move: from which statuses, to which, and the journal line it leaves.
type transition struct {
	from  []Status
	to    Status
	entry string
}

var transitions = map[Action]transition{
	ActionPause:   {[]Status{StatusActive, StatusRunning}, StatusPaused, "You paused it."},
	ActionResume:  {[]Status{StatusPaused, StatusBlocked}, StatusActive, "You started it again."},
	ActionAbandon: {[]Status{StatusActive, StatusRunning, StatusPaused, StatusWaitingForYou, StatusBlocked}, StatusAbandoned, "You gave it up."},
	ActionConfirm: {[]Status{StatusWaitingForYou}, StatusAchieved, "You confirmed it is done."},
	ActionReopen:  {[]Status{StatusWaitingForYou}, StatusActive, "You said it is not done yet."},
	ActionApprove: {[]Status{StatusProposed}, StatusActive, "You approved it."},
	ActionDismiss: {[]Status{StatusProposed}, StatusDismissed, "You declined it."},
}

// Do applies an action the owner chose. A move to active sets the timer first (a goal with no timer would be dead), any other move closes the
// record first and then drops the timer, so a stack that failed to drop it finds a goal that no longer runs.
func (s *Service) Do(ctx context.Context, id string, a Action) (Goal, error) {
	t, ok := transitions[a]
	if !ok {
		return Goal{}, fmt.Errorf("%w: unknown action %q", ErrInvalid, a)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.d.Now()
	if t.to == StatusActive {
		return s.activate(ctx, id, t, now)
	}
	g, err := s.update(id, func(g *Goal) error { return enter(g, t, now) })
	if err != nil {
		return Goal{}, err
	}
	_ = s.d.Timers.Cancel(ctx, Ref(id))
	return g, nil
}

// enter moves a goal along a transition, or refuses it.
func enter(g *Goal, t transition, now time.Time) error {
	if !slices.Contains(t.from, g.Status) {
		return fmt.Errorf("%w: it is %s", ErrNotNow, strings.ReplaceAll(string(g.Status), "_", " "))
	}
	g.Status, g.NextTickAt, g.Question, g.Note = t.to, time.Time{}, "", ""
	g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindState, Summary: t.entry})
	return nil
}

// activate moves a goal to active with its first check soon, after its timer is set.
func (s *Service) activate(ctx context.Context, id string, t transition, now time.Time) (Goal, error) {
	at := now.Add(firstTick).UTC()
	cur, err := s.current(id)
	if err != nil {
		return Goal{}, err
	}
	if !slices.Contains(t.from, cur.Status) {
		return Goal{}, fmt.Errorf("%w: it is %s", ErrNotNow, strings.ReplaceAll(string(cur.Status), "_", " "))
	}
	if err := s.d.Timers.Set(ctx, Ref(id), at); err != nil {
		return Goal{}, fmt.Errorf("the timer could not be set: %w", err)
	}
	return s.update(id, func(g *Goal) error {
		if err := enter(g, t, now); err != nil {
			return err
		}
		g.NextTickAt, g.NoProgress = at, 0
		if !now.Before(g.Deadline) {
			g.Deadline = now.Add(DefaultDeadline).UTC()
		}
		return nil
	})
}

func (s *Service) current(id string) (Goal, error) {
	all, err := s.d.Store.Load()
	if err != nil {
		return Goal{}, err
	}
	i := slices.IndexFunc(all, func(g Goal) bool { return g.ID == id })
	if i < 0 {
		return Goal{}, ErrNotFound
	}
	return all[i], nil
}

// steerable are the statuses a steering note may be added in.
var steerable = []Status{StatusActive, StatusRunning, StatusPaused, StatusWaitingForYou, StatusBlocked}

// Steer adds the owner's own words to a goal's journal: an answer, a change of focus. The goal's outcome and constraints are never rewritten (the
// agent reads the note beside them). A goal that was blocked or waiting for an answer goes back to work.
func (s *Service) Steer(ctx context.Context, id, text string) (Goal, error) {
	text = oneLine(text, MaxSteer)
	if text == "" {
		return Goal{}, fmt.Errorf("%w: write what you want to tell it", ErrInvalid)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.current(id)
	if err != nil {
		return Goal{}, err
	}
	if !slices.Contains(steerable, cur.Status) {
		return Goal{}, fmt.Errorf("%w: it is %s", ErrNotNow, strings.ReplaceAll(string(cur.Status), "_", " "))
	}
	now := s.d.Now()
	wake := cur.Status == StatusBlocked || cur.Status == StatusWaitingForYou
	at := now.Add(firstTick).UTC()
	if wake {
		if err := s.d.Timers.Set(ctx, Ref(id), at); err != nil {
			return Goal{}, fmt.Errorf("the timer could not be set: %w", err)
		}
	}
	return s.update(id, func(g *Goal) error {
		g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindSteer, Summary: text})
		g.Question = ""
		if wake {
			g.Status, g.NextTickAt, g.NoProgress, g.Note = StatusActive, at, 0, ""
		}
		return nil
	})
}
