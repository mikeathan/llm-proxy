package app

import (
	"context"
	"testing"

	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

type grantsOnly struct {
	handlers.WorkspaceService
	grants []models.FolderGrant
}

func (g grantsOnly) GetConfig(string) (*models.WorkspaceConfig, error) {
	return &models.WorkspaceConfig{Grants: g.grants}, nil
}

// The capabilities tool lists the chat's own grants, and a connector chat (whose replies leave the house) none.
func TestGrantedFoldersOf(t *testing.T) {
	list := grantedFoldersOf(grantsOnly{grants: []models.FolderGrant{{Path: "/data/a", Mode: models.GrantRead}}})
	if got := list(models.WithWorkspaceID(context.Background(), "workspace-1")); len(got) != 1 || got[0].Path != "/data/a" {
		t.Errorf("web chat got %+v", got)
	}
	if got := list(models.WithOriginConnector(context.Background(), "telegram")); len(got) != 0 {
		t.Errorf("connector chat got %+v", got)
	}
}

// The capabilities tool says where the switch is only for a tool the chat's own workspace guardrails turn off.
func TestGuardrailFixOf_NamesTheSwitchForTheWorkspacesOwnGuardrails(t *testing.T) {
	fix := guardrailFixOf(func(ws string) []string {
		if ws == "home" {
			return []string{models.ToolTerminalExecute}
		}
		return nil
	})
	home := models.WithWorkspaceID(context.Background(), "home")
	if got := fix(home, models.ToolTerminalExecute); got != guardrailOffFix {
		t.Errorf("guardrail-off tool: %q, want %q", got, guardrailOffFix)
	}
	if got := fix(home, models.ToolFileRead); got != "" {
		t.Errorf("a tool no guardrail turns off has no fix: %q", got)
	}
	if got := fix(models.WithWorkspaceID(context.Background(), "other"), models.ToolTerminalExecute); got != "" {
		t.Errorf("another workspace's guardrails do not apply: %q", got)
	}
}
