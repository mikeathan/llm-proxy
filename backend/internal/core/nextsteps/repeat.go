package nextsteps

import (
	"encoding/json"
	"slices"
	"strings"

	"llm-proxy/models"
)

// A read made twice (ADR-0110). When the owner reads the same saved HTTP source read in a second turn of one chat, the chat offers to make it a
// routine: a draft automation that reads it on a schedule. The repeat is found in code from the chat's own history, so it costs no model
// call, and the chip is a fixed step written from two saved names the stack checked, never from an answer or from what the model wrote.

// repeatID is the id a fixed step for a repeated read is logged under.
const repeatID = "repeated_read"

// sourceToolPrefix starts the tool name of every HTTP source (stacksdk.ToolPrefix of the sources package).
const sourceToolPrefix = "source__"

// turnsWithRead is the number of earlier turns of the chat that made each read of an HTTP source, by tool and read. A turn counts once,
// however many times it made the read.
type turnsWithRead map[string]int

func readKey(tool, read string) string { return tool + "\x00" + read }

// PastReads counts, from the chat's history before the current turn, the turns that made each HTTP source read. A turn is the messages from
// one user message to the next.
func PastReads(history []models.Message) map[string]int {
	out := turnsWithRead{}
	var seen map[string]bool
	flush := func() {
		for k := range seen {
			out[k]++
		}
		seen = nil
	}
	for _, m := range history {
		if m.Role == models.UserRole {
			flush()
			seen = map[string]bool{}
			continue
		}
		for _, c := range m.ToolCalls {
			if read, ok := sourceRead(c.Function.Name, c.Function.Arguments); ok && seen != nil {
				seen[readKey(c.Function.Name, read)] = true
			}
		}
	}
	flush()
	return out
}

// sourceRead is the saved read a call of an HTTP source's tool asked for.
func sourceRead(tool, args string) (string, bool) {
	if !strings.HasPrefix(tool, sourceToolPrefix) {
		return "", false
	}
	var in map[string]any
	if json.Unmarshal([]byte(args), &in) != nil {
		return "", false
	}
	read, ok := in[readArg].(string)
	return read, ok && savedName.MatchString(read)
}

// repeatSteps is the fixed step for a read this turn made that exactly one earlier turn made too: the second time is when it is offered, never
// the third, so a chat is asked once. Nothing is offered when the chat cannot draft an automation or already did, or for a source the settings
// do not list (a name is written only after the stack's rule and the saved services agree).
func repeatSteps(r Run) []models.NextStep {
	if !slices.Contains(r.Offered, models.ToolDraftSetup) || slices.Contains(r.Ran, models.ToolDraftSetup) {
		return nil
	}
	var out []models.NextStep
	for _, sv := range r.usedServices() {
		if !isSource(sv) || len(out) == 1 {
			continue
		}
		for _, tool := range sv.Tools {
			for _, read := range r.Reads[tool] {
				if r.Past[readKey(tool, read)] == 1 && savedName.MatchString(read) && savedName.MatchString(sv.Name) && len(out) == 0 {
					out = append(out, models.NextStep{
						Label:  cut("Make "+read+" a routine", maxLabelRunes),
						Prompt: "Draft an automation that reads my " + sv.Name + " source's " + read + " read every day and tells me only when it changes.",
					})
				}
			}
		}
	}
	return out
}

// fixedSteps are the steps written from facts alone, before the model's picks: the cut-read step, then the repeated-read step.
func fixedSteps(r Run) (steps []models.NextStep, ids []string) {
	for _, s := range cutSteps(r) {
		steps, ids = append(steps, s), append(ids, cutReadID)
	}
	for _, s := range repeatSteps(r) {
		steps, ids = append(steps, s), append(ids, repeatID)
	}
	if len(steps) > maxSteps {
		steps, ids = steps[:maxSteps], ids[:maxSteps]
	}
	return steps, ids
}
