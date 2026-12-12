package app

import (
	"context"
	"errors"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/followup"
	"llm-proxy/models"
)

type memFollowUps struct {
	mu   sync.Mutex
	recs []followup.Record
}

func (m *memFollowUps) Load() ([]followup.Record, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]followup.Record(nil), m.recs...), nil
}

func (m *memFollowUps) Save(r []followup.Record) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.recs = append([]followup.Record(nil), r...)
	return nil
}

type stackTimers struct{ p remindersPort }

func (s stackTimers) Set(ctx context.Context, ref string, at time.Time) error {
	return s.p.SetTimer(ctx, ref, at)
}
func (s stackTimers) Cancel(ctx context.Context, ref string) error { return s.p.CancelTimer(ctx, ref) }

type recordingRunner struct {
	mu   sync.Mutex
	jobs []followup.Job
}

func (r *recordingRunner) Run(_ context.Context, j followup.Job, _ func(followup.Outcome)) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.jobs = append(r.jobs, j)
	return nil
}

func (r *recordingRunner) count() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.jobs)
}

// A follow-up's timer lives in the real Reminders stack and, when it comes due, reaches the core's service through the followup port with the id alone:
// the service runs the task it holds. The stack never sees the task.
func TestFollowUp_ARealStackTimerFiresTheCoresRunByIDOnly(t *testing.T) {
	store := &memFollowUps{}
	runner := &recordingRunner{}
	// The service reads the clock from the stack's timer goroutine while the test moves it, so the clock is atomic.
	var clock atomic.Pointer[time.Time]
	start := time.Now()
	clock.Store(&start)
	now := func() time.Time { return *clock.Load() }
	app := &AppServices{}
	rig := newRemindersRigWith(t, t.TempDir(), nil, followUpPort{s: app})
	svc, err := followup.New(followup.Deps{Store: store, Runner: runner, Now: now, Timers: stackTimers{p: rig.port}})
	if err != nil {
		t.Fatal(err)
	}
	app.followups = svc

	rec, err := svc.Schedule(context.Background(), followup.Request{Workspace: "ws1", Task: "check the parcel", At: now().Add(20 * time.Minute),
		Model: "m1", Tools: []string{"internet_search"}, Scope: models.NetworkScopeInherit})
	if err != nil {
		t.Fatal(err)
	}
	// The stack holds a timer; make it due a second from now instead of waiting twenty minutes, and tell the service the time has come.
	if err := rig.port.SetTimer(context.Background(), rec.ID, time.Now().Add(time.Second)); err != nil {
		t.Fatal(err)
	}
	later := now().Add(20 * time.Minute)
	clock.Store(&later)

	deadline := time.Now().Add(5 * time.Second)
	for runner.count() == 0 && time.Now().Before(deadline) {
		time.Sleep(20 * time.Millisecond)
	}
	if runner.count() != 1 {
		t.Fatalf("the stack's timer did not make the core run the follow-up (runs: %d)", runner.count())
	}
	if j := runner.jobs[0]; j.ID != rec.ID || j.Task != "check the parcel" || j.Model != "m1" {
		t.Fatalf("job %+v", j)
	}
}

func TestFollowUpPort_MapsTheServicesAnswersToTheStacksCodes(t *testing.T) {
	app := &AppServices{}
	port := followUpPort{s: app}
	var coded *stacksdk.Error
	if err := port.Fire(context.Background(), "fu-x"); !errors.As(err, &coded) || coded.Code != stacksdk.CodeUnavailable {
		t.Fatalf("no service: %v, want unavailable (the stack asks again)", err)
	}
	svc, _ := followup.New(followup.Deps{Store: &memFollowUps{}, Runner: &recordingRunner{}, Timers: stackTimers{}})
	app.followups = svc
	if err := port.Fire(context.Background(), "fu-unknown"); !errors.As(err, &coded) || coded.Code != stacksdk.CodeNotFound {
		t.Fatalf("unknown id: %v, want not found (the stack drops the timer)", err)
	}
}

// The notice leaves the machine on the owner's connectors. A run's error or answer can carry a key (a URL with a key in its
// query, a token the model repeated), so nothing secret-shaped is sent: key-shaped text is blanked, and a stated
// credential holds the whole text back.
func TestAFollowUpNoticeNeverCarriesASecret(t *testing.T) {
	key := "sk-" + strings.Repeat("a1", 20)
	got := safeFollowUpText("Follow-up: check\n\nIt could not be done this time. Get \"https://api.example/v1?key=" + key + "\": timeout\nOpen the assistant for more.")
	if strings.Contains(got, key) || !strings.Contains(got, "[REDACTED]") || !strings.Contains(got, "timeout") {
		t.Fatalf("a key-shaped value must be blanked and the rest kept: %q", got)
	}
	held := safeFollowUpText("Follow-up: check\n\nThe password is hunter2hunter2")
	if strings.Contains(held, "hunter2") {
		t.Fatalf("a stated credential must hold the text back: %q", held)
	}
	if plain := "Follow-up: check\n\nIt shipped on Friday."; safeFollowUpText(plain) != plain {
		t.Fatal("an ordinary notice must go out unchanged")
	}
}
