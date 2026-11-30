package toolpolicy

import (
	"context"
	"testing"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// ctxProvider lists a tool only when the context names a workspace, as a tool that is hidden until a workspace has
// an audit does (host_check, agent_secrets_check, network_findings).
type ctxProvider struct{}

func (ctxProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	if models.GetWorkspaceID(ctx) == "" {
		return nil, nil
	}
	return []proxy.Tool{{Type: "function", Function: proxy.FunctionSchema{Name: models.ToolHostCheck}}}, nil
}
func (ctxProvider) UseNativeTools() bool { return false }

// The schema is listed once per turn without a tool call's context, so Resolve must put the run's workspace on it:
// a tool whose availability depends on the workspace was otherwise hidden from the model while capabilities said
// it was on (found on vertex 2026-11-30).
func TestResolve_ListsWithTheRunsWorkspace(t *testing.T) {
	for name, p := range map[string]Provider{
		"Resolve":         Resolve(ctxProvider{}, nil, "workspace-1", nil, nil),
		"ResolveForScope": ResolveForScope(ctxProvider{}, nil, "workspace-1", models.NetworkScopeInherit, nil, nil),
	} {
		tools, err := p.ListTools(context.Background())
		if err != nil || !toolNames(tools)[models.ToolHostCheck] {
			t.Errorf("%s: tools = %v, err = %v; want host_check listed", name, tools, err)
		}
	}
}
