package scriptbuild

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
	"unicode/utf8"

	"llm-proxy/internal/core/scriptsource"
	"llm-proxy/internal/platform/scriptrun"
)

const goodInput = `{"items":[{"name":"top-secret-name","qty":424242}]}`

// runnerFake answers every run with the same result.
type runnerFake struct{ res scriptrun.Result }

func (f runnerFake) Run(context.Context, string, []byte) (scriptrun.Result, error) { return f.res, nil }

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) add(d time.Duration) {
	c.mu.Lock()
	c.t = c.t.Add(d)
	c.mu.Unlock()
}

func newService(ask Ask, res scriptrun.Result, c *clock) *Service {
	return New(Config{Ask: ask, Runner: runnerFake{res: res}, Now: c.now})
}

func answer(text string) Ask {
	return func(context.Context, string, string) (string, error) { return text, nil }
}

func waitFor(t *testing.T, s *Service, id string, want State) View {
	t.Helper()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		v, ok := s.Get(id)
		if !ok {
			t.Fatal("the build is unknown")
		}
		if v.State == want {
			return v
		}
		time.Sleep(2 * time.Millisecond)
	}
	v, _ := s.Get(id)
	t.Fatalf("state = %q (%q), want %q", v.State, v.Failure, want)
	return View{}
}

func TestABuildThatWorksIsReadyWithItsCodeShapeAndDryRun(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("```python\nprint(1)\n```"), scriptrun.Result{Stdout: []byte(`{"total": 424242}`)}, c)
	defer s.Close()
	id, err := s.Start("total the quantities", json.RawMessage(goodInput))
	if err != nil {
		t.Fatal(err)
	}
	v := waitFor(t, s, id, StateReady)
	if v.Code != "print(1)\n" || string(v.Result) != `{"total":424242}` || v.Request != "total the quantities" || len(v.Paths) == 0 {
		t.Fatalf("view = %+v", v)
	}
}

// The builder is told the request and the shape only: no value of the data reaches the model (R2).
func TestTheBuilderNeverSeesAValue(t *testing.T) {
	var seen string
	ask := func(_ context.Context, system, user string) (string, error) {
		seen = system + user
		return "CANNOT: nope", nil
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("total the quantities", json.RawMessage(goodInput))
	waitFor(t, s, id, StateFailed)
	if strings.Contains(seen, "top-secret-name") || strings.Contains(seen, "424242") || !strings.Contains(seen, `"qty"`) {
		t.Fatalf("the model was sent %q", seen)
	}
}

func TestEveryWayABuildCanFailHasAFixedReason(t *testing.T) {
	cases := []struct {
		name string
		ask  Ask
		res  scriptrun.Result
		want Failure
	}{
		{"cannot", answer("CANNOT: no such field, secret-model-words"), scriptrun.Result{}, FailureCannot},
		{"no script", answer("I think so"), scriptrun.Result{}, FailureNoScript},
		{"script fails on today's data", answer("```python\nraise SystemExit(1)\n```"), scriptrun.Result{Err: errors.New("exit status 1")}, FailureDryRun},
		{"script prints no json", answer("```python\nprint('x')\n```"), scriptrun.Result{Stdout: []byte("hello")}, FailureDryRun},
		{"no model", func(context.Context, string, string) (string, error) { return "", ErrNoModel }, scriptrun.Result{}, FailureNoModel},
		{"model error", func(context.Context, string, string) (string, error) {
			return "", errors.New("provider said secret-key")
		}, scriptrun.Result{}, FailureModel},
		{"script too long", answer("```python\n" + strings.Repeat("x", scriptsource.MaxCodeBytes) + "\n```"), scriptrun.Result{}, FailureNoScript},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			c := &clock{t: time.Unix(1000, 0)}
			s := newService(tc.ask, tc.res, c)
			defer s.Close()
			id, _ := s.Start("do it", json.RawMessage(goodInput))
			v := waitFor(t, s, id, StateFailed)
			if v.Failure != tc.want || v.Code != "" {
				t.Fatalf("failure = %q code=%q, want %q", v.Failure, v.Code, tc.want)
			}
			if strings.Contains(v.Sentence, "secret") || v.Sentence == "" {
				t.Fatalf("sentence %q is empty or carries model text", v.Sentence)
			}
		})
	}
}

func TestStartRefusesWhatCannotBeBuilt(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer(""), scriptrun.Result{}, c)
	defer s.Close()
	for name, in := range map[string]struct {
		req   string
		input string
	}{
		"empty request":  {"  ", goodInput},
		"long request":   {strings.Repeat("x", MaxRequestRunes+1), goodInput},
		"input not json": {"total", "nope"},
		"input too big":  {"total", `"` + strings.Repeat("x", scriptsource.MaxInputBytes) + `"`},
	} {
		if _, err := s.Start(in.req, json.RawMessage(in.input)); !errors.Is(err, ErrInvalid) {
			t.Errorf("%s: err = %v, want ErrInvalid", name, err)
		}
	}
}

// One build at a time: the local model has one lane, and a second build would only queue behind the first.
func TestOnlyOneBuildRunsAtATime(t *testing.T) {
	release := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) {
		select {
		case <-release:
		case <-ctx.Done():
			return "", ctx.Err()
		}
		return "CANNOT: x", nil
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("one", json.RawMessage(goodInput))
	if _, err := s.Start("two", json.RawMessage(goodInput)); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second build: err = %v, want ErrBusy", err)
	}
	close(release)
	waitFor(t, s, id, StateFailed)
	if _, err := s.Start("two", json.RawMessage(goodInput)); err != nil {
		t.Fatalf("after the first finished: %v", err)
	}
}

func TestCancelStopsABuildAndItsModelCall(t *testing.T) {
	stopped := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) {
		<-ctx.Done()
		close(stopped)
		return "", ctx.Err()
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	if !s.Cancel(id) {
		t.Fatal("cancel found no build")
	}
	select {
	case <-stopped:
	case <-time.After(2 * time.Second):
		t.Fatal("the model call was not cancelled")
	}
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureCancelled {
		t.Fatalf("failure = %q", v.Failure)
	}
}

func TestElapsedIsReadFromTheClockWhileBuilding(t *testing.T) {
	release := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) { <-release; return "CANNOT: x", nil }
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer func() { close(release); s.Close() }()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	waitFor(t, s, id, StateBuilding)
	c.add(95 * time.Second)
	if v, _ := s.Get(id); v.State != StateBuilding || v.ElapsedSeconds != 95 {
		t.Fatalf("view = %+v", v)
	}
}

// Take hands the code to a save once and forgets the build, so a ready build cannot be saved twice or read after it was saved.
func TestTakeIsOnceOnly(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("```python\nprint(1)\n```"), scriptrun.Result{Stdout: []byte(`1`)}, c)
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	waitFor(t, s, id, StateReady)
	b, ok := s.Take(id)
	if !ok || b.Code != "print(1)\n" || len(b.Paths) == 0 {
		t.Fatalf("take = %+v %v", b, ok)
	}
	if _, ok := s.Take(id); ok {
		t.Fatal("a build was taken twice")
	}
	if _, ok := s.Get(id); ok {
		t.Fatal("a taken build is still readable")
	}
}

func TestOldBuildsAreForgotten(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("CANNOT: x"), scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	waitFor(t, s, id, StateFailed)
	c.add(TTL + time.Second)
	if _, ok := s.Get(id); ok {
		t.Fatal("a build older than the TTL is still there")
	}
}

func TestStoredBuildsAreBounded(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("CANNOT: x"), scriptrun.Result{}, c)
	defer s.Close()
	var first string
	for i := 0; i < MaxKept+3; i++ {
		id, err := s.Start("x", json.RawMessage(goodInput))
		if err != nil {
			t.Fatal(err)
		}
		if i == 0 {
			first = id
		}
		waitFor(t, s, id, StateFailed)
		c.add(time.Second)
	}
	if _, ok := s.Get(first); ok {
		t.Fatal("the oldest build was kept past the limit")
	}
	if n := s.Len(); n > MaxKept {
		t.Fatalf("%d builds kept, limit %d", n, MaxKept)
	}
}

// A build waits for the model's lane: while a chat holds it the builder is not asked, and it starts when the lane frees (ADR-0152: a build must never
// stall a chat's next turn, and never start under one).
func TestABuildWaitsForTheLaneBeforeAskingTheModel(t *testing.T) {
	free := make(chan struct{})
	released := make(chan struct{})
	var asked sync.Map
	ask := func(context.Context, string, string) (string, error) {
		asked.Store("yes", true)
		return "CANNOT: x", nil
	}
	admit := func(ctx context.Context) (context.Context, func(), error) {
		select {
		case <-free:
			return ctx, func() { close(released) }, nil
		case <-ctx.Done():
			return nil, nil, ctx.Err()
		}
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := New(Config{Ask: ask, Admit: admit, Runner: runnerFake{}, Now: c.now})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	time.Sleep(30 * time.Millisecond)
	if v, _ := s.Get(id); v.State != StateWaiting {
		t.Fatalf("state = %q while the lane is held", v.State)
	}
	if _, ok := asked.Load("yes"); ok {
		t.Fatal("the model was asked while the lane was held")
	}
	if _, err := s.Start("y", json.RawMessage(goodInput)); !errors.Is(err, ErrBusy) {
		t.Fatalf("a second build while one waits: %v", err)
	}
	close(free)
	waitFor(t, s, id, StateFailed)
	select {
	case <-released:
	case <-time.After(time.Second):
		t.Fatal("the lane was not released when the build ended")
	}
}

func TestCancellingAWaitingBuildNeverAsksTheModel(t *testing.T) {
	var asked sync.Map
	ask := func(context.Context, string, string) (string, error) { asked.Store("yes", true); return "", nil }
	admit := func(ctx context.Context) (context.Context, func(), error) { <-ctx.Done(); return nil, nil, ctx.Err() }
	c := &clock{t: time.Unix(1000, 0)}
	s := New(Config{Ask: ask, Admit: admit, Runner: runnerFake{}, Now: c.now})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	s.Cancel(id)
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureCancelled {
		t.Fatalf("failure = %q", v.Failure)
	}
	if _, ok := asked.Load("yes"); ok {
		t.Fatal("a cancelled waiting build asked the model")
	}
}

// The model's time starts after the lane is won, so a long wait cannot use it up.
func TestTheBuildTimeoutStartsAfterTheLaneIsWon(t *testing.T) {
	admit := func(ctx context.Context) (context.Context, func(), error) {
		time.Sleep(60 * time.Millisecond)
		return ctx, func() {}, nil
	}
	ask := func(ctx context.Context, _, _ string) (string, error) { return "CANNOT: x", nil }
	c := &clock{t: time.Unix(1000, 0)}
	s := New(Config{Ask: ask, Admit: admit, Runner: runnerFake{}, Now: c.now, Timeout: 40 * time.Millisecond})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureCannot {
		t.Fatalf("failure = %q: the wait for the lane used up the model's time", v.Failure)
	}
}

// When the lane takes the model back for a chat the build is stopped and says so; it is not mistaken for the owner's cancel.
func TestABuildStoppedByTheLaneIsPreemptedNotCancelled(t *testing.T) {
	lane, takeBack := context.WithCancel(context.Background())
	admit := func(ctx context.Context) (context.Context, func(), error) { return lane, func() {}, nil }
	started := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) {
		close(started)
		<-ctx.Done()
		return "", ctx.Err()
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := New(Config{Ask: ask, Admit: admit, Runner: runnerFake{}, Now: c.now})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	<-started
	takeBack()
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailurePreempted || !strings.Contains(v.Sentence, "chat") {
		t.Fatalf("failure = %q sentence = %q", v.Failure, v.Sentence)
	}
}

func TestCannotCarriesTheBuildersReasonAndTheFieldsTheDataHolds(t *testing.T) {
	s := newService(answer("CANNOT: there is no size field\x00 in the data"), scriptrun.Result{}, &clock{t: time.Unix(1000, 0)})
	defer s.Close()
	id, _ := s.Start("largest", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureCannot || v.Reason != "there is no size field in the data" {
		t.Fatalf("failure %q reason %q", v.Failure, v.Reason)
	}
	if len(v.Fields) == 0 || strings.Contains(strings.Join(v.Fields, ","), "top-secret") {
		t.Fatalf("fields name keys, never values: %v", v.Fields)
	}
	if got := cleanReason(strings.Repeat("é", 400)); len(got) > maxReasonBytes || !utf8.ValidString(got) {
		t.Fatalf("reason is cut on a character boundary: %d", len(got))
	}
}
