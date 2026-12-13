package goaltool

import (
	"context"
	"errors"
	"strings"
	"testing"

	"llm-proxy/internal/core/goals"
	"llm-proxy/models"
)

type fakeSvc struct {
	proposed goals.Request
	reported goals.Report
	repID    string
	err      error
}

func (f *fakeSvc) Propose(_ context.Context, q goals.Request) (goals.Goal, error) {
	f.proposed = q
	return goals.Goal{Title: q.Title}, f.err
}
func (f *fakeSvc) Report(id string, r goals.Report) error { f.repID, f.reported = id, r; return f.err }

func chat() context.Context {
	ctx := models.WithWorkspaceID(context.Background(), "ws")
	return models.WithShownTools(ctx, map[string]bool{"read_file": true, models.ToolProposeGoal: true, models.ToolScheduleFollowUp: true})
}

func goalRunCtx() context.Context {
	return models.WithUnattendedRun(models.WithTaskName(context.Background(), goals.Ref("abc")))
}

func TestPropose_TakesTheChatsGrantsAndNeverFromTheModel(t *testing.T) {
	f := &fakeSvc{}
	out, err := propose(chat(), f, proposeArgs{Title: "Flat", Outcome: "find one", CheckEveryHours: 0})
	if err != nil || !strings.Contains(out, "has not started") {
		t.Fatalf("%q %v", out, err)
	}
	if f.proposed.Workspace != "ws" || f.proposed.Every.Hours() != 24 {
		t.Errorf("%+v", f.proposed)
	}
	for _, tool := range f.proposed.Tools {
		if tool == models.ToolScheduleFollowUp {
			t.Errorf("a goal is not given the follow-up tool: %v", f.proposed.Tools)
		}
	}
}

func TestPropose_RefusedInAnUnattendedRunAndWhenTheServiceRefuses(t *testing.T) {
	f := &fakeSvc{}
	if _, err := propose(models.WithUnattendedRun(chat()), f, proposeArgs{Outcome: "x"}); err == nil {
		t.Error("a goal run cannot propose a goal")
	}
	f.err = goals.ErrTooMany
	if _, err := propose(chat(), f, proposeArgs{Outcome: "x"}); !errors.Is(err, goals.ErrTooMany) {
		t.Errorf("%v", err)
	}
}

func TestReport_ReadsTheGoalFromTheRunNotTheModel(t *testing.T) {
	f := &fakeSvc{}
	if _, err := report(goalRunCtx(), f, reportArgs{Progress: "some", Summary: "s", NextCheckHours: 2.5}); err != nil {
		t.Fatal(err)
	}
	if f.repID != "abc" || f.reported.Progress != goals.ProgressSome || f.reported.Next.Hours() != 2.5 {
		t.Errorf("%q %+v", f.repID, f.reported)
	}
	if _, err := report(chat(), f, reportArgs{Progress: "some", Summary: "s"}); err == nil {
		t.Error("a chat has no goal to report on")
	}
}

func TestModules_ProposeIsForAChatAndReportForAGoalRunOnly(t *testing.T) {
	attended := func(ctx context.Context) bool { return !models.IsUnattendedRun(ctx) }
	p, r := ProposeModule(&fakeSvc{}, attended), ReportModule(&fakeSvc{})
	if !p.Available(chat()) || p.Available(goalRunCtx()) {
		t.Error("propose_goal: chat only")
	}
	if r.Available(chat()) || !r.Available(goalRunCtx()) {
		t.Error("report_goal_progress: a goal's run only")
	}
	if r.Available(models.WithUnattendedRun(models.WithTaskName(context.Background(), "followup-x"))) {
		t.Error("a follow-up run is not a goal run")
	}
}
