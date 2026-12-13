// Package followuptool gives the assistant the schedule_followup tool (ADR-0117): a note to itself it acts on later, "I will check again tomorrow at 10".
//
// The tool reads the chat's own grants from the run context (the tools it is shown, the model, the network scope) and never from the model's arguments, so
// a follow-up can only ever be as wide as the chat that made it. It is offered in attended chat only: an unattended run, and so a follow-up run, cannot
// make another one.
package followuptool

import (
	"context"
	"fmt"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/core/followup"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// layout is how a time is given in the tool's local form and read back to the owner.
const (
	inLayout  = "2006-01-02 15:04"
	outLayout = "Mon 2 Jan 2006 15:04"
)

// Scheduler is the follow-up service as the tool uses it: *followup.Service.
type Scheduler interface {
	Schedule(ctx context.Context, q followup.Request) (followup.Record, error)
}

// Module builds the tool module. available says whether the tool is offered on this run (an attended chat while Reminders is on).
func Module(s Scheduler, available func(ctx context.Context) bool, now func() time.Time) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolScheduleFollowUp: toolregistry.Handle(func(ctx context.Context, a args) (any, error) { return schedule(ctx, s, now(), a) }),
		},
		Available: available,
		Fix:       "Follow-ups work in chat while Reminders is switched on.",
	}
}

type args struct {
	Task      string `json:"task"`
	When      string `json:"when"`
	InMinutes int    `json:"in_minutes"`
}

// Grants is what the chat may do, for a tool that makes something later no wider than the chat (a proposed goal does the same).
func Grants(ctx context.Context) (tools []string, model string, scope models.NetworkScope, err error) {
	return grants(ctx)
}

// grants reads what the chat may do. A chat whose tools cannot be read makes no follow-up: an empty list would mean every tool.
func grants(ctx context.Context) (tools []string, model string, scope models.NetworkScope, err error) {
	shown, ok := models.ShownToolsFrom(ctx)
	if !ok {
		return nil, "", "", fmt.Errorf("a follow-up could not be made: this chat's tools could not be read")
	}
	for name, on := range shown {
		if on && name != models.ToolScheduleFollowUp {
			tools = append(tools, name)
		}
	}
	slices.Sort(tools)
	if len(tools) == 0 {
		return nil, "", "", fmt.Errorf("a follow-up could not be made: this chat has no tools a follow-up could use")
	}
	scope, _ = models.RunNetworkScopeFrom(ctx)
	return tools, models.GetModelOverride(ctx), scope, nil
}

// due turns the arguments into a time: in_minutes counts from now; when is a local "YYYY-MM-DD HH:MM" in the chat's zone, or RFC 3339.
func due(ctx context.Context, now time.Time, a args) (time.Time, *time.Location, error) {
	loc := time.UTC
	if zone := models.ChatTimezone(ctx); zone != "" {
		if l, err := time.LoadLocation(zone); err == nil {
			loc = l
		}
	}
	switch {
	case a.InMinutes > 0 && strings.TrimSpace(a.When) != "":
		return time.Time{}, nil, fmt.Errorf("pass either in_minutes or when, not both")
	case a.InMinutes > 0:
		return now.Add(time.Duration(a.InMinutes) * time.Minute), loc, nil
	case strings.TrimSpace(a.When) == "":
		return time.Time{}, nil, fmt.Errorf("say when: pass in_minutes, or when as 'YYYY-MM-DD HH:MM'")
	}
	when := strings.TrimSpace(a.When)
	if at, err := time.Parse(time.RFC3339, when); err == nil {
		return at, loc, nil
	}
	at, err := time.ParseInLocation(inLayout, when, loc)
	if err != nil {
		return time.Time{}, nil, fmt.Errorf("'when' must be 'YYYY-MM-DD HH:MM' in the owner's zone, for example '2026-12-06 10:00'")
	}
	return at, loc, nil
}

func schedule(ctx context.Context, s Scheduler, now time.Time, a args) (string, error) {
	at, loc, err := due(ctx, now, a)
	if err != nil {
		return "", err
	}
	tools, model, scope, err := grants(ctx)
	if err != nil {
		return "", err
	}
	rec, err := s.Schedule(ctx, followup.Request{Workspace: models.GetWorkspaceID(ctx), Task: a.Task, At: at, Model: model, Tools: tools, Scope: scope})
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("Follow-up saved for %s (%s). When it comes due I will do this on my own, with no more access than this chat has, and tell the owner what I find: %s. "+
		"Tell the owner this exact time. The owner can see and cancel it on the Reminders page.", rec.DueAt.In(loc).Format(outLayout), loc, rec.Task), nil
}
