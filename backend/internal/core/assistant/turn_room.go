// turn_room.go — a turn is never started with less room in the window than its answer needs. Before each request the agent
// counts what is left of the serving window after the prompt: a request that leaves less than minTurnOutputTokens is refused
// at once (the part the sieves cannot cut is too big), and one that leaves less than the output cap is sent with this turn's
// max_tokens and think budget lowered to the room, so it ends on its own instead of being cut by the window.
package assistant

import (
	"fmt"
	"math"

	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/models"
)

const (
	// minTurnOutputTokens is the least room a turn needs for one tool call and a short thought. Run conv_20261221080653 sent its fifth
	// request with about 820 tokens left of a 16,384-token window; the model was cut by the window mid-thought and the run ended
	// minutes later. The 16k Qwen run that finished the same morning wrote its calls in under 400 tokens.
	minTurnOutputTokens = 1024

	// reasoningCharsMargin widens the characters a thinking budget may take before the server is suspected of ignoring it:
	// reasoning prose costs about 4.3 characters a token (6,046 characters for the 1,365 tokens asked on 2026-12-21), more than
	// the 4 the check assumed.
	reasoningCharsMargin = 1.25
)

// windowTokens is the window the run's model has. A local run's is the serving window it was sized for, read back from its budget: the
// local budget math is ContextBudget = (window − MaxTokens) × LocalCharsPerToken. A cloud run's is the one its provider publishes (its
// budget is a cost allowance, not a window). 0 when it is not known, so no guard applies.
func (a *Agent) windowTokens() int {
	if !a.isLocalWorkload() {
		return a.config.WindowTokens
	}
	if a.config.ContextBudget <= 0 || a.config.MaxTokens <= 0 {
		return 0
	}
	return int(float64(a.config.ContextBudget)/orchestrator.LocalCharsPerToken) + a.config.MaxTokens
}

// estimatePromptTokens is what chars of request cost in prompt tokens: at the ratio the server taught for this model, else at the
// nominal 4 characters. The default of the budget's own maths (3.0) is deliberately pessimistic and would refuse a request that
// fits; a refusal must rest on a measurement or on the nominal figure the budget is stated in.
func (a *Agent) estimatePromptTokens(chars int) int {
	ratio := orchestrator.LocalCharsPerToken
	if a.deps.Orchestrator != nil {
		if learned, ok := a.deps.Orchestrator.Ratios.Observed(a.config.ModelName); ok {
			ratio = learned
		}
	}
	return int(math.Ceil(float64(chars) / ratio))
}

// fitTurnOutput sets this turn's output cap from the room the prepared request leaves and returns ErrPromptTooLarge when the room
// is under the minimum. The cap lives on the agent for the one turn (executeTurn clears it): the agent's own settings do not change.
// Only a local run is refused: its window is what its server serves. A cloud window is what a catalogue says, so a request that looks too
// big still goes, and the provider's own rejection, which carries its counts, is what the run recovers from (shrinkToReportedWindow).
func (a *Agent) fitTurnOutput(size requestSize) error {
	a.turnCap.Store(0)
	window := a.windowTokens()
	if window <= 0 {
		return nil
	}
	room := window - a.estimatePromptTokens(size.full)
	if need := min(minTurnOutputTokens, a.config.MaxTokens); room < need {
		if !a.isLocalWorkload() {
			return nil
		}
		return fmt.Errorf("%w: this request needs about %d tokens of the model's %d-token window, leaving %d for the answer (at least %d are needed), and the system prompt and tools cannot be cut to make room",
			models.ErrPromptTooLarge, window-room, window, max(room, 0), need)
	}
	if room < a.config.MaxTokens {
		a.turnCap.Store(int64(room))
		a.deps.Logger.Info("turn output lowered to the room the window leaves", "model", a.config.ModelName,
			"window_tokens", window, "max_tokens", a.config.MaxTokens, "room_tokens", room)
	}
	return nil
}

// requestMaxTokens is the max_tokens this request carries: the turn's lowered cap, else the configured one.
func (a *Agent) requestMaxTokens() int {
	if lowered := int(a.turnCap.Load()); lowered > 0 {
		return lowered
	}
	return a.config.MaxTokens
}

// requestReasoningBudget is the think budget this request carries: the configured one, lowered the way
// lowerThinkBudgetToOutputCap lowers it when the turn's cap is lowered. An operator-set budget is left alone.
func (a *Agent) requestReasoningBudget() int {
	budget := a.config.ReasoningBudget
	if a.turnCap.Load() <= 0 || a.config.ReasoningSpec.Mode != reasoning.ModeThinkTokens || a.config.ReasoningBudgetConfigured {
		return budget
	}
	if derived := DefaultReasoningBudget(a.requestMaxTokens()); derived > 0 && derived < budget {
		return derived
	}
	return budget
}

// blindTurn is ErrPromptTooLarge when the sieve could not make the conversation fit even with every message at its floor and the newest tool result at
// its reserve, on a chat that may stub schemas whose model has been measured. Sending that request would give the model fragments of every answer it
// asked for, and it drafts from what it guesses (conv_20261221124521); saying so lets the owner start the job in a fresh chat, which reads the measured
// ratio and stubs what it needs to. A model never measured is not refused: its limit is the pessimistic default, so "does not fit" may be the
// estimate, not the window.
func (a *Agent) blindTurn() error {
	if !a.sieveShort.Load() || !a.isLocalWorkload() || !a.defersSchemas() || a.deps.Orchestrator == nil {
		return nil
	}
	if _, measured := a.deps.Orchestrator.Ratios.Observed(a.config.ModelName); !measured {
		return nil
	}
	return fmt.Errorf("%w: this chat's window cannot keep the answer of the tool it just ran readable: the tools and the system prompt leave under %d characters for the conversation. Start it again in a fresh chat (it reads what this model has measured and sends fewer full tool descriptions), or turn off the MCP servers and sources it does not need",
		models.ErrPromptTooLarge, newestResultReserveChars)
}
