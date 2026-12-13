package app

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"llm-proxy/internal/core/tools"
	"os"
	"path/filepath"
	"sync"
	"time"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/attention"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/followup"
	"llm-proxy/internal/core/goals"
	"llm-proxy/internal/core/tools/followuptool"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// followUpsFile is the file in the data folder that keeps the follow-ups: the assistant's notes to itself (ADR-0117).
const followUpsFile = "followups.json"

// initFollowUps gives the assistant the schedule_followup tool and starts the follow-up service. The service needs the Reminders stack (it holds the
// timers) and the dispatcher (it runs the follow-up); without the stack there is no tool, and everything else is unaffected. The stack tells the service a
// timer is due through the followup port (newRemindersHost), which reads s.followups when asked, so start order does not matter.
func (c *Container) initFollowUps(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if s.netaudit == nil || s.netaudit.Reminders == nil || registry == nil {
		logging.Warn("follow-ups disabled: the Reminders stack or the tool registry is unavailable")
		return
	}
	root := s.AppCtx.RootDir()
	svc, err := followup.New(followup.Deps{
		Store:           &followUpStore{path: filepath.Join(root, followUpsFile)},
		Timers:          followUpTimers{p: &remindersPort{h: s.netaudit.Reminders}},
		Runner:          followUpRunner{s: s},
		Sender:          followUpSender{s: s},
		WorkspaceExists: workspaceChecker(s),
	})
	if err != nil {
		logging.Warn("follow-ups disabled: the saved follow-ups could not be read", "error", err)
		return
	}
	s.followups = svc
	s.AppCtx.AfterFactoryReset("Your follow-ups", func() error { return removeIfPresent(filepath.Join(root, followUpsFile)) })
	attended := func(ctx context.Context) bool {
		return !models.IsUnattendedRun(ctx) && !s.AppCtx.GetSettings().Reminders.Effective().Disabled
	}
	registry.Use(followuptool.Module(svc, attended, time.Now))
}

// followUpControl is the service as the handlers read it, or nil while there is none (a nil *Service inside the interface would not be nil).
func (s *AppServices) followUpControl() handlers.FollowUpControl {
	if s.followups == nil {
		return nil
	}
	return s.followups
}

func removeIfPresent(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, os.ErrNotExist) {
		return err
	}
	return nil
}

// followUpStore keeps the records in one small JSON file, written whole and atomically.
type followUpStore struct {
	path string
	mu   sync.Mutex
}

func (f *followUpStore) Load() ([]followup.Record, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var recs []followup.Record
	if err := json.Unmarshal(data, &recs); err != nil {
		return nil, fmt.Errorf("the follow-ups file is not readable: %w", err)
	}
	return recs, nil
}

func (f *followUpStore) Save(recs []followup.Record) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := json.MarshalIndent(recs, "", "  ")
	if err != nil {
		return err
	}
	return storage.WriteAtomic(f.path, "followups-*.tmp", data, storage.ClassData)
}

// followUpTimers holds a follow-up's timer in the Reminders stack: its id and a time, never the task.
type followUpTimers struct{ p *remindersPort }

func (t followUpTimers) Set(ctx context.Context, ref string, at time.Time) error {
	return t.p.SetTimer(ctx, ref, at)
}

func (t followUpTimers) Cancel(ctx context.Context, ref string) error {
	return t.p.CancelTimer(ctx, ref)
}

// followUpRunPrefix starts the name a follow-up run is kept under.
const followUpRunPrefix = "followup-"

// followUpRunner runs a follow-up as one unattended run through the dispatcher's lane, with the grants the chat gave it.
type followUpRunner struct{ s *AppServices }

func (r followUpRunner) Run(_ context.Context, job followup.Job, done func(followup.Outcome)) error {
	if r.s.dispatcher == nil || r.s.persistence == nil {
		return errors.New("the run scheduler is not ready")
	}
	if !r.s.persistence.WorkspaceExists(job.Workspace) {
		return followup.ErrGone
	}
	return r.s.dispatcher.RunOneOff(automation.OneOff{
		Workspace: job.Workspace, Name: followUpRunPrefix + job.ID, Task: job.Task, Model: job.Model, Tools: job.Tools, Scope: job.Scope,
		Reason: &models.RunReason{Kind: models.RunReasonFollowUp, Summary: "A follow-up the assistant set for itself", SourceID: job.ID},
	}, func(res automation.OneOffResult) { done(followup.Outcome{Output: res.Report, Err: res.Err}) })
}

// safeFollowUpText is the one place a follow-up's text is checked before it leaves the machine: a run's error or answer can
// carry a key (an address with a key in it, a token the model repeated). Key-shaped values are blanked; a stated credential
// holds the whole text back, and the answer stays on the Reminders page.
func safeFollowUpText(text string) string {
	text = tools.RedactSecrets(text)
	if tools.ContainsCredentialAssignment(text) {
		return "A follow-up finished, but its text looked like it held a secret, so it was not sent. Open the Reminders page for it."
	}
	return text
}

// followUpSender tells the owner on every connector they enabled, as plain text.
type followUpSender struct {
	s *AppServices
	// source names the notice for the attention policy; empty is a follow-up.
	source string
}

func (f followUpSender) Send(ctx context.Context, text string) error {
	text = safeFollowUpText(text)
	c := communicationTools(f.s.toolProvider)
	if c == nil {
		return nil // no connector is set up: the answer is on the Reminders page
	}
	if f.s.attention != nil {
		// An answer is the assistant's own message: a normal one, held for the digest in quiet hours when the owner turned the policy on.
		_, err := f.s.attention.Submit(ctx, attention.Notice{Source: cmp.Or(f.source, "follow-up"), Urgency: attention.UrgencyNormal, Body: text, Plain: true})
		return err
	}
	return c.NotifyAllPlain(ctx, text, "")
}

// followUpPort is the followup port of the Reminders stack: a due timer is told to the service by id. The service is read when asked.
type followUpPort struct{ s *AppServices }

func (p followUpPort) Fire(ctx context.Context, ref string) error {
	if id, ok := goals.IDOf(ref); ok {
		return p.fireGoal(ctx, id)
	}
	svc := p.s.followups
	if svc == nil {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "follow-ups are not ready")
	}
	err := svc.Fire(ctx, ref)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, followup.ErrNotFound):
		return stacksdk.Errorf(stacksdk.CodeNotFound, "no such follow-up")
	case errors.Is(err, followup.ErrBusy):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "the run could not be started now")
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, "the follow-up could not be started")
}

// workspaceChecker lets the service refuse a follow-up for a workspace that is not there; with no storage it checks nothing.
func workspaceChecker(s *AppServices) func(string) bool {
	if s.persistence == nil {
		return nil
	}
	return s.persistence.WorkspaceExists
}
