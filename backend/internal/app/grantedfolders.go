package app

import (
	"context"

	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// initGrantedFolders lets the capabilities tool say which folders the owner granted the chat's workspace, so a question like "what is in
// my granted folders" has an answer without any of it living in the system prompt. A connector chat gets none: its replies leave the
// house, and /can drops folders there for the same reason. No tool registry, nothing to wire.
func (c *Container) initGrantedFolders(s *AppServices) {
	registry := localRegistry(s.toolProvider)
	if registry == nil {
		return
	}
	registry.GrantedFolders = grantedFoldersOf(handlers.NewWorkspaceService(s.Persistence()))
}

func grantedFoldersOf(workspaces handlers.WorkspaceService) func(context.Context) []models.FolderGrant {
	return func(ctx context.Context) []models.FolderGrant {
		if models.OriginConnector(ctx) != "" {
			return nil
		}
		cfg, err := workspaces.GetConfig(models.GetWorkspaceID(ctx))
		if err != nil || cfg == nil {
			return nil
		}
		return cfg.Grants
	}
}
