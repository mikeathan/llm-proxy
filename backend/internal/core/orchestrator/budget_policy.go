// budget_policy.go — Budget value + BudgetPolicy strategy selected by
// WorkloadClass.  LocalBudgetPolicy is a verbatim move of the original
// ctx/3 local math (workload-scoped, numeric-only on the runtime path).
// CloudBudgetPolicy is clamp-first and data-driven (§2.4): it fails with a
// typed error only when a published context is so small no viable prompt
// reserve can fit; otherwise it clamps and succeeds.
package orchestrator

import (
	"errors"

	"llm-proxy/models"
)

// File-top constants (§2.4 / §3.3).  No hardcoded values in logic.
const (
	// defaultLocalContextLength is the universal local fallback serving context
	// when no metadata resolves.  Used only by LocalBudgetPolicy.
	defaultLocalContextLength = 8192
	// defaultLocalContextMax caps a local training-context value that exceeds
	// any real serving window.
	defaultLocalContextMax = 1_048_576

	// promptReserveGuess reserves a minimum amount of the window for the
	// prompt when clamping cloud output caps.
	promptReserveGuess = 2048
	// minHistoryBudgetChars is the floor for a cloud history budget so a tight
	// published context never collapses the sieve to near-zero.
	minHistoryBudgetChars = 8000
	// minViablySmallContext is the smallest published window that can fit any
	// viable prompt reserve.  publishedCtx <= this → ErrCapabilityImpossible.
	minViablySmallContext = 1024

	// LocalCharsPerToken converts the local prompt-token reserve into a
	// character-based sieve budget. Real LLM tokenizers average ~3.5-4.75
	// chars/token (measured 4.75 for a mixed reasoning/JSON/code prompt on a
	// 35B thinking model); the project's own reasoning-budget check
	// (assistant/agent.go) and the Hermes agent both use 4.0. The old "2
	// chars/token" under-provisioned the sieve by ~2x, pruning history when
	// the real window was barely a third full. 4.0 is the nominal figure the
	// persisted char budget is stated in; it fits prose (4.1 measured on
	// Qwen3.6) but over-states dense tool output (JSON search results 2.8, raw
	// HTML 2.7-3.4 chars/token, measured 2026-10-18), where it let a 16k window
	// overflow. The assistant scales the budget by the ratio it learns from the
	// server's own prompt counts (TokenRatios), so a local run is held to the
	// token reserve whatever it contains.
	LocalCharsPerToken = 4.0

	// smallLocalWindow is the largest serving context treated as small: at or
	// below it the output reserve is capped at smallWindowOutputReserve instead
	// of ctx/3. A 16k window with a fixed prompt of ~7k tokens (system, tools,
	// first message) would otherwise leave ~3.6k tokens of conversation.
	smallLocalWindow = 16384
	// smallWindowOutputReserve is the output cap (max_tokens) on a small local
	// window. 3072 was measured (2026-12-12, Qwen3.6, 16384) to cut every
	// ~1,200-word answer (the stream interceptor counts ~2.2 characters per
	// token, so the cap stops a stream at ~6.9k characters); 4096 completes
	// them and still buys a turn before the first sieve. It also sizes stuck detection, the stream content cap and the
	// derived reasoning budget (max_tokens/3), so those shrink with it.
	smallWindowOutputReserve = 4096
)

// ErrCapabilityImpossible is a typed error returned when a published context
// window is too small to fit any viable prompt reserve — a contradictory
// configuration.  CloudBudgetPolicy clamps and succeeds for every larger
// window (§2.4 / §5 V3).
var ErrCapabilityImpossible = errors.New("capability impossible: published context too small for any viable prompt reserve")

// Budget is an immutable value object carrying the derived tuning numbers.
type Budget struct {
	MaxTokens     int
	ContextBudget int
}

// BudgetPolicy derives the tuning budget for a workload class.  Consumers
// depend on this small interface; constructors return concrete types.
type BudgetPolicy interface {
	Derive(cfg models.ModelConfig, ctx ContextResolution) (Budget, error)
}

// LocalBudgetPolicy is a copy of the original local math: ctx/3 for the output
// cap and (ctx - maxTokens) × LocalCharsPerToken for the sieve budget.
// Requires a resolved serving context; never consults providerCtxDefaults
// (Fix 2).  Numeric-only — no typed error on the runtime path.
type LocalBudgetPolicy struct{}

func (LocalBudgetPolicy) Derive(cfg models.ModelConfig, ctx ContextResolution) (Budget, error) {
	ctxLen := ctx.ServingContext
	if ctxLen <= 0 {
		ctxLen = defaultLocalContextLength
	}
	maxTokens := cfg.MaxTokens
	if maxTokens == 0 {
		maxTokens = ctxLen / 3
		if ctxLen <= smallLocalWindow {
			maxTokens = min(maxTokens, smallWindowOutputReserve)
		}
	}
	availableCtx := ctxLen - maxTokens
	if availableCtx <= 0 {
		availableCtx = ctxLen / 2
	}
	return Budget{
		MaxTokens:     maxTokens,
		ContextBudget: int(float64(availableCtx) * LocalCharsPerToken),
	}, nil
}

// CloudBudgetPolicy is clamp-first and data-driven.  The output cap comes from
// the OutputCapSource chain; the published context from the
// PublishedContextSource chain; both fall back to the per-provider tier row.
// The chain clamps the OUTPUT cap to min(published, tier) so a per-tier raise
// never exceeds what a model publishes (deliberate — see output_cap.go's
// publishedOutputCap comment: max_tokens also sizes stuck detection and the
// stream content cap, both tuned against the tier value).
//
// The HISTORY budget is different: it is a no-data fallback, not a ceiling.
// It only falls back to the tier row when nothing model-specific is known
// (ContextResolution.PublishedContextKnown false) — a verified real published
// context is never clamped down to a generic provider-type guess, since
// nothing downstream of ContextBudget couples it to the stuck-detection
// mechanisms that justify the output-cap ceiling (hot/recall/ledger budgets
// carry their own independent caps; see docs/SPECS/orchestrator.md §3).
type CloudBudgetPolicy struct{}

func (CloudBudgetPolicy) Derive(cfg models.ModelConfig, ctx ContextResolution) (Budget, error) {
	tier := models.TuningFor(cfg.Provider)

	maxTokens := ctx.OutputCap
	if maxTokens <= 0 {
		maxTokens = tier.MaxTokens
	}

	publishedCtx := ctx.PublishedContext
	if publishedCtx > 0 {
		reserve := maxTokens
		if reserve < promptReserveGuess {
			reserve = promptReserveGuess
		}
		if publishedCtx <= minViablySmallContext {
			return Budget{}, ErrCapabilityImpossible
		}
		// CLAMP, do not fail: a tight-but-viable window keeps a working
		// (possibly small) output cap instead of bricking the agent.
		maxTokens = min(maxTokens, max(1, publishedCtx-reserve))
		historyBudget := publishedCtx - maxTokens
		if historyBudget < minHistoryBudgetChars {
			historyBudget = minHistoryBudgetChars
		}
		// The tier row is a no-data fallback, not a ceiling: only clamp when
		// the published context itself is the tier's own guess (nothing
		// model-specific was found upstream).
		if !ctx.PublishedContextKnown && tier.ContextBudget > 0 && historyBudget > tier.ContextBudget {
			historyBudget = tier.ContextBudget
		}
		return Budget{MaxTokens: maxTokens, ContextBudget: historyBudget}, nil
	}

	// Capless: nothing to clamp against — use the tier history budget.
	return Budget{MaxTokens: maxTokens, ContextBudget: tier.ContextBudget}, nil
}

// budgetPolicyFor selects the policy strategy by workload class.  A third class
// later is one map entry, not a growing if chain.
func budgetPolicyFor(class models.WorkloadClass) BudgetPolicy {
	switch class {
	case models.WorkloadLocal:
		return LocalBudgetPolicy{}
	default:
		return CloudBudgetPolicy{}
	}
}
