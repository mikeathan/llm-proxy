package nextsteps

import (
	"slices"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/models"
)

// cutReadID is the id a fixed step after a cut source answer is logged under.
const cutReadID = "cut_read"

// cutSteps are the fixed steps after a source answer that was too large for the chat (ADR-0106): one per source whose read was made in this
// chat and was cut, offering to redraft that read so it picks only the values the question needs. They are not picked by the model, which
// may answer a cut list as if it were whole, and they are written only from two saved names the stack checked, never from the remote
// answer. Nothing is offered when propose_source is not available to the chat or already ran (the model drafted it), so a draft is never
// followed by a second offer to make it.
func cutSteps(r Run) []models.NextStep {
	if !slices.Contains(r.Offered, stacksdk.ProposeSourceTool) || slices.Contains(r.Ran, stacksdk.ProposeSourceTool) {
		return nil
	}
	var out []models.NextStep
	for _, sv := range r.usedServices() {
		if !isSource(sv) || len(out) == maxSteps {
			continue
		}
		for _, read := range sv.Cut {
			if savedName.MatchString(read) && savedName.MatchString(sv.Name) && r.readMade(&sv.StepService, read) {
				out = append(out, models.NextStep{
					Label:  cut("Make "+read+" fit the chat", maxLabelRunes),
					Prompt: "Redraft my " + sv.Name + " source's " + read + " read so it picks only the values my last question needs.",
				})
				break
			}
		}
	}
	return out
}
