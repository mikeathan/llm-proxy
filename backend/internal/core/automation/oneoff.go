package automation

import (
	"context"
	"errors"
	"fmt"
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/runlane"
	"llm-proxy/models"
)

// OneOffDir is the workspace folder a one-off run's task file is written to for the length of the run.
const OneOffDir = "followups"

// OneOff is a run of a task that is not a saved automation: a follow-up the assistant wrote for itself (ADR-0117). It goes through the same lane, the same
// executor and the same run history as an automation, but nothing is registered or written to the workspace's configuration. Tools is the allow list (never
// empty: an empty list would mean every tool) and Scope the network scope, both the grants of the chat that made it.
type OneOff struct {
	Workspace string
	// Name is the run's name in the history, unique to it.
	Name  string
	Task  string
	Model string
	Tools []string
	Scope models.NetworkScope
	// Framed says Task is already worded for the run (a goal's check); otherwise it is framed as a note to itself.
	Framed bool
	// Reason is the recorded cause of the run (nil when none is given); it goes to the run history, not the prompt.
	Reason *models.RunReason
}

// OneOffResult is how a one-off run ended: the agent's final report alone, or the error.
type OneOffResult struct {
	Report string
	Err    error
}

// RunOneOff admits a one-off run. It returns once the run is admitted or refused (an error means nothing was started and done is never called); done is
// called once, from the run's own goroutine, when the run ends. The task file lives in the workspace only while the run does.
func (d *Dispatcher) RunOneOff(o OneOff, done func(OneOffResult)) error {
	if o.Workspace == "" || o.Name == "" || strings.TrimSpace(o.Task) == "" {
		return errors.New("a one-off run needs a workspace, a name and a task")
	}
	if len(o.Tools) == 0 {
		return errors.New("a one-off run needs the list of tools it may use")
	}
	taskFile := OneOffDir + "/" + o.Name + ".md"
	entry := &AutomationEntry{
		ID: key(o.Workspace, o.Name), Workspace: o.Workspace, Name: o.Name, TaskFile: taskFile, Strategy: &IsolatedStrategy{},
		Model: o.Model, AllowedTools: o.Tools, NetworkGrant: o.Scope, MemoryMode: models.MemoryModeOff,
		Reason: o.Reason,
	}
	content := o.Task
	if !o.Framed {
		content = prompts.FollowUpTask(o.Task)
	}
	if err := d.persistence.WriteTaskFile(o.Workspace, taskFile, content); err != nil {
		return fmt.Errorf("failed to write the task file: %w", err)
	}
	_, err := d.lane.Submit(runlane.Job{
		Key: entry.ID, LaneKey: d.laneKeyFor(entry.Model), WorkspaceID: entry.Workspace, Automation: entry.Name,
		Label: entry.Workspace + "/" + entry.Name, Kind: runlane.KindFollowUp, Model: entry.Model,
		Run: func(ctx context.Context) error {
			resp, err := d.runAutomation(ctx, entry, "")
			if runlane.Preempted(ctx) {
				// A chat took the slot: the lane runs this job again from the front, so it needs its task file and its
				// outcome is not final. Reporting it now would fail the follow-up and the second run would find no file.
				return err
			}
			if rmErr := d.persistence.DeleteTaskFile(o.Workspace, taskFile); rmErr != nil {
				d.logger.Warn("one-off task file not removed", "workspace", o.Workspace, "error", rmErr.Error())
			}
			res := OneOffResult{Err: err}
			if resp != nil {
				res.Report = resp.Report
			}
			done(res)
			return err
		},
	})
	if err != nil && !errors.Is(err, runlane.ErrAlreadyQueued) {
		_ = d.persistence.DeleteTaskFile(o.Workspace, taskFile)
		return err
	}
	return nil
}
