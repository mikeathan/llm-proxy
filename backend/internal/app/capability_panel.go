package app

import (
	"context"

	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// guardrailOffFix is said for a tool the guardrails turn off for this workspace.
const guardrailOffFix = "A guardrail setting turns this off. You can change it in Settings, Agent Guardrails."

// canDescriber is the /can command's answer: the capability panel for the chat's workspace, as text.
func canDescriber(s *AppServices) func(context.Context, string) (string, error) {
	facts := capabilityFacts(s, handlers.NewWorkspaceService(s.Persistence()))
	return func(ctx context.Context, id string) (string, error) {
		f, err := facts(ctx, id)
		if err != nil {
			return "", err
		}
		// A connector reply leaves the house: it drops where things are (the workspace, scan ranges, folders).
		return capabilities.RenderPanel(capabilities.BuildPanel(f), models.OriginConnector(ctx) != ""), nil
	}
}

// capabilityFacts gathers what the capability panel shows for one workspace. Which tools are available comes from the same list the chat
// is shown (the registry's own gates, then the workspace's guardrails), so a line can never say ready for a tool the model cannot use. The
// context is an ordinary attended chat: no connector origin, not an unattended run.
func capabilityFacts(s *AppServices, workspaces handlers.WorkspaceService) func(context.Context, string) (capabilities.Facts, error) {
	return func(ctx context.Context, id string) (capabilities.Facts, error) {
		ctx = models.WithWorkspaceID(ctx, id)
		shown, err := toolpolicy.Resolve(s.toolProvider, s.guardrailEngine, id, nil, nil).ListTools(ctx)
		if err != nil {
			return capabilities.Facts{}, err
		}
		facts := capabilities.Facts{Workspace: id, Visible: map[string]bool{}, Fixes: map[string]string{}, FixTos: map[string]string{}}
		for _, t := range shown {
			facts.Visible[t.Function.Name] = true
		}
		s.addHiddenToolFixes(ctx, id, &facts)
		if err := addGrantedFolders(workspaces, id, &facts); err != nil {
			return capabilities.Facts{}, err
		}
		s.addScanScope(&facts)
		return facts, nil
	}
}

// addHiddenToolFixes says how to turn on a tool the chat is not shown: the registry's own text for a gate (no audit yet), and for a tool
// the guardrails switch off, where the switch is.
func (s *AppServices) addHiddenToolFixes(ctx context.Context, workspace string, facts *capabilities.Facts) {
	if registry := localRegistry(s.toolProvider); registry != nil {
		for _, o := range registry.Offers(ctx) {
			if !o.Available && o.Fix != "" {
				facts.Fixes[o.Name] = o.Fix
			}
		}
	}
	if s.guardrailEngine == nil {
		return
	}
	for _, name := range s.guardrailEngine.DisabledToolNames(workspace) {
		if facts.Fixes[name] == "" {
			facts.Fixes[name], facts.FixTos[name] = guardrailOffFix, capabilities.FixToGuardrails
		}
	}
}

func addGrantedFolders(workspaces handlers.WorkspaceService, id string, facts *capabilities.Facts) error {
	cfg, err := workspaces.GetConfig(id)
	if err != nil || cfg == nil {
		return err
	}
	for _, g := range cfg.Grants {
		facts.GrantedFolders = append(facts.GrantedFolders, g.Path)
	}
	return nil
}

// addScanScope adds the declared scan ranges and the scan profiles, when the Network module is there.
func (s *AppServices) addScanScope(facts *capabilities.Facts) {
	if s.netaudit == nil || s.netaudit.Scope == nil {
		return
	}
	for _, r := range s.netaudit.Scope.View().Ranges {
		facts.DeclaredRanges = append(facts.DeclaredRanges, r.CIDR)
	}
	facts.Profiles = scanProfiles(s.netaudit.Scope)()
}
