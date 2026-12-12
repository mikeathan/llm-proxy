// stream_run.go — streamRun, the per-turn stream reader: tick and chunk handling, the interceptor budgets, the guards before and
// after a chunk is accumulated, and the display staging. Moved out of stream.go unchanged (same package).
package assistant

import (
	"context"
	"sync/atomic"
	"time"

	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// streamRun is the transient state of one processStream call: the interceptor
// counters, coalesced-display buffers, liveness bookkeeping and end-notify
// helper, grouped as one value instead of separate pointer flags.
type streamRun struct {
	agent           *Agent
	fullMsg         *proxy.Message
	priorToolResult bool
	toolsAvailable  bool
	startTime       time.Time
	// firstDeltaAt is when the first content, reasoning or tool-call delta
	// arrived; zero until then.
	firstDeltaAt time.Time
	// repeatCheckedLen is the reasoning length at the last loop check.
	repeatCheckedLen int

	// The provider's token count for this call; the last one reported wins, so
	// a provider repeating it on several chunks is not counted twice.
	reportedUsage *proxy.TokenUsage

	// counter is this stream's own token counter: the Orchestrator's interceptor is shared by every agent, and its
	// code-fence state and fractional carry must not leak between concurrent streams.
	counter          *orchestrator.StreamInterceptor
	tokUsed          int
	reasonUsed       int
	budgetWarned     bool
	relaxedCapWarned bool

	pendingReasoning     string
	pendingContent       string
	lastEmittedReasoning string
	lastEmittedContent   string
	lastNotifyAt         time.Time

	contentLen        atomic.Int64
	reasoningLen      atomic.Int64
	lastTickContent   int64
	lastTickReasoning int64
}

// logStreamEnd records why the stream stopped, with the counters an operator
// needs to diagnose a truncation or stall.
func (s *streamRun) logStreamEnd(reason string) {
	s.agent.deps.Logger.Warn("stream ended",
		"end_reason", reason,
		"content_chars", len(s.fullMsg.Content),
		"reasoning_chars", len(s.fullMsg.ReasoningContent),
		"tool_calls", len(s.fullMsg.ToolCalls),
		"elapsed", time.Since(s.startTime).Seconds())
}

// flushPendingNotify emits the coalesced reasoning/content display events.
func (s *streamRun) flushPendingNotify() {
	if s.pendingReasoning != "" && s.pendingReasoning != s.lastEmittedReasoning {
		s.agent.notify(EventReasoning, s.pendingReasoning)
		s.lastEmittedReasoning = s.pendingReasoning
		s.pendingReasoning = ""
	}
	if s.pendingContent != "" && s.pendingContent != s.lastEmittedContent {
		s.agent.notify(EventToolStream, s.pendingContent)
		s.lastEmittedContent = s.pendingContent
		s.pendingContent = ""
	}
	s.lastNotifyAt = time.Now()
}

// handleTick is the liveness heartbeat: it emits still_thinking only while the
// stream is silent (no content/reasoning advanced since the last tick) so the UI
// never shows a dead bubble during a long provider TTFT or silent stall. It also
// ends a stream that outlives streamMaxDuration with no tool calls.
func (s *streamRun) handleTick() (stop bool) {
	contentLen := s.contentLen.Load()
	reasoningLen := s.reasoningLen.Load()
	s.agent.deps.Logger.Info("stream still generating", "content_len", contentLen, "reasoning_len", reasoningLen)
	if contentLen == s.lastTickContent && reasoningLen == s.lastTickReasoning {
		// Silent-stall gate: only signal liveness when nothing advanced
		// since the last tick, so active streaming stays quiet.
		s.agent.notifyLifecycle(PhaseStillThinking, map[string]any{
			"elapsed": time.Since(s.startTime).Round(time.Second).String(),
		})
	}
	s.lastTickContent, s.lastTickReasoning = contentLen, reasoningLen
	// Per-stream duration cap: a stream producing no native tool calls and no
	// natural completion beyond the cap is degenerate (e.g. a slow, varied
	// garbage loop the repetition guard does not catch). Bound it well under the
	// per-turn timeout so the recovery ladder can run instead of streaming
	// unchecked for minutes. Unlike the repetition guard, the accumulated content
	// is preserved (it may be a genuine slow report) — mirroring the char-cap
	// termination so handleTextTurn can complete or salvage it.
	if s.firstDeltaAt.IsZero() && s.agent.config.WorkloadClass != models.WorkloadLocal && time.Since(s.startTime) > streamFirstTokenTimeout {
		s.agent.deps.Logger.Warn("no token before the first-token timeout, terminating stream",
			"elapsed", time.Since(s.startTime).Round(time.Second).String())
		s.logStreamEnd("first_token_timeout")
		return true
	}
	if len(s.fullMsg.ToolCalls) == 0 && !s.firstDeltaAt.IsZero() && time.Since(s.firstDeltaAt) > streamMaxDuration {
		s.agent.deps.Logger.Warn("stream exceeded max duration with no tool calls, terminating stream",
			"elapsed", time.Since(s.startTime).Round(time.Second).String(),
			"generating", time.Since(s.firstDeltaAt).Round(time.Second).String(),
			"content_chars", len(s.fullMsg.Content),
			"reasoning_chars", len(s.fullMsg.ReasoningContent))
		s.logStreamEnd("stream_timeout")
		return true
	}
	return false
}

// mergeReportedUsage is the later chunk's count, which wins, keeping the cache count an earlier chunk reported
// when the later one carries none (llama.cpp's timings, then an OpenAI-style usage-only chunk).
func mergeReportedUsage(earlier, later *proxy.TokenUsage) *proxy.TokenUsage {
	if earlier == nil || later.CachedTokens != 0 || earlier.CachedTokens == 0 {
		return later
	}
	merged := *later
	merged.CachedTokens = earlier.CachedTokens
	return &merged
}

// handleChunk processes one stream chunk in the fixed guard order and reports
// whether the stream must stop (the caller then returns nil).
func (s *streamRun) handleChunk(ctx context.Context, resp *proxy.ChatResponse) (stop bool) {
	if usage := resp.ReportedUsage(); usage != nil {
		s.reportedUsage = mergeReportedUsage(s.reportedUsage, usage)
	}
	// A usage-only chunk (OpenAI-style) has no choices.
	if len(resp.Choices) == 0 {
		return false
	}
	choice := resp.Choices[0]
	chunk := resolveStreamChunk(choice)
	// The finish_reason arrives on the final chunk — last one wins (streams may
	// emit empty final chunks before [DONE]).
	if chunk.FinishReason != "" {
		s.fullMsg.FinishReason = chunk.FinishReason
	}
	if s.interceptChunk(ctx, chunk) {
		return true
	}
	if s.guardPreAccumulation() {
		return true
	}
	s.accumulate(choice, chunk)
	if s.guardPostAccumulation() {
		return true
	}
	s.stageDisplay(chunk)
	return false
}

// interceptChunk runs the orchestrator interceptor's per-chunk token accounting
// and reports whether the budget was exceeded.
func (s *streamRun) interceptChunk(ctx context.Context, chunk proxy.Message) (overBudget bool) {
	if s.agent.deps.Orchestrator == nil || s.agent.deps.Orchestrator.Interceptor == nil {
		return false
	}
	if s.counter == nil {
		s.counter = s.agent.deps.Orchestrator.Interceptor.ForStream()
	}
	result := s.counter.InterceptChunk(orchestrator.StreamChunk{
		Content:          chunk.Content,
		ReasoningContent: chunk.ReasoningContent,
		ProviderType:     s.agent.config.ProviderType,
	})
	s.tokUsed += result.TokensUsed
	s.reasonUsed += result.ReasoningUsed

	term := s.counter.InterceptChunkWithBudget(ctx,
		orchestrator.StreamChunk{},
		s.tokUsed, s.reasonUsed, s.agent.interceptorContentBudget(), s.agent.interceptorReasoningBudget(),
	)
	if !term.ShouldTerminate {
		return false
	}
	// Upstream servers don't always enforce max_tokens, so the client must end
	// the stream when the interceptor signals budget exceeded. Returning nil
	// hands the partial turn to the agent loop for evaluation.
	if !s.budgetWarned {
		s.budgetWarned = true
		s.agent.deps.Logger.Warn("token budget exceeded, terminating stream",
			"tokens_used", s.tokUsed, "reasoning_used", s.reasonUsed,
			"token_budget", s.agent.config.MaxTokens, "reasoning_budget", s.agent.config.ReasoningBudget)
	}
	// Thinking ran past the budget without an answer: the retry answers without
	// thinking (local workloads only, see noteStuckThinking).
	if s.reasonUsed > s.agent.interceptorReasoningBudget() && s.fullMsg.Content == "" && len(s.fullMsg.ToolCalls) == 0 {
		s.agent.noteStuckThinking()
	}
	s.logStreamEnd("budget_exceeded")
	return true
}

// contentCutMargin is how far past max_tokens the client's content count may run before it ends the stream. The
// server enforces max_tokens itself and ends the answer with finish_reason "length", which the loop can continue; the
// client cut is only the backstop for a server that does not honour it, so it must never win a race at the limit
// (a 1% estimate error decides whether a long answer gets its continuation).
const contentCutMargin = 1.2

// interceptorContentBudget is the content token budget the stream interceptor compares its estimate against; 0 (no
// cut) when max_tokens is unknown.
func (a *Agent) interceptorContentBudget() int {
	return int(float64(a.config.MaxTokens) * contentCutMargin)
}

// interceptorReasoningFactor scales the think-token budget for the client-side
// cut. The interceptor estimates 0.5 token per character of reasoning (content is counted at its own, accurate ratio) while real text is
// about 0.25, so the same number would cut thinking at half the budget the
// server enforces (about 3.6K characters for 1820 tokens, before the server's
// wrap-up message could act). A server that honours the budget ends thinking
// near 4 characters per token; the client cut is only the backstop for one that
// does not, at 1.5 times that.
const interceptorReasoningFactor = 3

// interceptorReasoningBudget is the reasoning budget the stream interceptor
// compares its estimated tokens against; 0 (no cut) when none is configured.
func (a *Agent) interceptorReasoningBudget() int {
	return a.config.ReasoningBudget * interceptorReasoningFactor
}

// guardPreAccumulation runs the guards that must fire before the chunk is
// appended: a tool call recovered from reasoning, then the reasoning-stuck
// detector.
func (s *streamRun) guardPreAccumulation() (stop bool) {
	if s.agent.tryExtractToolCallFromReasoning(s.fullMsg) {
		s.logStreamEnd("extracted_tool_from_reasoning")
		return true
	}
	if !s.agent.checkStreamStuck(s.fullMsg) {
		return false
	}
	emptyCalls := countEmptyClosedToolCalls(s.fullMsg.ReasoningContent)
	s.agent.deps.Logger.Warn("reasoning stuck detected, aborting stream early to trigger fallback",
		"reasoning_chars", len(s.fullMsg.ReasoningContent),
		"stuck_threshold", s.agent.stuckThreshold(),
		"empty_tool_calls", emptyCalls)
	s.agent.notifyLifecycle("stuck_detected", map[string]any{
		"reasoning_chars":  len(s.fullMsg.ReasoningContent),
		"empty_tool_calls": emptyCalls,
	})
	s.agent.noteStuckThinking()
	s.logStreamEnd("stuck_detected")
	return true
}

// markFirstDelta records when generation started: the first content, reasoning
// or tool-call delta, as opposed to the request being sent.
func (s *streamRun) markFirstDelta(choice proxy.Choice, chunk proxy.Message) {
	if s.firstDeltaAt.IsZero() && (chunk.Content != "" || chunk.ReasoningContent != "" || len(choice.Delta.ToolCalls) > 0) {
		s.firstDeltaAt = time.Now()
	}
}

// noteStuckThinking arms the recovery for a stream that got stuck thinking: the request that follows asks for less
// reasoning, through whichever control the model's provider uses (reasoning.StepDown). That is conservative everywhere: a
// local model answers without thinking, an effort model drops one level and never to none, and a provider that only
// offers an on/off toggle is left alone, because switching a cloud model's reasoning off is not ours to do.
func (a *Agent) noteStuckThinking() {
	a.reasoningStepDown.Store(true)
}

// accumulate appends the chunk's content, reasoning and tool-call deltas to
// fullMsg and refreshes the liveness counters.
func (s *streamRun) accumulate(choice proxy.Choice, chunk proxy.Message) {
	s.markFirstDelta(choice, chunk)
	if chunk.Content != "" {
		s.fullMsg.Content += chunk.Content
	}
	if chunk.ReasoningContent != "" {
		s.fullMsg.ReasoningContent += chunk.ReasoningContent
	}
	if chunk.Reasoning != "" {
		s.fullMsg.Reasoning += chunk.Reasoning
	}
	if len(chunk.ReasoningDetails) > 0 {
		s.fullMsg.ReasoningDetails = append(s.fullMsg.ReasoningDetails, chunk.ReasoningDetails...)
	}
	if len(choice.Delta.ToolCalls) > 0 {
		for _, tc := range choice.Delta.ToolCalls {
			if tc.ID != "" {
				s.fullMsg.ToolCalls = append(s.fullMsg.ToolCalls, tc)
			} else if len(s.fullMsg.ToolCalls) > 0 {
				last := &s.fullMsg.ToolCalls[len(s.fullMsg.ToolCalls)-1]
				last.Function.Arguments += tc.Function.Arguments
			}
		}
	}
	s.contentLen.Store(int64(len(s.fullMsg.Content)))
	s.reasoningLen.Store(int64(len(s.fullMsg.ReasoningContent)))
}

// guardPostAccumulation runs the guards that inspect the accumulated message:
// the content char cap, the content-repetition guard, then the relaxed cap.
func (s *streamRun) guardPostAccumulation() (stop bool) {
	if s.reasoningLooping() {
		s.agent.deps.Logger.Warn("reasoning repetition detected, aborting stream early to trigger fallback",
			"reasoning_chars", len(s.fullMsg.ReasoningContent))
		s.agent.noteStuckThinking()
		s.agent.abortStreamAsStuck("repetition_detected", s.fullMsg, s.logStreamEnd, map[string]any{
			"reason":          "reasoning_repetition",
			"reasoning_chars": len(s.fullMsg.ReasoningContent),
		})
		return true
	}
	if s.agent.exceedsContentCharCap(s.fullMsg) {
		s.logStreamEnd("char_cap")
		s.agent.deps.Logger.Warn("content char cap reached, terminating stream",
			"content_chars", len(s.fullMsg.Content),
			"cap", s.agent.config.MaxTokens*streamCharCapMultiplier)
		return true
	}
	// Content-level repetition guard: catch a degenerate loop that writes
	// visible content (e.g. a malformed tool-call dialect echoed as repeated
	// closing tags) with no tool calls and no progress. Runs after content
	// accumulation so it sees the dominated text; never fires when real tool
	// calls are parsed.
	if s.agent.repetitionDominated(s.fullMsg) {
		s.agent.deps.Logger.Warn("content repetition detected, aborting stream early to trigger fallback",
			"content_chars", len(s.fullMsg.Content))
		s.agent.abortStreamAsStuck("repetition_detected", s.fullMsg, s.logStreamEnd, map[string]any{
			"reason":        "content_repetition",
			"content_chars": len(s.fullMsg.Content),
		})
		return true
	}
	return s.enforceRelaxedCap()
}

// reasoningLooping reports whether the stream is still only thinking and its
// recent reasoning repeats itself. It stays on when stuck detection is skipped
// (XML retries, finalization): a loop is a loop on every path.
func (s *streamRun) reasoningLooping() bool {
	if len(s.fullMsg.Content) > 0 || len(s.fullMsg.ToolCalls) > 0 {
		return false
	}
	return reasoningRepeating(s.fullMsg.ReasoningContent, &s.repeatCheckedLen)
}

// enforceRelaxedCap applies the no-tool content cap and reports whether the
// stream must stop.
func (s *streamRun) enforceRelaxedCap() (stop bool) {
	if !s.agent.config.UseNativeTools || len(s.fullMsg.ToolCalls) > 0 || len(s.fullMsg.Content) <= s.agent.config.MaxTokens {
		return false
	}
	// An answer-first profile expects long text answers with no tools: only the hard cap in exceedsContentCharCap applies.
	if s.agent.config.Profile.AnswerFirst {
		return false
	}
	// Relax the cap for turns that are plausibly a genuine final answer: real
	// work already happened (prior tool result) or no tools are configured so a
	// pure-text answer is expected. Let the stream run to its natural stop so
	// checkTaskCompletion receives the full answer intact. Keep the cap armed
	// otherwise — a tool-free turn with no prior work is the runaway joke-loop.
	if !s.priorToolResult && s.toolsAvailable {
		if !s.relaxedCapWarned {
			s.relaxedCapWarned = true
			s.agent.deps.Logger.Warn("content exceeded max_tokens chars with no tool calls, terminating stream",
				"content_chars", len(s.fullMsg.Content),
				"cap", s.agent.config.MaxTokens)
		}
		return true
	}
	if !s.relaxedCapWarned {
		s.relaxedCapWarned = true
		s.agent.deps.Logger.Warn("content exceeded max_tokens chars with no tool calls, allowing stream to continue (legitimate final answer candidate)",
			"content_chars", len(s.fullMsg.Content),
			"cap", s.agent.config.MaxTokens,
			"prior_tool_result", s.priorToolResult,
			"tools_available", s.toolsAvailable)
	}
	return false
}

// stageDisplay coalesces the display events for the accumulated content and
// flushes them once the coalesce interval elapses.
func (s *streamRun) stageDisplay(chunk proxy.Message) {
	if chunk.ReasoningContent != "" || chunk.Reasoning != "" || len(chunk.ReasoningDetails) > 0 {
		if disp := s.fullMsg.ExtractReasoning(); disp != "" {
			s.pendingReasoning = disp
		}
	}
	if chunk.Content != "" {
		displayContent, _ := FilterStreamingMarkup(s.fullMsg.Content)
		if displayContent != "" {
			s.pendingContent = displayContent
		}
	}
	if time.Since(s.lastNotifyAt) >= streamNotifyCoalesceInterval {
		s.flushPendingNotify()
	}
}
