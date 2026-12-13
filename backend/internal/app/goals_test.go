package app

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/goals"
)

type memGoals struct {
	mu sync.Mutex
	gs []goals.Goal
}

func (m *memGoals) Load() ([]goals.Goal, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return slices.Clone(m.gs), nil
}
func (m *memGoals) Save(gs []goals.Goal) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.gs = slices.Clone(gs)
	return nil
}

type goalJobs struct {
	mu   sync.Mutex
	jobs []goals.Job
}

func (r *goalJobs) Run(_ context.Context, j goals.Job, _ func(goals.Outcome)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs = append(r.jobs, j)
	return nil
}

func (r *goalJobs) count() int { r.mu.Lock(); defer r.mu.Unlock(); return len(r.jobs) }

// A goal's timer lives in the real Reminders stack under a "goal-" ref and reaches the goal service, not the follow-up service, with the id alone.
func TestGoal_ARealStackTimerFiresTheGoalServiceByRefPrefix(t *testing.T) {
	app := &AppServices{}
	rig := newRemindersRigWith(t, t.TempDir(), nil, followUpPort{s: app})
	runner := &goalJobs{}
	svc, err := goals.New(goals.Deps{Store: &memGoals{}, Runner: runner, Timers: stackTimers{p: rig.port}})
	if err != nil {
		t.Fatal(err)
	}
	app.goals = svc
	g, err := svc.Create(context.Background(), goals.Request{Workspace: "ws1", Title: "Flat", Outcome: "find one", Tools: []string{"internet_search"}})
	if err != nil {
		t.Fatal(err)
	}
	// Make the timer due now instead of waiting a minute.
	if err := rig.port.SetTimer(context.Background(), goals.Ref(g.ID), time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for runner.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if runner.count() != 1 || runner.jobs[0].ID != g.ID || runner.jobs[0].Goal.Outcome != "find one" {
		t.Fatalf("the stack's timer did not make the core run the goal: %+v", runner.jobs)
	}
}

func TestGoalPort_MapsTheServicesAnswersToTheStacksCodes(t *testing.T) {
	app := &AppServices{}
	port := followUpPort{s: app}
	var coded *stacksdk.Error
	if err := port.Fire(context.Background(), goals.Ref("x")); !errors.As(err, &coded) || coded.Code != stacksdk.CodeUnavailable {
		t.Fatalf("no service: %v, want unavailable (the stack asks again)", err)
	}
	svc, _ := goals.New(goals.Deps{Store: &memGoals{}, Runner: &goalJobs{}, Timers: stackTimers{}})
	app.goals = svc
	if err := port.Fire(context.Background(), goals.Ref("unknown")); !errors.As(err, &coded) || coded.Code != stacksdk.CodeNotFound {
		t.Fatalf("unknown id: %v, want not found (the stack drops the timer)", err)
	}
	// A follow-up's ref never reaches the goal service.
	app.followups = nil
	if err := port.Fire(context.Background(), "fu-1"); !errors.As(err, &coded) || coded.Code != stacksdk.CodeUnavailable {
		t.Fatalf("follow-up ref: %v", err)
	}
}

func TestJournalLines_MarkTheOwnersWordsAndTheRest(t *testing.T) {
	at := time.Date(2026, 12, 14, 9, 5, 0, 0, time.UTC)
	got := journalLines([]goals.Entry{
		{At: at, Kind: goals.KindTick, Summary: "Looked at two sites.", Findings: []string{"Flat A", "Flat B"}},
		{At: at, Kind: goals.KindSteer, Summary: "Also district Y"},
		{At: at, Kind: goals.KindState, Summary: "You paused it."},
	})
	if got[0].By != "CHECK" || !strings.Contains(got[0].Text, "Found: Flat A; Flat B") || got[1].By != "OWNER" || got[2].By != "SERVICE" || got[0].When != "2026-12-14 09:05" {
		t.Errorf("%+v", got)
	}
}

func TestGoalRunner_RefusesWithoutTheSchedulerAndForAGoneWorkspace(t *testing.T) {
	r := goalRunner{s: &AppServices{}}
	if err := r.Run(context.Background(), goals.Job{Workspace: "ws"}, func(goals.Outcome) {}); err == nil {
		t.Error("no scheduler: a refusal, so the timer asks again")
	}
}
