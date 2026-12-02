// Package secretstool gives the assistant the Agents secrets pass as the agent_secrets_check tool: it reads the files agents wrote in the
// run's own workspace and says which ones hold a key- or token-shaped string, by place and kind only. The value never leaves the file. It is
// offered in the owner's own attended chat only (G4 of the Feature Builder design): a place is a name an agent chose, and the answer is
// about what agents wrote, so an unattended run or a connector chat gets nothing.
package secretstool

import (
	"context"
	"fmt"
	"strings"

	"llm-proxy-stacks/sdk"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/models"
)

// maxListed bounds the places sent to the model; the cut is stated.
const maxListed = 25

// fix is what the capabilities tool tells the owner while the tool is hidden.
const fix = "Looking for keys and tokens in what agents wrote works in your own chat (not in an unattended run or a connector chat), inside a workspace."

// Scanner reads one workspace by id: agentwatch.Scanner's ScanWorkspace.
type Scanner func(ctx context.Context, workspaceID string) ([]stacksdk.SecretHit, error)

// Module builds the tool module. It asks only for the run's own workspace, never one the model names.
func Module(scan Scanner) toolregistry.Module {
	return toolregistry.Module{
		Handlers: map[string]toolregistry.ToolHandler{
			models.ToolAgentSecrets: toolregistry.Handle(func(ctx context.Context, _ struct{}) (any, error) { return answer(ctx, scan) }),
		},
		Available: func(ctx context.Context) bool {
			return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == "" && models.GetWorkspaceID(ctx) != ""
		},
		Fix: fix,
	}
}

func answer(ctx context.Context, scan Scanner) (string, error) {
	hits, err := scan(ctx, models.GetWorkspaceID(ctx))
	if err != nil {
		return "", fmt.Errorf("failed to look for keys in this workspace: %w", err)
	}
	shown, more := hits, 0
	if len(hits) > maxListed {
		shown, more = hits[:maxListed], len(hits)-maxListed
	}
	var list strings.Builder
	for _, h := range shown {
		fmt.Fprintf(&list, "%s: %s\n", h.Where, h.Kind)
	}
	return header(len(hits), more) + "\n" + prompts.FenceData(strings.TrimRight(list.String(), "\n"), prompts.SourceAgentFiles), nil
}

// limits is said every time, so an empty list is never read as an all-clear.
const limits = " It reads regular files of at most 1 MiB in this workspace (not hidden folders, node_modules or links, and at most 5000 files). The values are never shown."

// header is fixed wording and numbers only: nothing an agent wrote can reach it.
func header(n, more int) string {
	h := "agent_secrets_check: a look at the files agents wrote in this workspace for text shaped like a key or token."
	switch n {
	case 0:
		h += " No such text was found, which does not prove there is none."
	case 1:
		h += " 1 place holds one."
	default:
		h += fmt.Sprintf(" %d places hold one.", n)
	}
	if more > 0 {
		h += fmt.Sprintf(" %d more are left out of the list.", more)
	}
	return h + limits
}
