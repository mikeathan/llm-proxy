package automation

import (
	"fmt"

	"llm-proxy/models"
)

// CheckAfterChain refuses an automation whose "after" trigger would close a loop (A after B after A) or make a chain longer than maxAfterChain, given the
// automations that are already there (an automation of the same name is the one being replaced). A followed automation that does not exist yet still counts
// as a link: the check must hold whichever order a workspace is loaded in. The API runs it before saving, and the dispatcher again before registering.
func CheckAfterChain(others []*models.Automation, auto *models.Automation) error {
	follows, err := followMap(others, auto)
	if err != nil {
		return err
	}
	for start := range follows {
		links, seen := 1, map[string]bool{start: true}
		for next, ok := follows[start]; ok; next, ok = follows[next] {
			if seen[next] {
				return ErrAfterCycle
			}
			seen[next] = true
			links++
		}
		if links > maxAfterChain {
			return ErrAfterTooLong
		}
	}
	return nil
}

// followMap is who follows whom: automation name to the name it waits for, with auto in place of any earlier automation of its name.
func followMap(others []*models.Automation, auto *models.Automation) (map[string]string, error) {
	follows := map[string]string{}
	for _, o := range others {
		if o == nil || o.Name == auto.Name || o.Trigger.Type != models.TriggerAfter {
			continue
		}
		if name, _, err := ParseAfter(o.Trigger.Value); err == nil {
			follows[o.Name] = name
		}
	}
	if auto.Trigger.Type != models.TriggerAfter {
		return follows, nil
	}
	name, _, err := ParseAfter(auto.Trigger.Value)
	if err != nil {
		return nil, err
	}
	if name == auto.Name {
		return nil, ErrAfterSelf
	}
	follows[auto.Name] = name
	return follows, nil
}

// checkAfterChain runs CheckAfterChain over the automations the registry holds for a workspace.
func (r *AutomationRegistry) checkAfterChain(workspaceID string, auto *models.Automation) error {
	var others []*models.Automation
	for _, e := range r.List(workspaceID) {
		others = append(others, &models.Automation{Name: e.Name, Trigger: models.TriggerConfig{Type: e.Trigger.Type(), Value: e.Trigger.Value()}})
	}
	return CheckAfterChain(others, auto)
}

// afterOutcome is how a run ended for the automations that wait for it; ok is false for a run that starts nothing: one stopped by hand (its context
// cancelled) or one that never reached the executor with an answer. Any other error is "failed".
func afterOutcome(resp *ExecuteResponse, runErr error) (outcome string, ok bool) {
	switch {
	case runErr != nil && isCancelled(runErr):
		return "", false
	case runErr != nil:
		return afterFailed, true
	case resp == nil:
		return "", false
	default:
		return afterCompleted, true
	}
}

// followsRun reports whether e is an "after" automation waiting for done to end this way.
func followsRun(e, done *AutomationEntry, outcome string) bool {
	if e.Trigger.Type() != models.TriggerAfter || e.Name == done.Name {
		return false
	}
	name, want, err := ParseAfter(e.Trigger.Value())
	return err == nil && name == done.Name && (want == afterAny || want == outcome)
}

// fireAfterRun starts the automations that wait for the run that just ended. Each follower goes through the same lane as every other run, so a follower
// queues behind running work and a second finish while it is queued is absorbed.
func (d *Dispatcher) fireAfterRun(done *AutomationEntry, resp *ExecuteResponse, runErr error) {
	outcome, ok := afterOutcome(resp, runErr)
	if !ok {
		return
	}
	for _, e := range d.registry.List(done.Workspace) {
		if !followsRun(e, done, outcome) {
			continue
		}
		reason := &models.RunReason{Kind: models.RunReasonAfter, Summary: fmt.Sprintf("After %s %s", done.Name, outcome), SourceID: done.ID}
		if _, err := d.admitRun(e, false, RunOptions{Reason: reason}); err != nil {
			d.logger.Error("Follower admission failed", "workspace", e.Workspace, "automation", e.Name, "after", done.Name, "error", err)
		}
	}
}
