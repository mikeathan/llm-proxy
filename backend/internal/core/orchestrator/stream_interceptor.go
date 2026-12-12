package orchestrator

// stream_interceptor counts tokens per SSE chunk with code-aware
// ratio switching (prose, and a higher ratio inside ``` fences) and delegates
// to the reasoning normalizer for provider protocol detection.
// It signals early termination when per-turn token or reasoning budgets
// are exceeded, enabling reactive mid-stream budget enforcement.

import (
	"context"
	"strings"
)

// Content ratios are tokens per byte, measured 2026-12-12 with the serving
// tokenizer's /tokenize on this repo's prose (3.9 to 4.1 bytes per token), Go
// code (3.7), a Cyrillic text (4.9) and Japanese (5.8); chat prose runs near
// 4.5 live on Qwen3.6 and about 5 on one deepseek sample. The prose ratio sits at 4.5 bytes per token so the client cut stays a
// little above max_tokens: the server's own length stop comes first, and this
// cut is the backstop for a server that does not honour it. Fenced code is
// denser than prose, but not a token per byte (Go code measured 3.7 bytes per
// token; 0.25 is 4.0, so it errs a little high). Cyrillic and Japanese run
// above 4.9 bytes per token, so they are still cut before the server's stop.
const (
	proseTokenRatio   = 0.22
	codeTokenRatio    = 0.25
	rollingWindowSize = 200

	// reasoningTokenRatio is deliberately left at the old 0.5 per byte:
	// assistant.interceptorReasoningFactor corrects for it.
	reasoningTokenRatio = 0.5
)

type StreamChunk struct {
	Content          string
	ReasoningContent string
	ProviderType     string
}

type StreamInterceptResult struct {
	ShouldTerminate bool
	TokensUsed      int
	ReasoningUsed   int
}

type StreamInterceptor struct {
	budget     *BudgetManager
	normalizer *ReasoningNormalizer
	inCode     bool
	window     strings.Builder
	contentAcc float64 // fractional content tokens carried between deltas
}

func NewStreamInterceptor(budget *BudgetManager, normalizer *ReasoningNormalizer) *StreamInterceptor {
	return &StreamInterceptor{
		budget:     budget,
		normalizer: normalizer,
	}
}

// ForStream returns an interceptor with its own code-fence state, fractional
// carry and reasoning normalizer. The Orchestrator is shared by every agent,
// so each stream counts on its own copy: two concurrent streams must not
// flip each other's fence state.
func (s *StreamInterceptor) ForStream() *StreamInterceptor {
	var n *ReasoningNormalizer
	if s.normalizer != nil {
		n = NewReasoningNormalizer()
	}
	return NewStreamInterceptor(s.budget, n)
}

// contentTokens converts one delta's bytes to whole tokens, carrying the
// fraction so a stream of one-token deltas (a few bytes each) is not rounded
// to zero.
func (s *StreamInterceptor) contentTokens(n int) int {
	ratio := proseTokenRatio
	if s.inCode {
		ratio = codeTokenRatio
	}
	s.contentAcc += float64(n) * ratio
	whole := int(s.contentAcc)
	s.contentAcc -= float64(whole)
	return whole
}

// InterceptChunk counts tokens in one SSE delta, applying the code-sniff
// ratio inside ``` fences.  Passes through the normalizer so reasoning
// tokens are separated from content tokens.
func (s *StreamInterceptor) InterceptChunk(chunk StreamChunk) StreamInterceptResult {
	s.updateCodeState(chunk.Content)

	var reasoningTokens int
	if s.normalizer != nil {
		_, reasoningTokens = s.normalizer.Accumulate(chunk)
	} else {
		reasoningTokens = int(float64(len(chunk.ReasoningContent)) * reasoningTokenRatio)
	}
	textTokens := s.contentTokens(len(chunk.Content))

	return StreamInterceptResult{
		TokensUsed:    textTokens,
		ReasoningUsed: reasoningTokens,
	}
}

// InterceptChunkWithBudget checks running token totals against per-turn
// budgets and signals ShouldTerminate when either budget is exceeded.
func (s *StreamInterceptor) InterceptChunkWithBudget(ctx context.Context, chunk StreamChunk, tokUsed, reasonUsed, tokenBudget, reasonBudget int) StreamInterceptResult {
	_ = ctx
	result := StreamInterceptResult{
		TokensUsed:    tokUsed,
		ReasoningUsed: reasonUsed,
	}
	if tokenBudget > 0 && tokUsed > tokenBudget {
		result.ShouldTerminate = true
	}
	if reasonBudget > 0 && reasonUsed > reasonBudget {
		result.ShouldTerminate = true
	}
	return result
}

func (s *StreamInterceptor) updateCodeState(content string) {
	if content == "" {
		return
	}
	s.window.WriteString(content)
	win := s.window.String()
	if len(win) > rollingWindowSize {
		win = win[len(win)-rollingWindowSize:]
		s.window.Reset()
		s.window.WriteString(win)
	}
	if strings.Count(win, "```")%2 == 1 {
		s.inCode = !s.inCode
		s.window.Reset()
	}
}
