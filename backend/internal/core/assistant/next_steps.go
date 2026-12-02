package assistant

import (
	"context"
	"sync"

	"llm-proxy/internal/core/nextsteps"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// stepsState is what a run keeps for the owner's next steps (ADR-0095): the tools that ran and the facts they returned. The calls of one
// batch run at the same time, so it is guarded.
type stepsState struct {
	mu  sync.Mutex
	run nextsteps.Run
}

func (s *stepsState) reset() {
	s.mu.Lock()
	s.run = nextsteps.Run{}
	s.mu.Unlock()
}

func (s *stepsState) add(tool string, f models.StepFacts) {
	s.mu.Lock()
	s.run.Add(tool, f)
	s.mu.Unlock()
}

func (s *stepsState) snapshot() nextsteps.Run {
	s.mu.Lock()
	defer s.mu.Unlock()
	r := s.run
	r.Ran = append([]string(nil), s.run.Ran...)
	return r
}

// noteFacts is the tool result the model reads. In an attended web chat a call that succeeded is recorded, with the facts a
// models.FactsResult carries; the model gets only the text, and a failed call passes through as it is. A text over the call's result
// cap is cut in the middle when it is written (appendToolResult), so its facts may name what the model never read: the call is
// recorded without them. A tool that fits its own output to the cap (proxy.FitCount) keeps them.
func (a *Agent) noteFacts(ctx context.Context, tool string, result any, err error) any {
	if err != nil {
		return result
	}
	facts, isFacts := result.(models.FactsResult)
	if a.attendedWebChat(ctx) {
		kept := facts.Facts
		if isFacts && proxy.EncodedLen(facts.Text) > a.currentResultCap() {
			a.deps.Logger.Info("next steps: facts dropped, the result is cut",
				"tool", tool, "chars", proxy.EncodedLen(facts.Text), "cap", a.currentResultCap())
			kept = models.StepFacts{}
		}
		a.steps.add(tool, kept)
	}
	if isFacts {
		return facts.Text
	}
	return result
}

// StepsRun is what this run left for the owner's next steps, with the tools the chat was offered. It is empty unless a capability tool
// ran in an attended web chat, so a caller asks the model nothing otherwise.
func (a *Agent) StepsRun(ctx context.Context) nextsteps.Run {
	r := a.steps.snapshot()
	if !r.Wanted() || a.deps.Provider == nil {
		return nextsteps.Run{}
	}
	tools, err := a.deps.Provider.ListTools(ctx)
	if err != nil {
		a.deps.Logger.Warn("next steps: could not list the chat's tools", "error", err)
		return nextsteps.Run{}
	}
	for _, t := range tools {
		r.Offered = append(r.Offered, t.Function.Name)
	}
	return r
}
