package commands

import (
	"context"
	"errors"
	"strings"
)

const (
	canName  = "can"
	canUsage = "/can"
)

// Can is the /can command: what the assistant can do in this workspace, and what waits on the owner. describe gathers and words it (the
// same panel the web screen shows); the web composer opens that panel instead of printing the reply, a connector prints it. It only
// reads, and it can grant nothing.
func Can(describe func(ctx context.Context, workspaceID string) (string, error)) Command {
	return Command{
		Name:     canName,
		Usage:    canUsage,
		Summary:  "What I can do here",
		Examples: []string{},
		Run: func(ctx context.Context, req Request) (string, error) {
			if strings.TrimSpace(req.Args) != "" {
				return "", errors.New("/can takes nothing after it: it lists everything I can do here. Type just /can")
			}
			if req.WorkspaceID == "" {
				return "", errors.New("this chat has no workspace to describe")
			}
			return describe(ctx, req.WorkspaceID)
		},
	}
}
