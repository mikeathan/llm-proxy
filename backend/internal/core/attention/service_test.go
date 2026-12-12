package attention

import (
	"context"
	"errors"
	"strings"
	"sync"
	"testing"
	"time"
)

type sent = Delivery

type fakeSender struct {
	mu   sync.Mutex
	got  []sent
	fail error
}

func (f *fakeSender) send(_ context.Context, d Delivery) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.fail != nil {
		return f.fail
	}
	f.got = append(f.got, d)
	return nil
}

func (f *fakeSender) count() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.got)
}

type memStore struct {
	mu    sync.Mutex
	state State
	saves int
}

func (m *memStore) Load() (State, error) { m.mu.Lock(); defer m.mu.Unlock(); return m.state, nil }
func (m *memStore) Save(s State) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.state = s
	m.saves++
	return nil
}

type clock struct {
	mu sync.Mutex
	t  time.Time
}

func (c *clock) now() time.Time  { c.mu.Lock(); defer c.mu.Unlock(); return c.t }
func (c *clock) set(t time.Time) { c.mu.Lock(); c.t = t; c.mu.Unlock() }

type rig struct {
	svc    *Service
	send   *fakeSender
	store  *memStore
	clock  *clock
	config Config
}

func newRig(t *testing.T, cfg Config, now string) *rig {
	t.Helper()
	r := &rig{send: &fakeSender{}, store: &memStore{}, clock: &clock{t: at(t, "UTC", now)}, config: cfg}
	svc, err := New(Deps{Config: func() Config { return r.config }, Send: r.send.send, Store: r.store, Now: r.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	r.svc = svc
	return r
}

func notice(body string) Notice {
	return Notice{Source: "agent", Urgency: UrgencyNormal, Body: body}
}

// With the policy off the message goes straight to the sender, with the same arguments and error, and nothing is stored.
func TestOffIsAPassthrough(t *testing.T) {
	r := newRig(t, Config{}, "2026-06-10 23:30") // quiet hours, but off
	out, err := r.svc.Submit(context.Background(), Notice{Body: "hi", Connector: "telegram", Plain: true})
	if err != nil || out != Delivered {
		t.Fatalf("%v %v", out, err)
	}
	if len(r.send.got) != 1 || r.send.got[0] != (Delivery{Body: "hi", Connector: "telegram", Plain: true}) {
		t.Fatalf("sent %+v", r.send.got)
	}
	if r.store.saves != 0 {
		t.Fatal("an off policy must write nothing")
	}
	boom := errors.New("down")
	r.send.fail = boom
	if _, err := r.svc.Submit(context.Background(), notice("x")); !errors.Is(err, boom) {
		t.Fatalf("the sender's error must come back unchanged, got %v", err)
	}
}

func TestQuietHoursHoldAndTheDigestDeliversOnce(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:30")
	ctx := context.Background()
	if out, err := r.svc.Submit(ctx, notice("one")); err != nil || out != Held {
		t.Fatalf("%v %v", out, err)
	}
	if out, _ := r.svc.Submit(ctx, notice("two")); out != Held {
		t.Fatal("second message must be held too")
	}
	if r.send.count() != 0 {
		t.Fatal("nothing may be sent in quiet hours")
	}
	r.clock.set(at(t, "UTC", "2026-06-11 08:00"))
	if err := r.svc.DigestIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	if r.send.count() != 1 {
		t.Fatalf("one digest expected, got %d", r.send.count())
	}
	d := r.send.got[0]
	if !d.Plain || !strings.Contains(d.Body, "one") || !strings.Contains(d.Body, "two") {
		t.Fatalf("digest %+v", d)
	}
	if err := r.svc.DigestIfDue(ctx); err != nil || r.send.count() != 1 {
		t.Fatal("a delivered digest must not be sent again")
	}
}

func TestDigestIsNotDueBeforeItsTimeAndNeverSentEmpty(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:30")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("held"))
	r.clock.set(at(t, "UTC", "2026-06-11 07:45")) // after quiet hours, before 08:00
	r.svc.DigestIfDue(ctx)
	if r.send.count() != 0 {
		t.Fatal("digest sent before its time")
	}
	empty := newRig(t, Config{Enabled: true}, "2026-06-11 09:00")
	empty.svc.DigestIfDue(ctx)
	if empty.send.count() != 0 {
		t.Fatal("an empty digest must not be sent")
	}
}

func TestBudgetCountsDeliveriesAndResetsNextDay(t *testing.T) {
	r := newRig(t, Config{Enabled: true, Budget: 2}, "2026-06-10 12:00")
	ctx := context.Background()
	for _, want := range []Outcome{Delivered, Delivered, Held} {
		if out, _ := r.svc.Submit(ctx, notice("m")); out != want {
			t.Fatalf("got %v, want %v", out, want)
		}
	}
	r.clock.set(at(t, "UTC", "2026-06-11 12:00"))
	if out, _ := r.svc.Submit(ctx, notice("next day")); out != Delivered {
		t.Fatal("the budget must reset with the local day")
	}
}

func TestFailedSendIsNotCountedAndIsNotHeld(t *testing.T) {
	r := newRig(t, Config{Enabled: true, Budget: 1}, "2026-06-10 12:00")
	r.send.fail = errors.New("down")
	if _, err := r.svc.Submit(context.Background(), notice("a")); err == nil {
		t.Fatal("a failed send is an error")
	}
	r.send.fail = nil
	if out, err := r.svc.Submit(context.Background(), notice("b")); err != nil || out != Delivered {
		t.Fatalf("the failed send must not use the budget: %v %v", out, err)
	}
	if len(r.store.state.Held) != 0 {
		t.Fatal("a failed delivery is the caller's error, never a held message")
	}
}

func TestUrgentPassesQuietHoursUpToTheNightCap(t *testing.T) {
	r := newRig(t, Config{Enabled: true, UrgentCap: 1}, "2026-06-10 23:00")
	ctx := context.Background()
	u := Notice{Source: "system", Urgency: UrgencyUrgent, Body: "alarm"}
	if out, _ := r.svc.Submit(ctx, u); out != Delivered {
		t.Fatal("first urgent passes")
	}
	if out, _ := r.svc.Submit(ctx, u); out != Held {
		t.Fatal("second urgent of the night is capped")
	}
	r.clock.set(at(t, "UTC", "2026-06-11 23:00"))
	if out, _ := r.svc.Submit(ctx, u); out != Delivered {
		t.Fatal("a new night, a new cap")
	}
}

func TestSameTopicIsMergedWhileHeld(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	ctx := context.Background()
	for _, b := range []string{"a", "b", "c"} {
		r.svc.Submit(ctx, Notice{Source: "automation:ws/nightly", Urgency: UrgencyNormal, Topic: "automation:ws/nightly", Body: b})
	}
	held := r.store.state.Held
	if len(held) != 1 || held[0].Count != 3 || held[0].Body != "c" {
		t.Fatalf("held %+v", held)
	}
}

func TestHeldStoreIsBoundedAndKeepsTheNewest(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	for i := 0; i < MaxHeld+25; i++ {
		r.svc.Submit(context.Background(), notice(strings.Repeat("x", 3)+string(rune('a'+i%26))))
	}
	if n := len(r.store.state.Held); n != MaxHeld {
		t.Fatalf("held %d, want the cap %d", n, MaxHeld)
	}
}

func TestOldHeldMessagesAreDroppedAfterRetention(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	r.svc.Submit(context.Background(), notice("old"))
	r.clock.set(at(t, "UTC", "2026-06-20 23:00"))
	r.svc.Submit(context.Background(), notice("new"))
	held := r.store.state.Held
	if len(held) != 1 || held[0].Body != "new" {
		t.Fatalf("held %+v", held)
	}
}

// Turning the policy off must not strand what it held: the next digest check sends it.
func TestSwitchingOffFlushesWhatWasHeld(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	r.svc.Submit(context.Background(), notice("held"))
	r.config = Config{}
	if err := r.svc.DigestIfDue(context.Background()); err != nil || r.send.count() != 1 {
		t.Fatalf("flush: %v, sent %d", err, r.send.count())
	}
}

func TestFailedDigestKeepsTheMessagesForARetry(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	r.svc.Submit(context.Background(), notice("held"))
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))
	r.send.fail = errors.New("down")
	if err := r.svc.DigestIfDue(context.Background()); err == nil {
		t.Fatal("a failed digest is an error")
	}
	r.send.fail = nil
	if err := r.svc.DigestIfDue(context.Background()); err != nil || r.send.count() != 1 {
		t.Fatalf("retry: %v, sent %d", err, r.send.count())
	}
}

func TestStateSurvivesARestart(t *testing.T) {
	r := newRig(t, Config{Enabled: true, Budget: 1}, "2026-06-10 12:00")
	r.svc.Submit(context.Background(), notice("a"))
	again, err := New(Deps{Config: func() Config { return r.config }, Send: r.send.send, Store: r.store, Now: r.clock.now})
	if err != nil {
		t.Fatal(err)
	}
	if out, _ := again.Submit(context.Background(), notice("b")); out != Held {
		t.Fatal("the day's count must survive a restart")
	}
}

// A message held for a connector named by its configured name is digested to that name, never widened to every connector.
func TestDigestKeepsEachMessagesRoute(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	ctx := context.Background()
	r.svc.Submit(ctx, Notice{Source: "a", Urgency: UrgencyNormal, Body: "by name", Connector: "my-telegram", ByName: true})
	r.svc.Submit(ctx, Notice{Source: "b", Urgency: UrgencyNormal, Body: "to all"})
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))
	if err := r.svc.DigestIfDue(ctx); err != nil {
		t.Fatal(err)
	}
	if len(r.send.got) != 2 {
		t.Fatalf("one digest per route expected, got %+v", r.send.got)
	}
	var named, all bool
	for _, d := range r.send.got {
		named = named || (d.Connector == "my-telegram" && d.ByName && strings.Contains(d.Body, "by name") && !strings.Contains(d.Body, "to all"))
		all = all || (d.Connector == "" && !d.ByName && strings.Contains(d.Body, "to all"))
	}
	if !named || !all {
		t.Fatalf("routes lost: %+v", r.send.got)
	}
}

// A factory reset forgets what was held and counted.
func TestResetForgetsEverything(t *testing.T) {
	r := newRig(t, Config{Enabled: true, Budget: 1}, "2026-06-10 23:00")
	r.svc.Submit(context.Background(), notice("held"))
	if err := r.svc.Reset(); err != nil {
		t.Fatal(err)
	}
	if len(r.store.state.Held) != 0 || r.store.state.Delivered != 0 {
		t.Fatalf("state %+v", r.store.state)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))
	r.svc.DigestIfDue(context.Background())
	if r.send.count() != 0 {
		t.Fatal("a reset policy must not digest what it forgot")
	}
}

// A slow connector at digest time must not make a message sent meanwhile wait: the digest sends outside the lock.
func TestSubmitIsNotBlockedByASlowDigest(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("held"))
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))

	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	var once sync.Once
	r.svc.deps.Send = func(c context.Context, d Delivery) error {
		if d.Plain && strings.HasPrefix(d.Body, "Held while") {
			once.Do(func() { entered <- struct{}{} })
			<-release
		}
		return r.send.send(c, d)
	}
	digestDone := make(chan error, 1)
	go func() { digestDone <- r.svc.DigestIfDue(ctx) }()
	<-entered

	submitted := make(chan Outcome, 1)
	go func() { out, _ := r.svc.Submit(ctx, notice("meanwhile")); submitted <- out }()
	select {
	case out := <-submitted:
		if out != Delivered {
			t.Fatalf("got %v", out)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("Submit waited for the digest's send")
	}
	close(release)
	if err := <-digestDone; err != nil {
		t.Fatal(err)
	}
}

// What was held while a digest was being sent is not lost when that digest fails: the failed batch goes back in front of it.
func TestFailedDigestKeepsWhatArrivedMeanwhile(t *testing.T) {
	r := newRig(t, Config{Enabled: true, Budget: 1}, "2026-06-10 23:00")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("first"))
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))
	r.svc.Submit(ctx, notice("uses the budget"))

	release := make(chan struct{})
	entered := make(chan struct{}, 1)
	r.svc.deps.Send = func(_ context.Context, d Delivery) error {
		if strings.HasPrefix(d.Body, "Held while") {
			entered <- struct{}{}
			<-release
			return errors.New("down")
		}
		return nil
	}
	done := make(chan error, 1)
	go func() { done <- r.svc.DigestIfDue(ctx) }()
	<-entered
	r.svc.Submit(ctx, notice("arrived during the send")) // over the budget: held
	close(release)
	if err := <-done; err == nil {
		t.Fatal("the digest failed")
	}
	bodies := []string{}
	for _, h := range r.store.state.Held {
		bodies = append(bodies, h.Body)
	}
	if len(bodies) != 2 || bodies[0] != "first" || bodies[1] != "arrived during the send" {
		t.Fatalf("held %v", bodies)
	}
}

// A reset while a digest is being sent is final: a failed send must not bring the forgotten messages back.
func TestResetDuringADigestIsFinal(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:00")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("held"))
	r.clock.set(at(t, "UTC", "2026-06-11 09:00"))
	release, entered := make(chan struct{}), make(chan struct{}, 1)
	r.svc.deps.Send = func(context.Context, Delivery) error { entered <- struct{}{}; <-release; return errors.New("down") }
	done := make(chan error, 1)
	go func() { done <- r.svc.DigestIfDue(ctx) }()
	<-entered
	if err := r.svc.Reset(); err != nil {
		t.Fatal(err)
	}
	close(release)
	<-done
	if len(r.store.state.Held) != 0 {
		t.Fatalf("a reset must stay reset: %+v", r.store.state.Held)
	}
}

// Status reports what waits for the digest, never null, and a copy: changing it must not change what the service holds.
func TestStatusListsTheHeldMessagesAsACopy(t *testing.T) {
	r := newRig(t, Config{Enabled: true, DigestAt: "09:15"}, "2026-06-10 23:30")
	if st := r.svc.Status(); !st.Enabled || st.DigestAt != "09:15" || st.Held == nil || len(st.Held) != 0 {
		t.Fatalf("empty status %+v", st)
	}
	if out, err := r.svc.Submit(context.Background(), notice("one")); err != nil || out != Held {
		t.Fatalf("%v %v", out, err)
	}
	st := r.svc.Status()
	if len(st.Held) != 1 || st.Held[0].Body != "one" {
		t.Fatalf("held %+v", st.Held)
	}
	st.Held[0].Body = "changed"
	if got := r.svc.Status().Held[0].Body; got != "one" {
		t.Fatalf("the service's own list was reachable: %q", got)
	}
}

func TestStatusSaysWhenTheQuietHoursItIsInsideEnd(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:30")
	until := r.svc.Status().QuietUntil
	if until.IsZero() || until.Hour() != 7 || until.Minute() != 30 || until.Day() != 11 {
		t.Fatalf("QuietUntil = %v, want 07:30 on the 11th", until)
	}
	day := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	if got := day.svc.Status().QuietUntil; !got.IsZero() {
		t.Errorf("outside quiet hours there is no end: %v", got)
	}
	off := newRig(t, Config{}, "2026-06-10 23:30")
	if got := off.svc.Status().QuietUntil; !got.IsZero() {
		t.Errorf("a policy that is off has no quiet hours to show: %v", got)
	}
}

func TestStatusOfAnOffPolicyIsNotEnabledAndStillShowsTheDefaultDigestTime(t *testing.T) {
	r := newRig(t, Config{}, "2026-06-10 12:00")
	if st := r.svc.Status(); st.Enabled || st.DigestAt != "08:00" {
		t.Fatalf("%+v", st)
	}
}

func TestMuteHoldsNormalMessagesUntilItEndsAndUrgentPasses(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	ctx := context.Background()
	until, err := r.svc.Mute(2 * time.Hour)
	if err != nil || !until.Equal(at(t, "UTC", "2026-06-10 14:00")) {
		t.Fatalf("until %v err %v", until, err)
	}
	if out, _ := r.svc.Submit(ctx, notice("quiet please")); out != Held {
		t.Fatal("a normal message must be held while muted")
	}
	if out, _ := r.svc.Submit(ctx, Notice{Urgency: UrgencyUrgent, Body: "approve?"}); out != Delivered {
		t.Fatal("an urgent message must pass a mute")
	}
	if got := r.svc.Status().MutedUntil; !got.Equal(until) {
		t.Fatalf("status shows %v", got)
	}
	r.clock.set(at(t, "UTC", "2026-06-10 14:01"))
	if out, _ := r.svc.Submit(ctx, notice("after")); out != Delivered {
		t.Fatal("a mute that has run out must not hold")
	}
	if !r.svc.Status().MutedUntil.IsZero() {
		t.Fatal("an expired mute must not show")
	}
}

func TestUnmuteAndTheMuteSurviveARestart(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	if _, err := r.svc.Mute(time.Hour); err != nil {
		t.Fatal(err)
	}
	again, err := New(Deps{Config: func() Config { return r.config }, Send: r.send.send, Store: r.store, Now: r.clock.now})
	if err != nil || again.Status().MutedUntil.IsZero() {
		t.Fatalf("the mute must be kept: %v", err)
	}
	if _, err := again.Unmute(); err != nil {
		t.Fatal(err)
	}
	if out, _ := again.Submit(context.Background(), notice("x")); out != Delivered {
		t.Fatal("after /unmute a normal message passes")
	}
}

func TestMuteRefusesWhenThePolicyIsOffOrTheTimeIsOutOfRange(t *testing.T) {
	off := newRig(t, Config{}, "2026-06-10 12:00")
	if _, err := off.svc.Mute(time.Hour); !errors.Is(err, ErrPolicyOff) {
		t.Fatalf("got %v", err)
	}
	on := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	for _, d := range []time.Duration{0, -time.Hour, MaxMute + time.Minute} {
		if _, err := on.svc.Mute(d); err == nil {
			t.Fatalf("%v must be refused", d)
		}
	}
}

// A mute means no pings, the digest included: it waits until the mute ends, then goes out at once if its time has passed.
func TestTheDigestWaitsOutAMute(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:30")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("held overnight"))
	r.clock.set(at(t, "UTC", "2026-06-11 07:30"))
	if _, err := r.svc.Mute(2 * time.Hour); err != nil { // until 09:30
		t.Fatal(err)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 08:05"))
	if err := r.svc.DigestIfDue(ctx); err != nil || r.send.count() != 0 {
		t.Fatalf("no digest during a mute: sent %d, err %v", r.send.count(), err)
	}
	if got := r.svc.nextWait(); got != maxIdleWait {
		t.Fatalf("more than an hour of mute left: sleep an hour, got %v", got)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 08:35"))
	if got := r.svc.nextWait(); got != 55*time.Minute+time.Second {
		t.Fatalf("the loop must wake when the mute ends, got %v", got)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 09:31"))
	if err := r.svc.DigestIfDue(ctx); err != nil || r.send.count() != 1 {
		t.Fatalf("the digest goes out once the mute is over: sent %d, err %v", r.send.count(), err)
	}
}

func TestUnmuteAndMuteWakeTheDigestLoop(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	if _, err := r.svc.Mute(time.Hour); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.svc.wake:
	default:
		t.Fatal("Mute must wake the loop so it re-reads when to sleep until")
	}
	if _, err := r.svc.Unmute(); err != nil {
		t.Fatal(err)
	}
	select {
	case <-r.svc.wake:
	default:
		t.Fatal("Unmute must wake the loop so a due digest goes out at once")
	}
}

func TestCanMuteFollowsThePolicySwitch(t *testing.T) {
	if err := newRig(t, Config{}, "2026-06-10 12:00").svc.CanMute(); !errors.Is(err, ErrPolicyOff) {
		t.Fatalf("off: %v", err)
	}
	if err := newRig(t, Config{Enabled: true}, "2026-06-10 12:00").svc.CanMute(); err != nil {
		t.Fatalf("on: %v", err)
	}
}

// A mute that ends before the digest time does not move the digest: it still goes out at its own time.
func TestAMuteEndingBeforeTheDigestTimeLeavesTheDigestAlone(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 23:30")
	ctx := context.Background()
	r.svc.Submit(ctx, notice("held overnight"))
	r.clock.set(at(t, "UTC", "2026-06-11 05:00"))
	if _, err := r.svc.Mute(2 * time.Hour); err != nil { // until 07:00
		t.Fatal(err)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 07:30"))
	if err := r.svc.DigestIfDue(ctx); err != nil || r.send.count() != 0 {
		t.Fatalf("before the digest time nothing goes out: %d, %v", r.send.count(), err)
	}
	r.clock.set(at(t, "UTC", "2026-06-11 08:00"))
	if err := r.svc.DigestIfDue(ctx); err != nil || r.send.count() != 1 {
		t.Fatalf("the digest goes out at its own time once the mute is over: %d, %v", r.send.count(), err)
	}
}

func TestUnmuteReportsHowManyAreStillHeld(t *testing.T) {
	r := newRig(t, Config{Enabled: true}, "2026-06-10 12:00")
	r.svc.Mute(time.Hour)
	r.svc.Submit(context.Background(), notice("a"))
	r.svc.Submit(context.Background(), Notice{Source: "agent", Topic: "t", Body: "b"})
	if n, err := r.svc.Unmute(); err != nil || n != 2 {
		t.Fatalf("held = %d, err %v", n, err)
	}
}

func TestDigestMarksUrgentMessagesHeldByTheNightLimit(t *testing.T) {
	out := digestMessages([]HeldNotice{
		{Source: "system", Body: "disk almost full", Reason: ReasonNightCap, Count: 1},
		{Source: "agent", Body: "backup done", Reason: ReasonQuiet, Count: 1},
		{Source: "agent", Body: "muted one", Reason: ReasonMuted, Count: 1},
	})
	text := strings.Join(out, "\n")
	if !strings.Contains(text, "• system (urgent, held overnight): disk almost full") {
		t.Fatalf("night-limit item not marked: %q", text)
	}
	if strings.Contains(text, "backup done (") || strings.Contains(text, "agent (urgent") {
		t.Fatalf("only night-limit items are marked: %q", text)
	}
}
