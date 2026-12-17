package followup

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

type memStore struct {
	mu   sync.Mutex
	recs []Record
}

func (m *memStore) Load() ([]Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Record(nil), m.recs...), nil
}

func (m *memStore) Save(r []Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recs = append([]Record(nil), r...)
	return nil
}

type fakeTimers struct {
	mu      sync.Mutex
	set     map[string]time.Time
	failSet error
}

func (f *fakeTimers) Set(_ context.Context, ref string, at time.Time) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failSet != nil {
		return f.failSet
	}
	if f.set == nil {
		f.set = map[string]time.Time{}
	}
	f.set[ref] = at
	return nil
}

func (f *fakeTimers) Cancel(_ context.Context, ref string) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	delete(f.set, ref)
	return nil
}

func (f *fakeTimers) has(ref string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	_, ok := f.set[ref]
	return ok
}

type fakeRunner struct {
	jobs    []Job
	done    func(Outcome)
	admitEr error
}

func (r *fakeRunner) Run(_ context.Context, j Job, done func(Outcome)) error {
	if r.admitEr != nil {
		return r.admitEr
	}
	r.jobs = append(r.jobs, j)
	r.done = done
	return nil
}

type fakeSender struct {
	sent        []string
	hadDeadline bool
}

func (s *fakeSender) Send(ctx context.Context, text string) error {
	_, s.hadDeadline = ctx.Deadline()
	s.sent = append(s.sent, text)
	return nil
}

type rig struct {
	svc    *Service
	store  *memStore
	timers *fakeTimers
	run    *fakeRunner
	send   *fakeSender
	now    time.Time
}

func newRig(t *testing.T) *rig {
	t.Helper()
	r := &rig{store: &memStore{}, timers: &fakeTimers{}, run: &fakeRunner{}, send: &fakeSender{}, now: time.Date(2026, 12, 5, 10, 0, 0, 0, time.UTC)}
	svc, err := New(Deps{Store: r.store, Timers: r.timers, Runner: r.run, Sender: r.send, Now: func() time.Time { return r.now }})
	if err != nil {
		t.Fatal(err)
	}
	r.svc = svc
	return r
}

func (r *rig) req(task string, in time.Duration) Request {
	return Request{Workspace: "ws1", Task: task, At: r.now.Add(in), Model: "m1", Tools: []string{"internet_search", "read_file"}, Scope: models.NetworkScopeInherit}
}

func TestScheduleHoldsTheTaskAndOnlyAnIDGoesToTheTimer(t *testing.T) {
	r := newRig(t)
	rec, err := r.svc.Schedule(context.Background(), r.req("check whether the parcel shipped", 2*time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	if rec.Status != StatusOpen || !strings.HasPrefix(rec.ID, "fu-") || len(rec.ID) > 40 {
		t.Fatalf("record %+v", rec)
	}
	if !r.timers.has(rec.ID) {
		t.Fatal("no timer was set for the id")
	}
	for ref := range r.timers.set {
		if strings.Contains(ref, "parcel") {
			t.Fatalf("the task text reached the timer: %q", ref)
		}
	}
}

func TestScheduleLimits(t *testing.T) {
	cases := []struct {
		name string
		mut  func(*Request, *rig)
		want error
	}{
		{"too soon", func(q *Request, r *rig) { q.At = r.now.Add(5 * time.Minute) }, ErrTooSoon},
		{"too far", func(q *Request, r *rig) { q.At = r.now.Add(31 * 24 * time.Hour) }, ErrTooFar},
		{"no task", func(q *Request, _ *rig) { q.Task = "  " }, ErrInvalid},
		{"no workspace", func(q *Request, _ *rig) { q.Workspace = "" }, ErrInvalid},
		{"task too long", func(q *Request, _ *rig) { q.Task = strings.Repeat("x", MaxTask+1) }, ErrInvalid},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r := newRig(t)
			q := r.req("look again", 2*time.Hour)
			c.mut(&q, r)
			if _, err := r.svc.Schedule(context.Background(), q); !errors.Is(err, c.want) {
				t.Fatalf("got %v, want %v", err, c.want)
			}
		})
	}
}

// The tool turns in_minutes into a time from its own clock a moment before Schedule checks it, and a "when" is given to the
// minute, so a request for the minimum itself (found live on vertex, v0.183.1) must not be refused for being a little short.
func TestTheMinimumItselfIsAccepted(t *testing.T) {
	for _, short := range []time.Duration{time.Millisecond, 20 * time.Second, aheadGrace} {
		r := newRig(t)
		q := r.req("look again", MinAhead-short)
		if _, err := r.svc.Schedule(context.Background(), q); err != nil {
			t.Fatalf("%v short of the minimum: %v", short, err)
		}
	}
	for _, short := range []time.Duration{aheadGrace + time.Second, 10 * time.Minute} {
		r := newRig(t)
		if _, err := r.svc.Schedule(context.Background(), r.req("look again", MinAhead-short)); !errors.Is(err, ErrTooSoon) {
			t.Fatalf("%v short of the minimum: got %v, want ErrTooSoon", short, err)
		}
	}
}

func TestAtMostTenOpenPerWorkspace(t *testing.T) {
	r := newRig(t)
	for i := range MaxOpen {
		if _, err := r.svc.Schedule(context.Background(), r.req("task", time.Duration(2+i)*time.Hour)); err != nil {
			t.Fatalf("follow-up %d: %v", i, err)
		}
	}
	if _, err := r.svc.Schedule(context.Background(), r.req("one more", 20*time.Hour)); !errors.Is(err, ErrTooMany) {
		t.Fatalf("got %v, want ErrTooMany", err)
	}
	other := r.req("elsewhere", 3*time.Hour)
	other.Workspace = "ws2"
	if _, err := r.svc.Schedule(context.Background(), other); err != nil {
		t.Fatalf("another workspace is counted on its own: %v", err)
	}
}

func TestAFailedTimerLeavesNoFollowUpBehind(t *testing.T) {
	r := newRig(t)
	r.timers.failSet = errors.New("stack off")
	if _, err := r.svc.Schedule(context.Background(), r.req("task", 2*time.Hour)); err == nil {
		t.Fatal("scheduling succeeded with no timer")
	}
	if got, _ := r.svc.List(context.Background(), "ws1"); len(got) != 0 {
		t.Fatalf("left behind: %+v", got)
	}
}

func TestFireRunsTheTaskWithTheGrantsOfTheChatOnce(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("check the parcel", time.Hour))
	r.now = r.now.Add(time.Hour + time.Minute)
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.run.jobs) != 1 {
		t.Fatalf("jobs = %d", len(r.run.jobs))
	}
	j := r.run.jobs[0]
	if j.Workspace != "ws1" || j.Model != "m1" || strings.Join(j.Tools, ",") != "internet_search,read_file" || j.Task != "check the parcel" {
		t.Fatalf("job %+v", j)
	}
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatalf("a second fire of the same timer: %v", err)
	}
	if len(r.run.jobs) != 1 {
		t.Fatalf("the same follow-up ran %d times", len(r.run.jobs))
	}
}

func TestFollowUpRunCannotScheduleAFollowUp(t *testing.T) {
	r := newRig(t)
	q := r.req("task", time.Hour)
	q.Tools = []string{"internet_search", "schedule_followup"}
	rec, _ := r.svc.Schedule(context.Background(), q)
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	for _, tool := range r.run.jobs[0].Tools {
		if tool == "schedule_followup" {
			t.Fatal("a follow-up run was given the tool that makes follow-ups (depth is 1)")
		}
	}
}

func TestLateByHalfADayIsMissedNotRun(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour + MaxLate + time.Minute)
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.run.jobs) != 0 {
		t.Fatal("a follow-up more than 12 hours late was run")
	}
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if got.Status != StatusMissed {
		t.Fatalf("status %s", got.Status)
	}
}

func TestACancelledFollowUpNeverRunsEvenIfTheStackCancelFailed(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	if err := r.svc.Cancel(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	r.now = r.now.Add(2 * time.Hour)
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.run.jobs) != 0 {
		t.Fatal("a cancelled follow-up ran")
	}
	if r.timers.has(rec.ID) {
		t.Fatal("the timer of a cancelled follow-up was kept")
	}
}

func TestUnknownIDIsNotFound(t *testing.T) {
	r := newRig(t)
	if err := r.svc.Fire(context.Background(), "fu-nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("got %v, want ErrNotFound", err)
	}
}

func TestFullLaneMeansTheStackAsksAgain(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	r.run.admitEr = errors.New("lane full")
	if err := r.svc.Fire(context.Background(), rec.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("got %v, want ErrBusy", err)
	}
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if got.Status != StatusOpen {
		t.Fatalf("status %s, want open so the next ask can run it", got.Status)
	}
	r.run.admitEr = nil
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatal(err)
	}
	if len(r.run.jobs) != 1 {
		t.Fatal("did not run on the second ask")
	}
}

func TestAGoneWorkspaceFailsTheFollowUpInsteadOfRetryingForever(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	r.run.admitEr = ErrGone
	if err := r.svc.Fire(context.Background(), rec.ID); err != nil {
		t.Fatalf("got %v, want nil so the timer is dropped", err)
	}
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if got.Status != StatusFailed || got.Note == "" {
		t.Fatalf("record %+v", got)
	}
}

func TestTheAnswerIsKeptAndSentToTheOwner(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("check the parcel", time.Hour))
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	r.run.done(Outcome{Output: "It shipped on Friday."})
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if got.Status != StatusDone || got.Result != "It shipped on Friday." {
		t.Fatalf("record %+v", got)
	}
	if len(r.send.sent) != 1 || !strings.Contains(r.send.sent[0], "It shipped on Friday.") || !strings.Contains(r.send.sent[0], "check the parcel") {
		t.Fatalf("sent %q", r.send.sent)
	}
}

func TestAFailedRunIsRecordedAndTheOwnerIsTold(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	r.run.done(Outcome{Err: errors.New("model offline")})
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if got.Status != StatusFailed {
		t.Fatalf("status %s", got.Status)
	}
	if len(r.send.sent) != 1 {
		t.Fatalf("the owner was not told: %q", r.send.sent)
	}
}

func TestAFailedRunKeepsWhyItFailedOnTheRecord(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	r.run.done(Outcome{Err: errors.New("model offline\n" + strings.Repeat("x", 2*MaxNote))})
	got, _ := r.svc.Get(context.Background(), rec.ID)
	if !strings.Contains(got.Note, "The run did not finish") || !strings.Contains(got.Note, "model offline") {
		t.Fatalf("note %q", got.Note)
	}
	if strings.Contains(got.Note, "\n") || len(got.Note) > MaxNote+64 {
		t.Fatalf("note is not one short line: %d bytes", len(got.Note))
	}
}

func TestTheOwnerIsToldWhyAFollowUpFailedAndTheSendIsBounded(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	r.run.done(Outcome{Err: errors.New("model offline")})
	if len(r.send.sent) != 1 || !strings.Contains(r.send.sent[0], "model offline") {
		t.Fatalf("the notice must carry the cause: %q", r.send.sent)
	}
	if !r.send.hadDeadline {
		t.Fatal("the send to the owner has no deadline: a hung connector would hold the run's lane")
	}
}

func TestAFollowUpForAWorkspaceThatDoesNotExistIsRefusedWhenMade(t *testing.T) {
	r := newRig(t)
	r.svc.d.WorkspaceExists = func(ws string) bool { return ws != "ws1" }
	_, err := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	if !errors.Is(err, ErrInvalid) {
		t.Fatalf("err %v", err)
	}
	if len(r.timers.set) != 0 {
		t.Fatal("a timer was set for a follow-up that was refused")
	}
}

func TestARunLeftRunningByARestartIsMarkedFailed(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	svc2, err := New(Deps{Store: r.store, Timers: r.timers, Runner: r.run, Sender: r.send, Now: func() time.Time { return r.now }})
	if err != nil {
		t.Fatal(err)
	}
	got, _ := svc2.Get(context.Background(), rec.ID)
	if got.Status != StatusFailed || got.Note == "" {
		t.Fatalf("record after restart %+v", got)
	}
}

func TestSnoozeMovesTheTimerAndKeepsTheLimits(t *testing.T) {
	r := newRig(t)
	rec, _ := r.svc.Schedule(context.Background(), r.req("task", time.Hour))
	moved, err := r.svc.Snooze(context.Background(), rec.ID, 3*time.Hour)
	if err != nil {
		t.Fatal(err)
	}
	if !moved.DueAt.Equal(rec.DueAt.Add(3*time.Hour)) || !r.timers.set[rec.ID].Equal(moved.DueAt) {
		t.Fatalf("moved %v, timer %v", moved.DueAt, r.timers.set[rec.ID])
	}
	if _, err := r.svc.Snooze(context.Background(), rec.ID, 40*24*time.Hour); !errors.Is(err, ErrTooFar) {
		t.Fatalf("got %v, want ErrTooFar", err)
	}
}

func TestListShowsOpenFirstThenRecentFinished(t *testing.T) {
	r := newRig(t)
	a, _ := r.svc.Schedule(context.Background(), r.req("a", 2*time.Hour))
	b, _ := r.svc.Schedule(context.Background(), r.req("b", time.Hour))
	_ = r.svc.Cancel(context.Background(), a.ID)
	got, _ := r.svc.List(context.Background(), "ws1")
	if len(got) != 2 || got[0].ID != b.ID || got[1].ID != a.ID {
		t.Fatalf("list %+v", got)
	}
}

func TestAFollowUpRunIsNotGivenTheToolThatMessagesTheOwner(t *testing.T) {
	// The service sends the run's answer to the owner itself; a run that also messaged the owner sent twice, or was
	// stopped by the approval guardrail and reported that as its answer.
	r := newRig(t)
	q := r.req("task", time.Hour)
	q.Tools = []string{"internet_search", models.ToolNotifyUser}
	rec, _ := r.svc.Schedule(context.Background(), q)
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), rec.ID)
	if got := strings.Join(r.run.jobs[0].Tools, ","); got != "internet_search" {
		t.Fatalf("tools = %q", got)
	}
}

// finishedRig holds one follow-up of each kind: open, running, done, cancelled.
func finishedRig(t *testing.T) (*rig, map[Status]string) {
	t.Helper()
	r := newRig(t)
	ctx := context.Background()
	ids := map[Status]string{}
	for _, s := range []Status{StatusDone, StatusCancelled, StatusRunning, StatusOpen} {
		rec, err := r.svc.Schedule(ctx, r.req("task "+string(s), time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		ids[s] = rec.ID
	}
	_ = r.svc.Cancel(ctx, ids[StatusCancelled])
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(ctx, ids[StatusDone])
	r.run.done(Outcome{Output: "found it"})
	_ = r.svc.Fire(ctx, ids[StatusRunning])
	return r, ids
}

func TestDeleteRemovesAFinishedFollowUpOnly(t *testing.T) {
	r, ids := finishedRig(t)
	ctx := context.Background()
	if err := r.svc.Delete(ctx, ids[StatusDone]); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Get(ctx, ids[StatusDone]); !errors.Is(err, ErrNotFound) {
		t.Fatalf("a deleted follow-up is still there: %v", err)
	}
	for _, s := range []Status{StatusOpen, StatusRunning} {
		if err := r.svc.Delete(ctx, ids[s]); !errors.Is(err, ErrNotFinished) {
			t.Fatalf("delete of a %s follow-up: got %v, want ErrNotFinished", s, err)
		}
	}
	if err := r.svc.Delete(ctx, "fu-nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown id: %v", err)
	}
}

func TestClearFinishedKeepsTheWaitingAndRunningOnes(t *testing.T) {
	r, ids := finishedRig(t)
	ctx := context.Background()
	n, err := r.svc.ClearFinished(ctx)
	if err != nil || n != 2 {
		t.Fatalf("cleared %d, %v; want 2", n, err)
	}
	recs, _ := r.svc.ListAll(ctx)
	got := map[string]bool{}
	for _, rec := range recs {
		got[rec.ID] = true
	}
	if len(recs) != 2 || !got[ids[StatusOpen]] || !got[ids[StatusRunning]] {
		t.Fatalf("left %+v", recs)
	}
}
