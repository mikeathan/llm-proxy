// Package followup holds the assistant's notes to itself (ADR-0117): "I will check again tomorrow". The core keeps the task text, the grants of the chat
// that made it and the answer; the Reminders stack keeps only a timer and the follow-up's id, and tells the core when the time comes. A follow-up runs
// as one unattended run, no wider than the chat that made it, and cannot make another follow-up.
package followup

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/platform/logging"
	"llm-proxy/models"
)

// The limits (owner decision D1, 2026-12-05).
const (
	// MaxOpen is the most open follow-ups one workspace holds.
	MaxOpen = 10
	// MinAhead is the soonest a follow-up may be due, so a note cannot become a tight loop of runs.
	MinAhead = 15 * time.Minute
	// aheadGrace is how far short of MinAhead a request may fall and still be taken as the minimum: the tool computes its time from
	// its own clock a moment before the check, and a "when" is given to the minute. One minute still stops a tight loop.
	aheadGrace = time.Minute
	// MaxAhead is the furthest a follow-up may be due.
	MaxAhead = 30 * 24 * time.Hour
	// MaxLate is how late a follow-up may still run (a service that was off); later than this it is missed, never run (D3).
	MaxLate = 12 * time.Hour
	// MaxTask bounds the note the assistant writes to itself.
	MaxTask = 2000
	// MaxResult bounds the answer kept on the record.
	MaxResult = 4000
	// MaxNote bounds the reason kept on a failed record.
	MaxNote = 300
	// sendTimeout bounds the notice to the owner.
	sendTimeout = 30 * time.Second
	// keepFinished is how many finished follow-ups of a workspace are kept for the list.
	keepFinished = 20
)

// ToolName is the tool the assistant uses to make a follow-up. A follow-up run is never given it (depth 1).
const ToolName = models.ToolScheduleFollowUp

// Status is where a follow-up stands.
type Status string

// The statuses of a follow-up.
const (
	StatusOpen      Status = "open"
	StatusRunning   Status = "running"
	StatusDone      Status = "done"
	StatusFailed    Status = "failed"
	StatusMissed    Status = "missed"
	StatusCancelled Status = "cancelled"
)

// The refusals. Each message is the sentence the assistant tells the owner.
var (
	ErrInvalid  = errors.New("invalid follow-up")
	ErrTooSoon  = fmt.Errorf("%w: a follow-up must be at least %d minutes from now", ErrInvalid, int(MinAhead/time.Minute))
	ErrTooFar   = fmt.Errorf("%w: a follow-up can be at most %d days ahead", ErrInvalid, int(MaxAhead/(24*time.Hour)))
	ErrTooMany  = fmt.Errorf("%w: this workspace already has %d open follow-ups: cancel one first", ErrInvalid, MaxOpen)
	ErrNotFound = errors.New("no such follow-up")
	// ErrBusy means the core could not take the run now; the timer asks again.
	ErrBusy = errors.New("the run could not be started now")
	// ErrGone is what a Runner answers when the workspace the follow-up belongs to no longer exists: the follow-up can never run, so it is failed, not retried.
	ErrGone = errors.New("the workspace is gone")
	// ErrNotOpen is the refusal to change a follow-up that is no longer open.
	ErrNotOpen = errors.New("the follow-up is not open")
	// ErrNotFinished is the refusal to delete a follow-up that is waiting or running: a waiting one is cancelled first.
	ErrNotFinished = errors.New("the follow-up has not finished: cancel it first")
)

// Record is one follow-up. Task is the assistant's own note; it is data, framed as a note to itself when it runs, never an instruction from the owner.
type Record struct {
	ID        string    `json:"id"`
	Workspace string    `json:"workspace"`
	Task      string    `json:"task"`
	DueAt     time.Time `json:"due_at"`
	CreatedAt time.Time `json:"created_at"`
	Status    Status    `json:"status"`
	// Model, Tools and Scope are the chat's grants when it made the follow-up: the run gets these or fewer, never more.
	Model string              `json:"model,omitempty"`
	Tools []string            `json:"tools,omitempty"`
	Scope models.NetworkScope `json:"scope,omitempty"`
	// Result is the answer of a finished run; Note says why a follow-up failed or was missed.
	Result     string    `json:"result,omitempty"`
	Note       string    `json:"note,omitempty"`
	FinishedAt time.Time `json:"finished_at,omitzero"`
}

// Request is what the assistant asked for, with the grants the core read from the chat's own context.
type Request struct {
	Workspace string
	Task      string
	At        time.Time
	Model     string
	Tools     []string
	Scope     models.NetworkScope
}

// Job is the run the core is asked to start.
type Job struct {
	ID        string
	Workspace string
	Task      string
	Model     string
	Tools     []string
	Scope     models.NetworkScope
}

// Outcome is how a run ended: its final text, or the error.
type Outcome struct {
	Output string
	Err    error
}

// Store keeps the records. Load and Save move the whole set: it is small (MaxOpen open per workspace and a few finished).
type Store interface {
	Load() ([]Record, error)
	Save([]Record) error
}

// Timers is the Reminders stack's timer: a time and the follow-up's id, nothing else.
type Timers interface {
	Set(ctx context.Context, ref string, at time.Time) error
	Cancel(ctx context.Context, ref string) error
}

// Runner starts one unattended run. Run returns once the run is admitted (an error means it was not, and nothing ran); done is called once with how the
// run ended.
type Runner interface {
	Run(ctx context.Context, job Job, done func(Outcome)) error
}

// Sender tells the owner, in plain text, on the owner's connectors.
type Sender interface {
	Send(ctx context.Context, text string) error
}

// Deps are what the service needs; Now defaults to time.Now.
type Deps struct {
	Store  Store
	Timers Timers
	Runner Runner
	Sender Sender
	// WorkspaceExists, when set, refuses a follow-up for a workspace that is not there when it is made, so a wrong
	// workspace fails at once where the model can correct it, not a day later when the timer fires.
	WorkspaceExists func(workspaceID string) bool
	Now             func() time.Time
}

// Service is the follow-up service.
type Service struct {
	d  Deps
	mu sync.Mutex
}

// New builds the service. A follow-up left running by a restart cannot be resumed: it is marked failed, so the list tells the truth.
func New(d Deps) (*Service, error) {
	if d.Store == nil || d.Timers == nil || d.Runner == nil {
		return nil, errors.New("followup: a store, timers and a runner are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &Service{d: d}
	recs, err := d.Store.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load follow-ups: %w", err)
	}
	changed := false
	for i := range recs {
		if recs[i].Status == StatusRunning {
			recs[i].Status, recs[i].Note, recs[i].FinishedAt = StatusFailed, "The service stopped while it was running.", d.Now()
			changed = true
		}
	}
	if changed {
		if err := d.Store.Save(recs); err != nil {
			return nil, fmt.Errorf("failed to save follow-ups: %w", err)
		}
	}
	return s, nil
}

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return "fu-" + hex.EncodeToString(b)
}

// grantTools is the chat's tools without the one that makes follow-ups (depth 1) and without the one that messages the owner: the service
// sends the run's answer itself, so a run that also messaged the owner sent twice, or was stopped by the approval guardrail and reported that
// as its answer. In a stable order.
func grantTools(tools []string) []string {
	out := slices.DeleteFunc(slices.Clone(tools), func(t string) bool { return t == ToolName || t == models.ToolNotifyUser })
	slices.Sort(out)
	return slices.Compact(out)
}

// Schedule keeps a follow-up and asks the stack for its timer; if the timer cannot be set, nothing is kept.
func (s *Service) Schedule(ctx context.Context, q Request) (Record, error) {
	now := s.d.Now()
	task, err := check(q, now)
	if err != nil {
		return Record{}, err
	}
	if s.d.WorkspaceExists != nil && !s.d.WorkspaceExists(q.Workspace) {
		return Record{}, fmt.Errorf("%w: there is no workspace %q", ErrInvalid, q.Workspace)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return Record{}, err
	}
	open := 0
	for _, r := range recs {
		if r.Workspace == q.Workspace && r.Status == StatusOpen {
			open++
		}
	}
	if open >= MaxOpen {
		return Record{}, ErrTooMany
	}
	rec := Record{ID: newID(), Workspace: q.Workspace, Task: task, DueAt: q.At.UTC(), CreatedAt: now.UTC(), Status: StatusOpen,
		Model: q.Model, Tools: grantTools(q.Tools), Scope: q.Scope}
	if err := s.d.Store.Save(trim(append(recs, rec))); err != nil {
		return Record{}, err
	}
	if err := s.d.Timers.Set(ctx, rec.ID, rec.DueAt); err != nil {
		s.drop(rec.ID)
		return Record{}, fmt.Errorf("the timer could not be set: %w", err)
	}
	return rec, nil
}

// check validates a request against the limits and returns the note, trimmed.
func check(q Request, now time.Time) (string, error) {
	task := strings.TrimSpace(q.Task)
	switch {
	case q.Workspace == "":
		return "", fmt.Errorf("%w: a follow-up belongs to a workspace", ErrInvalid)
	case task == "":
		return "", fmt.Errorf("%w: say what to do when it comes due", ErrInvalid)
	case len(task) > MaxTask:
		return "", fmt.Errorf("%w: the note is longer than %d characters", ErrInvalid, MaxTask)
	case q.At.Before(now.Add(MinAhead - aheadGrace)):
		return "", ErrTooSoon
	case q.At.After(now.Add(MaxAhead)):
		return "", ErrTooFar
	}
	return task, nil
}

// drop removes a record that never became real. Caller holds the lock.
func (s *Service) drop(id string) {
	recs, err := s.d.Store.Load()
	if err != nil {
		return
	}
	_ = s.d.Store.Save(slices.DeleteFunc(recs, func(r Record) bool { return r.ID == id }))
}

// trim keeps every unfinished record and the newest keepFinished finished ones of each workspace.
func trim(recs []Record) []Record {
	seen := map[string]int{}
	slices.SortStableFunc(recs, func(a, b Record) int { return b.CreatedAt.Compare(a.CreatedAt) })
	out := recs[:0:0]
	for _, r := range recs {
		if r.Status == StatusOpen || r.Status == StatusRunning {
			out = append(out, r)
			continue
		}
		if seen[r.Workspace]++; seen[r.Workspace] <= keepFinished {
			out = append(out, r)
		}
	}
	return out
}

// update changes one record and saves. Caller holds the lock.
func (s *Service) update(id string, apply func(*Record)) (Record, error) {
	recs, err := s.d.Store.Load()
	if err != nil {
		return Record{}, err
	}
	i := slices.IndexFunc(recs, func(r Record) bool { return r.ID == id })
	if i < 0 {
		return Record{}, ErrNotFound
	}
	apply(&recs[i])
	if err := s.d.Store.Save(recs); err != nil {
		return Record{}, err
	}
	return recs[i], nil
}

// Get returns one follow-up.
func (s *Service) Get(_ context.Context, id string) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return Record{}, err
	}
	i := slices.IndexFunc(recs, func(r Record) bool { return r.ID == id })
	if i < 0 {
		return Record{}, ErrNotFound
	}
	return recs[i], nil
}

// List returns a workspace's follow-ups: the unfinished by due time, then the finished, newest first.
func (s *Service) List(_ context.Context, workspace string) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return nil, err
	}
	var live, done []Record
	for _, r := range recs {
		switch {
		case r.Workspace != workspace:
		case r.Status == StatusOpen || r.Status == StatusRunning:
			live = append(live, r)
		default:
			done = append(done, r)
		}
	}
	slices.SortFunc(live, func(a, b Record) int { return a.DueAt.Compare(b.DueAt) })
	slices.SortFunc(done, func(a, b Record) int { return b.CreatedAt.Compare(a.CreatedAt) })
	return append(live, done...), nil
}

// ListAll returns every workspace's follow-ups in List's order: the unfinished by due time, then the finished, newest first.
func (s *Service) ListAll(_ context.Context) ([]Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return nil, err
	}
	slices.SortFunc(recs, func(a, b Record) int {
		switch {
		case live(a) && live(b):
			return a.DueAt.Compare(b.DueAt)
		case live(a):
			return -1
		case live(b):
			return 1
		}
		return b.CreatedAt.Compare(a.CreatedAt)
	})
	return recs, nil
}

// Cancel closes an open follow-up. The record is closed first, so a stack that failed to drop its timer finds a follow-up that no longer runs.
func (s *Service) Cancel(ctx context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.current(id)
	if err != nil {
		return err
	}
	if cur.Status != StatusOpen {
		return ErrNotOpen
	}
	if _, err := s.update(id, func(r *Record) { r.Status, r.FinishedAt = StatusCancelled, s.d.Now() }); err != nil {
		return err
	}
	_ = s.d.Timers.Cancel(ctx, id)
	return nil
}

// live is a follow-up that is waiting or running: one that still has a timer or a run.
func live(r Record) bool { return r.Status == StatusOpen || r.Status == StatusRunning }

// Delete removes a finished follow-up (done, failed, missed, cancelled) from the list. A waiting or running one is refused with
// ErrNotFinished: a waiting one has a timer, which Cancel drops, and a running one's answer is still to be recorded.
func (s *Service) Delete(_ context.Context, id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return err
	}
	i := slices.IndexFunc(recs, func(r Record) bool { return r.ID == id })
	if i < 0 {
		return ErrNotFound
	}
	if live(recs[i]) {
		return ErrNotFinished
	}
	return s.d.Store.Save(slices.Delete(recs, i, i+1))
}

// ClearFinished removes every finished follow-up of every workspace and says how many; the waiting and running ones stay.
func (s *Service) ClearFinished(_ context.Context) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	recs, err := s.d.Store.Load()
	if err != nil {
		return 0, err
	}
	kept := slices.DeleteFunc(slices.Clone(recs), func(r Record) bool { return !live(r) })
	if len(kept) == len(recs) {
		return 0, nil
	}
	if err := s.d.Store.Save(kept); err != nil {
		return 0, err
	}
	return len(recs) - len(kept), nil
}

func (s *Service) current(id string) (Record, error) {
	recs, err := s.d.Store.Load()
	if err != nil {
		return Record{}, err
	}
	i := slices.IndexFunc(recs, func(r Record) bool { return r.ID == id })
	if i < 0 {
		return Record{}, ErrNotFound
	}
	return recs[i], nil
}

// Snooze moves an open follow-up later by d, from its due time (or from now, if it is already past). It keeps the limits of a new one.
func (s *Service) Snooze(ctx context.Context, id string, d time.Duration) (Record, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	cur, err := s.current(id)
	if err != nil {
		return Record{}, err
	}
	if cur.Status != StatusOpen {
		return Record{}, ErrNotOpen
	}
	now := s.d.Now()
	at := cur.DueAt
	if at.Before(now) {
		at = now
	}
	at = at.Add(d)
	if at.After(now.Add(MaxAhead)) {
		return Record{}, ErrTooFar
	}
	if err := s.d.Timers.Set(ctx, id, at); err != nil {
		return Record{}, fmt.Errorf("the timer could not be moved: %w", err)
	}
	return s.update(id, func(r *Record) { r.DueAt = at.UTC() })
}

// Fire is the stack telling the core a timer is due. It returns nil once the follow-up is settled (run started, missed, cancelled, already run), ErrNotFound
// for an id the core does not hold, and ErrBusy when the run could not be admitted now (the stack asks again). The record is marked running before the
// run is admitted, so two calls of the same timer cannot start two runs.
func (s *Service) Fire(ctx context.Context, id string) error {
	s.mu.Lock()
	cur, err := s.current(id)
	if err != nil {
		s.mu.Unlock()
		return err
	}
	if cur.Status != StatusOpen {
		s.mu.Unlock()
		return nil
	}
	now := s.d.Now()
	if now.Sub(cur.DueAt) > MaxLate {
		_, err := s.update(id, func(r *Record) {
			r.Status, r.Note, r.FinishedAt = StatusMissed, "It came due while the service was off and was too late to run.", now
		})
		s.mu.Unlock()
		return err
	}
	if _, err := s.update(id, func(r *Record) { r.Status = StatusRunning }); err != nil {
		s.mu.Unlock()
		return err
	}
	s.mu.Unlock()

	job := Job{ID: cur.ID, Workspace: cur.Workspace, Task: cur.Task, Model: cur.Model, Tools: grantTools(cur.Tools), Scope: cur.Scope}
	if err := s.d.Runner.Run(ctx, job, func(o Outcome) { s.finish(id, cur.Task, o) }); err != nil {
		if errors.Is(err, ErrGone) {
			s.mu.Lock()
			_, uerr := s.update(id, func(r *Record) {
				r.Status, r.Note, r.FinishedAt = StatusFailed, "The workspace it belonged to is gone.", s.d.Now()
			})
			s.mu.Unlock()
			return uerr
		}
		s.mu.Lock()
		_, uerr := s.update(id, func(r *Record) { r.Status = StatusOpen })
		s.mu.Unlock()
		return errors.Join(ErrBusy, err, uerr)
	}
	return nil
}

// finish records how a run ended and tells the owner.
func (s *Service) finish(id, task string, o Outcome) {
	s.mu.Lock()
	rec, err := s.update(id, func(r *Record) {
		r.FinishedAt = s.d.Now()
		if o.Err != nil {
			r.Status, r.Note = StatusFailed, "The run did not finish: "+clip(strings.Join(strings.Fields(o.Err.Error()), " "), MaxNote)
			return
		}
		r.Status, r.Result = StatusDone, clip(strings.TrimSpace(o.Output), MaxResult)
	})
	s.mu.Unlock()
	if err != nil || s.d.Sender == nil {
		return
	}
	// The run's own context is gone by now, so the send gets its own deadline: a connector that hangs must not hold the
	// run's lane. A notice that cannot be sent is logged; the answer is still on the Reminders page.
	ctx, cancel := context.WithTimeout(context.Background(), sendTimeout)
	defer cancel()
	if err := s.d.Sender.Send(ctx, message(rec, task)); err != nil {
		logging.Warn("follow-up: the owner could not be told", "id", id, "error", err)
	}
}

func clip(s string, n int) string {
	if len(s) <= n {
		return s
	}
	end := n
	for end > 0 && s[end]&0xC0 == 0x80 {
		end--
	}
	return s[:end]
}

// message is what the owner is told when a follow-up ends. The core words it; the answer is the model's text, sent as plain text.
func message(r Record, task string) string {
	head := "Follow-up: " + clip(strings.Join(strings.Fields(task), " "), 120)
	if r.Status == StatusFailed {
		why := strings.TrimPrefix(r.Note, "The run did not finish: ")
		if why != "" {
			why = " " + why
		}
		return head + "\n\nIt could not be done this time." + why + "\nOpen the assistant for more."
	}
	if r.Result == "" {
		return head + "\n\nDone, with nothing to report."
	}
	return head + "\n\n" + r.Result
}
