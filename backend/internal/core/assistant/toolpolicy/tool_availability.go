// Package toolpolicy resolves the tool schema an agent can see from guardrail
// policy plus caller constraints, and (soon) the per-tool failure policy.
//
// It is the single narrow waist: every strategy and channel consumes
// deps.Provider.ListTools, so resolving here guarantees nothing that guardrail
// policy statically disables is ever exposed.
package toolpolicy

import (
	"context"

	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// Provider is the narrow tool-provider surface this package filters. Declared
// locally (consumer-defined) so the policy package never imports the assistant
// root — which would be an import cycle. Values of assistant.ToolProvider
// satisfy it structurally.
type Provider interface {
	ListTools(ctx context.Context) ([]proxy.Tool, error)
	UseNativeTools() bool
}

// Resolve applies the guardrail-derived static tool exclusions
// (DisabledToolNames, workspace-tier) plus the caller's allowed/excluded tool
// sets. Intersection: allow ∩ exclude ∩ guardrail-disabled. Used when the run
// has no explicit network scope (chat, default automations).
func Resolve(base Provider, gr *guardrails.GuardrailEngine, workspaceID string, allowed, excluded []string) Provider {
	if gr != nil {
		excluded = append(excluded, gr.DisabledToolNames(workspaceID)...)
	}
	return inWorkspace(applyFilter(base, allowed, excluded), workspaceID)
}

// ResolveForScope resolves schema availability for a run carrying an explicitly
// resolved network scope (automation grant, plan §4.4). Inherit/unknown
// delegates to the workspace-tier resolution.
func ResolveForScope(base Provider, gr *guardrails.GuardrailEngine, workspaceID string, scope models.NetworkScope, allowed, excluded []string) Provider {
	if scope == models.NetworkScopeInherit || !scope.Valid() || gr == nil {
		return Resolve(base, gr, workspaceID, allowed, excluded)
	}
	excluded = append(excluded, gr.DisabledToolNamesForScope(workspaceID, scope)...)
	return inWorkspace(applyFilter(base, allowed, excluded), workspaceID)
}

// inWorkspace lists the tools with the run's workspace on the context, as a tool call has it. The schema is listed
// once per turn from the turn's own context, which names no workspace; a tool whose availability depends on the
// workspace (host_check, agent_secrets_check, network_findings: an audit exists) was hidden from the model while the
// capabilities tool, run as a tool call, said it was on.
func inWorkspace(inner Provider, workspaceID string) Provider {
	return &workspaceProvider{inner: inner, workspaceID: workspaceID}
}

type workspaceProvider struct {
	inner       Provider
	workspaceID string
}

func (w *workspaceProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	return w.inner.ListTools(models.WithWorkspaceID(ctx, w.workspaceID))
}

func (w *workspaceProvider) UseNativeTools() bool { return w.inner.UseNativeTools() }

// applyFilter wraps base in a filteredProvider when the allowed or excluded
// sets are non-empty; otherwise it returns base unwrapped so the common case
// adds no indirection.
func applyFilter(base Provider, allowed, excluded []string) Provider {
	if len(allowed) == 0 && len(excluded) == 0 {
		return base
	}
	allow := make(map[string]bool, len(allowed))
	for _, n := range allowed {
		allow[n] = true
	}
	excl := make(map[string]bool, len(excluded))
	for _, n := range excluded {
		excl[n] = true
	}
	return &filteredProvider{inner: base, allow: allow, exclude: excl}
}

// filteredProvider restricts the inner provider's tool list to the caller's
// allowed set minus the excluded set. When both sets are empty it passes the
// inner list through untouched.
type filteredProvider struct {
	inner   Provider
	exclude map[string]bool
	allow   map[string]bool // when non-empty, only tools in this set pass through
}

func (f *filteredProvider) ListTools(ctx context.Context) ([]proxy.Tool, error) {
	tools, err := f.inner.ListTools(ctx)
	if err != nil {
		return nil, err
	}
	if len(f.allow) == 0 && len(f.exclude) == 0 {
		return tools, nil
	}
	filtered := make([]proxy.Tool, 0, len(tools))
	for _, t := range tools {
		if len(f.allow) > 0 && !f.allow[t.Function.Name] {
			continue
		}
		if f.exclude[t.Function.Name] {
			continue
		}
		filtered = append(filtered, t)
	}
	return filtered, nil
}

func (f *filteredProvider) UseNativeTools() bool {
	return f.inner.UseNativeTools()
}
