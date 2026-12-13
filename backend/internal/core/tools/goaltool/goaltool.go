// Package goaltool gives the assistant the two tools of standing goals. propose_goal, in an attended chat, saves a suggestion the owner confirms on the
// Reminders page: it starts nothing, and the goal's runs get no more access than the chat that proposed it. report_goal_progress is offered to a goal's
// own run alone, so a chat never sees it: it is how a check says what it did and found. Neither tool can make a goal or a follow-up from a goal's run
// (depth 1).
package goaltool

import (
	"context"
	"fmt"
	"strings"
	"time"

	"llm-proxy/internal/core/goals"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/core/tools/followuptool"
	"llm-proxy/models"
)

// defaultEveryHours is how often a proposed goal is looked at when the assistant does not say.
const defaultEveryHours = 24

// Service is the goal service as the tools use it: *goals.Service.
type Service interface {
	Propose(ctx context.Context, q goals.Request) (goals.Goal, error)
	Report(id string, r goals.Report) error
}

// ProposeModule builds the module of propose_goal. attended says whether it is offered on this run (an attended chat while Reminders is on).
func ProposeModule(s Service, attended func(ctx context.Context) bool) toolregistry.Module {
	return toolregistry.Module{
		Handlers:  map[string]toolregistry.ToolHandler{models.ToolProposeGoal: toolregistry.Handle(func(ctx context.Context, a proposeArgs) (any, error) { return propose(ctx, s, a) })},
		Available: attended,
		Fix:       "Goals work in chat while Reminders is switched on.",
	}
}

// ReportModule builds the module of report_goal_progress: offered to a goal's own run and to nothing else.
func ReportModule(s Service) toolregistry.Module {
	return toolregistry.Module{
		Handlers:  map[string]toolregistry.ToolHandler{models.ToolReportGoalProgress: toolregistry.Handle(func(ctx context.Context, a reportArgs) (any, error) { return report(ctx, s, a) })},
		Available: goalRun,
	}
}

// goalRun says whether ctx is a goal's own run: unattended, named for a goal by the dispatcher (never by the model).
func goalRun(ctx context.Context) bool {
	_, ok := goalOf(ctx)
	return ok && models.IsUnattendedRun(ctx)
}

func goalOf(ctx context.Context) (string, bool) { return goals.IDOf(models.GetTaskName(ctx)) }

type proposeArgs struct {
	Title           string `json:"title"`
	Outcome         string `json:"outcome"`
	SuccessCheck    string `json:"success_check"`
	Constraints     string `json:"constraints"`
	CheckEveryHours int    `json:"check_every_hours"`
}

func propose(ctx context.Context, s Service, a proposeArgs) (string, error) {
	if models.IsUnattendedRun(ctx) {
		return "", fmt.Errorf("a goal cannot be proposed from an unattended run")
	}
	tools, model, scope, err := followuptool.Grants(ctx)
	if err != nil {
		return "", err
	}
	hours := a.CheckEveryHours
	if hours <= 0 {
		hours = defaultEveryHours
	}
	g, err := s.Propose(ctx, goals.Request{Workspace: models.GetWorkspaceID(ctx), Title: a.Title, Outcome: a.Outcome, SuccessCheck: a.SuccessCheck,
		Constraints: a.Constraints, Every: time.Duration(hours) * time.Hour, Model: model, Tools: tools, Scope: scope})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Goal proposed: %q. It has not started. It waits on the Reminders page for the owner's one click to approve it; then I will work at it on my own, "+
		"with no more access than this chat has, and tell the owner when I find something. Tell the owner it is waiting there.", g.Title), nil
}

type reportArgs struct {
	Progress       string   `json:"progress"`
	Summary        string   `json:"summary"`
	Findings       []string `json:"findings"`
	Question       string   `json:"question"`
	NextCheckHours float64  `json:"next_check_hours"`
}

func report(ctx context.Context, s Service, a reportArgs) (string, error) {
	id, ok := goalOf(ctx)
	if !ok || !models.IsUnattendedRun(ctx) {
		return "", fmt.Errorf("this tool reports a goal's own check; there is no goal here")
	}
	err := s.Report(id, goals.Report{Progress: goals.Progress(strings.TrimSpace(a.Progress)), Summary: a.Summary, Findings: a.Findings,
		Question: a.Question, Next: time.Duration(a.NextCheckHours * float64(time.Hour))})
	if err != nil {
		return "", err
	}
	return "Report saved. Stop now: the owner is told only if there is a finding, a question or a change.", nil
}
