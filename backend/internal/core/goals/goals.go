// Package goals holds the owner's standing goals: an outcome stated once, which the assistant works at over days (docs/PLANS/autonomy/standing-goals.md).
// A goal is a follow-up that reschedules itself. The core keeps the goal, its limits, its journal and the grants of the chat or screen that made it; the
// Reminders stack keeps only a timer and the goal's id. Each time the timer is due the service starts one unattended run (a tick). The run ends by calling
// the report tool; the service, never the model, applies the report: it clamps the next check, counts "no progress", decides when the goal is stuck or
// done, and tells the owner only when there is a finding, a question or a change of state.
package goals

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

// RefPrefix starts the timer ref of every goal, so the follow-up port can tell a goal's timer from a follow-up's.
const RefPrefix = "goal-"

// The limits (defaults the owner may change, docs/PLANS/autonomy/standing-goals.md D1 to D8).
const (
	// MaxLive is the most goals one workspace holds that are not finished (proposals included).
	MaxLive = 5
	// TicksPerDay is the most runs one goal gets in a day (UTC), however often its timer fires.
	TicksPerDay = 4
	// MinInterval and MaxInterval clamp how soon and how late the next check may be.
	MinInterval = time.Hour
	MaxInterval = 7 * 24 * time.Hour
	// DefaultDeadline and MaxDeadline bound how long a goal runs before it pauses and asks.
	DefaultDeadline = 30 * 24 * time.Hour
	MaxDeadline     = 90 * 24 * time.Hour
	// StuckAfter is how many ticks in a row without progress make a goal blocked.
	StuckAfter = 3
	// firstTick is how soon after it starts a goal is first worked at.
	firstTick = time.Minute
	// MaxJournal, MaxEntry and PromptEntries bound the journal kept and the part of it a tick is shown.
	MaxJournal    = 40
	MaxEntry      = 600
	PromptEntries = 8
	// MaxTitle and MaxText bound the owner's words.
	MaxTitle = 120
	MaxText  = 1000
	// MaxSteer bounds one steering note.
	MaxSteer = 500
	// MaxFinding and MaxFindings bound what one report carries.
	MaxFinding  = 300
	MaxFindings = 5
	// keepFinished is how many finished goals of a workspace are kept for the list.
	keepFinished = 10
	// sendTimeout bounds the notice to the owner.
	sendTimeout = 30 * time.Second
)

// Status is where a goal stands.
type Status string

// The statuses of a goal.
const (
	StatusProposed      Status = "proposed"        // the assistant suggested it; waits for the owner's one click
	StatusActive        Status = "active"          // waiting for its next check
	StatusRunning       Status = "running"         // a tick is under way
	StatusPaused        Status = "paused"          // the owner paused it, or its deadline passed
	StatusWaitingForYou Status = "waiting_for_you" // the assistant thinks it is done, or asked a question
	StatusBlocked       Status = "blocked"         // several checks without progress
	StatusAchieved      Status = "achieved"
	StatusAbandoned     Status = "abandoned"
	StatusDismissed     Status = "dismissed" // a proposal the owner declined
)

// Progress is what a tick reports.
type Progress string

// The progress values of a tick report.
const (
	ProgressNone          Progress = "none"
	ProgressSome          Progress = "some"
	ProgressDoneCandidate Progress = "done_candidate"
)

// The refusals. Each message is the sentence the owner or the assistant is told.
var (
	ErrInvalid  = errors.New("invalid goal")
	ErrTooMany  = fmt.Errorf("%w: this workspace already has %d goals in progress: finish or abandon one first", ErrInvalid, MaxLive)
	ErrNotFound = errors.New("no such goal")
	// ErrNotNow is the refusal of a change the goal's state does not allow (a typed transition error).
	ErrNotNow = errors.New("the goal is not in a state that allows that")
	// ErrBusy means the core could not take the run now; the timer asks again.
	ErrBusy = errors.New("the run could not be started now")
	// ErrGone is what a Runner answers when the workspace no longer exists.
	ErrGone = errors.New("the workspace is gone")
)

// Entry is one line of a goal's journal. Summary is model text for a tick (data, never an instruction) and the owner's own words for steering.
type Entry struct {
	At       time.Time `json:"at"`
	Kind     string    `json:"kind"` // tick | steer | state
	Progress Progress  `json:"progress,omitempty"`
	Summary  string    `json:"summary"`
	Findings []string  `json:"findings,omitempty"`
}

// The entry kinds.
const (
	KindTick  = "tick"
	KindSteer = "steer"
	KindState = "state"
)

// Goal is one standing goal.
type Goal struct {
	ID           string `json:"id"`
	Workspace    string `json:"workspace"`
	Title        string `json:"title"`
	Outcome      string `json:"outcome"`
	SuccessCheck string `json:"success_check,omitempty"`
	Constraints  string `json:"constraints,omitempty"`
	Status       Status `json:"status"`
	// EveryMinutes is how often the owner wants it looked at; the model may ask for a different time and is clamped.
	EveryMinutes int       `json:"every_minutes"`
	Deadline     time.Time `json:"deadline"`
	CreatedAt    time.Time `json:"created_at"`
	NextTickAt   time.Time `json:"next_tick_at,omitzero"`
	// Model, Tools and Scope are the grants of the chat or screen that made it: a tick gets these or fewer, never more.
	Model string              `json:"model,omitempty"`
	Tools []string            `json:"tools,omitempty"`
	Scope models.NetworkScope `json:"scope,omitempty"`
	// Day, TicksToday and NoProgress are the service's own counters.
	Day        string `json:"day,omitempty"`
	TicksToday int    `json:"ticks_today,omitempty"`
	NoProgress int    `json:"no_progress,omitempty"`
	// Question is what the assistant waits on the owner for; Note says why a goal is paused or blocked.
	Question string    `json:"question,omitempty"`
	Note     string    `json:"note,omitempty"`
	Updated  time.Time `json:"updated_at"`
	Journal  []Entry   `json:"journal,omitempty"`
}

// Request is what a goal is made from. Tools, Model and Scope are the grants the core read from the chat or screen.
type Request struct {
	Workspace    string
	Title        string
	Outcome      string
	SuccessCheck string
	Constraints  string
	Every        time.Duration
	Days         int
	Model        string
	Tools        []string
	Scope        models.NetworkScope
}

// Report is what a tick tells the service; Next is the time the assistant asked for, which the service clamps.
type Report struct {
	Progress Progress
	Summary  string
	Findings []string
	Question string
	Next     time.Duration
}

// Job is the run the core is asked to start.
type Job struct {
	ID        string
	Workspace string
	Goal      Goal
	Model     string
	Tools     []string
	Scope     models.NetworkScope
}

// Outcome is how a run ended: its final text, or the error.
type Outcome struct {
	Output string
	Err    error
}

// Store keeps the goals; Load and Save move the whole set, which is small.
type Store interface {
	Load() ([]Goal, error)
	Save([]Goal) error
}

// Timers is the Reminders stack's timer: a ref and a time, nothing else.
type Timers interface {
	Set(ctx context.Context, ref string, at time.Time) error
	Cancel(ctx context.Context, ref string) error
}

// Runner starts one unattended run. Run returns once the run is admitted; done is called once with how it ended.
type Runner interface {
	Run(ctx context.Context, job Job, done func(Outcome)) error
}

// Sender tells the owner, in plain text, on the owner's connectors.
type Sender interface {
	Send(ctx context.Context, text string) error
}

// Deps are what the service needs; Now defaults to time.Now.
type Deps struct {
	Store           Store
	Timers          Timers
	Runner          Runner
	Sender          Sender
	WorkspaceExists func(workspaceID string) bool
	Now             func() time.Time
}

// Service is the goal service.
type Service struct {
	d       Deps
	mu      sync.Mutex
	pending map[string]Report
}

// New builds the service. A goal left running by a restart cannot be resumed: it goes back to active (Resync sets its timer again), so no goal is left dead.
func New(d Deps) (*Service, error) {
	if d.Store == nil || d.Timers == nil || d.Runner == nil {
		return nil, errors.New("goals: a store, timers and a runner are required")
	}
	if d.Now == nil {
		d.Now = time.Now
	}
	s := &Service{d: d, pending: map[string]Report{}}
	gs, err := d.Store.Load()
	if err != nil {
		return nil, fmt.Errorf("failed to load goals: %w", err)
	}
	changed := false
	for i := range gs {
		if gs[i].Status == StatusRunning {
			gs[i].Status, gs[i].NextTickAt = StatusActive, d.Now().Add(firstTick)
			gs[i].Journal = addEntry(gs[i].Journal, Entry{At: d.Now(), Kind: KindState, Summary: "The service stopped during a check; it will look again soon."})
			changed = true
		}
	}
	if changed {
		if err := d.Store.Save(gs); err != nil {
			return nil, fmt.Errorf("failed to save goals: %w", err)
		}
	}
	return s, nil
}

// Resync sets the timer again of every active goal whose next check is already past. A timer that is there is only moved, so it is safe to call often;
// it brings back a timer the stack lost, and the one a restart consumed while the goal was running.
func (s *Service) Resync(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	gs, err := s.d.Store.Load()
	if err != nil {
		return err
	}
	now := s.d.Now()
	var errs []error
	for _, g := range gs {
		if g.Status == StatusActive && g.NextTickAt.Before(now) {
			errs = append(errs, s.d.Timers.Set(ctx, Ref(g.ID), now.Add(firstTick)))
		}
	}
	return errors.Join(errs...)
}

// resyncEvery is how often Run looks for a goal whose timer was lost; firstResync is the wait before the first look, so the stack is up.
const (
	resyncEvery = 10 * time.Minute
	firstResync = 20 * time.Second
)

// Run keeps the goals' timers from being lost until ctx ends (Constitution II.2/II.14): one look soon after start, then one every few minutes. It is
// the goals' only background work.
func (s *Service) Run(ctx context.Context) {
	wait := firstResync
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(wait):
		}
		if err := s.Resync(ctx); err != nil {
			logging.Warn("goals: a timer could not be set again", "error", err)
		}
		wait = resyncEvery
	}
}

// Ref is the timer ref of a goal.
func Ref(id string) string { return RefPrefix + id }

// IDOf is the goal id of a timer ref, and whether the ref is a goal's.
func IDOf(ref string) (string, bool) { return strings.CutPrefix(ref, RefPrefix) }

func newID() string {
	b := make([]byte, 8)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

func clip(s string, n int) string {
	s = strings.TrimSpace(s)
	if len(s) <= n {
		return s
	}
	end := n
	for end > 0 && s[end]&0xC0 == 0x80 {
		end--
	}
	return s[:end]
}

// oneLine collapses white space, for a title or a summary that must stay on a line.
func oneLine(s string, n int) string { return clip(strings.Join(strings.Fields(s), " "), n) }

func addEntry(j []Entry, e Entry) []Entry {
	e.Summary = clip(e.Summary, MaxEntry)
	j = append(j, e)
	if len(j) > MaxJournal {
		j = j[len(j)-MaxJournal:]
	}
	return j
}

// grantTools is the grants without the tools a goal's own run must never have (depth 1, D7), in a stable order. notify_user is left out
// too: the service, not the run, decides when the owner is told (only for a finding, a question, a done candidate, a block or a deadline).
func grantTools(tools []string) []string {
	out := slices.DeleteFunc(slices.Clone(tools), func(t string) bool {
		return t == models.ToolScheduleFollowUp || t == models.ToolProposeGoal || t == models.ToolReportGoalProgress || t == models.ToolNotifyUser
	})
	slices.Sort(out)
	return slices.Compact(out)
}

// Live is whether a goal still counts against the limit: anything not finished.
func Live(st Status) bool {
	switch st {
	case StatusAchieved, StatusAbandoned, StatusDismissed:
		return false
	}
	return true
}

// check validates a request and returns the goal's fixed parts, trimmed.
func check(q Request, now time.Time) (Goal, error) {
	g := Goal{Workspace: q.Workspace, Title: oneLine(q.Title, MaxTitle), Outcome: clip(q.Outcome, MaxText),
		SuccessCheck: clip(q.SuccessCheck, MaxText), Constraints: clip(q.Constraints, MaxText)}
	switch {
	case g.Workspace == "":
		return Goal{}, fmt.Errorf("%w: a goal belongs to a workspace", ErrInvalid)
	case g.Outcome == "":
		return Goal{}, fmt.Errorf("%w: say what you want to end up true", ErrInvalid)
	case len(q.Outcome) > MaxText || len(q.SuccessCheck) > MaxText || len(q.Constraints) > MaxText:
		return Goal{}, fmt.Errorf("%w: each part can be at most %d characters", ErrInvalid, MaxText)
	case len(q.Tools) == 0:
		return Goal{}, fmt.Errorf("%w: no tools are available for a goal here", ErrInvalid)
	}
	if g.Title == "" {
		g.Title = oneLine(g.Outcome, MaxTitle)
	}
	g.EveryMinutes = int(clampInterval(q.Every, 24*time.Hour) / time.Minute)
	days := time.Duration(q.Days) * 24 * time.Hour
	if days <= 0 {
		days = DefaultDeadline
	}
	g.Deadline = now.Add(min(days, MaxDeadline)).UTC()
	g.Tools, g.Model, g.Scope = grantTools(q.Tools), q.Model, q.Scope
	if len(g.Tools) == 0 {
		return Goal{}, fmt.Errorf("%w: no tools are available for a goal here", ErrInvalid)
	}
	return g, nil
}

// clampInterval is d held between MinInterval and MaxInterval; zero or less means fallback.
func clampInterval(d, fallback time.Duration) time.Duration {
	if d <= 0 {
		d = fallback
	}
	return max(MinInterval, min(d, MaxInterval))
}

// add makes a goal in the given first status. Caller holds no lock.
func (s *Service) add(ctx context.Context, q Request, st Status) (Goal, error) {
	now := s.d.Now()
	g, err := check(q, now)
	if err != nil {
		return Goal{}, err
	}
	if s.d.WorkspaceExists != nil && !s.d.WorkspaceExists(q.Workspace) {
		return Goal{}, fmt.Errorf("%w: there is no workspace %q", ErrInvalid, q.Workspace)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.d.Store.Load()
	if err != nil {
		return Goal{}, err
	}
	if liveIn(all, q.Workspace) >= MaxLive {
		return Goal{}, ErrTooMany
	}
	g.ID, g.Status, g.CreatedAt, g.Updated = newID(), st, now.UTC(), now.UTC()
	if st == StatusActive {
		g.NextTickAt = now.Add(firstTick).UTC()
	}
	if err := s.d.Store.Save(trim(append(all, g))); err != nil {
		return Goal{}, err
	}
	if st == StatusActive {
		if err := s.d.Timers.Set(ctx, Ref(g.ID), g.NextTickAt); err != nil {
			s.drop(g.ID)
			return Goal{}, fmt.Errorf("the timer could not be set: %w", err)
		}
	}
	return g, nil
}

func liveIn(all []Goal, workspace string) int {
	n := 0
	for _, g := range all {
		if g.Workspace == workspace && Live(g.Status) {
			n++
		}
	}
	return n
}

// Create starts a goal the owner made.
func (s *Service) Create(ctx context.Context, q Request) (Goal, error) {
	return s.add(ctx, q, StatusActive)
}

// Propose keeps a goal the assistant suggested. It does nothing until the owner approves it (D3).
func (s *Service) Propose(ctx context.Context, q Request) (Goal, error) {
	return s.add(ctx, q, StatusProposed)
}

// drop removes a goal that never became real. Caller holds the lock.
func (s *Service) drop(id string) {
	all, err := s.d.Store.Load()
	if err != nil {
		return
	}
	_ = s.d.Store.Save(slices.DeleteFunc(all, func(g Goal) bool { return g.ID == id }))
}

// trim keeps every live goal and the newest keepFinished finished ones of each workspace.
func trim(all []Goal) []Goal {
	seen := map[string]int{}
	slices.SortStableFunc(all, func(a, b Goal) int { return b.CreatedAt.Compare(a.CreatedAt) })
	out := all[:0:0]
	for _, g := range all {
		if Live(g.Status) {
			out = append(out, g)
			continue
		}
		if seen[g.Workspace]++; seen[g.Workspace] <= keepFinished {
			out = append(out, g)
		}
	}
	return out
}

// update changes one goal and saves it. Caller holds the lock.
func (s *Service) update(id string, apply func(*Goal) error) (Goal, error) {
	all, err := s.d.Store.Load()
	if err != nil {
		return Goal{}, err
	}
	i := slices.IndexFunc(all, func(g Goal) bool { return g.ID == id })
	if i < 0 {
		return Goal{}, ErrNotFound
	}
	if err := apply(&all[i]); err != nil {
		return Goal{}, err
	}
	all[i].Updated = s.d.Now().UTC()
	if err := s.d.Store.Save(all); err != nil {
		return Goal{}, err
	}
	return all[i], nil
}

// Get returns one goal.
func (s *Service) Get(_ context.Context, id string) (Goal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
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

// ListAll returns every goal: those waiting on the owner first, then the other live ones by next check, then the finished, newest first.
func (s *Service) ListAll(_ context.Context) ([]Goal, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	all, err := s.d.Store.Load()
	if err != nil {
		return nil, err
	}
	slices.SortStableFunc(all, compare)
	return all, nil
}

func rank(g Goal) int {
	switch {
	case g.Status == StatusProposed || g.Status == StatusWaitingForYou || g.Status == StatusBlocked:
		return 0
	case Live(g.Status):
		return 1
	}
	return 2
}

func compare(a, b Goal) int {
	if ra, rb := rank(a), rank(b); ra != rb {
		return ra - rb
	}
	if rank(a) == 1 {
		return a.NextTickAt.Compare(b.NextTickAt)
	}
	return b.CreatedAt.Compare(a.CreatedAt)
}
