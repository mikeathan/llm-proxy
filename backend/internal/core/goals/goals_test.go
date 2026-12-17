package goals

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"llm-proxy/models"
)

type memStore struct{ gs []Goal }

func (m *memStore) Load() ([]Goal, error) { return slices.Clone(m.gs), nil }
func (m *memStore) Save(gs []Goal) error  { m.gs = slices.Clone(gs); return nil }

type fakeTimers struct{ at map[string]time.Time }

func (f *fakeTimers) Set(_ context.Context, ref string, at time.Time) error {
	f.at[ref] = at
	return nil
}
func (f *fakeTimers) Cancel(_ context.Context, ref string) error { delete(f.at, ref); return nil }

type fakeRunner struct {
	jobs []Job
	done func(Outcome)
	err  error
}

func (r *fakeRunner) Run(_ context.Context, j Job, done func(Outcome)) error {
	if r.err != nil {
		return r.err
	}
	r.jobs, r.done = append(r.jobs, j), done
	return nil
}

type fakeSender struct{ sent []string }

func (f *fakeSender) Send(_ context.Context, text string) error {
	f.sent = append(f.sent, text)
	return nil
}

type rig struct {
	t      *testing.T
	svc    *Service
	store  *memStore
	timers *fakeTimers
	run    *fakeRunner
	send   *fakeSender
	now    time.Time
}

var start = time.Date(2026, 12, 14, 9, 0, 0, 0, time.UTC)

func newRig(t *testing.T) *rig {
	r := &rig{t: t, store: &memStore{}, timers: &fakeTimers{at: map[string]time.Time{}}, run: &fakeRunner{}, send: &fakeSender{}, now: start}
	r.svc = r.build()
	return r
}

func (r *rig) build() *Service {
	s, err := New(Deps{Store: r.store, Timers: r.timers, Runner: r.run, Sender: r.send, Now: func() time.Time { return r.now },
		WorkspaceExists: func(id string) bool { return id != "gone" }})
	if err != nil {
		r.t.Fatal(err)
	}
	return s
}

func req() Request {
	return Request{Workspace: "ws", Title: "Flat hunt", Outcome: "Find a flat under 1200", Tools: []string{"internet_search", "read_file"}, Every: 6 * time.Hour}
}

func (r *rig) goal() Goal {
	g, err := r.svc.Create(context.Background(), req())
	if err != nil {
		r.t.Fatal(err)
	}
	return g
}

// tick fires the goal's timer, lets the run report (if rep is set) and end with out.
func (r *rig) tick(id string, rep *Report, out Outcome) {
	r.t.Helper()
	r.now = r.now.Add(7 * time.Hour)
	if err := r.svc.Fire(context.Background(), id); err != nil {
		r.t.Fatalf("fire: %v", err)
	}
	if rep != nil {
		if err := r.svc.Report(id, *rep); err != nil {
			r.t.Fatalf("report: %v", err)
		}
	}
	r.run.done(out)
}

func (r *rig) get(id string) Goal {
	g, err := r.svc.Get(context.Background(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	return g
}

func TestCreate_StartsActiveWithATimerAndNeverGrantsGoalOrFollowUpTools(t *testing.T) {
	r := newRig(t)
	q := req()
	// notify_user too: the service tells the owner only for a finding, a question, a done candidate, a block or a deadline (SPEC-011 §2.12),
	// so a check that could message the owner itself would get round it.
	q.Tools = []string{"read_file", models.ToolScheduleFollowUp, models.ToolProposeGoal, models.ToolReportGoalProgress, models.ToolNotifyUser, "read_file"}
	g, err := r.svc.Create(context.Background(), q)
	if err != nil {
		t.Fatal(err)
	}
	if g.Status != StatusActive || !r.timers.at[Ref(g.ID)].Equal(start.Add(firstTick)) {
		t.Errorf("status %s, timer %v", g.Status, r.timers.at)
	}
	if !slices.Equal(g.Tools, []string{"read_file"}) {
		t.Errorf("tools: %v", g.Tools)
	}
	if want := start.Add(DefaultDeadline); !g.Deadline.Equal(want) || g.EveryMinutes != 360 {
		t.Errorf("deadline %v every %d", g.Deadline, g.EveryMinutes)
	}
}

func TestCreate_Refusals(t *testing.T) {
	r := newRig(t)
	for name, mutate := range map[string]func(*Request){
		"no outcome":      func(q *Request) { q.Outcome = "  " },
		"no workspace":    func(q *Request) { q.Workspace = "" },
		"no tools":        func(q *Request) { q.Tools = nil },
		"only goal tools": func(q *Request) { q.Tools = []string{models.ToolProposeGoal} },
		"gone":            func(q *Request) { q.Workspace = "gone" },
		"too long":        func(q *Request) { q.Outcome = strings.Repeat("a", MaxText+1) },
	} {
		q := req()
		mutate(&q)
		if _, err := r.svc.Create(context.Background(), q); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: %v", name, err)
		}
	}
	for range MaxLive {
		r.goal()
	}
	if _, err := r.svc.Create(context.Background(), req()); !errors.Is(err, ErrTooMany) {
		t.Errorf("the sixth goal: %v", err)
	}
}

func TestIntervalsAreClamped(t *testing.T) {
	r := newRig(t)
	q := req()
	q.Every = time.Minute
	g, _ := r.svc.Create(context.Background(), q)
	if g.EveryMinutes != 60 {
		t.Errorf("too often: %d", g.EveryMinutes)
	}
	q.Every = 400 * 24 * time.Hour
	if g, _ = r.svc.Create(context.Background(), q); g.EveryMinutes != 7*24*60 {
		t.Errorf("too rarely: %d", g.EveryMinutes)
	}
	q.Days = 400
	if g, _ = r.svc.Create(context.Background(), q); !g.Deadline.Equal(start.Add(MaxDeadline)) {
		t.Errorf("deadline: %v", g.Deadline)
	}
}

func TestProposal_DoesNothingUntilApproved(t *testing.T) {
	r := newRig(t)
	p, err := r.svc.Propose(context.Background(), req())
	if err != nil || p.Status != StatusProposed || len(r.timers.at) != 0 {
		t.Fatalf("proposal %v %v timers %v", p.Status, err, r.timers.at)
	}
	if err := r.svc.Fire(context.Background(), p.ID); err != nil || len(r.run.jobs) != 0 {
		t.Errorf("a proposal must not run: %v %d", err, len(r.run.jobs))
	}
	g, err := r.svc.Do(context.Background(), p.ID, ActionApprove)
	if err != nil || g.Status != StatusActive || r.timers.at[Ref(p.ID)].IsZero() {
		t.Errorf("approve: %v %v", g.Status, err)
	}
	d, _ := r.svc.Propose(context.Background(), req())
	if g, err = r.svc.Do(context.Background(), d.ID, ActionDismiss); err != nil || g.Status != StatusDismissed {
		t.Errorf("dismiss: %v %v", g.Status, err)
	}
}

func TestDo_OnlyTheTableMovesAreAllowed(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	for _, a := range []Action{ActionResume, ActionConfirm, ActionReopen, ActionApprove, ActionDismiss} {
		if _, err := r.svc.Do(context.Background(), g.ID, a); !errors.Is(err, ErrNotNow) {
			t.Errorf("%s on an active goal: %v", a, err)
		}
	}
	if _, err := r.svc.Do(context.Background(), g.ID, "fly"); !errors.Is(err, ErrInvalid) {
		t.Errorf("unknown action: %v", err)
	}
	if _, err := r.svc.Do(context.Background(), "nope", ActionPause); !errors.Is(err, ErrNotFound) {
		t.Errorf("unknown goal: %v", err)
	}
	if p, err := r.svc.Do(context.Background(), g.ID, ActionPause); err != nil || p.Status != StatusPaused {
		t.Fatalf("pause: %v %v", p.Status, err)
	}
	if _, ok := r.timers.at[Ref(g.ID)]; ok {
		t.Error("a paused goal keeps no timer")
	}
	if a, err := r.svc.Do(context.Background(), g.ID, ActionResume); err != nil || a.Status != StatusActive || r.timers.at[Ref(g.ID)].IsZero() {
		t.Errorf("resume: %v %v", a.Status, err)
	}
	if a, err := r.svc.Do(context.Background(), g.ID, ActionAbandon); err != nil || a.Status != StatusAbandoned {
		t.Errorf("abandon: %v %v", a.Status, err)
	}
	if _, err := r.svc.Do(context.Background(), g.ID, ActionResume); !errors.Is(err, ErrNotNow) {
		t.Errorf("an abandoned goal stays: %v", err)
	}
}

func TestTicks_JournalGrowsNextCheckIsClampedAndOnlyFindingsAreNotified(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.tick(g.ID, &Report{Progress: ProgressSome, Summary: "Found two flats.", Findings: []string{"Flat A 1100", "Flat B 1180"}, Next: time.Minute}, Outcome{})
	got := r.get(g.ID)
	if got.Status != StatusActive || len(got.Journal) != 1 || len(r.send.sent) != 1 {
		t.Fatalf("after tick 1: %s journal %d notices %d", got.Status, len(got.Journal), len(r.send.sent))
	}
	if want := r.now.Add(MinInterval); !got.NextTickAt.Equal(want) || !r.timers.at[Ref(g.ID)].Equal(want) {
		t.Errorf("next %v timer %v, want %v", got.NextTickAt, r.timers.at[Ref(g.ID)], want)
	}
	if !strings.Contains(r.send.sent[0], "Flat A 1100") || !strings.HasPrefix(r.send.sent[0], "Goal: Flat hunt") {
		t.Errorf("notice: %q", r.send.sent[0])
	}
	r.tick(g.ID, &Report{Progress: ProgressNone, Summary: "Nothing new.", Next: 5000 * time.Hour}, Outcome{})
	got = r.get(g.ID)
	if len(r.send.sent) != 1 {
		t.Errorf("nothing new is never a notice: %v", r.send.sent)
	}
	if want := r.now.Add(MaxInterval); !got.NextTickAt.Equal(want) {
		t.Errorf("a far ask is held at the longest: %v want %v", got.NextTickAt, want)
	}
	if !strings.Contains(r.run.jobs[1].Goal.Journal[0].Summary, "Found two flats") {
		t.Errorf("the next run is shown the journal: %+v", r.run.jobs[1].Goal.Journal)
	}
}

func TestTicks_ARunThatNeverReportsOrFailsCountsAsNoProgress(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.tick(g.ID, nil, Outcome{Output: "I looked at three sites."})
	if e := r.get(g.ID).Journal[0]; e.Progress != ProgressNone || e.Summary != "I looked at three sites." {
		t.Errorf("no report: %+v", e)
	}
	r.tick(g.ID, nil, Outcome{Err: errors.New("model offline")})
	if e := r.get(g.ID).Journal[1]; !strings.Contains(e.Summary, "did not finish") || !strings.Contains(e.Summary, "model offline") {
		t.Errorf("failed run: %+v", e)
	}
}

func TestStuck_ThreeTicksWithoutProgressBlockTheGoalWithOneNotice(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	for range StuckAfter {
		r.tick(g.ID, &Report{Progress: ProgressNone, Summary: "No change."}, Outcome{})
	}
	got := r.get(g.ID)
	if got.Status != StatusBlocked || len(r.send.sent) != 1 || !got.NextTickAt.IsZero() {
		t.Fatalf("status %s notices %d next %v", got.Status, len(r.send.sent), got.NextTickAt)
	}
	if err := r.svc.Fire(context.Background(), g.ID); err != nil || len(r.run.jobs) != StuckAfter {
		t.Errorf("a blocked goal does not run again: %v", err)
	}
	got, err := r.svc.Steer(context.Background(), g.ID, "Try district Y as well")
	if err != nil || got.Status != StatusActive || got.NoProgress != 0 || r.timers.at[Ref(g.ID)].IsZero() {
		t.Errorf("steering answers a blocked goal: %v %v", got.Status, err)
	}
	if last := got.Journal[len(got.Journal)-1]; last.Kind != KindSteer || last.Summary != "Try district Y as well" {
		t.Errorf("the owner's words are kept as they are: %+v", last)
	}
}

func TestProgressResetsTheStuckCount(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.tick(g.ID, &Report{Progress: ProgressNone, Summary: "a"}, Outcome{})
	r.tick(g.ID, &Report{Progress: ProgressNone, Summary: "b"}, Outcome{})
	r.tick(g.ID, &Report{Progress: ProgressSome, Summary: "c"}, Outcome{})
	r.tick(g.ID, &Report{Progress: ProgressNone, Summary: "d"}, Outcome{})
	if got := r.get(g.ID); got.Status != StatusActive || got.NoProgress != 1 {
		t.Errorf("%s %d", got.Status, got.NoProgress)
	}
}

func TestDone_WaitsForTheOwnerWhoConfirmsOrReopens(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.tick(g.ID, &Report{Progress: ProgressDoneCandidate, Summary: "Flat A fits."}, Outcome{})
	got := r.get(g.ID)
	if got.Status != StatusWaitingForYou || len(r.send.sent) != 1 || !strings.Contains(r.send.sent[0], "I think this is done") {
		t.Fatalf("%s %v", got.Status, r.send.sent)
	}
	if a, err := r.svc.Do(context.Background(), g.ID, ActionConfirm); err != nil || a.Status != StatusAchieved {
		t.Errorf("confirm: %v %v", a.Status, err)
	}
	h := r.goal()
	r.tick(h.ID, &Report{Progress: ProgressDoneCandidate, Summary: "Maybe."}, Outcome{})
	if a, err := r.svc.Do(context.Background(), h.ID, ActionReopen); err != nil || a.Status != StatusActive {
		t.Errorf("reopen: %v %v", a.Status, err)
	}
}

func TestQuestion_WaitsForAnAnswerAndSteeringWakesIt(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.tick(g.ID, &Report{Progress: ProgressSome, Summary: "Two districts fit.", Question: "Which district first?"}, Outcome{})
	got := r.get(g.ID)
	if got.Status != StatusWaitingForYou || got.Question != "Which district first?" || !strings.Contains(r.send.sent[0], "I need you: Which district first?") {
		t.Fatalf("%s %q %v", got.Status, got.Question, r.send.sent)
	}
	got, err := r.svc.Steer(context.Background(), g.ID, "District X")
	if err != nil || got.Status != StatusActive || got.Question != "" {
		t.Errorf("answer: %v %q %v", got.Status, got.Question, err)
	}
}

func TestDeadline_PausesWithoutARunAndStartingAgainGivesMoreTime(t *testing.T) {
	r := newRig(t)
	q := req()
	q.Days = 1
	g, _ := r.svc.Create(context.Background(), q)
	r.now = r.now.Add(48 * time.Hour)
	if err := r.svc.Fire(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	got := r.get(g.ID)
	if got.Status != StatusPaused || len(r.run.jobs) != 0 || len(r.send.sent) != 1 || !strings.Contains(r.send.sent[0], "deadline passed") {
		t.Fatalf("%s runs %d notices %v", got.Status, len(r.run.jobs), r.send.sent)
	}
	got, err := r.svc.Do(context.Background(), g.ID, ActionResume)
	if err != nil || !got.Deadline.After(r.now) {
		t.Errorf("resume after the deadline: %v %v", got.Deadline, err)
	}
}

func TestDailyCap_TheFifthTimerOfADayIsMovedToTomorrowWithoutARun(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.now = start.Add(time.Hour)
	for i := range TicksPerDay {
		if err := r.svc.Fire(context.Background(), g.ID); err != nil {
			t.Fatal(err)
		}
		if err := r.svc.Report(g.ID, Report{Progress: ProgressSome, Summary: "x"}); err != nil {
			t.Fatalf("tick %d: %v", i, err)
		}
		r.run.done(Outcome{})
	}
	if err := r.svc.Fire(context.Background(), g.ID); err != nil || len(r.run.jobs) != TicksPerDay {
		t.Fatalf("fifth fire: %v runs %d", err, len(r.run.jobs))
	}
	tomorrow := time.Date(2026, 12, 15, 0, 0, 0, 0, time.UTC).Add(firstTick)
	if got := r.get(g.ID); got.Status != StatusActive || !got.NextTickAt.Equal(tomorrow) || !r.timers.at[Ref(g.ID)].Equal(tomorrow) {
		t.Errorf("%s next %v timer %v", got.Status, got.NextTickAt, r.timers.at[Ref(g.ID)])
	}
	r.now = tomorrow
	if err := r.svc.Fire(context.Background(), g.ID); err != nil || len(r.run.jobs) != TicksPerDay+1 {
		t.Errorf("the next day runs again: %v %d", err, len(r.run.jobs))
	}
}

func TestPausedOrAbandonedDuringARunKeepsThatState(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.now = r.now.Add(time.Hour)
	if err := r.svc.Fire(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.svc.Do(context.Background(), g.ID, ActionPause); err != nil {
		t.Fatal(err)
	}
	if err := r.svc.Report(g.ID, Report{Progress: ProgressSome, Summary: "late"}); !errors.Is(err, ErrNotNow) {
		t.Errorf("a report after the pause: %v", err)
	}
	r.run.done(Outcome{Output: "late"})
	got := r.get(g.ID)
	if got.Status != StatusPaused || len(r.send.sent) != 0 || len(r.timers.at) != 0 {
		t.Errorf("%s notices %v timers %v", got.Status, r.send.sent, r.timers.at)
	}
}

func TestRunNotAdmitted_BusyPutsTheGoalBackAndAGoneWorkspaceEndsIt(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.now = r.now.Add(time.Hour)
	r.run.err = errors.New("lane full")
	if err := r.svc.Fire(context.Background(), g.ID); !errors.Is(err, ErrBusy) {
		t.Fatalf("busy: %v", err)
	}
	if got := r.get(g.ID); got.Status != StatusActive || got.TicksToday != 0 {
		t.Errorf("%s ticks %d", got.Status, got.TicksToday)
	}
	r.run.err = ErrGone
	if err := r.svc.Fire(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	if got := r.get(g.ID); got.Status != StatusAbandoned || got.Note == "" {
		t.Errorf("gone: %s %q", got.Status, got.Note)
	}
}

func TestRestart_ARunningGoalGoesBackToActiveAndResyncSetsItsTimer(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	r.now = r.now.Add(time.Hour)
	if err := r.svc.Fire(context.Background(), g.ID); err != nil {
		t.Fatal(err)
	}
	r.timers.at = map[string]time.Time{}
	s := r.build()
	if got := r.get(g.ID); got.Status != StatusActive || got.NextTickAt.IsZero() {
		t.Fatalf("%s %v", got.Status, got.NextTickAt)
	}
	if err := s.Resync(context.Background()); err != nil || len(r.timers.at) != 0 {
		t.Errorf("a goal that is not due yet is left alone: %v %v", err, r.timers.at)
	}
	r.now = r.now.Add(5 * time.Minute)
	if err := s.Resync(context.Background()); err != nil || r.timers.at[Ref(g.ID)].IsZero() {
		t.Errorf("an overdue goal gets its timer back: %v %v", err, r.timers.at)
	}
}

func TestReport_RefusesBadInput(t *testing.T) {
	r := newRig(t)
	g := r.goal()
	if err := r.svc.Report(g.ID, Report{Progress: ProgressSome, Summary: "x"}); !errors.Is(err, ErrNotNow) {
		t.Errorf("not running: %v", err)
	}
	r.now = r.now.Add(time.Hour)
	_ = r.svc.Fire(context.Background(), g.ID)
	if err := r.svc.Report(g.ID, Report{Progress: "great", Summary: "x"}); !errors.Is(err, ErrInvalid) {
		t.Errorf("progress: %v", err)
	}
	if err := r.svc.Report(g.ID, Report{Progress: ProgressSome}); !errors.Is(err, ErrInvalid) {
		t.Errorf("summary: %v", err)
	}
	long := strings.Repeat("é", 400)
	if err := r.svc.Report(g.ID, Report{Progress: ProgressSome, Summary: long, Findings: []string{long, "", "a", "b", "c", "d", "e"}}); err != nil {
		t.Fatal(err)
	}
	r.run.done(Outcome{})
	e := r.get(g.ID).Journal[0]
	if len(e.Summary) > MaxEntry || len(e.Findings) != MaxFindings {
		t.Errorf("bounds: %d %d", len(e.Summary), len(e.Findings))
	}
}

func TestJournalIsBounded(t *testing.T) {
	var j []Entry
	for range MaxJournal + 10 {
		j = addEntry(j, Entry{Summary: strings.Repeat("x", 2000)})
	}
	if len(j) != MaxJournal || len(j[0].Summary) != MaxEntry {
		t.Errorf("%d %d", len(j), len(j[0].Summary))
	}
}

func TestListAll_PutsWhatWaitsOnTheOwnerFirst(t *testing.T) {
	r := newRig(t)
	a := r.goal()
	b := r.goal()
	r.tick(b.ID, &Report{Progress: ProgressDoneCandidate, Summary: "done?"}, Outcome{})
	c, _ := r.svc.Do(context.Background(), a.ID, ActionAbandon)
	d := r.goal()
	list, _ := r.svc.ListAll(context.Background())
	if len(list) != 3 || list[0].ID != b.ID || list[1].ID != d.ID || list[2].ID != c.ID {
		t.Errorf("order: %v", []string{string(list[0].Status), string(list[1].Status), string(list[2].Status)})
	}
}
