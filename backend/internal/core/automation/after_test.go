package automation

import (
	"errors"
	"testing"

	"llm-proxy/models"
)

func registerAfter(t *testing.T, d *Dispatcher, name, follows string) error {
	t.Helper()
	return d.Register("ws", &models.Automation{Name: name, TaskFile: "task.md", Trigger: models.TriggerConfig{Type: models.TriggerAfter, Value: follows}})
}

func TestAfter_AFinishedRunStartsItsFollowerOnceWithTheReason(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	d := newLaneDispatcher(t, exec)
	registerManualAutomation(t, d, "ws", "a")
	if err := registerAfter(t, d, "b", "a"); err != nil {
		t.Fatal(err)
	}

	if _, err := d.Trigger("ws", "a", RunOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a and then b", func() bool { return exec.count() == 2 })

	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.requests[0].AutomationName != "a" || exec.requests[1].AutomationName != "b" {
		t.Fatalf("order = %s, %s", exec.requests[0].AutomationName, exec.requests[1].AutomationName)
	}
	r := exec.requests[1].Reason
	if r == nil || r.Kind != models.RunReasonAfter || r.SourceID != "ws/a" {
		t.Errorf("the follower records why it ran: %+v", r)
	}
	if exec.requests[0].Reason != nil {
		t.Errorf("the first run was started by hand and has no reason: %+v", exec.requests[0].Reason)
	}
}

func TestAfter_OnlyTheOutcomeItWaitsFor(t *testing.T) {
	exec := newRecordingExecutor("", errors.New("boom"))
	d := newLaneDispatcher(t, exec)
	registerManualAutomation(t, d, "ws", "a")
	for name, follows := range map[string]string{"on-done": "a", "on-fail": "a:failed", "on-any": "a:any"} {
		if err := registerAfter(t, d, name, follows); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := d.Trigger("ws", "a", RunOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a, on-fail and on-any", func() bool { return exec.count() >= 3 })
	exec.mu.Lock()
	names := map[string]bool{}
	for _, r := range exec.requests {
		names[r.AutomationName] = true
	}
	exec.mu.Unlock()
	if names["on-done"] || !names["on-fail"] || !names["on-any"] {
		t.Errorf("a failed run starts only its failed and any followers: %v", names)
	}
}

func TestAfter_LoopsAndLongChainsAreRefusedWhenTheLastLinkIsSaved(t *testing.T) {
	d := newLaneDispatcher(t, newRecordingExecutor("done", nil))
	registerManualAutomation(t, d, "ws", "root")
	if err := registerAfter(t, d, "self", "self"); !errors.Is(err, ErrAfterSelf) {
		t.Errorf("self: %v", err)
	}
	if err := registerAfter(t, d, "x", "y"); err != nil {
		t.Fatal(err)
	}
	if err := registerAfter(t, d, "y", "x"); !errors.Is(err, ErrAfterCycle) {
		t.Errorf("x after y after x: %v", err)
	}
	if _, ok := d.registry.Get("ws", "y"); ok {
		t.Error("a refused automation is not stored")
	}

	prev := "root"
	for i, name := range []string{"c1", "c2", "c3", "c4"} {
		if err := registerAfter(t, d, name, prev); err != nil {
			t.Fatalf("link %d: %v", i, err)
		}
		prev = name
	}
	if err := registerAfter(t, d, "c5", prev); !errors.Is(err, ErrAfterTooLong) {
		t.Errorf("a sixth automation in a chain: %v", err)
	}
}

func TestAfter_UnregisteringAFollowerStopsIt(t *testing.T) {
	exec := newRecordingExecutor("done", nil)
	d := newLaneDispatcher(t, exec)
	registerManualAutomation(t, d, "ws", "a")
	if err := registerAfter(t, d, "b", "a"); err != nil {
		t.Fatal(err)
	}
	if err := d.Unregister("ws", "b"); err != nil {
		t.Fatal(err)
	}
	if _, err := d.Trigger("ws", "a", RunOptions{}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "a", func() bool { return exec.count() == 1 })
	eventuallySettled(t, func() bool { return exec.count() == 1 }, "b must not run")
}
