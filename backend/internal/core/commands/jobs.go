package commands

import (
	"context"
	"errors"
	"fmt"

	"llm-proxy/internal/core/assistant/toolpolicy"
)

const exitName = "exit"

// job is one build command: its name, what it builds and an example, for the menu.
type job struct {
	job      toolpolicy.Job
	builds   string
	example  string
	preview  string
	noArgsIs string
}

var jobs = []job{
	{toolpolicy.JobScript, "a script that computes from your data", "sum the garden and attic readings from nodeherder", "Runs with the script-building tools in full", "say what the script should compute after /script"},
	{toolpolicy.JobPanel, "a panel that shows values", "show the garden temperature and the weather alerts from nodeherder", "Runs with the panel-building tools in full", "say what the panel should show after /panel"},
	{toolpolicy.JobWidget, "a widget to use: a gauge, a calculator, a game", "a round gauge of this computer's memory and CPU use", "Runs with the widget-building tool in full", "say what the widget should do after /widget"},
	{toolpolicy.JobCreate, "a board, source, watch or read", "watch the attic sensor and tell me when it reads wet", "Runs with every drafting tool in full", "say what to create after /create"},
}

// Jobs are the build commands (/script, /panel, /widget, /create) and /exit. A build command is a turn command: the message that follows runs with the
// job's tools whole and the rest as stubs, so a small window keeps room for the work (ADR-0157). The web chat keeps the job for the follow-ups
// until /exit; a connector starts a fresh conversation every time, so the job applies to that message only.
func Jobs() []Command {
	out := make([]Command, 0, len(jobs)+1)
	for _, j := range jobs {
		out = append(out, j.command())
	}
	return append(out, Command{
		Name:    exitName,
		Usage:   "/" + exitName,
		Summary: "Leave /script, /panel, /widget or /create and go back to the full tool list",
		Run: func(context.Context, Request) (string, error) {
			return "Back to the full tool list.", nil
		},
		ClearsJob: true,
	})
}

func (j job) command() Command {
	name := string(j.job)
	return Command{
		Name:     name,
		Usage:    fmt.Sprintf("/%s <what to build>", name),
		Summary:  "Build " + j.builds + "; stays on for follow-ups until /exit",
		Examples: []string{j.example},
		Turn: func(_ context.Context, req Request) (TurnStart, error) {
			if req.Args == "" {
				return TurnStart{}, errors.New(j.noArgsIs)
			}
			return TurnStart{Spec: TurnSpec{Message: req.Args, Job: name}, Preview: j.preview}, nil
		},
	}
}
