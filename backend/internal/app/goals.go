package app

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/goals"
	"llm-proxy/internal/core/tools/goaltool"
	"llm-proxy/internal/platform/logging"
	"llm-proxy/internal/platform/storage"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// goalsFile is the file in the data folder that keeps the owner's standing goals and their journals.
const goalsFile = "goals.json"

// goalWhen is how a journal line's time is shown to a check.
const goalWhen = "2006-01-02 15:04"

// initGoals gives the assistant propose_goal (and a goal's own run report_goal_progress) and starts the goal service. Like follow-ups it needs the
// Reminders stack (it holds the timers) and the dispatcher (it runs a check); without the stack there are no goals and everything else is unaffected.
// The stack tells the service a timer is due through the follow-up port (followUpPort.Fire routes a goal's ref here).
func (c *Container) initGoals(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if s.netaudit == nil || s.netaudit.Reminders == nil || registry == nil {
		logging.Warn("goals disabled: the Reminders stack or the tool registry is unavailable")
		return
	}
	root := s.AppCtx.RootDir()
	svc, err := goals.New(goals.Deps{
		Store:           &goalStore{path: filepath.Join(root, goalsFile)},
		Timers:          followUpTimers{p: &remindersPort{h: s.netaudit.Reminders}},
		Runner:          goalRunner{s: s},
		Sender:          followUpSender{s: s, source: "goal"},
		WorkspaceExists: workspaceChecker(s),
	})
	if err != nil {
		logging.Warn("goals disabled: the saved goals could not be read", "error", err)
		return
	}
	s.goals = svc
	s.AppCtx.AfterFactoryReset("Your goals", func() error { return removeIfPresent(filepath.Join(root, goalsFile)) })
	attended := func(ctx context.Context) bool {
		return !models.IsUnattendedRun(ctx) && !s.AppCtx.GetSettings().Reminders.Effective().Disabled
	}
	registry.Use(goaltool.ProposeModule(svc, attended))
	registry.Use(goaltool.ReportModule(svc))
}

// StartGoals runs the goals' timer check until ctx ends (Constitution II.2/II.14).
func (s *AppServices) StartGoals(ctx context.Context) {
	if s.goals != nil {
		go s.goals.Run(ctx)
	}
}

// goalControl is the service as the handlers read it, or nil while there is none (a nil *Service inside the interface would not be nil).
func (s *AppServices) goalControl() handlers.GoalControl {
	if s.goals == nil {
		return nil
	}
	return s.goals
}

// fireGoal is a goal's timer coming due.
func (p followUpPort) fireGoal(ctx context.Context, id string) error {
	svc := p.s.goals
	if svc == nil {
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "goals are not ready")
	}
	err := svc.Fire(ctx, id)
	switch {
	case err == nil:
		return nil
	case errors.Is(err, goals.ErrNotFound):
		return stacksdk.Errorf(stacksdk.CodeNotFound, "no such goal")
	case errors.Is(err, goals.ErrBusy):
		return stacksdk.Errorf(stacksdk.CodeUnavailable, "the run could not be started now")
	}
	return stacksdk.Errorf(stacksdk.CodeInternal, "the goal could not be started")
}

// goalStore keeps the goals in one small JSON file, written whole and atomically.
type goalStore struct {
	path string
	mu   sync.Mutex
}

func (f *goalStore) Load() ([]goals.Goal, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := os.ReadFile(f.path)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var gs []goals.Goal
	if err := json.Unmarshal(data, &gs); err != nil {
		return nil, fmt.Errorf("the goals file is not readable: %w", err)
	}
	return gs, nil
}

func (f *goalStore) Save(gs []goals.Goal) error {
	f.mu.Lock()
	defer f.mu.Unlock()
	data, err := json.MarshalIndent(gs, "", "  ")
	if err != nil {
		return err
	}
	return storage.WriteAtomic(f.path, "goals-*.tmp", data, storage.ClassData)
}

// goalRunner runs one check of a goal as one unattended run through the dispatcher's lane, with the grants the goal was made with and the report tool.
type goalRunner struct{ s *AppServices }

func (r goalRunner) Run(_ context.Context, job goals.Job, done func(goals.Outcome)) error {
	if r.s.dispatcher == nil || r.s.persistence == nil {
		return errors.New("the run scheduler is not ready")
	}
	if !r.s.persistence.WorkspaceExists(job.Workspace) {
		return goals.ErrGone
	}
	g := job.Goal
	task := prompts.GoalTask(g.Title, g.Outcome, g.SuccessCheck, g.Constraints, journalLines(g.Recent(goals.PromptEntries)))
	tools := append(slices.Clone(job.Tools), models.ToolReportGoalProgress)
	return r.s.dispatcher.RunOneOff(automation.OneOff{
		Workspace: job.Workspace, Name: goals.Ref(job.ID), Task: task, Framed: true, Model: job.Model, Tools: tools, Scope: job.Scope,
		Reason: &models.RunReason{Kind: models.RunReasonGoal, Summary: "A check of a standing goal", SourceID: job.ID},
	}, func(res automation.OneOffResult) { done(goals.Outcome{Output: res.Report, Err: res.Err}) })
}

// journalLines turns journal entries into the lines a check is shown: the owner's own words are marked, everything else is a past note.
func journalLines(entries []goals.Entry) []prompts.GoalLine {
	out := make([]prompts.GoalLine, 0, len(entries))
	for _, e := range entries {
		text := e.Summary
		if len(e.Findings) > 0 {
			text += " Found: " + strings.Join(e.Findings, "; ")
		}
		by := "CHECK"
		switch e.Kind {
		case goals.KindSteer:
			by = "OWNER"
		case goals.KindState:
			by = "SERVICE"
		}
		out = append(out, prompts.GoalLine{When: e.At.UTC().Format(goalWhen), By: by, Text: text})
	}
	return out
}

// goalGrants is what a goal made on the screen may use: the tools an unattended run of the workspace is offered, as draft_setup would allow them.
func (s *AppServices) goalGrants(ctx context.Context, workspace string) ([]string, error) {
	registry := localRegistry(s.toolProvider)
	if registry == nil {
		return nil, errors.New("goals need the tool registry")
	}
	offers := unattendedOffers(registry, s.guardrailEngine)(models.WithWorkspaceID(ctx, workspace))
	var tools []string
	for _, o := range offers {
		if o.Available {
			tools = append(tools, o.Name)
		}
	}
	if len(tools) == 0 {
		return nil, fmt.Errorf("no tools are available to an unattended run in this workspace")
	}
	return tools, nil
}
