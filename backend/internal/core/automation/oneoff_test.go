package automation

import (
	"context"
	"strings"
	"sync"
	"testing"
	"time"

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
