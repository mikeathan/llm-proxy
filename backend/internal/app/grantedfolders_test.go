package app

import (
	"context"
	"testing"

	"llm-proxy/internal/core/assistant/guardrails"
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
	}, func(string, string) guardrails.ToolOffCause { return guardrails.CauseNetwork })
	networkFix, _ := guardrailOffText(guardrails.CauseNetwork)
	home := models.WithWorkspaceID(context.Background(), "home")
	if got := fix(home, models.ToolTerminalExecute); got != networkFix {
		t.Errorf("guardrail-off tool: %q, want %q", got, networkFix)
	}
	if got := fix(home, models.ToolFileRead); got != "" {
		t.Errorf("a tool no guardrail turns off has no fix: %q", got)
	}
	if got := fix(models.WithWorkspaceID(context.Background(), "other"), models.ToolTerminalExecute); got != "" {
		t.Errorf("another workspace's guardrails do not apply: %q", got)
	}
}

// Every cause is said in its own words: none is the generic line, and each names the switch and the screen it lives on.
func TestGuardrailOffText_EachCauseNamesItsSwitch(t *testing.T) {
	seen := map[string]bool{}
	for cause, wantTo := range map[guardrails.ToolOffCause]string{
		guardrails.CauseCommunication:    "guardrails",
		guardrails.CauseNetwork:          "guardrails",
		guardrails.CauseSearchProvider:   "search",
		guardrails.CauseSearchTier:       "",
		guardrails.CauseHostNetwork:      "security",
		guardrails.CauseWorkspaceNetwork: "workspace_guardrails",
	} {
		fix, to := guardrailOffText(cause)
		if fix == guardrailOffFix || fix == "" || seen[fix] {
			t.Errorf("%s: %q is not its own words", cause, fix)
		}
		seen[fix] = true
		if to != wantTo {
			t.Errorf("%s links to %q, want %q", cause, to, wantTo)
		}
	}
}
