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

func TestAFinishedBuildSaysHowLongItIsKept(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("CANNOT: x"), scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	waitFor(t, s, id, StateFailed)
	c.add(10 * time.Minute)
	if v, _ := s.Get(id); v.ExpiresInSeconds != 20*60 {
		t.Errorf("expires in %d s, want 1200", v.ExpiresInSeconds)
	}
}

// A saved script is changed from its own code: the builder sees it with the keys to keep, and the system text stays the measured one.
func TestBuild_AChangeOfAScriptIsToldItsCode(t *testing.T) {
	var system, user string
	ask := func(_ context.Context, s, u string) (string, error) {
		system, user = s, u
		return "CANNOT: x", nil
	}
	svc := newService(ask, scriptrun.Result{}, &clock{t: time.Unix(1000, 0)})
	defer svc.Close()
	id, err := svc.StartWith(Request{Text: "sum. Change: in GB", Previous: "print('old')", Input: json.RawMessage(goodInput)})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, id, StateFailed)
	if !strings.Contains(user, "print('old')") || !strings.Contains(user, "Keep every key") || !strings.Contains(user, "Change: in GB") || system != scriptsource.SystemPrompt {
		t.Errorf("user = %q", user)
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

// lentLane is a lane that takes the model back from a build the first `times` times it is lent.
func lentLane(times int) (Admit, func() int) {
	var mu sync.Mutex
	lent := 0
	return func(ctx context.Context) (context.Context, func(), error) {
			mu.Lock()
			defer mu.Unlock()
			lent++
			run, takeBack := context.WithCancel(context.Background())
			if lent <= times {
				takeBack()
			}
			return run, takeBack, nil
		}, func() int {
			mu.Lock()
			defer mu.Unlock()
			return lent
		}
}

// askWhileLent answers only while the model is lent, as a real call does.
func askWhileLent(ctx context.Context, _, _ string) (string, error) {
	if ctx.Err() != nil {
		return "", ctx.Err()
	}
	return "```python\nprint(1)\n```", nil
}

// A chat that takes the model back does not lose the owner's build: it waits its turn again and is written then.
func TestABuildAChatStoppedGoesBackToTheQueue(t *testing.T) {
	admit, lent := lentLane(maxRequeues)
	s := New(Config{Ask: askWhileLent, Admit: admit, Runner: runnerFake{res: scriptrun.Result{Stdout: []byte(`{"n":1}`)}}})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	if waitFor(t, s, id, StateReady); lent() != maxRequeues+1 {
		t.Fatalf("lent %d times, want %d", lent(), maxRequeues+1)
	}
}

// One that keeps losing the model stops in the end and says why; it is not mistaken for the owner's cancel.
func TestABuildThatKeepsLosingTheModelIsPreemptedNotCancelled(t *testing.T) {
	admit, lent := lentLane(maxRequeues + 1)
	s := New(Config{Ask: askWhileLent, Admit: admit, Runner: runnerFake{}})
	defer s.Close()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailurePreempted || !strings.Contains(v.Sentence, "chat") || lent() != maxRequeues+1 {
		t.Fatalf("failure = %q sentence = %q after %d turns", v.Failure, v.Sentence, lent())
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

// seqRunner answers each run with the next result, then the last one again.
type seqRunner struct {
	mu   sync.Mutex
	res  []scriptrun.Result
	runs int
}

func (r *seqRunner) Run(context.Context, string, []byte) (scriptrun.Result, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	i := min(r.runs, len(r.res)-1)
	r.runs++
	return r.res[i], nil
}

const keyErrorText = `prlimit failed: exit status 1: Traceback (most recent call last): | File "script.py", line 1, in <module> | KeyError: 'MediaSources'`

// A script that crashes on the real data is written again once, told what crashed and where, and the second one is what the owner gets.
func TestACrashOnTheRealDataIsRepairedOnce(t *testing.T) {
	var prompts []string
	ask := func(_ context.Context, _, user string) (string, error) {
		prompts = append(prompts, user)
		if len(prompts) == 1 {
			return "```python\nprint(it['MediaSources'])\n```", nil
		}
		return "```python\nprint(2)\n```", nil
	}
	runner := &seqRunner{res: []scriptrun.Result{{Err: errors.New(keyErrorText)}, {Stdout: []byte(`{"ok":1}`)}}}
	s := New(Config{Ask: ask, Runner: runner})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateReady)
	if v.Code != "print(2)\n" || v.Try != 2 || len(prompts) != 2 {
		t.Fatalf("view = %+v, asks = %d", v, len(prompts))
	}
	for _, want := range []string{"KeyError on line 1", "print(it['MediaSources'])"} {
		if !strings.Contains(prompts[1], want) {
			t.Fatalf("the second try was not told %q:\n%s", want, prompts[1])
		}
	}
	if strings.Contains(prompts[1], "424242") || strings.Contains(prompts[1], "top-secret-name") {
		t.Fatal("a value of the data reached the repair")
	}
}

// Two crashes end the build, and the owner is told what crashed, never the error's own words.
func TestTwoCrashesFailTheBuildWithTheDiagnosisAndNoErrorText(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) { asks++; return "```python\nx\n```", nil }
	crash := scriptrun.Result{Err: errors.New(`Traceback (most recent call last): | File "script.py", line 1, in <module> | ValueError: bad value 'top-secret-name'`)}
	s := New(Config{Ask: ask, Runner: &seqRunner{res: []scriptrun.Result{crash}}})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureDryRun || asks != maxTries || v.Try != 2 {
		t.Fatalf("failure = %q, asks = %d, try = %d", v.Failure, asks, v.Try)
	}
	if !strings.Contains(v.Detail, "ValueError on line 1: x") || strings.Contains(v.Detail, "secret") || strings.Contains(v.Detail, "bad value") {
		t.Fatalf("detail = %q", v.Detail)
	}
}

// A problem that is not the script's fault is not sent back to the model, and the owner is still told.
func TestAProblemThatIsNotTheScriptsFaultIsNotRepaired(t *testing.T) {
	for _, err := range []error{scriptsource.ErrShapeChanged, scriptsource.ErrUnavailable} {
		forModel, forOwner := problemOf(err, "x")
		if forModel != "" || forOwner == "" {
			t.Errorf("%v: forModel = %q, forOwner = %q", err, forModel, forOwner)
		}
	}
	for _, err := range []error{scriptsource.ErrScriptDenied, scriptsource.ErrScriptOverCap, scriptsource.ErrBadOutput, &scriptsource.FailedError{}} {
		if forModel, _ := problemOf(err, "x"); forModel == "" {
			t.Errorf("%v: the model was not told", err)
		}
	}
}

func TestAModelThatWritesNothingOnTheSecondTryLeavesTheCrash(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) {
		asks++
		if asks == 1 {
			return "```python\nx\n```", nil
		}
		return "I could not", nil
	}
	s := New(Config{Ask: ask, Runner: &seqRunner{res: []scriptrun.Result{{Err: errors.New(keyErrorText)}}}})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureDryRun || !strings.Contains(v.Detail, "KeyError") {
		t.Fatalf("failure = %q, detail = %q", v.Failure, v.Detail)
	}
}

// What the model reports as progress shows on the running build as a stage and a count, and how long ago it last moved.
func TestAProgressUpdateShowsAsAStageAndAnIdleTime(t *testing.T) {
	reported := make(chan struct{})
	release := make(chan struct{})
	ask := func(ctx context.Context, _, _ string) (string, error) {
		p := ProgressFrom(ctx)
		p(Update{Loading: true})
		p(Update{Reasoning: 1200})
		close(reported)
		<-release
		return "CANNOT: x", nil
	}
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer func() { s.Close() }()
	id, _ := s.Start("x", json.RawMessage(goodInput))
	<-reported
	c.add(7 * time.Second)
	v, _ := s.Get(id)
	if v.Stage != StageThinking || v.Chars != 1200 || v.IdleSeconds != 7 || v.State != StateBuilding {
		t.Fatalf("view = %+v", v)
	}
	close(release)
	if done := waitFor(t, s, id, StateFailed); done.Stage != "" || done.IdleSeconds != 0 {
		t.Fatalf("a finished build still shows a stage: %+v", done)
	}
}

func TestAQueuedBuildIsWaitingAndAWritingBuildCountsTheAnswer(t *testing.T) {
	ask := func(ctx context.Context, _, _ string) (string, error) { return "", ErrNoModel }
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(ask, scriptrun.Result{}, c)
	defer s.Close()
	b := &build{view: View{State: StateBuilding}, active: c.now()}
	s.progress(b, Update{Reasoning: 10})
	s.progress(b, Update{Reasoning: 20, Answer: 5})
	if b.view.Stage != StageWriting || b.view.Chars != 5 {
		t.Fatalf("view = %+v", b.view)
	}
	s.progress(b, Update{})
	if b.view.Stage != StageWriting {
		t.Fatal("an empty update changed the stage")
	}
}

// A model that has finished loading is no longer "loading": the stage goes back to asking, and a later stage is never pulled back by a late "loaded".
func TestAModelThatHasLoadedStopsShowingAsLoading(t *testing.T) {
	ask := func(context.Context, string, string) (string, error) { return "", ErrNoModel }
	s := newService(ask, scriptrun.Result{}, &clock{t: time.Unix(1000, 0)})
	defer s.Close()
	b := &build{view: View{State: StateBuilding, Stage: StageAsking}}
	s.progress(b, Update{Loading: true})
	if b.view.Stage != StageLoading {
		t.Fatalf("stage = %q", b.view.Stage)
	}
	s.progress(b, Update{Loaded: true})
	if b.view.Stage != StageAsking {
		t.Fatalf("a loaded model still shows as %q", b.view.Stage)
	}
	s.progress(b, Update{Reasoning: 10})
	s.progress(b, Update{Loaded: true})
	if b.view.Stage != StageThinking {
		t.Fatalf("a late loaded changed the stage to %q", b.view.Stage)
	}
}

// What the owner wrote about the read reaches the builder's user text, and the system text stays the measured one.
func TestBuild_TellsTheBuilderWhatTheOwnerSaidAboutTheRead(t *testing.T) {
	var system, user string
	ask := func(_ context.Context, s, u string) (string, error) {
		system, user = s, u
		return "CANNOT: no such key", nil
	}
	svc := newService(ask, scriptrun.Result{}, &clock{t: time.Unix(1000, 0)})
	id, err := svc.StartWith(Request{Text: "rank by size", Hint: "Every movie with its size (MediaSources[].Size)", Input: json.RawMessage(`{"Items":[{"Name":"a"}]}`)})
	if err != nil {
		t.Fatal(err)
	}
	waitFor(t, svc, id, StateFailed)
	if !strings.Contains(user, "MediaSources[].Size") || system != scriptsource.SystemPrompt {
		t.Errorf("hint missing from the user text, or the system text changed: %q", user)
	}
}

// A script that runs but prints an empty result on data that has entries (it read a key at the wrong level) is written again once, told so; an answer that
// is still empty is kept, because "nothing matched" can be the true answer.
func TestBuild_AnEmptyResultIsRepairedOnceThenKept(t *testing.T) {
	var asks []string
	ask := func(_ context.Context, _, u string) (string, error) {
		asks = append(asks, u)
		return "```python\nprint('[]')\n```", nil
	}
	svc := newService(ask, scriptrun.Result{Stdout: []byte(`[]`)}, &clock{t: time.Unix(1000, 0)})
	id, err := svc.Start("rank", json.RawMessage(`{"Items":[{"Name":"a"}]}`))
	if err != nil {
		t.Fatal(err)
	}
	v := waitFor(t, svc, id, StateReady)
	if len(asks) != 2 || !strings.Contains(asks[1], "empty result") || string(v.Result) != "[]" {
		t.Errorf("asks = %d, second = %q, result = %s", len(asks), asks[len(asks)-1], v.Result)
	}
}

// A reply with no script is a form problem: the builder is asked once more for the form, and the second reply is the first script (never a repair of a
// "script" that was the quoted shape).
func TestBuild_AReplyWithNoScriptIsAskedForAgainNotRepaired(t *testing.T) {
	var prompts []string
	ask := func(_ context.Context, _, user string) (string, error) {
		prompts = append(prompts, user)
		if len(prompts) == 1 {
			return "```\n{\n  \"app\": [{\"bytes?\": number, ...}],\n}\n```", nil
		}
		return "```python\nprint(1)\n```", nil
	}
	var traced []string
	s := New(Config{Ask: ask, Runner: runnerFake{res: scriptrun.Result{Stdout: []byte(`{"ok":1}`)}}, Trace: func(msg string, f ...string) { traced = append(traced, msg+" "+strings.Join(f, " ")) }})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateReady)
	if v.Code != "print(1)\n" || v.Try > 1 || len(prompts) != 2 {
		t.Fatalf("view = %+v, asks = %d", v, len(prompts))
	}
	if !strings.Contains(prompts[1], scriptFormat.noCode+" "+scriptFormat.form) || strings.Contains(prompts[1], repairWord) {
		t.Fatalf("the second ask must name the form and not be a repair:\n%s", prompts[1])
	}
	if got := strings.Join(traced, "\n"); !strings.Contains(got, "kind malformed") || !strings.Contains(got, "kind code") || strings.Contains(got, "424242") ||
		!strings.Contains(got, "blocks bare") || !strings.Contains(got, "reasked true") || !strings.Contains(got, "code_start print(1)") {
		t.Fatalf("trace:\n%s", got)
	}
}

// A python block that holds a JSON document is not a script.
func TestBuild_AFencedDocumentIsNoScript(t *testing.T) {
	c := &clock{t: time.Unix(1000, 0)}
	s := newService(answer("```python\n{\"a\": number}\n```"), scriptrun.Result{}, c)
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureNoScript {
		t.Fatalf("failure = %q", v.Failure)
	}
}

const repairWord = "crashed when it was run"

// A script that was written but is unfit (here, too long) is not a reply without a script: the builder is not told it wrote none, and is asked once.
func TestBuild_AnUnfitScriptIsNotAskedForAgain(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) {
		asks++
		return "```python\n" + strings.Repeat("x", scriptsource.MaxCodeBytes) + "\n```", nil
	}
	s := New(Config{Ask: ask, Runner: runnerFake{}})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureNoScript || asks != 1 {
		t.Fatalf("failure = %q, asks = %d", v.Failure, asks)
	}
}

// The second try is never asked for the form again: a repair that wrote nothing ends the build on the crash, at once.
func TestBuild_ARepairWithNoScriptIsNotAskedForAgain(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) {
		asks++
		if asks == 1 {
			return "```python\nprint(it['MediaSources'])\n```", nil
		}
		return "no idea", nil
	}
	s := New(Config{Ask: ask, Runner: &seqRunner{res: []scriptrun.Result{{Err: errors.New(keyErrorText)}}}})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureDryRun || asks != 2 {
		t.Fatalf("failure = %q, asks = %d", v.Failure, asks)
	}
}

// Both asks for the form that fail leave the build with "no script", after exactly two asks.
func TestBuild_TwoRepliesWithNoScriptStopAfterTwoAsks(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) { asks++; return "```json\n{}\n```", nil }
	s := New(Config{Ask: ask, Runner: runnerFake{}})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	if v := waitFor(t, s, id, StateFailed); v.Failure != FailureNoScript || asks != 2 {
		t.Fatalf("failure = %q, asks = %d", v.Failure, asks)
	}
}

// drawFake is a Drawable that refuses a record holding a record and gives a fixed sentence, as the panel step's own check does.
func drawFake(out json.RawMessage) string {
	if strings.Contains(string(out), `{"x":{`) {
		return "nothing a panel can draw"
	}
	return ""
}

// A script that runs but prints what a panel cannot draw is written again once, told so (not told it crashed), and the second is what the owner gets.
func TestBuild_AnAnswerNoPanelCanDrawIsRewrittenOnceWithTheReason(t *testing.T) {
	var asks []string
	ask := func(_ context.Context, _, u string) (string, error) {
		asks = append(asks, u)
		return "```python\nprint(1)\n```", nil
	}
	runner := &seqRunner{res: []scriptrun.Result{{Stdout: []byte(`{"x":{"y":{"z":1}}}`)}, {Stdout: []byte(`{"x":1}`)}}}
	s := New(Config{Ask: ask, Runner: runner, Drawable: drawFake})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateReady)
	if len(asks) != 2 || v.Try != 2 || string(v.Result) != `{"x":1}` {
		t.Fatalf("asks = %d, try = %d, result = %s", len(asks), v.Try, v.Result)
	}
	for _, want := range []string{"a panel cannot draw what it printed", "nothing a panel can draw", "never as null"} {
		if !strings.Contains(asks[1], want) {
			t.Errorf("the second try was not told %q:\n%s", want, asks[1])
		}
	}
	if strings.Contains(asks[1], "crashed") {
		t.Errorf("a script that ran was told it crashed:\n%s", asks[1])
	}
}

// Two answers a panel cannot draw end the build, and the owner is told why in the check's own fixed words.
func TestBuild_TwoAnswersNoPanelCanDrawFailTheBuildWithTheReason(t *testing.T) {
	ask := func(context.Context, string, string) (string, error) { return "```python\nprint(1)\n```", nil }
	s := New(Config{Ask: ask, Runner: runnerFake{res: scriptrun.Result{Stdout: []byte(`{"x":{"k":1}}`)}}, Drawable: drawFake})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateFailed)
	if v.Failure != FailureDryRun || !strings.Contains(v.Detail, "cannot be shown in a panel: nothing a panel can draw") {
		t.Fatalf("failure = %q, detail = %q", v.Failure, v.Detail)
	}
	if strings.Contains(v.Detail, `"k"`) {
		t.Errorf("a key of the answer reached the owner's words: %q", v.Detail)
	}
}

// A record with a null for each thing it looked for is an empty answer: written again once, then kept as the true answer, never refused as undrawable.
func TestBuild_ARecordOfNullsIsAnEmptyResultRepairedOnceThenKept(t *testing.T) {
	asks := 0
	ask := func(context.Context, string, string) (string, error) { asks++; return "```python\nprint(1)\n```", nil }
	s := New(Config{Ask: ask, Runner: runnerFake{res: scriptrun.Result{Stdout: []byte(`{"a":null,"b":{},"c":[]}`)}}, Drawable: func(json.RawMessage) string { return "never asked" }})
	defer s.Close()
	id, _ := s.Start("rank", json.RawMessage(goodInput))
	v := waitFor(t, s, id, StateReady)
	if asks != 2 || v.Try != 2 {
		t.Errorf("asks = %d, try = %d", asks, v.Try)
	}
}
