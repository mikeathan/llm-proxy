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
	"sync/atomic"
	"time"
	"unicode"

	"llm-proxy/internal/core"
	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/reasoning"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/orchestrator"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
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
		MaxTokens: a.config.MaxTokens,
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
		resolver := reasoning.NewReasoningResolver(a.config.WorkloadClass, a.config.ProviderType, a.config.ReasoningBudget)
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
	tools []proxy.Tool, llmTools []proxy.Tool, toolChoice proxy.ToolChoice,
) (proxy.Message, error) {
	history = injectRetryContext(history)
	if llmTools != nil {
		// Native tools produced an empty response.  For native-only models
		// (usePrefill=false) the XML retry never produces tool calls either,
		// so skip it and go straight to non-streaming + nag prompt.
		// For models with prefill (usePrefill=true, i.e. local XML-text models)
		// the XML retry may still produce <tool_call> blocks.
		if !a.config.UsePrefill {
			a.deps.Logger.Info("empty response with native tools, returning stuck signal for nag recovery")
			return proxy.Message{
				Role:             proxy.AssistantRole,
				ReasoningContent: "[stuck]",
			}, nil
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
		return proxy.Message{
			Role:             proxy.AssistantRole,
			ReasoningContent: "[stuck]",
		}, nil
	}
	return a.computeNextResponseNonStreaming(ctx, history, tools, toolChoice)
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
	llmTools = tools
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
		return a.handleEmptyStream(ctx, history, tools, llmTools, toolChoice)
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

// repetitionDominated reports whether the streamed visible content is
// dominated by verbatim repeated fragments while no native tool calls have
// been parsed. This is the content-level complement to checkStreamStuck: the
// latter only fires on reasoning-only streams, whereas a model in a
// degenerate loop can also write visible content (e.g. a malformed tool-call
// dialect echoed as ~190 closing tags) with no tool calls and no progress.
// Real tool calls are never discarded — the guard requires zero parsed calls.
func (a *Agent) repetitionDominated(fullMsg *proxy.Message) bool {
	return len(fullMsg.ToolCalls) == 0 && isRepetitionDominated(fullMsg.Content)
}

// countEmptyClosedToolCalls counts closed <tool_call>...</tool_call> blocks whose
// body is empty/whitespace. Dangling open tags (still forming) are not counted.
// Case-insensitive to match containsSubstantiveToolCall.
func countEmptyClosedToolCalls(s string) int {
	count := 0
	lower := strings.ToLower(s)
	for {
		idx := strings.Index(lower, "<tool_call>")
		if idx == -1 {
			return count
		}
		closeIdx := strings.Index(lower[idx:], "</tool_call>")
		if closeIdx == -1 {
			return count // dangling open — still forming, do not count
		}
		body := strings.TrimSpace(s[idx+len("<tool_call>") : idx+closeIdx])
		if body == "" {
			count++
		}
		lower = lower[idx+closeIdx+len("</tool_call>"):]
		s = s[idx+closeIdx+len("</tool_call>"):]
	}
}

// containsSubstantiveToolCall checks whether s contains at least one <tool_call>
// block with a non-empty body (after trimming whitespace).  An empty block
// (<tool_call></tool_call> or <tool_call>  \n  </tool_call>) means the model
// hasn't finished forming the call — the stream should keep going so it can
// fill it in.  Tag matching is case-insensitive to align with the (?si) regex.
func containsSubstantiveToolCall(s string) bool {
	lower := strings.ToLower(s)
	for {
		idx := strings.Index(lower, "<tool_call>")
		if idx == -1 {
			return false
		}
		closeIdx := strings.Index(lower[idx:], "</tool_call>")
		if closeIdx == -1 {
			return false // dangling open tag — still forming
		}
		body := strings.TrimSpace(s[idx+len("<tool_call>") : idx+closeIdx])
		if body != "" {
			return true // found a substantive call
		}
		// Empty block — skip past it and check for more
		lower = lower[idx+closeIdx+len("</tool_call>"):]
		s = s[idx+closeIdx+len("</tool_call>"):]
	}
}

// isRepetitionDominated reports whether text is dominated by verbatim
// repeated fragments. A fragment is "repetition-dominated" when a single
// 60+ char substring appears often enough that its occurrences cover at
// least half of the text — the signature of a model repetition loop
// (Hermes Agent `repetition_guard.is_repetition_dominated`, incident
// #86581). Returns false for short inputs (fail-open: never flags content
// the guard cannot confidently judge). Model- and provider-agnostic: it keys
// purely off the streamed bytes, so it is independent of grammar/tool format.
func isRepetitionDominated(text string) bool {
	text = dropDrawingLines(text)
	n := len(text)
	if n < minRepetitionFragmentLen {
		return false
	}

	// Fast path: one normalized line duplicated often enough to cover half
	// the fragment (a repeated paragraph or sentence on its own line).
	if lineRepetitionDominated(text, n) {
		return true
	}

	// General path: fixed-size exact-repeat windows, sliding one char at a
	// time. Catches repetition loops that do not align to line boundaries
	// (e.g. a repeated closing tag on a single line). Integer math keeps this
	// exact: ratio/window = 0.5/60 = 1/120, so the required count is
	// ceil(n/120) = (n+119)/120.
	needed := max(minRepetitionCount, (n+repetitionWindow-1)/(repetitionWindow*2))
	// Count only non-overlapping occurrences, so a count is the number of times the fragment really repeats (the coverage rule
	// above) and a short-period pattern is not counted once per start position.
	type tally struct{ count, nextFree int }
	seen := make(map[string]*tally, n-repetitionWindow+1)
	for i := 0; i <= n-repetitionWindow; i++ {
		key := text[i : i+repetitionWindow]
		t := seen[key]
		if t == nil {
			t = &tally{}
			seen[key] = t
		}
		if i < t.nextFree {
			continue
		}
		t.count++
		t.nextFree = i + repetitionWindow
		if t.count >= needed {
			return true
		}
	}
	return false
}

// dropDrawingLines removes every line with no letter or digit: drawn rules, grid lines, table separators and empty box rows
// ("┌────┐", "├──┼──┤", "|---|", "│    │"). Both repetition guards share it, because a drawing is a legitimate answer or draft
// whose rows repeat by design, and counting it cut a good reply three times (conv_20261208075428). A repeated word, tag or
// sentence has letters, so a real loop still shows. A loop of pure punctuation is no longer seen here and ends at the content
// char cap (or the stream cap) instead.
func dropDrawingLines(text string) string {
	if !strings.ContainsFunc(text, isRuleRune) {
		return text
	}
	var b strings.Builder
	b.Grow(len(text))
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.ContainsFunc(line, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			b.WriteString(line)
		}
	}
	return b.String()
}

// isRuleRune reports a rune that can only be part of a drawn line, so text without one skips the line scan.
func isRuleRune(r rune) bool {
	return !unicode.IsLetter(r) && !unicode.IsDigit(r) && !unicode.IsSpace(r)
}

func lineRepetitionDominated(text string, n int) bool {
	counts := make(map[string]int)
	for _, line := range strings.Split(text, "\n") {
		norm := strings.TrimSpace(line)
		if norm == "" {
			continue
		}
		counts[norm]++
	}
	half := (n + 1) / 2 // ceil(n*0.5)
	for line, c := range counts {
		if c >= minRepetitionCount && c*len(line) >= half {
			return true
		}
	}
	return false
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
