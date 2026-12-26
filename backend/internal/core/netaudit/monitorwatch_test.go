package netaudit

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/models"
)

// monitorClock is a hand-moved clock for the watch.
type monitorClock struct {
	mu sync.Mutex
	at time.Time
}

func (c *monitorClock) now() time.Time { c.mu.Lock(); defer c.mu.Unlock(); return c.at }
func (c *monitorClock) add(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.at = c.at.Add(d)
}

// monitorFake is one watched part whose reading the test sets.
type monitorFake struct {
	mu      sync.Mutex
	reading MonitorReading
}

func (f *monitorFake) set(r MonitorReading) { f.mu.Lock(); defer f.mu.Unlock(); f.reading = r }
func (f *monitorFake) read() MonitorReading { f.mu.Lock(); defer f.mu.Unlock(); return f.reading }

type monitorSent struct {
	mu   sync.Mutex
	msgs []string
	err  error
}

func (s *monitorSent) notify(_ context.Context, m string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.err != nil {
		return s.err
	}
	s.msgs = append(s.msgs, m)
	return nil
}

func (s *monitorSent) count() int { s.mu.Lock(); defer s.mu.Unlock(); return len(s.msgs) }

func newMonitorTest(t *testing.T) (*MonitorWatch, *monitorClock, *monitorFake, *monitorSent) {
	t.Helper()
	clock := &monitorClock{at: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
	part := &monitorFake{}
	sent := &monitorSent{}
	w := NewMonitorWatch(MonitorWatchDeps{
		Parts:  []MonitorPart{{ID: MonitorPresence, Words: "the presence check", Read: part.read}},
		Notify: sent.notify,
		Now:    clock.now,
	})
	return w, clock, part, sent
}

func TestMonitorWatch_AStoppedPartRaisesOneAlertAndOneFinding(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: time.Hour})
	w.Tick(t.Context())
	clock.add(2 * time.Hour) // the part never succeeds again
	w.Tick(t.Context())
	w.Tick(t.Context())
	if sent.count() != 1 {
		t.Fatalf("alerts = %d, want 1", sent.count())
	}
	if !strings.Contains(sent.msgs[0], "the presence check") {
		t.Fatalf("message %q does not name the part", sent.msgs[0])
	}
	findings := MonitorFindings(w.Stalled())
	if len(findings) != 1 || findings[0].Check != CheckMonitorStalled || findings[0].Device != HostDevice {
		t.Fatalf("findings = %+v, want one monitor_stalled finding for this computer", findings)
	}
}

func TestMonitorWatch_APartWhoseLatestRunFailedCountsAsStoppedAtOnce(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: 72 * time.Hour, Failed: true})
	w.Tick(t.Context())
	if got := w.Stalled(); len(got) != 1 || sent.count() != 1 {
		t.Fatalf("stalled = %+v, alerts = %d: a failed run does not wait for the limit", got, sent.count())
	}
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: 72 * time.Hour})
	w.Tick(t.Context())
	if got := w.Stalled(); len(got) != 0 {
		t.Fatalf("stalled after a run that worked = %+v", got)
	}
}

func TestMonitorWatch_ARecoveryClearsTheStallAndAllowsANewAlert(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: time.Hour})
	w.Tick(t.Context())
	clock.add(2 * time.Hour)
	w.Tick(t.Context())
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: time.Hour})
	w.Tick(t.Context())
	if got := w.Stalled(); len(got) != 0 {
		t.Fatalf("stalled after recovery = %+v, want none", got)
	}
	clock.add(2 * time.Hour)
	w.Tick(t.Context())
	if sent.count() != 2 {
		t.Fatalf("alerts = %d, want 2 (one per stall)", sent.count())
	}
}

func TestMonitorWatch_APartThatIsOffNeverAlerts(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: false})
	for range 5 {
		clock.add(10 * time.Hour)
		w.Tick(t.Context())
	}
	if sent.count() != 0 || len(w.Stalled()) != 0 {
		t.Fatalf("alerts = %d, stalled = %v; a part that is off must never count", sent.count(), w.Stalled())
	}
}

func TestMonitorWatch_GivesAPartItsLimitAfterItIsSwitchedOnOrTheAppStarts(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: true, Limit: time.Hour}) // never succeeded yet: just started, or just switched on
	w.Tick(t.Context())
	clock.add(30 * time.Minute)
	w.Tick(t.Context())
	if sent.count() != 0 {
		t.Fatal("a part was called stalled before its limit had passed since it was first seen on")
	}
	clock.add(31 * time.Minute)
	w.Tick(t.Context())
	if sent.count() != 1 {
		t.Fatalf("alerts = %d, want 1 once the limit passed with no success", sent.count())
	}
}

func TestMonitorWatch_AFailedAlertIsSentAgainOnTheNextTick(t *testing.T) {
	w, clock, part, sent := newMonitorTest(t)
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: time.Hour})
	w.Tick(t.Context())
	clock.add(2 * time.Hour)
	sent.err = errors.New("no connector")
	w.Tick(t.Context())
	sent.err = nil
	w.Tick(t.Context())
	w.Tick(t.Context())
	if sent.count() != 1 {
		t.Fatalf("alerts = %d, want 1 after the retry", sent.count())
	}
}

func TestMonitorWatch_RunStopsWithItsContext(t *testing.T) {
	w, _, part, _ := newMonitorTest(t)
	part.set(MonitorReading{On: false})
	w.deps.Every = time.Millisecond
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { w.Run(ctx); close(done) }()
	time.Sleep(5 * time.Millisecond)
	cancel()
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("Run did not stop with its context")
	}
}

func TestMonitorFindings_NoStallNoFinding(t *testing.T) {
	if got := MonitorFindings(nil); got != nil {
		t.Fatalf("findings = %v, want none", got)
	}
}

type fakeStalls []MonitorStall

func (f fakeStalls) Stalled() []MonitorStall { return f }

func TestRunReporter_AStalledMonitorIsAFindingAboutThisComputer(t *testing.T) {
	store := &memBaselines{data: map[string]models.ScanBaseline{}}
	stall := MonitorStall{ID: MonitorDecoys, Words: "the decoy services", Since: reportTime.Add(-time.Hour)}
	r := reporter(store, reportTime).WithHost(fakeHostLooker{}).WithMonitors(fakeStalls{stall})
	got := r.Augment(scanned(finding("10.0.0.1", 22, "")), "ws", "nightly", "")
	if !strings.Contains(got, "the decoy services") {
		t.Errorf("the stalled monitor must be in the report:\n%s", got)
	}
	if !slices.ContainsFunc(store.data["ws/nightly"].Findings, func(f Finding) bool { return f.Check == CheckMonitorStalled }) {
		t.Fatalf("baseline lacks the monitor finding: %+v", store.data["ws/nightly"].Findings)
	}
}

// memMonitors is the kept state between two starts of the service.
type memMonitors struct {
	state  models.MonitorMemory
	writes int
	err    error
}

func (m *memMonitors) Read() (models.MonitorMemory, error) { return m.state, m.err }
func (m *memMonitors) Write(s models.MonitorMemory) error {
	m.state, m.writes = s, m.writes+1
	return nil
}

// A service that restarts several times a day must still notice a sensor that has heard nothing for a day, must not say it again after
// each restart, and must call it stopped from the first moment, not "working" until the next look.
func TestMonitorWatch_RestartsDoNotGiveASilentPartAFreshStart(t *testing.T) {
	clock := &monitorClock{at: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
	part, sent, store := &monitorFake{}, &monitorSent{}, &memMonitors{}
	part.set(MonitorReading{On: true, Limit: 24 * time.Hour}) // on, and nothing ever received
	restart := func() *MonitorWatch {
		w := NewMonitorWatch(MonitorWatchDeps{Parts: []MonitorPart{{ID: MonitorRouterLogQuiet, Words: "the router's log", Read: part.read}}, Notify: sent.notify, Now: clock.now, Store: store})
		w.Restore()
		return w
	}
	for range 5 { // 30 hours in five runs of six hours, none as long as the limit
		w := restart()
		for range 6 {
			w.Tick(t.Context())
			clock.add(time.Hour)
		}
	}
	if sent.count() != 1 {
		t.Fatalf("alerts = %d, want exactly one across the restarts", sent.count())
	}
	w := restart()
	if got := w.Stalled(); len(got) != 1 || got[0].Words != "the router's log" || !got[0].Since.Equal(time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)) {
		t.Fatalf("stalled right after a restart = %+v", got)
	}
	part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: 24 * time.Hour})
	w.Tick(t.Context())
	if len(w.Stalled()) != 0 || len(restart().Stalled()) != 0 {
		t.Fatal("a part that works again is not stopped, before or after a restart")
	}
}

// The service being off is not a part having failed: after a long stop each part gets a short time to do its first work.
func TestMonitorWatch_APartGetsTimeToWorkAfterTheServiceWasOff(t *testing.T) {
	clock := &monitorClock{at: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
	part, sent := &monitorFake{}, &monitorSent{}
	store := &memMonitors{state: models.MonitorMemory{Parts: map[string]models.MonitorPartMemory{MonitorPresence: {Good: clock.now().Add(-72 * time.Hour)}}}}
	part.set(MonitorReading{On: true, Limit: time.Hour})
	w := NewMonitorWatch(MonitorWatchDeps{Parts: []MonitorPart{{ID: MonitorPresence, Words: "the presence check", Read: part.read}}, Notify: sent.notify, Now: clock.now, Store: store})
	w.Restore()
	clock.add(5 * time.Minute)
	w.Tick(t.Context())
	if len(w.Stalled()) != 0 {
		t.Fatal("stopped before it had time to work")
	}
	clock.add(restartGrace)
	w.Tick(t.Context())
	if len(w.Stalled()) != 1 || sent.count() != 1 {
		t.Fatalf("stalled %v, alerts %d: a part that still does nothing is stopped", w.Stalled(), sent.count())
	}
}

// Days with the service off are not days a part was silent: the nightly audit gets its whole limit back, less what it used before.
func TestMonitorWatch_ALongOutageIsNotHeldAgainstAPart(t *testing.T) {
	clock := &monitorClock{at: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
	part, store := &monitorFake{}, &memMonitors{}
	part.set(MonitorReading{On: true, LastGood: clock.now().Add(-9 * time.Hour), Limit: 48 * time.Hour})
	start := func() *MonitorWatch {
		w := NewMonitorWatch(MonitorWatchDeps{Parts: []MonitorPart{{ID: MonitorAudit, Words: "the nightly audit", Read: part.read}}, Now: clock.now, Store: store})
		w.Restore()
		return w
	}
	start().Tick(t.Context())
	clock.add(72 * time.Hour)
	w := start()
	clock.add(2 * restartGrace)
	w.Tick(t.Context())
	if len(w.Stalled()) != 0 {
		t.Fatal("stopped for the days the service was off")
	}
	clock.add(48 * time.Hour)
	w.Tick(t.Context())
	if len(w.Stalled()) != 1 {
		t.Fatal("a part that still does nothing after its limit is stopped")
	}
}

// A part switched off is forgotten for good, an unreadable store only costs the memory, and a quiet hour does not write the file each look.
func TestMonitorWatch_KeepsLittleAndForgetsWhatIsOff(t *testing.T) {
	clock := &monitorClock{at: time.Date(2026, 11, 4, 12, 0, 0, 0, time.UTC)}
	part, store := &monitorFake{}, &memMonitors{}
	deps := MonitorWatchDeps{Parts: []MonitorPart{{ID: MonitorDecoys, Words: "the decoys", Read: part.read}}, Now: clock.now, Store: store}
	w := NewMonitorWatch(deps)
	w.Restore()
	for range 6 {
		part.set(MonitorReading{On: true, LastGood: clock.now(), Limit: time.Hour})
		w.Tick(t.Context())
		clock.add(5 * time.Minute)
	}
	if store.writes != 1 {
		t.Errorf("writes = %d in half an hour of working, want 1", store.writes)
	}
	part.set(MonitorReading{})
	w.Tick(t.Context())
	if len(store.state.Parts) != 0 {
		t.Errorf("kept %+v for a part that is off", store.state.Parts)
	}
	var trouble []error
	deps.Store, deps.OnError = &memMonitors{err: errors.New("corrupt")}, func(err error) { trouble = append(trouble, err) }
	w = NewMonitorWatch(deps)
	w.Restore()
	w.Tick(t.Context())
	if len(trouble) != 1 {
		t.Errorf("trouble = %v, want the unreadable file reported once", trouble)
	}
}
