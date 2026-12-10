package assistant

import (
	"fmt"

	"llm-proxy/internal/core/assistant/guardrails"
)

// GuardrailOutcome is what answering a blocked tool call did.
type GuardrailOutcome int

const (
	// GuardrailNotFound: no live wait and nothing to persist (it was answered already, or the wait expired and the answer
	// was not an "allow and remember").
	GuardrailNotFound GuardrailOutcome = iota
	// GuardrailResolved: the waiting agent got the decision.
	GuardrailResolved
	// GuardrailLatePersisted: the wait had expired, so the current tool call stays skipped, but an "allow and remember"
	// saved its override so future calls pass.
	GuardrailLatePersisted
)

// ResolveGuardrailDecision answers a blocked tool call. It is the one place that does, for the web UI and for a
// connector's button, so the late "allow and remember" rule cannot differ between them. engine may be nil (no late
// persistence). A non-nil error means the override could not be saved.
func ResolveGuardrailDecision(store *GuardrailDecisionStore, engine *guardrails.GuardrailEngine, decisionID string, decision GuardrailDecision) (GuardrailOutcome, error) {
	if store.Resolve(decisionID, decision) {
		return GuardrailResolved, nil
	}
	// The approval wait already expired (the agent moved on). Honor an "allow & remember" decision by persisting the
	// override so future calls are not re-blocked; the current run's tool stays skipped.
	payload, found := store.Payload(decisionID)
	if !found || !decision.Allow || !decision.Persist || engine == nil || payload.WorkspaceID == "" {
		return GuardrailNotFound, nil
	}
	if err := engine.PersistOverride(payload.WorkspaceID, payload.Category, payload.Tool, payload.Args); err != nil {
		return GuardrailNotFound, fmt.Errorf("persist guardrail override: %w", err)
	}
	return GuardrailLatePersisted, nil
}
