package app

import (
	"context"
	"testing"

	"llm-proxy-stacks/sdk"

	assistantPkg "llm-proxy/internal/core/assistant"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// workspaceOnlyProvider lists host_check only when the context names a workspace, as the real tool does until a workspace has an audit.
type workspaceOnlyProvider struct{ assistantPkg.ToolProvider }

func (workspaceOnlyProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	if models.GetWorkspaceID(ctx) == "" {
		return nil, nil
	}
	return []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: models.ToolHostCheck}}}, nil
}
func (workspaceOnlyProvider) UseNativeTools() bool { return false }

type grantsWorkspaces struct{ handlers.WorkspaceService }

func (grantsWorkspaces) GetConfig(string) (*models.WorkspaceConfig, error) {
	return &models.WorkspaceConfig{Grants: []models.FolderGrant{{Path: "/data/notes", Mode: models.GrantRead}}}, nil
}

// The panel must say what the chat is shown, not what the registry holds: the chat lists tools with the run's workspace on the context.
func TestCapabilityFacts_AreWhatTheChatIsShownForThatWorkspace(t *testing.T) {
	s := &AppServices{toolProvider: workspaceOnlyProvider{}}
	facts, err := capabilityFacts(s, grantsWorkspaces{})(context.Background(), "workspace-1", "")
	if err != nil {
		t.Fatal(err)
	}
	if !facts.Visible[models.ToolHostCheck] || facts.Visible[models.ToolFileRead] {
		t.Fatalf("visible = %v, want only host_check", facts.Visible)
	}
	if len(facts.GrantedFolders) != 1 || facts.GrantedFolders[0] != "/data/notes" {
		t.Fatalf("folders = %v", facts.GrantedFolders)
	}
	panel := capabilities.BuildPanel(facts)
	var read capabilities.Item
	for _, a := range panel.Areas {
		for _, it := range a.Items {
			if it.Tool == models.ToolFileRead && a.ID == "files" && it.Label == "Read and change files in the workspace" {
				read = it
			}
		}
	}
	if read.Status == capabilities.StatusReady {
		t.Fatalf("file tools are not shown to this chat, yet the panel says %+v", read)
	}
}

// An HTTP source's parts are its reads, behind its one tool; an MCP server's parts are its tools.
func TestServiceFact_SourcesAndServers(t *testing.T) {
	src := serviceFact(stacksdk.Service{Kind: stacksdk.ServiceHTTP, Name: "jellyfin", Status: stacksdk.ServiceReady, Tool: "source__jellyfin", Parts: []stacksdk.ServicePart{{Name: "counts"}}})
	if len(src.Tools) != 1 || src.Tools[0].Name != "source__jellyfin" || len(src.Reads) != 1 || src.Reads[0].Name != "counts" {
		t.Fatalf("source: %+v", src)
	}
	srv := serviceFact(stacksdk.Service{Kind: stacksdk.ServiceMCP, Name: "nh", Status: stacksdk.ServiceReady, Ask: true, Parts: []stacksdk.ServicePart{{Name: "mcp__nh__q", About: "q"}}})
	if len(srv.Tools) != 1 || srv.Tools[0].About != "q" || len(srv.Reads) != 0 || !srv.Ask {
		t.Fatalf("server: %+v", srv)
	}
}
