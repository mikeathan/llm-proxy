// context_resolution.go — ContextResolution value + the context sources that
// feed budget policies.  Two independent chains per §2.4:
//
//   - LocalBudgetPolicy resolves the SERVING context workload-scoped
//     (priorities 1/2/3 + defaultLocalContextLength), NEVER providerCtxDefaults
//     (Fix 2 — a local workload is never given a cloud guess).
//   - CloudBudgetPolicy resolves the PUBLISHED context via a
//     PublishedContextSource chain (top_provider → top-level → knownCtx →
//     provider tier default).
//
// No network calls happen here; capability chains read cached catalog / model
// metadata only.
package orchestrator

import (
	"slices"
	"strconv"
	"strings"

	"llm-proxy/models"
)

// ContextResolution carries the resolved context inputs a BudgetPolicy needs.
// Policies receive it read-only and never re-resolve.
type ContextResolution struct {
	// ServingContext is the resolved local serving window (n_ctx from /slots
	// or /v1/props, GGUF training context, or the numeric local default).
	ServingContext int
	// PublishedContext is the resolved published context length for cloud
	// workloads (0 when nothing is published and no tier default exists).
	PublishedContext int
	// PublishedContextKnown reports whether PublishedContext came from
	// model-specific data (live catalog, metadata, or a knownCtx fragment
	// match) rather than the provider tier's own DefaultContext guess.
	// CloudBudgetPolicy uses this to decide whether the tier HISTORY budget
	// is a ceiling (false — nothing model-specific known) or a no-data
	// fallback that a real published context is never clamped down to
	// (true). It does NOT affect the output-cap (max_tokens) clamp, which
	// stays min(published, tier) unconditionally — see output_cap.go.
	PublishedContextKnown bool
	// OutputCap is the resolved per-model output cap (0 when unknown).
	OutputCap int
}

// --- Local serving context (workload-scoped, never providerCtxDefaults) ---

// ResolveLocalContext resolves the serving context for a local workload:
//
//  1. Metadata.Nctx               (serving context, /slots or /v1/props)
//  2. --ctx-size in the launch args (the window the server is started with)
//  3. Metadata.ContextLength      capped by defaultLocalContextMax
//  4. defaultLocalContextLength   (8192) — the universal local fallback
//
// It never consults providerCtxDefaults, so a local workload can never leak
// into a 128K/1M cloud calculation.  Always returns a numeric value — the
// runtime local path never returns a typed unresolved-context error.
func ResolveLocalContext(cfg *models.ModelConfig) int {
	if cfg.Metadata != nil && cfg.Metadata.Nctx > 0 {
		return cfg.Metadata.Nctx
	}
	if ctx := ServingContextFromArgs(cfg.Args); ctx > 0 {
		return ctx
	}
	if cfg.Metadata != nil && cfg.Metadata.ContextLength > 0 {
		ctx := cfg.Metadata.ContextLength
		if ctx > defaultLocalContextMax {
			return defaultLocalContextMax
		}
		return ctx
	}
	return defaultLocalContextLength
}

// ContextWindow is the window a call to this model can fill, and whether it is known. A local model's is the window its server serves (never a
// guess from a cloud table); a cloud model's is the one its provider publishes, and is not known when only a last-resort tier default matched, so a
// caller can leave such a model unrestricted.
func ContextWindow(cfg models.ModelConfig) (int, bool) {
	class := cfg.WorkloadClass
	if class == "" {
		class = classifyWorkload(cfg)
	}
	if class == models.WorkloadLocal {
		return ResolveLocalContext(&cfg), true
	}
	return resolvePublishedContext(cfg)
}

// DropStoredServingContext clears the stored serving window (Metadata.Nctx) of a model this app launches whose launch
// args set its window: until its server answers, the args are the window (ResolveLocalContext then reads them), and the
// live report replaces them when it does (ReconcileLocalServingContext, in memory). A stored n_ctx on such a model is a
// training-context guess the add form recorded, or a report taken under args since changed; it used to outrank
// --ctx-size (vertex 2026-11-26: Ornith launched at 8192 stored 262144). The metadata is copied, never changed in place:
// other copies of the config share it.
func DropStoredServingContext(cfg *models.ModelConfig) {
	launched := cfg.Provider == "" || cfg.Provider == models.ProviderLocal
	if !launched || cfg.Metadata == nil || cfg.Metadata.Nctx == 0 || ServingContextFromArgs(cfg.Args) == 0 {
		return
	}
	md := *cfg.Metadata
	md.Nctx = 0
	cfg.Metadata = &md
}

// ctxSizeFlags are the llama-server flags that set the serving window.
var ctxSizeFlags = []string{"--ctx-size", "--context-size", "-c"}

// ServingContextFromArgs is the serving window a local model's launch args set (--ctx-size N, --context-size N or
// -c N); 0 when they set none, or set 0, which tells llama-server to use the file's own context.
func ServingContextFromArgs(args []string) int {
	for i := 0; i+1 < len(args); i++ {
		if !slices.Contains(ctxSizeFlags, args[i]) {
			continue
		}
		if n, err := strconv.Atoi(args[i+1]); err == nil && n > 0 {
			return n
		}
	}
	return 0
}

// --- Published context source (cloud) ---

// PublishedContextSource is one element of the cloud published-context chain.
// Each element reports a known context or declines; the chain takes the first
// known value.
type PublishedContextSource interface {
	Context(cfg models.ModelConfig) (int, bool)
}

// publishedMetadataContext reads the published context from the live catalog
// (top_provider.context_length / context_length) carried on ModelConfig.
type publishedMetadataContext struct{}

func (publishedMetadataContext) Context(cfg models.ModelConfig) (int, bool) {
	if cfg.PublishedContextLength > 0 {
		return cfg.PublishedContextLength, true
	}
	return 0, false
}

// publishedServingMetadataContext falls back to the model's metadata context
// (n_ctx serving context, then n_ctx_train) when a cloud provider carries it.
type publishedServingMetadataContext struct{}

func (publishedServingMetadataContext) Context(cfg models.ModelConfig) (int, bool) {
	if cfg.Metadata == nil {
		return 0, false
	}
	if cfg.Metadata.Nctx > 0 {
		return cfg.Metadata.Nctx, true
	}
	if cfg.Metadata.ContextLength > 0 {
		return cfg.Metadata.ContextLength, true
	}
	return 0, false
}

// knownCtxContext matches exceptional model names (deepseek-v3, claude-opus,
// etc.) whose context differs from their provider default.
type knownCtxContext struct{}

func (knownCtxContext) Context(cfg models.ModelConfig) (int, bool) {
	name := strings.ToLower(cfg.Name + " " + cfg.Filename)
	for fragment, ctx := range knownCtx {
		if strings.Contains(name, fragment) {
			return ctx, true
		}
	}
	return 0, false
}

// tierDefaultContext is the per-provider default context row from the leaf
// tuning table — the last resort, data-driven (no global constant).
type tierDefaultContext struct{}

func (tierDefaultContext) Context(cfg models.ModelConfig) (int, bool) {
	if ctx := models.TuningFor(cfg.Provider).DefaultContext; ctx > 0 {
		return ctx, true
	}
	return 0, false
}

// publishedContextChain is the ordered chain of responsibility (§2.4).  First
// known wins: top_provider → top-level → knownCtx → tier default.
var publishedContextChain = []PublishedContextSource{
	publishedMetadataContext{},
	publishedServingMetadataContext{},
	knownCtxContext{},
	tierDefaultContext{},
}

// resolvePublishedContext walks the chain and returns the first known context
// length, or 0 when nothing is published/known (capless). known is false when
// nothing matched, or when only the last-resort tier default matched — the
// only two cases where the result is a guess rather than real per-model data.
func resolvePublishedContext(cfg models.ModelConfig) (ctxLen int, known bool) {
	lastIdx := len(publishedContextChain) - 1
	for i, src := range publishedContextChain {
		if ctx, ok := src.Context(cfg); ok {
			return ctx, i != lastIdx
		}
	}
	return 0, false
}

// knownCtx lists exceptional models — context length differs from their
// provider default.  Data, not logic.
var knownCtx = map[string]int{
	"deepseek-v3":    64_000,  // V3 has 64K, all other DeepSeek models default to 128K
	"claude-sonnet":  200_000, // Claude 4 Sonnet
	"claude-opus":    200_000, // Claude 4 Opus
	"claude-3.5":     200_000, // Claude 3.5 Sonnet
	"o3":             200_000, // o-series has 200K, not standard OpenAI 128K
	"o4":             200_000,
	"gemini-1.5-pro": 2_097_152, // 2M — only Gemini model above the 1M provider default
	"mistral-small":  32_000,    // 32K — unusually small in Mistral family
}
