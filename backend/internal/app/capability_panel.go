package app

import (
	"context"
	"fmt"

	"llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/transport/http/handlers"
	"llm-proxy/models"
)

// guardrailOffFix is said for a tool the guardrails turn off when the engine cannot name the one switch (it always can today; this keeps
// the line honest if a new gate is added before its words).
const guardrailOffFix = "A guardrail setting turns this off. You can change it in Settings, Agent Guardrails."

// guardrailOffText says which one switch hides a tool and where it is, in the words of the screen, with the place the panel links to
// ("" when the owner turns it on some other way than a screen). Search is told apart from the rest because its guardrail tier has no
// switch on the Guardrails page: it is allowed (and remembered) when the assistant asks, or it is the provider that is missing.
func guardrailOffText(cause guardrails.ToolOffCause) (fix, fixTo string) {
	switch cause {
	case guardrails.CauseCommunication:
		return "Turn on the Communication switch (top right of the Communication section) in Settings, Agent Guardrails. Until then the assistant cannot send you a message.", capabilities.FixToGuardrails
	case guardrails.CauseNetwork:
		return "Turn on the Agent network access switch in Settings, Agent Guardrails, then choose Local network or Internet under it.", capabilities.FixToGuardrails
	case guardrails.CauseWorkspaceNetwork:
		return "This workspace turns network access off, over Settings where it is on. Open this workspace's settings, find its Guardrails and remove or change the network override.", capabilities.FixToWorkspaceGuardrails
	case guardrails.CauseSearchProvider:
		return "Web search has no provider yet. Choose one and add its key in Settings, Search.", capabilities.FixToSearch
	case guardrails.CauseSearchTier:
		return "Web search is switched off for this workspace. Ask the assistant to search the web, then choose Allow and remember when it asks.", ""
	case guardrails.CauseHostNetwork:
		return "Agent network is off for the whole app. Turn on Allow agent network in Settings, Sandboxing, then save.", capabilities.FixToSecurity
	}
	return guardrailOffFix, capabilities.FixToGuardrails
}

// canDescriber is the /can command's answer: the capability panel for the chat's workspace, as text.
func canDescriber(s *AppServices) func(context.Context, string) (string, error) {
	facts := capabilityFacts(s, handlers.NewWorkspaceService(s.Persistence()))
	return func(ctx context.Context, id string) (string, error) {
		f, err := facts(ctx, id, "")
		if err != nil {
			return "", err
		}
		// A connector reply leaves the house: it drops where things are (the workspace, scan ranges, folders).
		return capabilities.RenderPanel(capabilities.BuildPanel(f), models.OriginConnector(ctx) != ""), nil
	}
}

// capabilityAreasOf is the capabilities tool's grouped answer (ADR-0107): the same panel the screen and /can show, built for the chat's
// workspace, then cut to the tools this chat is actually shown. The panel is computed for the workspace, but a chat can be narrower (an agent
// profile, the window fit), so a line is never ready for a tool the model cannot call.
func capabilityAreasOf(facts func(context.Context, string, string) (capabilities.Facts, error)) func(context.Context) (capabilities.Panel, error) {
	return func(ctx context.Context) (capabilities.Panel, error) {
		f, err := facts(ctx, models.GetWorkspaceID(ctx), "")
		if err != nil {
			return capabilities.Panel{}, err
		}
		if shown, ok := models.ShownToolsFrom(ctx); ok {
			for name := range f.Visible {
				if !shown[name] {
					delete(f.Visible, name)
					f.Fixes[name] = narrowedFix(ctx, name, f.Fixes[name])
				}
			}
		}
		return capabilities.BuildPanel(f), nil
	}
}

// narrowedFix says why a tool the workspace has is not shown to this chat. A fix the panel already knows stands; otherwise the window
// fit or the agent profile hid it, and the person is told which, because "not available" sent them to a switch that does not exist.
func narrowedFix(ctx context.Context, name, known string) string {
	switch {
	case known != "":
		return known
	case models.OnSmallWindow(ctx) && !toolpolicy.KeptOnSmallWindow(name):
		return fmt.Sprintf("This chat's model has a context window under %d tokens, so this tool is left out. Serve the model with a larger one (--ctx-size %d or more).",
			toolpolicy.MinFullToolWindow, toolpolicy.MinFullToolWindow)
	default:
		return "This chat's agent profile does not include this tool."
	}
}

// capabilityFacts gathers what the capability panel shows for one workspace. Which tools are available comes from the same list the chat
// is shown (the registry's own gates, then the workspace's guardrails), so a line can never say ready for a tool the model cannot use. The
// context is an ordinary attended chat: no connector origin, not an unattended run.
func capabilityFacts(s *AppServices, workspaces handlers.WorkspaceService) func(context.Context, string, string) (capabilities.Facts, error) {
	return func(ctx context.Context, id, profileID string) (capabilities.Facts, error) {
		ctx = models.WithWorkspaceID(ctx, id)
		shown, err := toolpolicy.Resolve(s.toolProvider, s.guardrailEngine, id, nil, s.profileExclusions(profileID)).ListTools(ctx)
		if err != nil {
			return capabilities.Facts{}, err
		}
		facts := capabilities.Facts{Workspace: id, Visible: map[string]bool{}, Fixes: map[string]string{}, FixTos: map[string]string{}}
		for _, t := range shown {
			facts.Visible[t.Function.Name] = true
		}
		s.addHiddenToolFixes(ctx, id, &facts)
		s.addUnattended(ctx, &facts)
		if err := addGrantedFolders(workspaces, id, &facts); err != nil {
			return capabilities.Facts{}, err
		}
		s.addScanScope(&facts)
		s.addServices(ctx, &facts)
		s.addOwnerData(ctx, id, &facts)
		// The request log is a read of counts; a failure to read it leaves the panel without it rather than failing the panel.
		if store := s.Persistence(); store != nil {
			if rows, err := store.ReadDraftRefusals(id); err == nil {
				facts.Refusals = rows
			}
		}
		return facts, nil
	}
}

// profileExclusions is the tools an agent profile hides from its chat; the default (no id, or an id that is not a profile) hides none.
func (s *AppServices) profileExclusions(id string) []string {
	if id == "" || s.profiles == nil {
		return nil
	}
	if p, ok := s.profiles.Get(id); ok {
		return p.ExcludedTools()
	}
	return nil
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
			facts.Fixes[name], facts.FixTos[name] = guardrailOffText(s.guardrailEngine.ToolOffCause(workspace, name))
		}
	}
}

// addUnattended is what an unattended run of the workspace is offered, from the same offers draft_setup checks (unattendedOffers).
func (s *AppServices) addUnattended(ctx context.Context, facts *capabilities.Facts) {
	registry := localRegistry(s.toolProvider)
	if registry == nil {
		return
	}
	facts.Unattended = map[string]bool{}
	for _, o := range unattendedOffers(registry, s.guardrailEngine)(ctx) {
		if o.Available {
			facts.Unattended[o.Name] = true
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

// addServices adds the owner's MCP servers and HTTP sources, as the Agents stack reports them (ADR-0099). Which of them this chat can use is
// still decided by Visible: the panel shows a service as ready only when the chat is shown one of its tools.
func (s *AppServices) addServices(ctx context.Context, facts *capabilities.Facts) {
	if s.dynamicTools == nil {
		return
	}
	for _, sv := range s.dynamicTools.Services(ctx) {
		facts.Services = append(facts.Services, serviceFact(sv))
	}
}

func serviceFact(sv stacksdk.Service) capabilities.Service {
	out := capabilities.Service{Kind: sv.Kind, Name: sv.Name, Status: sv.Status, Problem: sv.Problem, Ask: sv.Ask, Guide: sv.Guide, Panel: sv.Panel, IdleDays: sv.IdleDays}
	parts := make([]capabilities.Part, 0, len(sv.Parts))
	for _, p := range sv.Parts {
		parts = append(parts, capabilities.Part{Name: p.Name, About: p.About, Fields: p.Fields})
	}
	for _, p := range sv.ScriptReads {
		out.ScriptReads = append(out.ScriptReads, capabilities.Part{Name: p.Name, About: p.About, Fields: p.Fields})
	}
	if sv.Kind == stacksdk.ServiceHTTP {
		out.Reads = parts
		if sv.Tool != "" {
			out.Tools = []capabilities.Part{{Name: sv.Tool}}
		}
		return out
	}
	out.Tools = parts
	return out
}

// StepServices are the owner's services that are ready, as next steps see them (ADR-0100): their saved names, the tools the chat is offered
// for them, a source's saved read names, and whether a panel may read them. A service that is off or failing offers no step.
func (s AppServices) StepServices(ctx context.Context) []models.StepService {
	if s.dynamicTools == nil {
		return nil
	}
	var out []models.StepService
	for _, sv := range s.dynamicTools.Services(ctx) {
		if sv.Status != stacksdk.ServiceReady {
			continue
		}
		step := models.StepService{Kind: models.StepServiceKind(sv.Kind), Name: sv.Name, Panel: sv.Panel}
		for _, p := range sv.Parts {
			if sv.Kind == stacksdk.ServiceHTTP {
				step.Reads = append(step.Reads, p.Name)
				if p.Cut {
					step.Cut = append(step.Cut, p.Name)
				}
			} else {
				step.Tools = append(step.Tools, p.Name)
			}
		}
		if sv.Kind == stacksdk.ServiceHTTP && sv.Tool != "" {
			step.Tools = []string{sv.Tool}
		}
		out = append(out, step)
	}
	return out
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
