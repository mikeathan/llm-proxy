// session_finalize.go — how a run ends: the best available answer, the finalization turn, continuation of a truncated
// answer and the synthesized run summary. Moved out of session.go unchanged (same package).
package assistant

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// bestAvailableAnswer returns the most recent substantive assistant message
// that is NOT a tool call and NOT a stuck placeholder. Content is stripped of
// reasoning blocks before length/placeholder checks. Skips control messages so
// injected nags/recoveries never count as the answer, and skips tool-call
// markup content — a truncated/failed <tool_call> attempt streamed as visible
// text is not an answer, and surfacing it would complete a run with raw JSON
// (observed after an upstream outage: finalizeReport's fallback returned the
// markup as the "best available answer").
func (s *runSession) bestAvailableAnswer() string {
	for i := len(s.history) - 1; i >= 0; i-- {
		m := s.history[i]
		if m.Role != proxy.AssistantRole || len(m.ToolCalls) > 0 {
			continue
		}
		if isStuckPlaceholder(m) {
			continue
		}
		if stripped := stripThinkBlocks(m.Content); len(strings.TrimSpace(stripped)) >= MinAnswerContentLength {
			if hasToolCallMarker(m.Content) || endsWithBareActionMarker(stripped) {
				continue
			}
			return stripped
		}
	}
	return ""
}

// resolveFallbackAnswer picks a deliverable when the loop cannot continue
// (hard-cap backstop only). Returns the last substantive assistant text — a
// genuine final message the model actually wrote. No synthesis, no salvage: the
// real report is surfaced only when the model actually emitted it.
func (s *runSession) resolveFallbackAnswer() string {
	return s.bestAvailableAnswer()
}

// completeWith emits lifecycle completed and returns the final answer.
// Callers that need EventMessage must notify before calling this.
func (s *runSession) completeWith(content string) (string, []proxy.Message, error) {
	s.agent.notifyLifecycle("completed", map[string]any{"content": content})
	return content, s.history, nil
}

// finalizeReport runs the deterministic tools-disabled finalization turn and
// returns the report text (or the best-available-answer fallback). It is the
// universal "produce the content" step for strategies that have no natural text
// completion — the mirror of the generatePlan pre-loop primitive (SPEC-010
// §IV.2). Shared by every strategy so the completion paths cannot drift:
// plan-execute calls it after executePlan, and the react recovery ladder
// delegates handleNoToolCalls step (2) to it. A non-empty prompt override is
// appended as the finalization instruction (defaults to AutomationFinalizePrompt);
// the caller seals the run via completeWith.
func (s *runSession) finalizeReport(ctx context.Context, prompt ...string) (string, error) {
	if reply, ok := s.finishDraft(); ok {
		return reply, nil
	}
	finalizePrompt := prompts.AutomationFinalizePrompt
	if len(prompt) > 0 && prompt[0] != "" {
		finalizePrompt = prompt[0]
	}

	s.finalize.finalizeAttempts++
	s.finalize.textOnlyNextTurn = true
	s.history = append(s.history, proxy.Message{
		Role:    proxy.UserRole,
		Content: finalizePrompt,
	})
	s.agent.deps.Logger.Warn("forcing text-only finalization turn", "step", s.steps)

	turnMsg, parseErr, err := s.runFinalizationTurn(ctx)
	if err != nil {
		return s.finalizationFallback(err, "finalization turn")
	}

	// The finalization turn can itself be cut off by the output-token cap
	// (finish_reason="length") mid-report. Nudge a bounded continuation so the
	// report is completed instead of persisted truncated — same mechanism as
	// handleTextTurn, sharing the same counter/fragments so both paths cannot
	// exceed lengthContinuationMax combined.
	for s.maybeContinueTruncated(turnMsg, parseErr) {
		s.finalize.textOnlyNextTurn = true
		turnMsg, parseErr, err = s.runFinalizationTurn(ctx)
		if err != nil {
			return s.finalizationFallback(err, "finalization continuation")
		}
	}

	if len(strings.TrimSpace(stripThinkBlocks(turnMsg.Content))) > 0 && !hasToolCallMarker(turnMsg.Content) {
		turnMsg.Content = s.agent.withDraftNotice(ctx, turnMsg.Content)
	}
	s.history = append(s.history, turnMsg)
	s.agent.notify(EventMessage, turnMsg)

	report := s.stitchTruncated(stripThinkBlocks(turnMsg.Content))
	if strings.TrimSpace(report) == "" || (parseErr != nil && parseErr.XMLFound) || hasToolCallMarker(report) || endsWithBareActionMarker(report) {
		if fallback, fbErr := s.finalizationFallback(nil, "empty finalization turn"); fallback != "" || fbErr != nil {
			return fallback, fbErr
		}
		// Nothing usable to show: say what happened rather than hand over the raw JSON.
		if hasToolCallMarker(report) || (parseErr != nil && parseErr.XMLFound) {
			return MsgUnreadableToolCall, nil
		}
	}
	return strings.TrimSpace(report), nil
}

// runFinalizationTurn runs one LLM turn with the reasoning-stuck check
// disabled, restoring the prior setting afterwards. A thinking model may
// reason for a long stretch before writing its final report; the reasoning-
// stuck abort (designed for degenerate loops, firing at maxTokens chars of
// pure reasoning) killed finalization turns prematurely — the report never got
// written. Skip the stuck check here; the per-stream duration cap
// (streamMaxDuration) still bounds the turn.
func (s *runSession) runFinalizationTurn(ctx context.Context) (proxy.Message, *proxy.ParseError, error) {
	savedStuck := s.agent.config.SkipStuckCheck
	s.agent.config.SkipStuckCheck = true
	turnMsg, parseErr, _, err := s.agent.executeTurn(ctx, &s.history)
	s.agent.config.SkipStuckCheck = savedStuck
	return turnMsg, parseErr, err
}

// finalizationFallback recovers a deliverable when a finalization LLM turn
// fails (err != nil) or comes back unusable (empty / tool-markup / scaffold).
// Order: best available assistant answer, then a summary synthesized from the
// run's actual tool activity. A transient LLM failure must not discard
// completed work. Returns the wrapped error only when nothing recoverable
// exists (nil err → empty deliverable, so the caller can still surface the raw
// report).
func (s *runSession) finalizationFallback(err error, what string) (string, error) {
	if fallback := s.bestAvailableAnswer(); fallback != "" {
		s.agent.deps.Logger.Warn(what+" failed; using best available answer", "error", err)
		return fallback, nil
	}
	cause := finalizeFailureUnusable
	if err != nil {
		cause = finalizeFailureProvider
	}
	if summary := s.synthesizeRunSummary(cause); summary != "" {
		s.agent.deps.Logger.Warn(what+" failed; using synthesized run summary", "error", err)
		return summary, nil
	}
	if err != nil {
		return "", fmt.Errorf("%s failed: %w", what, err)
	}
	return "", nil
}

// maybeContinueTruncated handles a content-only turn whose stream ended with
// finish_reason="length" (output-token cap): the model was cut off mid-answer,
// so this is a truncated final answer, not a completion. When the guard fires
// it keeps the partial in history, injects the bounded continuation nudge
// (mirroring Hermes's length-continuation), and returns true so the caller
// runs the next turn; the fragments are stitched at completion by
// stitchTruncated. Returns false when the turn is not truncated, attempted a
// tool call (the parse-error ladder owns that), or the continuation budget is
// exhausted.
func (s *runSession) maybeContinueTruncated(turnMsg proxy.Message, parseErr *proxy.ParseError) bool {
	if turnMsg.FinishReason != "length" || len(turnMsg.ToolCalls) > 0 {
		return false
	}
	if parseErr != nil && parseErr.XMLFound {
		return false
	}
	if s.finalize.lengthContinuationCount >= lengthContinuationMax {
		return false
	}
	// Strip once and reuse: the guard needs visible text, and the fragment
	// stored for stitching must be stripped too so the stitched report never
	// mixes stripped final content with raw reasoning blocks.
	content := stripThinkBlocks(turnMsg.Content)
	if strings.TrimSpace(content) == "" {
		return false
	}
	note := proxy.Message{Role: proxy.UserRole, Content: prompts.LengthContinuationPrompt}
	// The continuation carries every earlier partial of this answer: on a small window a second one does not fit, and
	// the server would refuse the call. Deliver what was written rather than send a request that cannot be served.
	// Only what the sieve never removes is measured (the system prompt and tools, the question, this answer's partials
	// and the nudge): old tool results are the sieve's to trim before the call, as on any other turn.
	// A cloud model's ContextBudget is a cost allowance, not a window, so only a local model is held to it.
	if s.agent.isLocalWorkload() && s.agent.measureRequest(s.continuationFloor(turnMsg, note), s.turnTools).over() {
		s.agent.deps.Logger.Warn("final answer truncated (finish_reason=length), no room to continue: delivering it as it is",
			"content_chars", len(content), "continuations", s.finalize.lengthContinuationCount)
		return false
	}
	s.finalize.lengthContinuationCount++
	s.finalize.truncatedParts = append(s.finalize.truncatedParts, content)
	s.history = append(s.history, turnMsg)
	s.agent.notify(EventMessage, turnMsg)
	s.history = append(s.history, note)
	// The live chat is told too: the fragment above is not the whole answer, and the next reply carries it on.
	s.agent.notify(EventMessage, note)
	s.agent.deps.Logger.Warn("final answer truncated (finish_reason=length), nudging continuation",
		"content_chars", len(content),
		"continuation", s.finalize.lengthContinuationCount,
		"max", lengthContinuationMax)
	return true
}

// keepReportOverSignOff returns the report a model wrote in the same turn as a housekeeping tool call (saved in
// prompt.lastContentWithTools) when the natural-completion turn is only a short sign-off. A playbook that says "save to
// memory before you answer" makes the model write its report beside the memory_update call; without this the next
// turn's one-line "done" would replace it as the run's result. A later answer that is not much shorter is a real
// answer and wins. The saved text is consumed either way, and length-continuation fragments are left alone.
func (s *runSession) keepReportOverSignOff(final string) string {
	saved := s.prompt.lastContentWithTools
	s.prompt.lastContentWithTools = ""
	if saved == "" || len(s.finalize.truncatedParts) > 0 {
		return final
	}
	if len(saved) >= signOffRatio*len(final) {
		return saved
	}
	return final
}

// continuationFloor is the part of a continuation request the sieve cannot shrink: the question being worked on, the
// earlier partials of this answer, the one just cut and the nudge.
func (s *runSession) continuationFloor(turnMsg, note proxy.Message) []proxy.Message {
	var floor []proxy.Message
	if i := taskIndex(s.history); i >= 0 {
		floor = append(floor, s.history[i])
	}
	for _, part := range s.finalize.truncatedParts {
		floor = append(floor, proxy.Message{Role: proxy.AssistantRole, Content: part})
	}
	return append(floor, turnMsg, note)
}

// stitchTruncated joins the accumulated length-continuation fragments with
// content and clears the fragment buffer, so the completed answer is the full
// stitched text rather than just the last fragment (Hermes _join_truncated_parts).
func (s *runSession) stitchTruncated(content string) string {
	if len(s.finalize.truncatedParts) == 0 {
		return content
	}
	stitched := joinTruncatedParts(append(s.finalize.truncatedParts, content))
	s.finalize.truncatedParts = nil
	return stitched
}

// synthesizeRunSummary builds a degraded-but-real report from the run's actual
// tool activity when the finalization LLM turn fails (or comes back empty) and
// no assistant text exists to salvage — the plan_execute shape, where history
// is pure tool calls. A provider outage on the report turn must not discard
// completed work. Returns "" when the run did no tool work, so the caller can
// still fail loudly. The cause is named in the headline so an operator is not
// sent chasing the provider when the model's reply was the problem.
func (s *runSession) synthesizeRunSummary(cause finalizeFailure) string {
	perTool := make(map[string]int)
	var failures []string
	// Tool calls are counted from the usage tracker — the per-execution record
	// that survives sieving. Scanning s.history alone under-counts because the
	// physical sieve prunes history to head+tail (e.g. "2 of 18 tool calls").
	if t := usage.FromContext(s.ctx); t != nil {
		for _, name := range t.UsedToolsSnapshot() {
			if name == models.ToolSystemError {
				continue
			}
			perTool[name]++
		}
	} else {
		// Fallback: count from history directly (unpruned runs only).
		for _, m := range s.history {
			for _, tc := range m.ToolCalls {
				if tc.Function.Name == models.ToolSystemError {
					continue
				}
				perTool[tc.Function.Name]++
			}
		}
	}
	for _, m := range s.history {
		if m.Role == proxy.ToolRole {
			if errText := toolResultError(m.Content); errText != "" {
				failures = append(failures, errText)
			}
		}
	}
	total := 0
	for _, n := range perTool {
		total += n
	}
	if total == 0 {
		return ""
	}

	names := make([]string, 0, len(perTool))
	for name := range perTool {
		names = append(names, name)
	}
	sort.Strings(names)

	var b strings.Builder
	b.WriteString(cause.summaryHeadline() + " Summary synthesized from the run history:\n\n")
	b.WriteString(fmt.Sprintf("- Tool calls: %d\n", total))
	for _, name := range names {
		b.WriteString(fmt.Sprintf("  - %s × %d\n", name, perTool[name]))
	}
	if len(failures) > 0 {
		b.WriteString("- Failures recorded:\n")
		for _, f := range failures {
			b.WriteString(fmt.Sprintf("  - %s\n", truncateString(f, sessionSummaryErrorMaxLen)))
		}
	}
	b.WriteString("\nFull tool outputs are in the run recording.")
	return b.String()
}

const sessionSummaryErrorMaxLen = 240 // chars per failure line in a synthesized summary

// finalizeFailure says why a finalization turn gave no usable report.
type finalizeFailure string

const (
	finalizeFailureProvider finalizeFailure = "provider" // the report turn's LLM call returned an error
	finalizeFailureUnusable finalizeFailure = "unusable" // the turn came back empty, as tool-call text or as a bare scaffold

	summaryHeadlineProvider = "Run executed tool work, but the final report generation failed (provider error)."
	summaryHeadlineUnusable = "Run executed tool work, but the model did not produce a usable final report (its last reply was empty or tool-call text)."
)

// summaryHeadline is the first line of a synthesized summary for this cause.
func (f finalizeFailure) summaryHeadline() string {
	if f == finalizeFailureProvider {
		return summaryHeadlineProvider
	}
	return summaryHeadlineUnusable
}

// toolResultError extracts the "error" field from a marshaled tool result JSON
// (the shape appendToolResult produces for failures). Returns "" when the
// result is not a JSON object with a non-empty error field.
func toolResultError(content string) string {
	var m map[string]any
	if err := json.Unmarshal([]byte(content), &m); err != nil {
		return ""
	}
	if e, ok := m["error"].(string); ok && strings.TrimSpace(e) != "" {
		return e
	}
	return ""
}

// truncateString shortens s to max runes with an ellipsis when longer.
func truncateString(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max]) + "…"
}

// joinTruncatedParts joins length-continuation fragments into the final
// answer, adding a newline where two fragments would otherwise glue together
// without whitespace. Port of Hermes Agent's _join_truncated_parts
// (agent/conversation_loop.py): continuation fragments are written to continue
// exactly where the previous one stopped, so the seam needs a separator only
// when neither side already ends/starts with whitespace.
func joinTruncatedParts(parts []string) string {
	var b strings.Builder
	for _, part := range parts {
		if part == "" {
			continue
		}
		if b.Len() > 0 && !isSpaceByte(b.String()[b.Len()-1]) && !isSpaceByte(part[0]) {
			b.WriteByte('\n')
		}
		b.WriteString(part)
	}
	return b.String()
}

func isSpaceByte(c byte) bool {
	switch c {
	case ' ', '\t', '\n', '\r', '\v', '\f':
		return true
	}
	return false
}
