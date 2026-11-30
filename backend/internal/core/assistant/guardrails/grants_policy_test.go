package guardrails

import (
	"testing"

	"llm-proxy/internal/platform/storage"
	"llm-proxy/models"
)

// Granted folders are not a guardrail layer. A workspace that has grants and no layer must keep the global policy exactly: a zero layer
// would switch off notification review (MergeWith applies a layer's zero values) and the shell idle timeout.
func TestGrantedFolders_DoNotChangeThePolicyOfAWorkspaceWithoutALayer(t *testing.T) {
	global := models.AgentGuardrailsConfig{
		Communication: models.CommunicationGuardrailsConfig{Enabled: true, RequireReview: true},
		Terminal:      models.TerminalGuardrailsConfig{Enabled: true, SessionIdleTimeoutSeconds: 1800},
	}
	ws := &models.WorkspaceConfig{Grants: []models.FolderGrant{{Path: "/data", Mode: models.GrantRead}}}
	e := NewGuardrailEngine(func() models.AgentGuardrailsConfig { return global }, storage.NewPathResolver("", "", ""), nil,
		func(string) (*models.WorkspaceConfig, error) { return ws, nil })
	got := e.mergedCfg("w1")
	if !got.Communication.RequireReview || got.Terminal.SessionIdleTimeoutSeconds != 1800 {
		t.Fatalf("a workspace with grants and no layer changed the policy: %+v", got)
	}
}
