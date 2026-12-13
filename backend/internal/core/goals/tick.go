package goals

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/platform/logging"
)

// dayLayout keys a goal's runs-today counter (UTC).
const dayLayout = "2006-01-02"

// Fire is the stack telling the core a goal's timer is due. It returns nil once the goal is settled (run started, nothing to do, paused, already
// running), ErrNotFound for an id the core does not hold, and ErrBusy when the run could not be admitted now (the stack asks again). The goal is
// marked running before the run is admitted, so two calls of the same timer cannot start two runs.
func (s *Service) Fire(ctx context.Context, id string) error {
	g, run, notice, err := s.claim(ctx, id)
	if notice != "" {
		s.tell(g, notice)
	}
	if err != nil || !run {
		return err
	}
	job := Job{ID: g.ID, Workspace: g.Workspace, Goal: g, Model: g.Model, Tools: grantTools(g.Tools), Scope: g.Scope}
	if err := s.d.Runner.Run(ctx, job, func(o Outcome) { s.finish(g.ID, o) }); err != nil {
		return s.unclaim(id, err)
	}
	return nil
}

// claim decides what a due timer means, under the lock: run the goal (marked running), or settle it without a run (not active, past its deadline, or
// out of runs for today). A notice is returned when the owner is to be told.
func (s *Service) claim(ctx context.Context, id string) (g Goal, run bool, notice string, err error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.current(id)
	if err != nil || cur.Status != StatusActive {
		return cur, false, "", err
	}
	now := s.d.Now()
	if !now.Before(cur.Deadline) {
		g, err = s.update(id, func(g *Goal) error { pauseAtDeadline(g, now); return nil })
		return g, false, noticeDeadline(g), err
	}
	if day := now.UTC().Format(dayLayout); cur.Day != day {
		cur.Day, cur.TicksToday = day, 0
	}
	if cur.TicksToday >= TicksPerDay {
		return cur, false, "", s.deferToTomorrow(ctx, cur, now)
	}
	g, err = s.update(id, func(g *Goal) error {
		g.Day, g.TicksToday = cur.Day, cur.TicksToday+1
		g.Status, g.NextTickAt = StatusRunning, time.Time{}
		return nil
	})
	return g, err == nil, "", err
}

func pauseAtDeadline(g *Goal, now time.Time) {
	g.Status, g.NextTickAt, g.Note = StatusPaused, time.Time{}, "Its deadline passed."
	g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindState, Summary: "Its deadline passed, so it paused. Start it again to give it more time."})
}

// deferToTomorrow moves the next check to the start of the next day (UTC): the goal has had its runs for today.
func (s *Service) deferToTomorrow(ctx context.Context, g Goal, now time.Time) error {
	y, m, d := now.UTC().Date()
	at := time.Date(y, m, d+1, 0, 0, 0, 0, time.UTC).Add(firstTick)
	if at.After(g.Deadline) {
		at = g.Deadline
	}
	if err := s.d.Timers.Set(ctx, Ref(g.ID), at); err != nil {
		return errors.Join(ErrBusy, err)
	}
	_, err := s.update(g.ID, func(x *Goal) error { x.Day, x.TicksToday, x.NextTickAt = g.Day, g.TicksToday, at; return nil })
	return err
}

// unclaim undoes a claim whose run was not admitted: a workspace that is gone ends the goal, any other refusal puts it back for the timer to try again.
func (s *Service) unclaim(id string, cause error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := s.d.Now()
	if errors.Is(cause, ErrGone) {
		_, err := s.update(id, func(g *Goal) error {
			g.Status, g.Note = StatusAbandoned, "The workspace it belonged to is gone."
			g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindState, Summary: g.Note})
			return nil
		})
		return err
	}
	_, err := s.update(id, func(g *Goal) error {
		g.Status, g.NextTickAt, g.TicksToday = StatusActive, now, max(0, g.TicksToday-1)
		return nil
	})
	return errors.Join(ErrBusy, cause, err)
}

// Report is the tick's own account of itself, given by the run through the report tool. It is kept until the run ends; a run that never reports counts
// as no progress. The service never takes the model's word for timing: finish clamps it.
func (s *Service) Report(id string, r Report) error {
	switch r.Progress {
	case ProgressNone, ProgressSome, ProgressDoneCandidate:
	default:
		return fmt.Errorf("%w: progress must be none, some or done_candidate", ErrInvalid)
	}
	r.Summary = oneLine(r.Summary, MaxEntry)
	if r.Summary == "" {
		return fmt.Errorf("%w: say in a sentence what you did and found", ErrInvalid)
	}
	r.Question = oneLine(r.Question, MaxFinding)
	r.Findings = cleanFindings(r.Findings)
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.current(id)
	if err != nil {
		return err
	}
	if cur.Status != StatusRunning {
		return fmt.Errorf("%w: no check of this goal is under way", ErrNotNow)
	}
	s.pending[id] = r
	return nil
}

func cleanFindings(in []string) []string {
	var out []string
	for _, f := range in {
		if f = oneLine(f, MaxFinding); f != "" && len(out) < MaxFindings {
			out = append(out, f)
		}
	}
	return out
}

// finish records how a run ended and tells the owner when there is something to say. A goal the owner paused or gave up during the run keeps that
// state: the run only leaves its line in the journal.
func (s *Service) finish(id string, o Outcome) {
	s.mu.Lock()
	rep := s.reportOf(id, o)
	now := s.d.Now()
	var notice string
	g, err := s.update(id, func(g *Goal) error {
		if g.Status != StatusRunning {
			g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindTick, Progress: rep.Progress, Summary: rep.Summary, Findings: rep.Findings})
			return nil
		}
		notice = settle(g, rep, now)
		return nil
	})
	if err == nil && g.Status == StatusActive {
		ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
		if err := s.d.Timers.Set(ctx, Ref(id), g.NextTickAt); err != nil {
			logging.Warn("goal: the next check could not be set", "id", id, "error", err)
		}
		cancel()
	}
	s.mu.Unlock()
	if err == nil && notice != "" {
		s.tell(g, notice)
	}
}

// reportOf is what the run reported, or what its end says when it did not: a failed run, or a run that never called the tool, made no progress.
// Caller holds the lock.
func (s *Service) reportOf(id string, o Outcome) Report {
	rep, ok := s.pending[id]
	delete(s.pending, id)
	switch {
	case ok:
		return rep
	case o.Err != nil:
		return Report{Progress: ProgressNone, Summary: "The check did not finish: " + oneLine(o.Err.Error(), MaxFinding)}
	}
	text := oneLine(o.Output, MaxEntry)
	if text == "" {
		text = "It finished without saying what it found."
	}
	return Report{Progress: ProgressNone, Summary: text}
}

// settle applies a report to a goal that was running: the journal line, the counters, the next state and the next check. It returns the notice for
// the owner, or "" when there is nothing new to say.
func settle(g *Goal, rep Report, now time.Time) string {
	g.Journal = addEntry(g.Journal, Entry{At: now, Kind: KindTick, Progress: rep.Progress, Summary: rep.Summary, Findings: rep.Findings})
	g.Question, g.Note = rep.Question, ""
	if rep.Progress == ProgressNone {
		g.NoProgress++
	} else {
		g.NoProgress = 0
	}
	g.Status = stateAfter(g, rep)
	if g.Status == StatusBlocked {
		g.Note = fmt.Sprintf("No progress in %d checks in a row.", g.NoProgress)
	}
	g.NextTickAt = time.Time{}
	if g.Status == StatusActive {
		g.NextTickAt = nextCheck(g, rep.Next, now)
	}
	return noticeOf(*g, rep)
}

func stateAfter(g *Goal, rep Report) Status {
	switch {
	case rep.Progress == ProgressDoneCandidate || rep.Question != "":
		return StatusWaitingForYou
	case g.NoProgress >= StuckAfter:
		return StatusBlocked
	}
	return StatusActive
}

// nextCheck is when the goal is looked at next: what the run asked for, held between the interval limits and never after the deadline.
func nextCheck(g *Goal, asked time.Duration, now time.Time) time.Time {
	at := now.Add(clampInterval(asked, time.Duration(g.EveryMinutes)*time.Minute))
	if at.After(g.Deadline) {
		at = g.Deadline
	}
	return at.UTC()
}

// noticeOf words what the owner is told. The core words it; the model's summary, findings and question are plain text inside it. "Nothing new" is
// never a notice.
func noticeOf(g Goal, rep Report) string {
	head := "Goal: " + g.Title + "\n\n"
	switch {
	case g.Status == StatusWaitingForYou && rep.Question != "":
		return head + "I need you: " + rep.Question
	case g.Status == StatusWaitingForYou:
		return head + "I think this is done: " + rep.Summary + "\nOpen Reminders to confirm it, or say what is left."
	case g.Status == StatusBlocked:
		return head + g.Note + " I stopped. " + rep.Summary + "\nOpen Reminders to tell me what to change."
	case rep.Progress == ProgressSome && len(rep.Findings) > 0:
		return head + rep.Summary + "\n- " + strings.Join(rep.Findings, "\n- ")
	}
	return ""
}

func noticeDeadline(g Goal) string {
	return "Goal: " + g.Title + "\n\nIts deadline passed, so I paused it. Open Reminders to give it more time."
}

// tell sends the owner a notice. The run's own context is gone, so the send gets its own deadline; a notice that cannot be sent is logged and the goal
// still shows it on the Reminders page.
func (s *Service) tell(g Goal, text string) {
	if s.d.Sender == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := s.d.Sender.Send(ctx, text); err != nil {
		logging.Warn("goal: the owner could not be told", "id", g.ID, "error", err)
	}
}

// Recent is the newest journal entries a tick is shown, oldest first.
func (g Goal) Recent(n int) []Entry {
	if len(g.Journal) <= n {
		return slices.Clone(g.Journal)
	}
	return slices.Clone(g.Journal[len(g.Journal)-n:])
}
