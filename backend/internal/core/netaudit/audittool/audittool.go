// Package audittool lets the assistant start one of the owner's network audits now, as the audit_start tool. It runs an audit the owner
// already set up, with the settings and scan ranges it already has: it widens nothing, takes no target from the model and names no other
// workspace. The tool is the same run the Run button starts (a manual trigger on the dispatcher), so it queues behind running work. It is
// offered in the owner's own attended chat only (G4 of the Feature Builder design): an unattended run may be steered by text it read, and
// whoever writes to a connector chat is not the owner.
package audittool

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// fix is what the capabilities tool tells the owner while the tool is hidden.
const fix = "Starting an audit works in your own chat (not in an unattended run or a connector chat) once a network audit is set up in this workspace."

// Outcomes of a start, as the dispatcher reports them.
const (
	Started = "started"
	Queued  = "queued"
	Skipped = "skipped"
)

// Start asks the dispatcher to run the named automation of a workspace now.
type Start func(workspaceID, name string) (status string, position int, err error)

type input struct {
	Name string `json:"name"`
}

// Module builds the tool module. audits names the network audits of a workspace, resolved on the server for the run's own workspace.
func Module(start Start, audits func(workspaceID string) []string) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolAuditStart: toolregistry.Handle(func(ctx context.Context, in input) (any, error) { return answer(ctx, start, audits, in) }),
		},
		Available: func(ctx context.Context) bool {
			return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == "" && len(audits(models.GetWorkspaceID(ctx))) > 0
		},
		Fix: fix,
	}
}

func answer(ctx context.Context, start Start, audits func(string) []string, in input) (string, error) {
	workspace := models.GetWorkspaceID(ctx)
	names := audits(workspace)
	name, err := pick(names, strings.TrimSpace(in.Name))
	if err != nil {
		return "", err
	}
	status, position, err := start(workspace, name)
	if err != nil {
		return "", fmt.Errorf("failed to start the audit %s: %w", name, err)
	}
	switch status {
	case Queued:
		return fmt.Sprintf("audit_start: the audit %s is queued at position %d behind other work and runs when it reaches the front. Its findings come to network_findings when it ends.", name, position), nil
	case Skipped:
		return fmt.Sprintf("audit_start: the audit %s was not started because the run lane is busy. Nothing ran; ask again in a while.", name), nil
	default:
		return fmt.Sprintf("audit_start: the audit %s has started. It takes a while; its findings come to network_findings when it ends. It scans only what its saved settings and the allowed ranges permit.", name), nil
	}
}

// pick chooses the audit: the only one when none is named, else the named one if it is one of this workspace's audits.
func pick(names []string, asked string) (string, error) {
	switch {
	case asked != "" && slices.Contains(names, asked):
		return asked, nil
	case asked != "":
		return "", fmt.Errorf("no network audit named %q in this workspace; the audits are: %s", asked, strings.Join(names, ", "))
	case len(names) == 1:
		return names[0], nil
	case len(names) == 0:
		return "", fmt.Errorf("no network audit is set up in this workspace")
	default:
		return "", fmt.Errorf("this workspace has several audits; name one of: %s", strings.Join(names, ", "))
	}
}
