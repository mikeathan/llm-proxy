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
