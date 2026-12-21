// stream.go — All LLM streaming and non-streaming calls, stream processing
// (chunk accumulation, stuck detection, tool-call extraction from reasoning),
// budget pre-flight, prefill logic, and fallback chains (native→XML→non-streaming).
// Also holds FilterStreamingMarkup and normalizeContent (moved from content_filter.go).
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"llm-proxy/internal/core"
	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/llm/providers"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
)

const (
	// ⚠ DO NOT CHANGE THIS VALUE without running the full smoke test.
	// divisor=4 was tried and caused recompilation loops at late turns because
	// 682 tokens was too little for the model to plan the next step at turn 18+.
	// divisor=3 gives 910 tokens — enough headroom.  Going higher than 3 wastes
	// generation budget, going lower than 3 causes the planning-cutoff loop.
	// See docs/audits/memory-injection-investigation.md for the investigation.
	streamReasoningBudgetDivisor = 3 // reasoning_budget = max_tokens / 3 — gives ~910 tokens for 2730 max_tokens, enough to review history and plan next tool call
	streamNotifyCoalesceInterval = 50 * time.Millisecond
	stuckThresholdMultiplier     = 2 // stuck threshold = max_tokens * 2
	streamCharCapMultiplier      = 7 // content char cap = max_tokens * 7 (the token cut is at max_tokens * contentCutMargin, about 5.5x at 4.5 chars per token, and this sits above it) — safety net for runaway streams where token counting underestimates output. 2730 max_tokens → 19110 chars. Only fires after token-budget termination should have.
	// emptyToolCallSpiralLimit: closed empty <tool_call></tool_call> blocks in pure-reasoning
	// streams trigger stuck early. Qwen 3.5 observed looping 100+ empty tags (~19s) before the
	// char threshold; abort at 3 closed empties so recovery (nag) starts in ~1s. Does not kill
	// the run — same stuck_detected → handleEmptyStream → nag path as char-threshold stuck.
	// Dangling open tags (still forming a real call) are not counted.
	emptyToolCallSpiralLimit = 3

	// Content-level repetition guard (Hermes Agent `repetition_guard` port).
	// A model in a degenerate loop can spend its output budget echoing one
	// fragment (observed: ~190 identical `</konjll>` closing tags, no tool
	// calls, no progress). Existing stuck/spiral detectors inspect reasoning or
	// parsed native tool calls; neither fires when visible content is dominated
	// by repeats. These constants mirror Hermes; see isRepetitionDominated.
	minRepetitionFragmentLen = 400 // below this the guard fails open
	repetitionWindow         = 60  // exact-repeat window length
	minRepetitionCount       = 5   // repeats of a window required to signal
	repetitionDominanceRatio = 0.5 // fraction of content a repeat must cover
)

// Heartbeat cadences are variables (not consts) so the stream/non-stream
// liveness tests can shorten them without waiting for the production cadence.
var (
	streamHeartbeatInterval    = 30 * time.Second // progress log during long streams
	nonStreamHeartbeatInterval = 15 * time.Second // fallback_waiting lifecycle event
	// streamMaxDuration bounds a single stream that is producing no native
	// tool calls and no natural completion, so a slow degenerate stream cannot
	// run ~50s+ unchecked (the pre-change per-turn timeout is 10 minutes).
	// Fires via the heartbeat tick; test-shortenable like the heartbeat. It
	// counts from the first token, not the request: a busy local server can
	// spend a minute on prompt processing before it generates anything, and
	// loops are caught sooner by the repetition and length guards.
	streamMaxDuration = 5 * time.Minute
	// streamFirstTokenTimeout bounds the wait for the first token of a cloud
	// stream. Without it a stream that sends headers or keepalives but no token
	// would run to the turn timeout. Local workloads are exempt: prefill of a
	// large prompt on a busy server can legitimately take longer (their client
	// already allows a 10-minute response header).
	streamFirstTokenTimeout = 3 * time.Minute
)

var (
	toolCallInContent = regexp.MustCompile(`(?si)<tool_call>.*?</tool_call>`)
	extractionRegexes = []*regexp.Regexp{
		regexp.MustCompile(`(?s)\[?\s*\{\s*['"]type['"]\s*:\s*['"]text['"]\s*,\s*['"]text['"]\s*:\s*['"](.*?)['"]\s*\}?\s*\]?`),
		regexp.MustCompile(`(?s)\[?\s*\{\s*['"]type['"]\s*:\s*['"]text['"]\s*,\s*['"]text['"]\s*:\s*['"]([^'"]*)`),
	}

	// NOTE: no provider output-constraint (GBNF grammar) map lives here any
	// more. llama.cpp — the only server that accepted a GBNF grammar — refuses
	// a custom grammar combined with native `tools` in the same request (HTTP
	// 400 "Cannot use custom grammar constraints with tools."), and local
	// llama.cpp is always reached over the OpenAI-compatible wire (provider
	// "local" included). Attaching the grammar made every tool-using turn fail
	// before generation started (observed 2026-09-05: assistant execution
	// failed on the locally-managed llama.cpp path while the same model via an
	// OpenAI-style registration worked). Native tool-call arguments are already
	// constrained by the server's own tool template; llm-proxy validates the
	// result post-hoc (handleContentToolCalls + ValidateToolCall). The bare
	// JSON GBNF builder lives on in proxy.GBNFConstraint for future
	// non-tools/JSON-mode use; it is deliberately not wired to native-tools
	// requests.
)

func (a *Agent) buildChatRequest(
	prepared []proxy.Message,
	llmTools []proxy.Tool,
) proxy.ChatRequest {
	a.noteToolText(llmTools)
	req := proxy.ChatRequest{
		Messages:  prepared,
		Tools:     llmTools,
		MaxTokens: a.requestMaxTokens(),
	}
	a.applyRequestConfig(&req)
	// No GBNF grammar is attached to native-tools requests: llama.cpp rejects
	// grammar + tools in one request with HTTP 400 (see the providerConstraints
	// note above). Native tool-call arguments are server-constrained and
	// validated post-hoc, so skipping the grammar costs nothing and removes the
	// guaranteed upstream rejection.
	return req
}

// applyRequestConfig applies per-model request defaults shared by every LLM
// call path — the turn loop (via buildChatRequest) and plan generation (via
// ExecutionPlanStrategy.Generate): temperature and the reasoning wire params.
// Single source of truth for both concerns.
func (a *Agent) applyRequestConfig(req *proxy.ChatRequest) {
	if a.config.Temperature > 0 {
		req.Temperature = a.config.Temperature
		// Recovery escalation: when the loop is breaking a rut (e.g. a
		// guardrail-blocked tool streak) the run raises its per-turn
		// temperature so the next sample is more exploratory. One shared flow
		// for every provider — only runs that already send an explicit
		// temperature escalate, capped at maxRecoveryTemp.
		if a.runS != nil && a.runS.guardrail.tempEscalation > 0 {
			req.Temperature = a.config.Temperature + a.runS.guardrail.tempEscalation
			if req.Temperature > maxRecoveryTemp {
				req.Temperature = maxRecoveryTemp
			}
		}
	}
	// Single source of truth for reasoning wire params. The resolver is chosen
	// by workload class + provider type; applyRequestConfig knows nothing about
	// per-provider wire details (Dependency Inversion).
	// Runtime guard: the final spec must pass Validate() before hitting the
	// wire. An invalid spec (e.g. ModeObject + EffortNone) would otherwise
	// reach the provider; on failure we emit no reasoning params at all.
	if err := a.config.ReasoningSpec.Validate(); err != nil {
		if a.deps.Logger != nil {
			a.deps.Logger.Error("reasoning spec invalid; omitting reasoning params", "error", err)
		}
	} else {
		resolver := reasoning.NewReasoningResolver(a.config.WorkloadClass, a.config.ProviderType, a.requestReasoningBudget())
		resolver.Apply(req, a.config.ReasoningSpec)
	}
	if a.reasoningStepDown.Swap(false) {
		if reasoning.StepDown(req, a.config.ReasoningSpec) && a.deps.Logger != nil {
			a.deps.Logger.Info("reasoning stepped down for this request after a loop cut", "reasoning", reasoning.Describe(req))
		}
	}
	if a.deps.Logger != nil {
		a.deps.Logger.Debug("reasoning resolver applied",
			"provider", a.config.ProviderType,
			"mode", int(a.config.ReasoningSpec.Mode),
			"budget", a.config.ReasoningSpec.Budget)
	}
}

func (a *Agent) prepareMessagesForTurn(
	history []proxy.Message,
	tools []proxy.Tool,
	llmTools []proxy.Tool,
) ([]proxy.Message, string) {
	prepared := a.prepareMessages(history)
	if llmTools == nil && len(tools) > 0 {
		prepared = a.injectToolInstructions(prepared, tools)
	} else if llmTools != nil && len(tools) > 0 {
		prepared = a.injectNativeToolReference(prepared, tools)
	}

	// Hot memory rides in the head system message from the run's frozen
	// snapshot, so the prompt prefix is byte-identical every turn (KV cache).
	// See hot_memory.go and docs/audits/memory-injection-investigation.md.
	prepared = a.injectActiveMemory(prepared)
	// Recall rides on the run's user message, after the stable prefix (recall_memory.go).
	prepared = a.injectRecall(prepared)

	var prefill string
	if a.shouldPrefill() {
		prefill = prompts.AutomationPrefline
		prepared = append(prepared, proxy.Message{
			Role:    proxy.AssistantRole,
			Content: prefill,
		})
	}
	return prepared, prefill
}

func (a *Agent) doPreflightCheck(
	ctx context.Context,
	history []proxy.Message,
	req *proxy.ChatRequest,
) (txnID string, err error) {
	if a.deps.Orchestrator == nil || a.deps.Orchestrator.Budget == nil {
		return "", nil
	}
	totalChars := HistoryChars(history)
	preflight, pfErr := a.deps.Orchestrator.Budget.PreFlightCheck(ctx, a.config.WorkspaceID,
		orchestrator.PreFlightRequest{
			ModelName:       a.config.ModelName,
			ProviderType:    a.config.ProviderType,
			ContextChars:    totalChars,
			MaxTokens:       a.config.MaxTokens,
			ReasoningBudget: a.config.ReasoningBudget,
			ICUWeight:       a.config.ICUWeight,
		})
	if pfErr != nil {
		return "", fmt.Errorf("budget error: %w", pfErr)
	}
	if !preflight.Allowed {
		return "", fmt.Errorf("budget exceeded: %s", preflight.Reason)
	}
	if preflight.SqueezeFactor < 1.0 {
		a.config.MaxTokens = preflight.AdjustedMaxTokens
		a.config.ReasoningBudget = preflight.AdjustedReasoning
		req.MaxTokens = a.config.MaxTokens
	}
	return preflight.TransactionID, nil
}

// disablePrefill persists the "no prefill" override for the rest of the run and
// tells the UI once why. Shared by every prefill-rejection retry path.
func (a *Agent) disablePrefill() {
	a.setPrefillDisabled(true)
	a.notifySystem(MsgPrefillDisabled)
}

// buildXMLRequest is the deliberately bare request shape for the XML fallback
// tier: no tools and no reasoning wire params — that tier only runs when the
// provider already rejected tools or the prefill, so it must not re-apply the
// native-tools request config.
func (a *Agent) buildXMLRequest(prepared []proxy.Message) proxy.ChatRequest {
	req := proxy.ChatRequest{
		Messages:  prepared,
		Tools:     nil,
		MaxTokens: a.config.MaxTokens,
	}
	if a.config.Temperature > 0 {
		req.Temperature = a.config.Temperature
	}
	return req
}

// handlePrefillRejection re-issues the stream after the server rejected the
// prefill because thinking mode is active: tools stay out of the wire payload
// but their instructions remain in the prompt, and the request is the bare XML
// shape rather than the native-tools config.
func (a *Agent) handlePrefillRejection(
	ctx context.Context, history []proxy.Message, tools []proxy.Tool,
) (<-chan *proxy.ChatResponse, error) {
	a.disablePrefill()
	prepared := a.prepareMessages(history)
	if len(tools) > 0 {
		prepared = a.injectToolInstructions(prepared, tools)
	}
	return a.sendStream(ctx, a.buildXMLRequest(prepared))
}

// retryStreamWithoutPrefill re-issues the stream with prefill disabled when the
// server rejected the prefill because thinking mode is active. It returns the
// original stream untouched when prefill was empty or the error was unrelated,
// so the caller can apply its own fallback ladder to whatever comes back.
func (a *Agent) retryStreamWithoutPrefill(
	ctx context.Context, history []proxy.Message, tools []proxy.Tool,
	ch <-chan *proxy.ChatResponse, streamErr error, prefill string,
) (<-chan *proxy.ChatResponse, error, string) {
	if prefill == "" || !failures.IsPrefillThinkingError(streamErr) {
		return ch, streamErr, prefill
	}
	a.deps.Logger.Info("prefill rejected by server, retrying without prefill")
	ch, streamErr = a.handlePrefillRejection(ctx, history, tools)
	return ch, streamErr, ""
}

func (a *Agent) handleEmptyStream(
	ctx context.Context, history []proxy.Message,
	tools []proxy.Tool, llmTools []proxy.Tool, toolChoice proxy.ToolChoice, finishReason string,
) (proxy.Message, error) {
	if finishReason == "length" && a.isLocalWorkload() && a.measureRequest(history, tools).over() {
		// The turn ran out of room, not out of format: a retry would only send a bigger request (the XML manual) into the same
		// window. It goes to the context-size recovery, as a rejected-too-large request does. Only a local limit is a window; a
		// cloud budget is a cost allowance, so a cloud turn keeps the retry chain.
		a.deps.Logger.Warn("turn cut by length before it wrote anything, on a request over its limit: treating it as a context overflow")
		return proxy.Message{}, errTurnOutOfRoom
	}
	history = injectRetryContext(history)
	if llmTools != nil {
		// Native tools produced an empty response.  For native-only models
		// (usePrefill=false) the XML retry never produces tool calls either,
		// so skip it and go straight to non-streaming + nag prompt.
		// For models with prefill (usePrefill=true, i.e. local XML-text models)
		// the XML retry may still produce <tool_call> blocks.
		if !a.config.UsePrefill {
			a.deps.Logger.Info("empty response with native tools, returning stuck signal for nag recovery")
			return stuckSignal(), nil
		}
		if !a.xmlRetryFits(history, tools) {
			// The XML retry renders every tool's full manual into the prompt; on a window the schemas already crowd that request is
			// rejected before the model reads it (conv_20261220212749: 69,837 characters, 17,551 tokens in a 16,384 window).
			a.deps.Logger.Info("empty response with native tools; the XML retry would not fit the window, returning stuck signal for nag recovery")
			return stuckSignal(), nil
		}

		a.deps.Logger.Info("empty response with native tools, retrying in XML mode")
		a.notifyLifecycle("fallback_started", map[string]any{
			"reason": "empty stream with native tools", "mode": "xml",
		})
		savedNative := a.config.UseNativeTools
		a.config.UseNativeTools = false
		msg, err := a.computeNextResponseStreamXML(ctx, history, tools, toolChoice)
		a.config.UseNativeTools = savedNative
		return msg, err
	}
	// Empty text-only turn after the recovery ladder already forced a
	// finalization attempt: do NOT issue another LLM request. Retrying via
	// non-stream would burn an upstream call that can surface as a 503 and mask
	// the ladder's intended graceful termination. Return the stuck signal so
	// handleNoToolCalls falls through to bestAvailableAnswer().
	if a.runS != nil && a.runS.finalize.finalizeAttempts >= 1 {
		a.deps.Logger.Info("empty finalization turn — returning stuck signal for terminal recovery",
			"finalizeAttempts", a.runS.finalize.finalizeAttempts)
		return stuckSignal(), nil
	}
	return a.computeNextResponseNonStreaming(ctx, history, tools, toolChoice)
}

// errTurnOutOfRoom is a turn that ended on the length cap with neither text nor a call, on a request over its limit. It matches
// failures.IsContextSizeError and carries no server counts, so the recovery uses the sieves, not a shrink sized from counts.
var errTurnOutOfRoom = fmt.Errorf("%w: the turn ran out of room before it wrote an answer or a call (finish_reason length)", providers.ErrContextOverflow)

// stuckSignal is the empty turn handed to the nag recovery (handleNoToolCalls reads it with isStuckPlaceholder).
func stuckSignal() proxy.Message {
	return proxy.Message{Role: proxy.AssistantRole, ReasoningContent: "[stuck]"}
}

// xmlRetryFits is whether the XML retry's request, the history with the full tool manual rendered into it, is within the request
// limit. No limit known means it fits, as before, and so does any cloud run: its budget is a cost allowance, not a window.
func (a *Agent) xmlRetryFits(history []proxy.Message, tools []proxy.Tool) bool {
	if !a.isLocalWorkload() {
		return true
	}
	saved := a.config.UseNativeTools
	a.config.UseNativeTools = false
	defer func() { a.config.UseNativeTools = saved }()
	return !a.measureRequest(history, tools).over()
}

// xmlRetryOverflow ends an XML retry the server rejected as too large. That request is never sent again and the server's counts
// describe it, not the native request the run goes on with, so the rejection must not reach the shrinker (it would size the
// history from a 69k-character request and end the run as too large): the turn becomes the stuck signal for the nag recovery.
func (a *Agent) xmlRetryOverflow(err error) (proxy.Message, error) {
	a.deps.Logger.Warn("xml retry rejected as too large for the window; returning stuck signal for nag recovery", "error", err)
	return stuckSignal(), nil
}

// isUserCanceled returns true when err signals that the user explicitly
// stopped the agent.  Used by fallback chains to bail out instead of
// retrying — re-attempting after a cancel is wasted work that races with
// the agent's outer loop seeing ctx.Err() and exiting.
func isUserCanceled(err error) bool {
	return errors.Is(err, context.Canceled)
}

// computeNextResponse tries streaming first, with fallback to non-streaming
// or XML-mode streaming on failure.  streamErr reuse across the deferred refund
// closure and subsequent retries is intentional (shadow-free single var).
// prepareTurnRequest resolves the turn's tool list and assembles the chat
// request — the shared opening of every computeNextResponse variant, so the
// three fallback tiers cannot drift in how they prepare a turn.
func (a *Agent) prepareTurnRequest(history []proxy.Message, tools []proxy.Tool, toolChoice proxy.ToolChoice) (prepared []proxy.Message, llmTools []proxy.Tool, req proxy.ChatRequest, prefill string) {
	llmTools = a.wireTools(tools)
	if !a.config.UseNativeTools {
		llmTools = nil
	}
	prepared, prefill = a.prepareMessagesForTurn(history, tools, llmTools)
	req = a.buildChatRequest(prepared, llmTools)
	if toolChoice != "" {
		req.ToolChoice = toolChoice
	}
	return prepared, llmTools, req, prefill
}

// waitWithHeartbeat runs one blocking LLM call on a goroutine while draining the
// heartbeat ticker, emitting fallback_waiting liveness until the call returns or
// ctx is done. The goroutine terminates when fn returns, which is bounded by the
// ctx/chatCtx timeouts it observes, so a canceled turn leaks nothing.
func waitWithHeartbeat(ctx context.Context, hb *core.Heartbeat, start time.Time, notify func(string, map[string]any), fn func() (*proxy.ChatResponse, error)) (*proxy.ChatResponse, error) {
	type res struct {
		resp *proxy.ChatResponse
		err  error
	}
	result := make(chan res, 1)
	go func() {
		resp, err := fn()
		result <- res{resp, err}
	}()
	for {
		select {
		case <-hb.C:
			notify("fallback_waiting", map[string]any{
				"elapsed": time.Since(start).Round(time.Second).String(),
			})
		case <-ctx.Done():
			return nil, ctx.Err()
		case r := <-result:
			return r.resp, r.err
		}
	}
}

func (a *Agent) computeNextResponse(ctx context.Context, history []proxy.Message, tools []proxy.Tool, toolChoice proxy.ToolChoice) (proxy.Message, error) {
	prepared, llmTools, req, prefill := a.prepareTurnRequest(history, tools, toolChoice)

	txnID, pfErr := a.doPreflightCheck(ctx, history, &req)
	if pfErr != nil {
		return proxy.Message{}, pfErr
	}

	// Signal the UI that the agent is now working (reasoning compute / pre-token
	// wait) before any response content arrives. Neutral status only.
	a.notifyAgentThinking()

	ch, streamErr := a.sendStream(ctx, req)
	a.deps.Logger.Info("stream request sent", "model", a.config.ModelName,
		"max_tokens", a.config.MaxTokens, "tool_choice", req.ToolChoice,
		"temperature", req.Temperature, "reasoning", reasoning.Describe(&req))

	if a.deps.Orchestrator != nil && a.deps.Orchestrator.Budget != nil && txnID != "" {
		defer func() {
			if streamErr != nil {
				if refErr := a.deps.Orchestrator.Budget.Refund(ctx, txnID); refErr != nil {
					a.deps.Logger.Warn("ICU refund failed", "txn", txnID, "error", refErr)
				} else {
					a.deps.Logger.Warn("ICU refunded due to stream failure", "txn", txnID)
				}
			}
		}()
	}

	if streamErr != nil {
		// User cancel — bail out, do not fall back to a retry path.
		// Falling back to non-streaming would issue another LLM call
		// against a dead context; the outer loop's ctx.Err() check is
		// the right place to handle termination.
		if isUserCanceled(streamErr) {
			return proxy.Message{}, streamErr
		}
		ch, streamErr, prefill = a.retryStreamWithoutPrefill(ctx, history, tools, ch, streamErr, prefill)
		if isUserCanceled(streamErr) {
			return proxy.Message{}, streamErr
		}
		if failures.IsContextSizeError(streamErr) {
			// The prompt itself is too big: the non-streaming fallback would send
			// the same prompt and get the same 400. Hand it to the sieve recovery.
			return proxy.Message{}, streamErr
		}
		if streamErr != nil {
			// Distinguish transport failures from genuine "streaming not
			// supported" rejections so the operator knows WHY the stream died:
			// an upstream connection drop (unexpected EOF / timeout / reset)
			// means the provider never responded, while an HTTP-level error
			// means the provider answered but rejected streaming. Both fall
			// back to non-streaming (same as before), but the log now says
			// which one it was.
			var terr *proxy.TransportError
			if errors.As(streamErr, &terr) {
				a.deps.Logger.Warn("upstream transport failure, falling back to non-streaming",
					"error_class", terr.Class, "elapsed", terr.Elapsed.Round(time.Second).String(), "error", streamErr)
			} else {
				a.deps.Logger.Warn("streaming not supported, falling back to non-streaming", "error", streamErr)
			}
			return a.computeNextResponseNonStreaming(ctx, history, tools, toolChoice)
		}
	}

	var fullMsg proxy.Message
	fullMsg.Role = proxy.AssistantRole
	if streamErr = a.processStream(ctx, ch, &fullMsg, hasToolResult(history), len(tools) > 0); streamErr != nil {
		return proxy.Message{}, streamErr
	}

	if prefill != "" {
		fullMsg.Content = joinPrefill(prefill, fullMsg.Content)
	}

	reasons := len(fullMsg.ReasoningContent)
	if ReasoningBudgetExceeded(reasons, a.config.ReasoningBudget) {
		a.deps.Logger.Warn("reasoning budget far exceeded — server may not be enforcing",
			"reasoning_budget", a.config.ReasoningBudget,
			"reasoning_len", reasons,
			"model", a.config.ModelName)
	}
	a.deps.Logger.Info("stream completed",
		"content_len", len(fullMsg.Content),
		"reasoning_len", reasons,
		"tool_calls", len(fullMsg.ToolCalls),
		"finish_reason", fullMsg.FinishReason)

	if t := usage.FromContext(ctx); t != nil {
		t.AddLLMCall(len(prepared), len(fullMsg.Content), len(fullMsg.ReasoningContent))
	}

	if fullMsg.Content == "" && len(fullMsg.ToolCalls) == 0 {
		// A stream the repetition guard cut as a degenerate loop, in a run that has already used tools, is not a format
		// problem: the model is deliberating, not failing to speak the tool format. Retrying it in XML mode drops the
		// native tools and could end the run on a line of prose ("Let me fetch…", the incident of 2026-10-21), so it goes
		// straight to the nag recovery with the tools still offered. That is tried once per stretch of progress: a model
		// the nag did not stop, an empty stream, and a loop on the first turn keep the retry chain (XML retry, then a
		// non-streaming call).
		if isStuckPlaceholder(fullMsg) && hasToolResult(history) && a.nagOnLoopCut() {
			a.deps.Logger.Info("reasoning loop cut after tool use, returning stuck signal for nag recovery")
			return fullMsg, nil
		}
		return a.handleEmptyStream(ctx, history, tools, llmTools, toolChoice, fullMsg.FinishReason)
	}

	return fullMsg, nil
}

// nagOnLoopCut reports whether a loop cut should go to the nag recovery rather than the retry chain, and counts it. The
// count lives with the run's other recovery counters, so it re-arms after every successful tool turn.
func (a *Agent) nagOnLoopCut() bool {
	if a.runS == nil || a.runS.recovery.loopCutNags >= loopCutNagMax {
		return false
	}
	a.runS.recovery.loopCutNags++
	return true
}

func injectRetryContext(history []proxy.Message) []proxy.Message {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == proxy.UserRole {
			history[i].Content = fmt.Sprintf("%s\n\n%s", prompts.RetrySignal, history[i].Content)
			break
		}
	}
	return history
}

// checkStreamStuck aborts early when reasoning content exceeds the threshold
// with no text or tool call output.  The threshold is scaled by
// reasoningBudget * 2 (in chars) so models that don't enforce the budget
// server-side are caught mid-stream; falls back to maxTokens * 2 when the
// reasoning budget is 0 (non-automation turns).
//
// Also aborts on empty-tool_call spiral: N closed empty <tool_call></tool_call>
// blocks in reasoning with no content/native tools (see emptyToolCallSpiralLimit).
func (a *Agent) checkStreamStuck(fullMsg *proxy.Message) bool {
	if a.config.SkipStuckCheck || len(fullMsg.Content) > 0 || len(fullMsg.ToolCalls) > 0 {
		return false
	}

	// Empty closed tool_call tags looping in pure reasoning (Qwen 3.5 etc).
	// Catch before char threshold so recovery starts in ~1s instead of ~19s.
	if countEmptyClosedToolCalls(fullMsg.ReasoningContent) >= emptyToolCallSpiralLimit {
		return true
	}

	// Any stream that reasons gets the same ceiling, whatever the provider
	// reports about a reasoning budget: a thinking model behind an OpenAI-style
	// URL has no budget to read, yet its thinking is legitimate. Loops are caught
	// by content (reasoningRepeating), not by length.
	return len(fullMsg.ReasoningContent) > a.stuckThreshold()
}

// tryExtractToolCallFromReasoning handles models (e.g. Qwen 3.5) that emit
// <tool_call> blocks inside reasoning content, where they're invisible
// to the native-tool parser but still valid XML.  Extracts tool calls
// directly into fullMsg.ToolCalls without copying reasoning text into
// Content — reasoning text belongs to thinking, not visible output.
// The llama.cpp server already separates reasoning_content from content
// at the wire level; this function bridges the gap when the model writes
// tool calls as text inside reasoning instead of using native deltas.
func (a *Agent) tryExtractToolCallFromReasoning(fullMsg *proxy.Message) bool {
	if len(fullMsg.ReasoningContent) == 0 {
		return false
	}
	// If the model already wrote visible content, the tool call (if any)
	// came through the native path or is already in Content.  Do not
	// inject reasoning text on top of real user-facing output.
	if len(fullMsg.Content) > 0 {
		return false
	}
	if !toolCallInContent.MatchString(fullMsg.ReasoningContent) {
		return false
	}
	cleaned := cleanReasoningContent(fullMsg.ReasoningContent)
	if cleaned == "" {
		return false
	}
	// Only extract if the tool call block contains a non-empty body.
	// An empty <tool_call></tool_call> means the model hasn't finished
	// forming the call — keep streaming so it can fill it in.
	if !containsSubstantiveToolCall(fullMsg.ReasoningContent) {
		return false
	}
	_, calls, parseErr := proxy.ParseContentToolCalls(cleaned)
	if parseErr != nil || len(calls) == 0 {
		return false
	}
	fullMsg.ToolCalls = append(fullMsg.ToolCalls, calls...)
	return true
}

// resolveStreamChunk resolves one stream chunk's content/reasoning fields into
// a Message using the Delta→Message fallback (Delta wins; Message only when the
// Delta field is empty). It is the exact field semantics shared by
// processStream and plan-generation streaming — a single source of truth, so a
// new provider reasoning field is learned by every consumer in one place.
func resolveStreamChunk(choice proxy.Choice) proxy.Message {
	msg := choice.Delta
	if msg.Content == "" {
		msg.Content = choice.Message.Content
	}
	if msg.ReasoningContent == "" {
		msg.ReasoningContent = choice.Message.ReasoningContent
	}
	// Openrouter-style opaque/structured reasoning (ReasoningObject).
	if msg.Reasoning == "" {
		msg.Reasoning = choice.Message.Reasoning
	}
	if len(msg.ReasoningDetails) == 0 {
		msg.ReasoningDetails = choice.Message.ReasoningDetails
	}
	// The finish_reason arrives at the choice level on the wire
	// (Message.FinishReason is json:"-" so it is never populated from JSON).
	msg.FinishReason = choice.FinishReason
	return msg
}

// processStream consumes an LLM stream, accumulating content/reasoning/tool
// calls into fullMsg and terminating the stream when a budget or safety cap is
// reached. The relaxation flags let the caller suppress the no-tool content cap
// for turns that are plausibly a legitimate final answer:
//   - priorToolResult: history already contains a ToolRole (real work was done)
//   - toolsAvailable:  at least one tool is configured for this turn
//
// When both are false, a long tool-free answer is most likely the runaway
// joke-loop, so the cap stays armed. See §2.1 of the automation renderer plan.
//
// The per-stream state lives in a streamRun; the guard order below is the
// observable contract, so each guard runs in the original sequence.
func (a *Agent) processStream(ctx context.Context, ch <-chan *proxy.ChatResponse, fullMsg *proxy.Message, priorToolResult, toolsAvailable bool) error {
	st := &streamRun{
		agent:           a,
		fullMsg:         fullMsg,
		priorToolResult: priorToolResult,
		toolsAvailable:  toolsAvailable,
		startTime:       time.Now(),
	}
	defer st.flushPendingNotify()
	defer st.recordReportedUsage(ctx)

	hb := core.NewHeartbeat()
	hb.Start(ctx, streamHeartbeatInterval)
	defer hb.Stop()

	for {
		select {
		case <-ctx.Done():
			st.logStreamEnd("context_canceled")
			return ctx.Err()
		case <-hb.C:
			if st.handleTick() {
				return nil
			}
		case resp, ok := <-ch:
			if !ok {
				return nil
			}
			if st.handleChunk(ctx, resp) {
				return nil
			}
		}
	}
}

// abortStreamAsStuck terminates a degenerate stream into the existing stuck
// recovery ladder. The accumulated content is garbage (a repetition loop), so
// it is discarded and the turn is signalled as [stuck]: computeNextResponse
// then routes through handleEmptyStream → handleNoToolCalls → the
// progressive-sieve nag recovery, exactly like char-threshold stuck. The
// repetition guard only invokes this with zero parsed tool calls, so nothing
// legitimate is discarded.
func (a *Agent) abortStreamAsStuck(reason string, fullMsg *proxy.Message, logStreamEnd func(string), extra map[string]any) {
	a.notifyLifecycle("stuck_detected", extra)
	logStreamEnd(reason)
	fullMsg.Content = ""
	fullMsg.ReasoningContent = "[stuck]"
}

func (a *Agent) retryWithoutTools(ctx context.Context, history []proxy.Message) (*proxy.ChatResponse, error) {
	chatCtx, cancel := context.WithTimeout(ctx, AgentRetryTimeout)
	defer cancel()
	// Sanitized like every other request: persisted UI fields (a run's error,
	// a turn's run record) and reasoning never reach the provider (II.8).
	return a.sendChat(chatCtx, proxy.ChatRequest{Messages: proxy.SanitizeHistory(history), MaxTokens: a.config.MaxTokens})
}

func (a *Agent) computeNextResponseNonStreaming(ctx context.Context, history []proxy.Message, tools []proxy.Tool, toolChoice proxy.ToolChoice) (proxy.Message, error) {
	chatCtx, cancel := context.WithTimeout(ctx, AgentTurnTimeout)
	defer cancel()

	preparedHistory, _, req, prefill := a.prepareTurnRequest(history, tools, toolChoice)

	if rawReq, err := json.Marshal(req); err == nil {
		a.deps.Logger.Debug("Outgoing LLM Non-Stream Request", "payload", string(rawReq))
	}

	a.deps.Logger.Info("non-stream request sent", "model", a.config.ModelName, "max_tokens", a.config.MaxTokens, "tool_choice", req.ToolChoice, "temperature", req.Temperature, "reasoning", reasoning.Describe(&req))

	// Neutral "working" status before the (single) response arrives.
	a.notifyAgentThinking()

	// wait runs each blocking LLM call on a goroutine while draining the
	// heartbeat ticker, so the UI keeps receiving fallback_waiting liveness
	// during a slow provider response. Every retry path reuses it. The goroutine
	// terminates when fn returns, which is bounded by the ctx/chatCtx timeouts it
	// observes (no leak on ctx.Done).
	hb := core.NewHeartbeat()
	hb.Start(ctx, nonStreamHeartbeatInterval)
	defer hb.Stop()
	heartbeatStart := time.Now()
	wait := func(fn func() (*proxy.ChatResponse, error)) (*proxy.ChatResponse, error) {
		return waitWithHeartbeat(ctx, hb, heartbeatStart, a.notifyLifecycle, fn)
	}

	resp, err := wait(func() (*proxy.ChatResponse, error) { return a.sendChat(chatCtx, req) })
	if err != nil && prefill != "" && failures.IsPrefillThinkingError(err) {
		a.deps.Logger.Info("prefill rejected by server (thinking mode), retrying without prefill in XML mode (non-stream)")
		a.disablePrefill()
		prefill = ""
		preparedHistory = a.prepareMessages(history)
		if len(tools) > 0 {
			preparedHistory = a.injectToolInstructions(preparedHistory, tools)
		}
		req = proxy.ChatRequest{
			Messages:   preparedHistory,
			Tools:      nil,
			ToolChoice: toolChoice,
			MaxTokens:  a.config.MaxTokens,
		}
		resp, err = wait(func() (*proxy.ChatResponse, error) { return a.sendChat(chatCtx, req) })
	}
	if err != nil && failures.IsToolSupportError(err) {
		a.deps.Logger.Warn("model does not support tools, retrying without them", "error", err)
		a.notifySystemf(MsgFallbackWarning, err.Error())
		resp, err = wait(func() (*proxy.ChatResponse, error) { return a.retryWithoutTools(ctx, history) })
	}
	if err != nil && failures.IsUnsupportedParameterError(err) {
		a.deps.Logger.Warn("provider rejected unsupported parameter, retrying without reasoning params", "error", err)
		proxy.ClearReasoningParams(&req)
		resp, err = wait(func() (*proxy.ChatResponse, error) { return a.sendChat(chatCtx, req) })
	}

	if err != nil {
		return proxy.Message{}, fmt.Errorf("llm completion failed: %w", err)
	}

	if len(resp.Choices) == 0 {
		return proxy.Message{}, fmt.Errorf("llm returned no choices")
	}

	msg := resp.Choices[0].Message
	msg.FinishReason = resp.Choices[0].FinishReason
	a.recordUsage(ctx, resp.ReportedUsage())
	if prefill != "" {
		msg.Content = joinPrefill(prefill, msg.Content)
	}
	if t := usage.FromContext(ctx); t != nil {
		inputTokens := HistoryChars(preparedHistory)
		t.AddLLMCall(inputTokens, len(msg.Content), len(msg.ReasoningContent))
	}
	return msg, nil
}

func (a *Agent) computeNextResponseStreamXML(ctx context.Context, history []proxy.Message, tools []proxy.Tool, toolChoice proxy.ToolChoice) (proxy.Message, error) {
	ctx, cancel := context.WithTimeout(ctx, AgentTurnTimeout)
	defer cancel()

	prepared, prefill := a.prepareMessagesForTurn(history, tools, nil)
	req := a.buildXMLRequest(prepared)

	a.deps.Logger.Info("xml stream retry sent", "model", a.config.ModelName, "max_tokens", a.config.MaxTokens, "prefill", prefill != "")

	// Neutral "working" status before the stream begins.
	a.notifyAgentThinking()

	ch, err := a.sendStream(ctx, req)

	if err != nil && prefill != "" && failures.IsPrefillThinkingError(err) {
		a.deps.Logger.Info("prefill rejected by server (thinking mode), retrying stream without prefill")
		a.disablePrefill()
		prefill = ""
		prepared, _ = a.prepareMessagesForTurn(history, tools, nil)
		ch, err = a.sendStream(ctx, a.buildXMLRequest(prepared))
	}

	if err != nil {
		if isUserCanceled(err) {
			return proxy.Message{}, err
		}
		if failures.IsContextSizeError(err) {
			// The non-streaming fallback would send the same request and get the same rejection.
			return a.xmlRetryOverflow(err)
		}
		a.deps.Logger.Warn("xml stream retry failed, falling back to non-streaming", "error", err)
		return a.computeNextResponseNonStreaming(ctx, history, tools, toolChoice)
	}

	a.config.SkipStuckCheck = true
	var fullMsg proxy.Message
	fullMsg.Role = proxy.AssistantRole
	streamErr := a.processStream(ctx, ch, &fullMsg, hasToolResult(history), len(tools) > 0)
	a.config.SkipStuckCheck = false

	if streamErr != nil {
		return proxy.Message{}, streamErr
	}

	if fullMsg.Content == "" && len(fullMsg.ToolCalls) == 0 {
		saved := a.prefillDisabled()
		a.setPrefillDisabled(true)
		msg, err := a.computeNextResponseNonStreaming(ctx, history, tools, toolChoice)
		a.setPrefillDisabled(saved)
		if failures.IsContextSizeError(err) {
			return a.xmlRetryOverflow(err)
		}
		return msg, err
	}

	if prefill != "" {
		fullMsg.Content = prefill + fullMsg.Content
	}

	a.deps.Logger.Info("xml stream retry completed", "content_len", len(fullMsg.Content), "reasoning_len", len(fullMsg.ReasoningContent), "tool_calls", len(fullMsg.ToolCalls))
	return fullMsg, nil
}

// joinPrefill puts the prefill back in front of the model's reply. A model that continues the
// prefill is joined to it. One that restates the call from the start (Nemotron answers with the
// whole <tool_call> block, or just the JSON) must not get the prefill doubled, which would make
// the call unparseable: its own text stands, with the opening tag added when it left that out.
func joinPrefill(prefill, content string) string {
	tag, jsonStart, _ := strings.Cut(prefill, "\n")
	reply := strings.TrimLeft(content, " \t\r\n")
	jsonKey, _, _ := strings.Cut(jsonStart, ":") // `{"tool"`
	switch {
	case tag != "" && strings.HasPrefix(reply, tag):
		return reply
	case jsonKey != "" && strings.HasPrefix(reply, jsonKey):
		return tag + "\n" + reply
	}
	return prefill + content
}

func (a *Agent) shouldPrefill() bool {
	return a.config.UsePrefill && !a.prefillDisabled() && !a.config.UseNativeTools
}

func (a *Agent) stuckThreshold() int {
	threshold := a.config.MaxTokens * stuckThresholdMultiplier
	if threshold < MinReasoningStuckThreshold {
		return MinReasoningStuckThreshold
	}
	return threshold
}

// exceedsContentCharCap is a safety net for runaway streams where the
// interceptor's token count underestimates output (e.g. provider returns
// content in a way the token counter mis-parses).  Caps the raw content
// character length at maxTokens * streamCharCapMultiplier.  Only fires after
// the token-budget termination should have; if it fires, the token
// counter has a bug we want to surface in logs.
func (a *Agent) exceedsContentCharCap(fullMsg *proxy.Message) bool {
	return a.config.MaxTokens > 0 && len(fullMsg.Content) > a.config.MaxTokens*streamCharCapMultiplier
}

var thinkTagsRe = regexp.MustCompile(`</?think>`)

func cleanReasoningContent(s string) string {
	return strings.TrimSpace(thinkTagsRe.ReplaceAllString(s, ""))
}

func FilterStreamingMarkup(content string) (displayContent string, hasToolCall bool) {
	cutoffPatterns := []string{
		"<function-name>", "</function-name>", "<args-json-object>", "</args-json-object>",
		"<tools>", "functions.",
		"<|tool_call", "<tool_call",
		"[TOOL_CALLS]", "[ARGS]",
		"```json",
		"{\"name\":", "[{\"name\":",
		"{\"target\":", "{\"mode\":", "{\"command\":",
		"[{'type':", "{\"type\":",
	}

	displayContent = content
	for _, p := range cutoffPatterns {
		if idx := strings.Index(displayContent, p); idx != -1 {
			displayContent = displayContent[:idx]
			hasToolCall = true
			break
		}
	}
	return displayContent, hasToolCall
}

func normalizeContent(content string) string {
	content = strings.TrimSpace(content)

	for _, re := range extractionRegexes {
		content = re.ReplaceAllString(content, "$1")
	}

	return strings.TrimSpace(content)
}

// recordReportedUsage adds the stream's provider-reported token count, if
// any, to the run's tracker once the stream ends.
func (s *streamRun) recordReportedUsage(ctx context.Context) {
	var firstByte time.Duration
	if sent := s.agent.sentTime(); !s.firstDeltaAt.IsZero() && !sent.IsZero() {
		firstByte = s.firstDeltaAt.Sub(sent)
	}
	s.agent.recordUsageTimed(ctx, s.reportedUsage, max(firstByte, 0))
}

// recordReportedUsage adds one call's provider-reported token count to the
// run's tracker; nothing when the provider reported none.
func recordReportedUsage(ctx context.Context, reported *proxy.TokenUsage) {
	if t := usage.FromContext(ctx); t != nil && reported != nil {
		t.AddReportedUsage(reported.PromptTokens, reported.CompletionTokens)
		t.AddCachedTokens(reported.CachedTokens)
	}
}
