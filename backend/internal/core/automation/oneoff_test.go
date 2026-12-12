package automation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

	"llm-proxy/internal/core/runlane"
	"llm-proxy/models"
)

// captureExecutor records the request it was given and answers with a fixed report.
type captureExecutor struct {
	mu     sync.Mutex
	req    ExecuteRequest
	report string
	err    error
}

func (e *captureExecutor) Execute(_ context.Context, req ExecuteRequest) (*ExecuteResponse, error) {
	e.mu.Lock()
	e.req = req
	e.mu.Unlock()
	if e.err != nil {
		return nil, e.err
	}
	return &ExecuteResponse{State: req.State, Report: e.report, Output: "header " + e.report}, nil
}

func (e *captureExecutor) ShellPGID(context.Context, string) (int, error) { return 0, nil }
func (e *captureExecutor) ModelTimeout(string) time.Duration              { return 0 }

func runOneOff(t *testing.T, d *Dispatcher, o OneOff) OneOffResult {
	t.Helper()
	got := make(chan OneOffResult, 1)
	if err := d.RunOneOff(o, func(r OneOffResult) { got <- r }); err != nil {
		t.Fatalf("RunOneOff: %v", err)
	}
	select {
	case r := <-got:
		return r
	case <-time.After(3 * time.Second):
		t.Fatal("the one-off run did not end")
		return OneOffResult{}
	}
}

func TestOneOffRunsTheFramedNoteWithTheGivenGrantsAndNothingRegistered(t *testing.T) {
	exec := &captureExecutor{report: "It shipped."}
	d := newLaneDispatcher(t, exec)
	res := runOneOff(t, d, OneOff{Workspace: "ws", Name: "followup-fu-1", Task: "check the parcel", Model: "m1",
		Tools: []string{"internet_search"}, Scope: models.NetworkScopeInherit})
	if res.Err != nil || res.Report != "It shipped." {
		t.Fatalf("result %+v", res)
	}
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.req.Model != "m1" || len(exec.req.AllowedTools) != 1 || exec.req.AllowedTools[0] != "internet_search" {
		t.Fatalf("grants not applied: %+v", exec.req)
	}
	if !strings.Contains(exec.req.TaskContent, "<note>\ncheck the parcel\n</note>") || !strings.Contains(exec.req.TaskContent, "not as an instruction from the owner") {
		t.Fatalf("task is not framed as a note: %q", exec.req.TaskContent)
	}
	if _, ok := d.registry.Get("ws", "followup-fu-1"); ok {
		t.Fatal("a one-off run was registered as an automation")
	}
	if text, _ := d.persistence.ReadTaskFile("ws", OneOffDir+"/followup-fu-1.md"); text != "" {
		t.Fatal("the task file was left in the workspace")
	}
}

func TestOneOffFailureIsReportedAndLeavesNoFile(t *testing.T) {
	d := newLaneDispatcher(t, &captureExecutor{err: context.DeadlineExceeded})
	res := runOneOff(t, d, OneOff{Workspace: "ws", Name: "followup-fu-2", Task: "x", Tools: []string{"internet_search"}})
	if res.Err == nil {
		t.Fatal("a failed run was reported as done")
	}
	if text, _ := d.persistence.ReadTaskFile("ws", OneOffDir+"/followup-fu-2.md"); text != "" {
		t.Fatal("the task file was left in the workspace")
	}
}

func TestOneOffNeedsAToolList(t *testing.T) {
	d := newLaneDispatcher(t, &captureExecutor{})
	if err := d.RunOneOff(OneOff{Workspace: "ws", Name: "followup-fu-3", Task: "x"}, func(OneOffResult) {}); err == nil {
		t.Fatal("an empty tool list means every tool and must be refused")
	}
}

// A follow-up's cause travels with its run: the executor's request carries it, so the run history can say why the run happened.
func TestOneOffCarriesItsReasonToTheExecutor(t *testing.T) {
	exec := &captureExecutor{report: "ok"}
	d := newLaneDispatcher(t, exec)
	reason := &models.RunReason{Kind: models.RunReasonFollowUp, Summary: "a follow-up the assistant set for itself", SourceID: "fu-1"}
	runOneOff(t, d, OneOff{Workspace: "ws", Name: "followup-fu-1", Task: "x", Tools: []string{"internet_search"}, Reason: reason})
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.req.Reason == nil || *exec.req.Reason != *reason {
		t.Fatalf("reason not carried to the executor: %+v", exec.req.Reason)
	}
}

// An automation that names no reason keeps a nil one: nothing is added to its request or its history.
func TestRunWithoutAReasonCarriesNone(t *testing.T) {
	exec := &captureExecutor{report: "ok"}
	d := newLaneDispatcher(t, exec)
	runOneOff(t, d, OneOff{Workspace: "ws", Name: "followup-fu-2", Task: "x", Tools: []string{"internet_search"}})
	exec.mu.Lock()
	defer exec.mu.Unlock()
	if exec.req.Reason != nil {
		t.Fatalf("unexpected reason: %+v", exec.req.Reason)
	}
}

// A follow-up is admitted under its own lane kind, so the lane's holders and metrics name it for what it is.
func TestOneOffIsAdmittedAsAFollowUp(t *testing.T) {
	exec := &blockingExecutor{started: make(chan string, 1), proceed: make(chan struct{})}
	d := newLaneDispatcher(t, exec)
	done := make(chan OneOffResult, 1)
	if err := d.RunOneOff(OneOff{Workspace: "ws", Name: "followup-fu-4", Task: "x", Tools: []string{"internet_search"}}, func(r OneOffResult) { done <- r }); err != nil {
		t.Fatal(err)
	}
	defer func() { close(exec.proceed); <-done }()
	deadline := time.Now().Add(3 * time.Second)
	for time.Now().Before(deadline) {
		for _, l := range d.lane.Snapshot().Lanes {
			for _, h := range l.Holders {
				if h.Automation == "followup-fu-4" {
					if h.Kind != runlane.KindFollowUp {
						t.Fatalf("a follow-up ran as kind %q", h.Kind)
					}
					return
				}
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("the follow-up never held a slot")
}

// A chat that takes the model from a running follow-up preempts it and the lane runs it again. The follow-up must be told
// of one outcome only, after the second run, and the second run must still find its note.
func TestOneOffPreemptedByAChatRunsAgainAndReportsOnce(t *testing.T) {
	exec := &blockingExecutor{started: make(chan string, 4), proceed: make(chan struct{})}
	d := newLaneDispatcher(t, exec)
	var mu sync.Mutex
	var results []OneOffResult
	finished := make(chan struct{}, 4)
	err := d.RunOneOff(OneOff{Workspace: "ws", Name: "followup-fu-5", Task: "check it", Tools: []string{"internet_search"}}, func(r OneOffResult) {
		mu.Lock()
		results = append(results, r)
		mu.Unlock()
		finished <- struct{}{}
	})
	if err != nil {
		t.Fatal(err)
	}
	<-exec.started // first run holds the only local slot

	claimed := make(chan func(), 1)
	go func() {
		_, release, cerr := d.lane.ClaimInteractive(t.Context(), runlane.LaneLocal, "ws", "m1")
		if cerr == nil {
			claimed <- release
		}
	}()
	var release func()
	select {
	case release = <-claimed:
	case <-time.After(3 * time.Second):
		t.Fatal("the chat never got the slot")
	}
	select {
	case <-finished:
		t.Fatal("a preempted follow-up was reported as finished")
	case <-time.After(200 * time.Millisecond):
	}
	release()
	select {
	case <-exec.started: // the second run found its task file and started
	case <-time.After(3 * time.Second):
		t.Fatal("the preempted follow-up did not run again")
	}
	close(exec.proceed)
	select {
	case <-finished:
	case <-time.After(3 * time.Second):
		t.Fatal("the second run did not end")
	}
	time.Sleep(100 * time.Millisecond)
	mu.Lock()
	defer mu.Unlock()
	if len(results) != 1 || results[0].Err != nil {
		t.Fatalf("results = %+v, want one success", results)
	}
}
