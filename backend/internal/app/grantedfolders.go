package app

import (
	"context"
	"slices"
	"time"

	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/automation"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/toolregistry"
	"llm-proxy/internal/platform/logging"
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
	registry.Areas = capabilityAreasOf(capabilityFacts(s, handlers.NewWorkspaceService(s.Persistence())))
	if s.guardrailEngine != nil {
		registry.HiddenFix = guardrailFixOf(s.guardrailEngine.DisabledToolNames, s.guardrailEngine.ToolOffCause)
	}
}

// guardrailFixOf says where the switch is for a tool the chat's workspace guardrails turn off, so the capabilities tool, the
// panel and the draft check all say the same thing; "" for a tool no guardrail turns off.
func guardrailFixOf(disabled func(workspace string) []string, cause func(workspace, name string) guardrails.ToolOffCause) func(context.Context, string) string {
	return func(ctx context.Context, name string) string {
		ws := models.GetWorkspaceID(ctx)
		if slices.Contains(disabled(ws), name) {
			fix, _ := guardrailOffText(cause(ws, name))
			return fix
		}
		return ""
	}
}

// initDraftSetup gives draft_setup the scheduler's own trigger check, so a draft never carries a schedule that Save would then refuse.
func (c *Container) initDraftSetup(s *AppServices) {
	if registry := localRegistry(s.toolProvider); registry != nil {
		registry.ValidTrigger = func(t models.TriggerConfig) error {
			_, err := automation.New(t)
			return err
		}
		builtin := unattendedOffers(registry, s.guardrailEngine)
		registry.DraftOffers = func(ctx context.Context) []capabilities.Offer {
			if s.dynamicTools == nil {
				return builtin(ctx)
			}
			return append(builtin(ctx), s.dynamicTools.UnattendedOffers(ctx)...)
		}
		store := s.Persistence()
		registry.DraftRefused = func(ctx context.Context, tool, kind string) {
			if ws := models.GetWorkspaceID(ctx); ws != "" {
				if err := store.RecordDraftRefusal(ws, tool, kind, time.Now()); err != nil {
					logging.Warn("could not count a refused draft", "error", err)
				}
			}
		}
	}
}

// unattendedOffers is what an automation of the chat's workspace would be offered: the registry's offers under an unattended context, with
// the tools that workspace's guardrails switch off marked unavailable (the registry does not know the guardrails). A draft that named such a
// tool would save and then fail every run, so the draft check refuses it with where the switch is.
func unattendedOffers(registry *toolregistry.LocalToolRegistry, engine *guardrails.GuardrailEngine) func(context.Context) []capabilities.Offer {
	return func(ctx context.Context) []capabilities.Offer {
		offers := registry.Offers(models.WithUnattendedRun(ctx))
		if engine == nil {
			return offers
		}
		return markGuardrailOff(offers, engine.DisabledToolNames(models.GetWorkspaceID(ctx)), func(name string) string {
			fix, _ := guardrailOffText(engine.ToolOffCause(models.GetWorkspaceID(ctx), name))
			return fix
		})
	}
}

// markGuardrailOff marks the offers a guardrail switches off as unavailable, keeping a fix the registry already gave.
func markGuardrailOff(offers []capabilities.Offer, disabled []string, fixOf func(name string) string) []capabilities.Offer {
	for i := range offers {
		if slices.Contains(disabled, offers[i].Name) {
			offers[i].Available = false
			if offers[i].Fix == "" {
				offers[i].Fix = fixOf(offers[i].Name)
			}
		}
	}
	return offers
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
