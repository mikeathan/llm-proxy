package toolregistry

import (
	"context"
	"fmt"
	"strings"

	"llm-proxy/internal/core/capabilities"
	"llm-proxy/models"
)

// draftSetupFix is shown while draft_setup is hidden: drafting is for the owner's own chat.
const draftSetupFix = "Setups are drafted in your own chat, not in an unattended run or a connector chat."

// registerDraftSetup offers draft_setup. The draft is checked against what an UNATTENDED run is offered, so a tool that works only in the
// owner's own chat (a host check, a reminder) cannot be put into an automation. Nothing is saved.
func (r *LocalToolRegistry) registerDraftSetup() {
	attended := func(ctx context.Context) bool {
		return !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == ""
	}
	registerScopedTool(r, models.ToolDraftSetup, attended, draftSetupFix, func(ctx context.Context, args struct {
		Name         string   `json:"name"`
		Task         string   `json:"task"`
		TriggerType  string   `json:"trigger_type"`
		TriggerValue string   `json:"trigger_value"`
		Tools        []string `json:"tools"`
		When         string   `json:"when"`
	}) (any, error) {
		if r.ValidTrigger == nil {
			return nil, models.ErrToolUnavailable
		}
		d, err := capabilities.NewDraft(r.draftOffers(ctx), r.ValidTrigger, capabilities.DraftRequest{
			Name: args.Name, Task: args.Task, TriggerType: args.TriggerType, TriggerValue: args.TriggerValue, Tools: args.Tools, When: args.When,
		})
		if err != nil {
			// A plain error: the model reads it and corrects the draft. models.ErrToolUnavailable would end the run's use of the tool.
			if tool, kind := capabilities.RefusalOf(err); kind != "" && r.DraftRefused != nil {
				r.DraftRefused(ctx, tool, kind)
			}
			return nil, err
		}
		return models.DraftResult{
			Text:  renderDraft(d),
			Draft: models.SetupDraft{Name: d.Name, Task: d.Task, Trigger: d.Trigger, Tools: d.Tools, Notes: d.Notes},
		}, nil
	})
}

// draftOffers is what an unattended run would be offered: DraftOffers when the app wired it, else the registry's own offers.
func (r *LocalToolRegistry) draftOffers(ctx context.Context) []capabilities.Offer {
	if r.DraftOffers != nil {
		return r.DraftOffers(ctx)
	}
	return r.Offers(models.WithUnattendedRun(ctx))
}

// renderDraft is what the model reads back: the draft, and that nothing was saved.
func renderDraft(d capabilities.Draft) string {
	var b strings.Builder
	fmt.Fprintf(&b, "Draft (not saved): %q runs %s %s with %s.\nTask: %s\n", d.Name, d.Trigger.Type, d.Trigger.Value, strings.Join(d.Tools, ", "), d.Task)
	for _, n := range d.Notes {
		b.WriteString("Note: " + n + "\n")
	}
	b.WriteString("Tell the owner exactly this draft and that nothing exists until the owner saves it; you cannot save it.")
	return b.String()
}
