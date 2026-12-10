package assistant

import "testing"

// One place answers a blocked tool call, for the web UI and for a connector's button: a live wait is resolved; an
// expired wait takes only an "allow and remember", which persists the override; anything else is not found.
func TestResolveGuardrailDecision(t *testing.T) {
	t.Run("a live wait is resolved and gets the decision", func(t *testing.T) {
		store := NewGuardrailDecisionStore()
		ch := make(chan GuardrailDecision, 1)
		store.Register("d1", ch)
		out, err := ResolveGuardrailDecision(store, nil, "d1", GuardrailDecision{Allow: true})
		if err != nil || out != GuardrailResolved {
			t.Fatalf("outcome, err = %v, %v; want resolved", out, err)
		}
		if got := <-ch; !got.Allow {
			t.Errorf("the wait got %+v, want allow", got)
		}
	})
	t.Run("an unknown decision is not found", func(t *testing.T) {
		out, err := ResolveGuardrailDecision(NewGuardrailDecisionStore(), nil, "nope", GuardrailDecision{Allow: true})
		if err != nil || out != GuardrailNotFound {
			t.Errorf("outcome, err = %v, %v; want not found", out, err)
		}
	})
	t.Run("a second answer to the same decision is not found", func(t *testing.T) {
		store := NewGuardrailDecisionStore()
		store.Register("d2", make(chan GuardrailDecision, 1))
		_, _ = ResolveGuardrailDecision(store, nil, "d2", GuardrailDecision{Allow: false})
		if out, _ := ResolveGuardrailDecision(store, nil, "d2", GuardrailDecision{Allow: true}); out != GuardrailNotFound {
			t.Errorf("outcome = %v, want not found", out)
		}
	})
	t.Run("an expired wait takes only allow and remember, and needs an engine to persist it", func(t *testing.T) {
		store := NewGuardrailDecisionStore()
		store.Retain(GuardrailBlockedPayload{DecisionID: "d3", WorkspaceID: "ws", Tool: "run_command", Category: "terminal"})
		if out, _ := ResolveGuardrailDecision(store, nil, "d3", GuardrailDecision{Allow: true}); out != GuardrailNotFound {
			t.Errorf("allow once after expiry: outcome = %v, want not found", out)
		}
		if out, _ := ResolveGuardrailDecision(store, nil, "d3", GuardrailDecision{Allow: false, Persist: true}); out != GuardrailNotFound {
			t.Errorf("deny after expiry: outcome = %v, want not found", out)
		}
		if out, _ := ResolveGuardrailDecision(store, nil, "d3", GuardrailDecision{Allow: true, Persist: true}); out != GuardrailNotFound {
			t.Errorf("allow and remember with no engine: outcome = %v, want not found", out)
		}
	})
}
