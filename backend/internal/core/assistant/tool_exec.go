// tool_exec.go — Tool call validation, guardrail resolution, execution via
// Engine, and result appending.  Also holds ExecutionPlan, ExecutionPlanStrategy
// (moved from strategy_plan.go), formatGuardrailError, toolCategory,
// validateToolArgs.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/assistant/guardrails"
	"llm-proxy/internal/core/assistant/progress"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/capabilities"
	"llm-proxy/internal/core/lockdown"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/core/tools"
	"llm-proxy/models"
)

const planGenMaxTokens = 4096 // max tokens for plan generation LLM call

const (
	planErrMaxSteps  = "plan exceeds max steps: %d > %d"             // pre-check at executePlan entry
	planErrStepLimit = "plan aborted: exceeded max steps limit (%d)" // in-loop belt-and-suspenders check
)

// guardrailDenialReason classifies why a guardrail block became a denial, so
// the model is told the right guidance (hard policy block vs explicit user deny
// vs an approval prompt that expired without consent).
type guardrailDenialReason int

const (
	denialSecurity guardrailDenialReason = iota // hard policy block; no approval prompt was offered
	denialUser                                  // user explicitly denied the approval
	denialTimeout                               // approval prompt expired without a response
)

const (
	// guardrailDeniedByPolicy is appended when a security-boundary block is
	// denied without an approval prompt (path outside workspace, blocked system
	// file). No user consent was involved — it is a hard policy denial.
	guardrailDeniedByPolicy = "Action blocked by security policy. Do NOT retry, rephrase, or attempt the same outcome via a different path."
	// guardrailDeniedByUser is appended when the user explicitly denies an
	// approval so the model does not retry, rephrase, or route around the block.
	guardrailDeniedByUser = "Action denied by the user. Do NOT retry, rephrase, or attempt the same outcome via a different path."
	// guardrailDeniedByTimeout is appended when the approval prompt expired
	// without a response. Silence is not consent.
	guardrailDeniedByTimeout = "Action timed out without user response; silence is not consent. Do NOT retry, rephrase, or attempt the same outcome via a different path."
)

// toolFailureStreakLimit bounds consecutive failures, "consecutive" meaning with no successful call of any tool between them. In a chat it is counted
// per tool: a tool that reaches it is stopped until another tool succeeds, and the others stay usable, because the read that would show what the failing
// call lacks is another tool (conv_20261223134018). An automation has nobody to correct it: any three in a row fail the run.
const toolFailureStreakLimit = 3

// runFailureStreakLimit bounds the consecutive failures of all of a chat's tools together, calls of a stopped tool included: past it no tool runs and the
// model finalizes.
const runFailureStreakLimit = 2 * toolFailureStreakLimit

// revisionsPerTool bounds how often one tool may refuse a draft with guidance (models.ErrCorrectiveRefusal) in a run before that tool alone is ended.
// Such a refusal is not counted with the consecutive failures: the same answer, probed directly, would have been a success that resets them.
const revisionsPerTool = 3

// errToolFailureLimit marks a run that exceeded the consecutive tool-failure
// bound. (Terminal tool errors carry models.ErrToolUnavailable instead.)
var errToolFailureLimit = errors.New("too many consecutive tool failures")

// toolFailureState is the per-run state of the terminal tool-failure policy
// (tool-error-classification): tools disabled after an operator-actionable
// failure, the consecutive-failure streaks (the run's and each tool's), the suppression flag, and the
// non-fatal delivery warnings. One cohesive owner keeps these fields out of
// Agent/runSession and gives the policy a single mutation point.
type toolFailureState struct {
	disabled   map[string]struct{}
	revisions  map[string]int // corrective refusals per tool
	spent      map[string]struct{}
	streak     int
	perTool    map[string]int // consecutive failures of each tool; cleared by any success
	suppressed bool
	warnings   []string
	batch      failureBatch
}

// failureBatch scopes the consecutive-failure count to one assistant turn's
// tool calls: the calls of a batch are emitted together, so several of them
// failing is one failed step, not several.
type failureBatch int

const (
	batchNone    failureBatch = iota // calls count one by one (plan steps, a lone call)
	batchOpen                        // inside a turn's batch; no failure counted yet
	batchCounted                     // a failure of this batch has already been counted
)

// reset clears the state for a new run.
func (s *toolFailureState) reset() { *s = toolFailureState{} }

// beginBatch starts counting failures per batch (processToolCalls).
func (s *toolFailureState) beginBatch() { s.batch = batchOpen }

// endBatch returns to per-call counting.
func (s *toolFailureState) endBatch() { s.batch = batchNone }

// shortCircuit returns a directive (and true) when a call must not execute:
// tool execution is suppressed, or the tool was disabled earlier in this run.
func (s *toolFailureState) shortCircuit(tool string) (string, bool) {
	if s.suppressed {
		return prompts.ToolCallsSuppressedPrompt, true
	}
	if _, spent := s.spent[tool]; spent {
		return fmt.Sprintf(prompts.ToolRevisionsSpentPrompt, tool), true
	}
	if _, disabled := s.disabled[tool]; disabled {
		return fmt.Sprintf(prompts.ToolUnavailablePrompt, tool,
			"it failed earlier this run and is disabled until its configuration is fixed"), true
	}
	if s.stopped(tool) {
		return fmt.Sprintf(prompts.ToolStoppedPrompt, tool), true
	}
	return "", false
}

// stopped reports whether a tool failed as often in a row as it may; a success of any tool opens it again.
func (s *toolFailureState) stopped(tool string) bool {
	return s.perTool[tool] >= toolFailureStreakLimit
}

// forgive opens a tool the model was stopped from calling, for the one call the code makes itself. A tool that is not configured stays disabled.
func (s *toolFailureState) forgive(tool string) {
	delete(s.perTool, tool)
	delete(s.spent, tool)
	s.suppressed = false
}

// disable marks a tool disabled for the remainder of the run.
func (s *toolFailureState) disable(tool string) {
	if s.disabled == nil {
		s.disabled = make(map[string]struct{})
	}
	s.disabled[tool] = struct{}{}
}

// addWarning records a non-fatal (delivery) failure for the run report.
func (s *toolFailureState) addWarning(warning string) { s.warnings = append(s.warnings, warning) }

// noteCorrective counts a refusal with guidance against its tool and reports whether the tool's revisions are spent (it is then answered by
// shortCircuit, and no other tool is affected). It neither adds to the consecutive-failure streak nor resets it.
func (s *toolFailureState) noteCorrective(tool string) (spent bool) {
	if s.revisions == nil {
		s.revisions = make(map[string]int)
	}
	s.revisions[tool]++
	if s.revisions[tool] < revisionsPerTool {
		return false
	}
	if s.spent == nil {
		s.spent = make(map[string]struct{})
	}
	s.spent[tool] = struct{}{}
	return true
}

// noteFailure counts a failure of tool, for the tool and for the run, and reports whether the run's bound (limit) tripped, which suppresses all
// further tool execution. Inside a batch only the first failure since the batch began (or since its last success)
// counts.
func (s *toolFailureState) noteFailure(tool string, limit int) (suppressed bool) {
	switch s.batch {
	case batchCounted:
		return false
	case batchOpen:
		s.batch = batchCounted
	}
	if s.perTool == nil {
		s.perTool = make(map[string]int)
	}
	s.perTool[tool]++
	s.streak++
	if s.streak < limit {
		return false
	}
	s.suppressed = true
	return true
}

// noteSuccess resets the consecutive-failure streaks, every tool's too; inside a batch, the next
// failure counts again.
func (s *toolFailureState) noteSuccess() {
	s.streak = 0
	clear(s.perTool)
	if s.batch == batchCounted {
		s.batch = batchOpen
	}
}

// warningsSnapshot returns a copy of the delivery warnings.
func (s *toolFailureState) warningsSnapshot() []string {
	out := make([]string, len(s.warnings))
	copy(out, s.warnings)
	return out
}

// toolErrorResult builds the tool result for a failed execution: an actionable
// directive for a terminal (operator-actionable) failure, otherwise a
// non-empty string result if the tool supplied one alongside the error, else
// the raw error map (transient/input — model-actionable).
func toolErrorResult(tool string, err error, result any) any {
	if errors.Is(err, models.ErrToolUnavailable) {
		reason := err.Error()
		if toolpolicy.FailurePolicyFor(tool) == toolpolicy.WarnOnTerminalError {
			return fmt.Sprintf(prompts.DeliveryFailedPrompt, tool, reason)
		}
		return fmt.Sprintf(prompts.ToolUnavailablePrompt, tool, reason)
	}
	if str, ok := result.(string); ok && strings.TrimSpace(str) != "" {
		return str
	}
	return map[string]string{"error": err.Error()}
}

// Run warnings for a terminal (operator-actionable) tool failure. The reason is clipped: a provider error can carry a
// whole response body.
const (
	deliveryWarningFormat    = "%s: %s"
	unavailableWarningFormat = "%s unavailable: %s — check its configuration in Settings"
	toolWarningMaxReason     = 300
)

// noteTerminalToolFailure disables the tool for the rest of the run and records a warning whenever the failure does
// not end the run: always for a delivery tool, and for any tool in chat — so the operator learns that a credential was
// rejected whether or not the model says so. An automation fails on the error instead, which is its record.
func (a *Agent) noteTerminalToolFailure(tool, reason string) {
	a.toolFailure.disable(tool)
	reason = clipReason(reason)
	if toolpolicy.FailurePolicyFor(tool) == toolpolicy.WarnOnTerminalError {
		a.toolFailure.addWarning(fmt.Sprintf(deliveryWarningFormat, tool, reason))
		a.notifySystemf(MsgToolWarning, tool, reason)
		a.deps.Logger.Warn("delivery tool failed (non-fatal)", "name", tool, "error", reason)
		return
	}
	if !a.toolFailureIsRunFatal(models.ErrToolUnavailable) {
		a.toolFailure.addWarning(fmt.Sprintf(unavailableWarningFormat, tool, reason))
	}
}

func clipReason(reason string) string {
	if len(reason) <= toolWarningMaxReason {
		return reason
	}
	return reason[:toolWarningMaxReason] + "…"
}

// toolFailureIsRunFatal reports whether a tool failure must end the run. Only
// unattended (automation) runs fail: no user can fix configuration, and a
// terminal or runaway failure makes the result untrustworthy. Delivery tools
// never reach here (executeSingleToolStep returns nil for them).
func (a *Agent) toolFailureIsRunFatal(err error) bool {
	if a.config.Channel != ChannelAutomation {
		return false
	}
	return errors.Is(err, models.ErrToolUnavailable) || errors.Is(err, errToolFailureLimit)
}

// toolContext is the context a tool call runs in: the run's workspace and result cap, and the chat it belongs to (so a tool
// can leave that chat out of what it reads).
func (a *Agent) toolContext(ctx context.Context) context.Context {
	toolCtx := models.WithResultCap(models.WithWorkspaceID(ctx, a.config.WorkspaceID), a.currentResultCap())
	if a.config.ConversationID != "" {
		toolCtx = models.WithConversationID(toolCtx, a.config.ConversationID)
	}
	return toolCtx
}

// executeSingleToolStep resolves guardrails, executes one tool, appends
// the result to history, and fires notifications.
// Returns stopBatch (guardrail denied) and execErr (execution failed).
func (a *Agent) executeSingleToolStep(
	ctx context.Context,
	tc proxy.ToolCall,
	history *[]proxy.Message,
	mu *sync.Mutex,
) (stopBatch bool, execErr error) {
	if directive, blocked := a.notRun(tc); blocked {
		mu.Lock()
		a.appendToolResult(history, tc, directive)
		a.notifyToolResult(tc.ID, tc.Function.Name, directive)
		mu.Unlock()
		a.deps.Logger.Warn("tool call short-circuited", "name", tc.Function.Name, "reason", directive)
		return false, nil
	}

	a.drafts.noteTry(tc.Function.Name)
	approved, stopBatch := a.resolveGuardrail(ctx, tc, history, mu)
	if stopBatch {
		return true, nil
	}

	a.notifyToolCall(tc)
	toolCtx := a.toolContext(ctx)
	if approved {
		toolCtx = models.WithGuardrailApproved(toolCtx)
	}

	toolCtx, cancel := a.toolCtxWithTimeout(toolCtx, tc.Function.Name)
	defer cancel()

	result, err := a.executeTool(toolCtx, tc)
	a.drafts.note(tc, result, err)
	result = a.offerDraft(ctx, result, err)
	result = a.offerCard(ctx, result, err)
	result = a.noteFacts(ctx, tc, result, err)

	// The card goes out before the result is written, so the refusal the model reads can say the owner has a button for it.
	cardShown := err != nil && errors.Is(err, models.ErrToolUnavailable) && a.noteSetupNeeded(ctx, err)
	mu.Lock()
	var finalResult any
	if err != nil {
		finalResult = withSetupNote(toolErrorResult(tc.Function.Name, err, result), cardShown)
	} else {
		finalResult = result
	}
	resultStr := a.appendToolResult(history, tc, finalResult)
	a.deps.Logger.Debug("tool execution completed", "name", tc.Function.Name, "error", err, "result", resultStr)
	a.notifyToolResult(tc.ID, tc.Function.Name, finalResult)
	if t := usage.FromContext(ctx); t != nil {
		t.AddToolCall(tc.Function.Name)
	}
	mu.Unlock()

	if err == nil {
		a.toolFailure.noteSuccess()
		return false, nil
	}
	if errors.Is(err, models.ErrToolUnavailable) {
		a.noteTerminalToolFailure(tc.Function.Name, models.UnavailableReason(err))
		if toolpolicy.FailurePolicyFor(tc.Function.Name) == toolpolicy.WarnOnTerminalError {
			return false, nil // delivery failure: recorded as a warning, run continues
		}
		return false, err
	}
	return false, a.noteToolError(tc.Function.Name, err)
}

// notRun is the answer to a call that is not to run: of a tool this run has stopped, or a save of a drafted panel as a fact.
func (a *Agent) notRun(tc proxy.ToolCall) (directive string, blocked bool) {
	if a.savesDraftAsFact(tc) {
		return prompts.DraftIsNoFact, true
	}
	directive, blocked = a.toolFailure.shortCircuit(tc.Function.Name)
	if blocked && a.toolFailure.stopped(tc.Function.Name) {
		a.toolFailure.noteFailure(tc.Function.Name, a.runFailureLimit()) // going on with a stopped tool is flailing too
	}
	if blocked {
		a.drafts.noteBlocked(tc.Function.Name)
	}
	return directive, blocked
}

// noteToolError books a failed call: a refusal with guidance counts against its tool's revisions, anything else against the consecutive-failure streak,
// and the error that tripped the streak's bound is the one the loop reads.
func (a *Agent) noteToolError(tool string, err error) error {
	if errors.Is(err, models.ErrCorrectiveRefusal) {
		a.toolFailure.noteCorrective(tool)
		return err
	}
	if a.toolFailure.noteFailure(tool, a.runFailureLimit()) {
		return fmt.Errorf("%w: %s", errToolFailureLimit, err)
	}
	return err
}

// runFailureLimit is how many consecutive failures, of whichever tools, end this run's tool use.
func (a *Agent) runFailureLimit() int {
	if a.config.Channel == ChannelAutomation {
		return toolFailureStreakLimit
	}
	return runFailureStreakLimit
}

// processToolCalls validates tool args, resolves guardrails, and executes
// via Engine. Every call of a batch is emitted before any result, so a call
// can only depend on another's side effects, never on its output: a non-fatal
// failure of a read-only tool (toolpolicy.EffectReadOnly) lets the batch go on
// (its reads only, when the tool is an outside one that is marked read-only),
// while invalid arguments, a guardrail denial, a run-fatal error or a failure
// of any other tool stops it. When the batch stops early, each call left unrun
// is answered with prompts.ToolCallNotExecuted so every tool_call id has a
// result. Failures inside one batch count once toward toolFailureStreakLimit.
// Returns (salvagedReport, err). salvagedReport is non-empty when a truncated
// write_file/append_file content field was recovered as the task deliverable.
func (a *Agent) processToolCalls(ctx context.Context, msg proxy.Message, history *[]proxy.Message, toolsList []proxy.Tool) (string, error) {
	var mu sync.Mutex

	toolsList, err := a.toolsForValidation(ctx, toolsList)
	if err != nil {
		return "", err
	}

	a.asked = nil
	a.toolFailure.beginBatch()
	defer a.toolFailure.endBatch()
	a.beginResultCap(len(msg.ToolCalls))
	defer a.endResultCap()

	readsOnly := false
	for i, tc := range msg.ToolCalls {
		if err := ctx.Err(); err != nil {
			return "", err
		}
		if tc.Type != "" && tc.Type != "function" {
			continue
		}

		if readsOnly && !isRead(tc.Function.Name, toolsList) {
			mu.Lock()
			a.appendSkippedToolResults(history, []proxy.ToolCall{tc})
			mu.Unlock()
			continue
		}
		step := a.runBatchCall(ctx, tc, history, &mu, toolsList)
		readsOnly = readsOnly || step.readsOnly
		if step.report != "" {
			// Salvaged report: the run completes with it and handleToolTurn
			// drops the turn's tool calls, so nothing is left to answer.
			return step.report, nil
		}
		if step.stop {
			mu.Lock()
			a.appendSkippedToolResults(history, msg.ToolCalls[i+1:])
			mu.Unlock()
			return "", step.err
		}
	}
	return "", nil
}

// toolsForValidation returns the tool list used to validate call arguments,
// listing the provider's tools when the caller has none.
func (a *Agent) toolsForValidation(ctx context.Context, toolsList []proxy.Tool) ([]proxy.Tool, error) {
	if len(toolsList) > 0 {
		return toolsList, nil
	}
	listed, err := a.deps.Provider.ListTools(ctx)
	if err != nil {
		a.deps.Logger.Error("failed to list tools for validation", "error", err)
		return nil, fmt.Errorf("list tools: %w", err)
	}
	return listed, nil
}

// batchStep is the outcome of one call of a tool-call batch.
type batchStep struct {
	report string // salvaged write content: the run's final answer
	stop   bool   // the remaining calls of the batch must not run
	err    error  // run-fatal error (returned by processToolCalls)
	// readsOnly: of the remaining calls only reads may run
	readsOnly bool
}

// isRead reports whether a tool changes nothing: the catalog says so of a built-in one, and its stack or its server of any other (proxy.Tool.ReadOnly).
func isRead(name string, tools []proxy.Tool) bool {
	return toolpolicy.EffectFor(name) == toolpolicy.EffectReadOnly ||
		slices.ContainsFunc(tools, func(t proxy.Tool) bool { return t.ReadOnly && t.Function.Name == name })
}

// runBatchCall validates and executes one call of a batch and decides whether
// the batch may go on.
func (a *Agent) runBatchCall(ctx context.Context, tc proxy.ToolCall, history *[]proxy.Message, mu *sync.Mutex, toolsList []proxy.Tool) batchStep {
	a.deps.Logger.Debug("agent attempting tool execution", "name", tc.Function.Name, "args", tc.Function.Arguments)
	a.deps.Logger.Info("executing tool", "name", tc.Function.Name)

	tc, err := a.checkedCall(tc, toolsList)
	if err != nil {
		return a.rejectInvalidToolArgs(ctx, tc, err, history, mu)
	}
	if tc.Function.Name == models.ToolAskOwner {
		return a.askOwner(ctx, tc, history, mu)
	}

	stopBatch, execErr := a.executeSingleToolStep(ctx, tc, history, mu)
	a.deps.Logger.Info("tool execution completed", "name", tc.Function.Name, "error", execErr)
	switch {
	case stopBatch:
		return batchStep{stop: true}
	case execErr == nil:
		return batchStep{}
	case a.toolFailureIsRunFatal(execErr):
		a.deps.Logger.Warn("tool execution failed - stopping batch", "name", tc.Function.Name, "error", execErr)
		return batchStep{stop: true, err: execErr}
	case toolpolicy.EffectFor(tc.Function.Name) == toolpolicy.EffectReadOnly:
		a.deps.Logger.Warn("read-only tool failed - continuing batch", "name", tc.Function.Name, "error", execErr)
		return batchStep{}
	case isRead(tc.Function.Name, toolsList):
		// Its word is a server's, not the catalog's: the other reads go on, and a call that may change something waits for the model to ask again.
		a.deps.Logger.Warn("read of an outside tool failed - continuing the batch's reads", "name", tc.Function.Name, "error", execErr)
		return batchStep{readsOnly: true}
	default:
		a.deps.Logger.Warn("tool execution failed - stopping batch", "name", tc.Function.Name, "error", execErr)
		return batchStep{stop: true}
	}
}

// rejectInvalidToolArgs handles a call whose arguments failed validation: a
// truncated write is salvaged as the report, anything else is answered with
// the validation error and stops the batch.
func (a *Agent) rejectInvalidToolArgs(ctx context.Context, tc proxy.ToolCall, valErr error, history *[]proxy.Message, mu *sync.Mutex) batchStep {
	a.deps.Logger.Warn("tool argument validation failed", "name", tc.Function.Name, "error", valErr)
	if report, handled := a.salvageTruncatedWrite(ctx, tc, history, mu); handled {
		return batchStep{report: report, stop: true}
	}
	errMsg := fmt.Sprintf("INVALID ARGUMENTS: %v", valErr)
	if failures.IsTruncationError(valErr.Error()) {
		errMsg = prompts.AutomationContentTooLongPrompt
	}
	mu.Lock()
	a.appendToolResult(history, tc, map[string]string{"error": errMsg})
	mu.Unlock()
	return batchStep{stop: true}
}

// appendSkippedToolResults answers each call in rest — the calls a batch
// stopped before running — with prompts.ToolCallNotExecuted (or, after a
// question to the owner, ToolCallNotExecutedAsked), so every tool_call
// id of the assistant message has a result (strict OpenAI-style APIs reject a
// request with an unanswered id). It bypasses appendToolResult on purpose: a
// skipped call is not an outcome, so it must not reset the guardrail denial
// streak, enter the progress ledger, or count as a tool call. The caller holds
// the batch mutex.
func (a *Agent) appendSkippedToolResults(history *[]proxy.Message, rest []proxy.ToolCall) {
	if len(rest) == 0 {
		return
	}
	// Marshalling a string constant cannot fail; it gives the same JSON string
	// shape as every other string tool result.
	reason := prompts.ToolCallNotExecuted
	if a.asked != nil {
		reason = prompts.ToolCallNotExecutedAsked
	}
	raw, _ := json.Marshal(reason)
	for _, tc := range rest {
		*history = append(*history, proxy.Message{Role: proxy.ToolRole, Content: string(raw), ToolCallID: tc.ID})
	}
	a.deps.Logger.Info("tool calls not executed after the batch stopped", "count", len(rest))
}

func (a *Agent) resolveGuardrail(ctx context.Context, tc proxy.ToolCall, history *[]proxy.Message, mu *sync.Mutex) (approved, stopBatch bool) {
	grCtx, grCancel := a.guardrailCtxWithTimeout(ctx)
	defer grCancel()
	// denial records why the block became a denial. Defaults to an explicit
	// user denial; set to timeout when the approval prompt expires so the model
	// is told the block was "no response", never consent.
	denial := denialUser
	if err := a.deps.Guardrails.ValidateToolCall(grCtx, tc, a.config.WorkspaceID); err != nil {
		// A timeout (or other context error) during guardrail evaluation is not a
		// policy decision. Apply the configured failure behavior instead of
		// treating it as a guardrail violation (which would wrongly prompt for an
		// allow/deny decision).
		if errors.Is(grCtx.Err(), context.DeadlineExceeded) {
			switch a.config.GuardrailTimeoutBehavior {
			case "fail-closed":
				a.deps.Logger.Error("guardrail evaluation timed out; failing closed (tool denied)",
					"name", tc.Function.Name, "timeout", a.config.GuardrailTimeout)
				mu.Lock()
				a.appendToolResult(history, tc, map[string]string{"error": "guardrail evaluation timed out"})
				mu.Unlock()
				return false, true
			default: // fail-open (and any unrecognized value)
				a.deps.Logger.Warn("guardrail evaluation timed out; failing open (tool allowed)",
					"name", tc.Function.Name, "timeout", a.config.GuardrailTimeout)
				return false, false
			}
		}
		a.deps.Logger.Warn("guardrail check rejected tool call", "name", tc.Function.Name, "error", err)
		a.notifyGuardrailViolation(tc.Function.Name, err)
		// A file path outside the granted folders is a card for the owner, never a retry for the model.
		cardShown := a.noteSetupNeeded(ctx, err)

		// Security boundary violations (path outside workspace, blocked system files)
		// are denied immediately — no approval dialog.
		if isGuardrailSecurityBoundary(err) {
			a.appendDenial(history, mu, tc, formatGuardrailError(err, denialSecurity), cardShown)
			return false, true
		}

		// Unattended automation runs have no interactive user to answer an
		// approval prompt (Constitution II.10: in automation mode the callback
		// is nil and violations fail immediately). Deny right away with hard
		// policy guidance so the model adapts instead of stalling the run for
		// the approval bound — an unanswered prompt previously burned the full
		// GuardrailApprovalTimeout and pushed the run past its deadline.
		if a.config.Channel == ChannelAutomation {
			a.appendGuardrailDenial(history, mu, tc, err, denialSecurity)
			return false, true
		}

		// The approval wait, the timeout classification and the returned
		// decision are the callback's concern; only a hard denial falls through.
		if a.deps.OnGuardrail != nil {
			approved, stopBatch, decided := a.awaitGuardrailApproval(ctx, tc, err, &denial)
			if decided {
				return approved, stopBatch
			}
		}

		a.appendGuardrailDenial(history, mu, tc, err, denial)
		return false, true
	}
	return false, false
}

// rememberPreview is what "Allow and remember" would change for a blocked step,
// for the approval prompt. Without a guardrail engine there is nothing to save.
func (a *Agent) rememberPreview(tool, category, args string) guardrails.RememberPreview {
	if a.deps.Guardrails == nil {
		return guardrails.RememberPreview{Reason: "Nothing can be remembered here."}
	}
	if reason := a.deps.Guardrails.DynamicRememberReason(tool); reason != "" {
		return guardrails.RememberPreview{Reason: reason}
	}
	return a.deps.Guardrails.PreviewRemember(a.config.WorkspaceID, category, args)
}

// awaitGuardrailApproval asks the interactive callback for a decision, bounded
// by GuardrailApprovalTimeout (Constitution II.10 / SPEC guardrails) so an
// unanswered prompt cannot stall the run indefinitely. decided=false means the
// caller should fall through to its default denial; an expired prompt sets
// *denial to denialTimeout, never user consent.
func (a *Agent) awaitGuardrailApproval(ctx context.Context, tc proxy.ToolCall, err error, denial *guardrailDenialReason) (approved, stopBatch, decided bool) {
	approvalCtx, approvalCancel := context.WithTimeout(ctx, a.config.GuardrailApprovalTimeout)
	defer approvalCancel()
	category := models.CategoryOf(tc.Function.Name)
	remember := a.rememberPreview(tc.Function.Name, category, tc.Function.Arguments)
	decision, decErr := a.deps.OnGuardrail(approvalCtx, GuardrailBlockedPayload{
		DecisionID:     fmt.Sprintf("gr_%d", time.Now().UnixNano()),
		Tool:           tc.Function.Name,
		Args:           tc.Function.Arguments,
		Reason:         err.Error(),
		Category:       category,
		WorkspaceID:    a.config.WorkspaceID,
		Remember:       remember.Lines,
		RememberReason: remember.Reason,
	})
	if decErr != nil {
		// No decision arrived before the approval bound — the prompt expired.
		// Reported as "no response", never as user consent.
		a.deps.Logger.Warn("guardrail approval wait ended without a decision, treating as denied",
			"name", tc.Function.Name, "error", decErr)
		*denial = denialTimeout
		return false, false, false
	}
	if !decision.Allow {
		return false, false, false
	}
	if decision.Persist {
		if pErr := a.deps.Guardrails.PersistOverride(a.config.WorkspaceID, models.CategoryOf(tc.Function.Name), tc.Function.Name, tc.Function.Arguments); pErr != nil {
			a.deps.Logger.Warn("failed to persist guardrail override", "error", pErr)
		}
	} else {
		a.deps.Guardrails.MarkApproved(a.config.WorkspaceID, tc)
	}
	return true, false, true
}

// appendGuardrailDenial records a denied tool call on the shared history under
// the caller's lock, so every denial path reports the outcome the same way and
// the run continues without the tool.
func (a *Agent) appendGuardrailDenial(history *[]proxy.Message, mu *sync.Mutex, tc proxy.ToolCall, err error, reason guardrailDenialReason) {
	a.appendDenial(history, mu, tc, formatGuardrailError(err, reason), false)
}

// appendDenial records a denial as the tool result; cardShown adds the note that the owner has a button for it.
func (a *Agent) appendDenial(history *[]proxy.Message, mu *sync.Mutex, tc proxy.ToolCall, denial map[string]string, cardShown bool) {
	if cardShown {
		denial["error"] = withSetupNote(denial["error"], true).(string)
	}
	mu.Lock()
	a.appendToolResult(history, tc, denial)
	mu.Unlock()
}

// withSetupNote adds prompts.SetupCardShownNote to a refusal text when the owner was shown a card for it; any other result is unchanged.
func withSetupNote(result any, cardShown bool) any {
	if text, ok := result.(string); ok && cardShown {
		return text + " " + prompts.SetupCardShownNote
	}
	return result
}

func isGuardrailSecurityBoundary(err error) bool {
	// Host-level network gate (plan D1/R4): synchronous, non-approvable.
	if errors.Is(err, guardrails.ErrNetworkDisabled) || errors.Is(err, lockdown.ErrLockedDown) {
		return true
	}
	// The workspace's instruction file is never writable by the agent, whoever approves.
	if errors.Is(err, tools.ErrInstructionFileReadOnly) {
		return true
	}
	s := err.Error()
	return strings.Contains(s, "path access denied") ||
		strings.Contains(s, "security violation")
}

func formatGuardrailError(err error, reason guardrailDenialReason) map[string]string {
	// Hermes-aligned denial guidance: the model must not silently work around
	// a block by rephrasing or taking a different path to the same outcome.
	// A timeout is reported as "no response", never as consent.
	var guidance string
	switch reason {
	case denialTimeout:
		guidance = guardrailDeniedByTimeout
	case denialSecurity:
		guidance = guardrailDeniedByPolicy
	default:
		guidance = guardrailDeniedByUser
	}
	return map[string]string{"error": fmt.Sprintf("Guardrail violation: %s. %s", err.Error(), guidance)}
}

func (a *Agent) executePlan(ctx context.Context, history []proxy.Message, plan *ExecutionPlan) (string, []proxy.Message, error) {
	a.deps.Logger.Debug("executing plan", "steps", len(plan.Steps), "description", plan.Description)
	currentHistory := append([]proxy.Message{}, history...)

	if a.config.MaxPlanSteps > 0 && len(plan.Steps) > a.config.MaxPlanSteps {
		return "", currentHistory, fmt.Errorf(planErrMaxSteps, len(plan.Steps), a.config.MaxPlanSteps)
	}

	planCtx := ctx
	var planCancel context.CancelFunc
	if a.config.MaxPlanDuration > 0 {
		planCtx, planCancel = context.WithTimeout(ctx, a.config.MaxPlanDuration)
		defer planCancel()
	}

	toolsList, listErr := a.deps.Provider.ListTools(planCtx)
	if listErr != nil {
		return "", currentHistory, fmt.Errorf("list tools: %w", listErr)
	}
	toolsList = planTools(toolsList)

	var mu sync.Mutex
	for i, step := range plan.Steps {
		if a.config.MaxPlanSteps > 0 && i >= a.config.MaxPlanSteps {
			a.deps.Logger.Info("plan execution aborted: max steps exceeded", "step", i, "limit", a.config.MaxPlanSteps)
			return "", currentHistory, fmt.Errorf(planErrStepLimit, a.config.MaxPlanSteps)
		}

		if err := planCtx.Err(); err != nil {
			a.deps.Logger.Info("plan execution halted", "step", i, "error", err)
			return "", currentHistory, fmt.Errorf("plan execution halted: %w", err)
		}

		a.deps.Logger.Debug("plan step", "step", i, "tool", step.ToolName, "description", step.Description)

		argsJSON, err := json.Marshal(step.Parameters)
		if err != nil {
			a.deps.Logger.Info("plan step marshal failed", "step", i, "tool", step.ToolName, "error", err)
			return "", currentHistory, fmt.Errorf("plan step %d: marshal args: %w", i, err)
		}

		tc := proxy.ToolCall{
			ID:   fmt.Sprintf("plan_%d", i),
			Type: "function",
			Function: proxy.FunctionCall{
				Name:      step.ToolName,
				Arguments: string(argsJSON),
			},
		}

		// Enforce the tool manifest schema exactly like the react loop
		// (processToolCalls → validateToolArgs): required parameters present and
		// non-empty. Plan steps bypass the react loop, so the name-only check is
		// not enough — a plan that guesses a parameter name (e.g. file_path vs
		// path) must fail fast instead of executing a tool with an empty value.
		tc, valErr := a.checkedCall(tc, toolsList)
		if valErr != nil {
			a.deps.Logger.Info("plan step validation failed", "step", i, "tool", step.ToolName, "error", valErr)
			return "", currentHistory, fmt.Errorf("plan step %d: invalid tool call: %w", i, valErr)
		}

		turnMsg := proxy.Message{
			Role:      proxy.AssistantRole,
			ToolCalls: []proxy.ToolCall{tc},
		}
		currentHistory = append(currentHistory, turnMsg)

		stopBatch, execErr := a.executeSingleToolStep(planCtx, tc, &currentHistory, &mu)
		if stopBatch {
			// Guardrail-denied step: the denial is already recorded as a
			// tool-result error by resolveGuardrail. Continue with the
			// remaining plan steps (mirrors processToolCalls) rather than
			// aborting the whole plan on a single denial.
			a.deps.Logger.Warn("plan step guardrail denied, continuing", "step", i, "tool", step.ToolName)
			continue
		}
		if execErr != nil {
			if a.toolFailureIsRunFatal(execErr) {
				// Terminal (operator-actionable) failure of an essential tool in an
				// unattended run: abort — the plan's result cannot be trusted.
				return "", currentHistory, execErr
			}
			// A tool execution failure (e.g. a shell command exiting non-zero,
			// a compile error, a missing file) is a step outcome, not a plan
			// bug: executeSingleToolStep already appended the error as a tool
			// result, so the finalization turn can report it. Record and
			// continue — mirroring the react loop (processToolCalls) so every
			// strategy tolerates step errors identically and a single failed
			// step never discards the rest of the run. Only structural plan
			// errors (marshal, validation, limits, deadline) abort above.
			a.deps.Logger.Warn("plan step failed, continuing", "step", i, "tool", step.ToolName, "error", execErr)
			continue
		}
	}

	a.deps.Logger.Debug("plan execution complete", "steps", len(plan.Steps))
	return "[Plan execution complete]", currentHistory, nil
}

// executeTool runs one tool call: the delegate tool here, every other tool through the engine. The capabilities tool is
// handed the tools this model is shown, so it answers for this chat and not for the registry; schedule_followup and propose_goal are
// handed them too, because a follow-up or a goal may use no tool its chat lacks.
func (a *Agent) executeTool(ctx context.Context, tc proxy.ToolCall) (any, error) {
	if tc.Function.Name == models.ToolDelegate && a.deps.SubRunner != nil {
		return a.runDelegate(ctx, tc)
	}
	if tc.Function.Name == models.ToolCapabilities || tc.Function.Name == models.ToolScheduleFollowUp || tc.Function.Name == models.ToolProposeGoal {
		ctx = a.withShownTools(ctx)
	}
	return a.deps.Engine.ExecuteTool(ctx, tc)
}

// withShownTools puts the tools the model is shown on ctx: the same provider every turn lists from, so the allow list, the
// guardrails, the agent profile and the window fit are all applied. A list that fails leaves ctx as it was, and the tool
// falls back to the registry's own view.
func (a *Agent) withShownTools(ctx context.Context) context.Context {
	if a.smallWindow {
		ctx = models.WithSmallWindow(ctx)
	}
	listed, err := a.deps.Provider.ListTools(ctx)
	if err != nil {
		a.deps.Logger.Warn("capabilities: could not list the tools this chat is shown", "error", err)
		return ctx
	}
	shown := make(map[string]bool, len(listed))
	for _, t := range listed {
		shown[t.Function.Name] = true
	}
	return models.WithShownTools(ctx, shown)
}

// toolCtxWithTimeout wraps ctx with the per-tool timeout derived from
// the tool's category (models.CategoryOf) and AgentConfig. Returns ctx unchanged when the timeout is 0
// (disabled). Filesystem tools use FilesystemToolTimeout; the delegate and scan tools have bounds of their own; all
// others use ToolTimeout.
func (a *Agent) toolCtxWithTimeout(ctx context.Context, toolName string) (context.Context, context.CancelFunc) {
	if toolName == models.ToolDelegate {
		// A delegated task is a whole child run, minutes on a slow cloud model; its own step limit, stuck detection and
		// run timeout bound it, and the parent's run timeout bounds the call.
		return ctx, func() {}
	}
	if toolName == models.ToolNetworkScan {
		// A thorough scan of a /24 takes minutes, far past the default tool timeout. The scan engine has its own bound
		// (a timeout that kills the whole process group) and the run's timeout bounds the call.
		return ctx, func() {}
	}
	timeout := a.config.ToolTimeout
	if models.CategoryOf(toolName) == models.CategoryFileSystem && a.config.FilesystemToolTimeout > 0 {
		timeout = a.config.FilesystemToolTimeout
	}
	if timeout > 0 {
		return context.WithTimeout(ctx, timeout)
	}
	return ctx, func() {}
}

// guardrailCtxWithTimeout wraps ctx with GuardrailTimeout so a slow guardrail
// evaluation (external policy service, DB, expensive computation) cannot block
// the agent loop past the configured bound. Returns ctx unchanged when the
// timeout is 0 (disabled) so guardrail evaluation remains unbounded (legacy).
func (a *Agent) guardrailCtxWithTimeout(ctx context.Context) (context.Context, context.CancelFunc) {
	if a.config.GuardrailTimeout > 0 {
		return context.WithTimeout(ctx, a.config.GuardrailTimeout)
	}
	return ctx, func() {}
}

// checkedCall is validateToolArgs with what it repaired logged: the fields and kinds, never a value.
func (a *Agent) checkedCall(tc proxy.ToolCall, tools []proxy.Tool) (proxy.ToolCall, error) {
	checked, repairs, err := validateToolArgs(tc, tools)
	if len(repairs) > 0 {
		a.deps.Logger.Info("tool arguments repaired", "name", tc.Function.Name, "repairs", strings.Join(repairs, "; "))
	}
	return checked, err
}

// validateToolArgs checks required parameters from the tool's JSON schema
// against the actual call arguments.  Returns a descriptive error so the
// model can self-correct in the next turn, and the call to run: its arguments
// are repaired when they were JSON but for unescaped quotes, and where the
// schema leaves one reading of what was sent (ADR-0173). Every tool of every
// kind passes here, before the guardrails, so they judge the call that runs.
func validateToolArgs(tc proxy.ToolCall, tools []proxy.Tool) (checked proxy.ToolCall, repairs []string, err error) {
	at := slices.IndexFunc(tools, func(t proxy.Tool) bool { return t.Function.Name == tc.Function.Name })
	if at < 0 {
		return tc, nil, unknownToolError(tc.Function.Name, tools)
	}
	params, ok := tools[at].Function.Parameters.(map[string]any)
	if !ok {
		return tc, nil, nil
	}
	tc, args, repairs, err := parseToolArgs(tc, params)
	if err != nil {
		return tc, repairs, err
	}
	if faults := requiredFaults(args, params); len(faults) > 0 {
		return tc, repairs, withExpectedShape(errors.New(strings.Join(faults, "; ")), params)
	}
	return tc, repairs, nil
}

// requiredFaults names every required argument that is missing or empty: told one at a time, a model spends its tries on them one by one.
func requiredFaults(args, params map[string]any) (faults []string) {
	props, _ := models.SchemaProperties(params)
	for _, field := range requiredFields(params) {
		val, given := args[field]
		if given && val == nil {
			prop, _ := props[field].(map[string]any)
			_, oneType := prop["type"].(string)
			given = !oneType || prop["nullable"] == true // null is no value where the schema asks for one plain type
		}
		if !given {
			faults = append(faults, fmt.Sprintf("missing required parameter '%s'", field))
		} else if s, ok := val.(string); ok && strings.TrimSpace(s) == "" {
			faults = append(faults, fmt.Sprintf("parameter '%s' cannot be empty", field))
		}
	}
	return faults
}

// parseToolArgs reads a call's arguments as an object, repaired against the tool's schema. No arguments at all is an empty object, so a call that lacks a
// required one is told which, not that its text was cut off.
func parseToolArgs(tc proxy.ToolCall, params map[string]any) (fixed proxy.ToolCall, args map[string]any, repairs []string, err error) {
	if strings.TrimSpace(tc.Function.Arguments) == "" {
		return tc, nil, nil, nil
	}
	err = json.Unmarshal([]byte(tc.Function.Arguments), &args)
	if err != nil {
		// Try to fix common JSON issues (unescaped quotes in string values)
		// before rejecting.  The model often produces valid tool names but
		// malformed JSON with unescaped quotes in content fields.
		if sanitized := sanitizeToolArgs(tc.Function.Arguments, err); sanitized != "" {
			tc.Function.Arguments = sanitized
		}
	}
	if schema, schemaErr := json.Marshal(params); schemaErr == nil {
		tc.Function.Arguments, repairs = proxy.RepairToolArgs(tc.Function.Arguments, schema)
	}
	args = nil // what was read before the repair must not show through
	if json.Unmarshal([]byte(tc.Function.Arguments), &args) != nil {
		return tc, nil, repairs, fmt.Errorf("failed to parse arguments as JSON: %w", err)
	}
	return tc, args, repairs, nil
}

// unknownToolError refuses a call of a tool this chat is not offered, with the offered names closest to it: models drop a server's prefix.
func unknownToolError(name string, tools []proxy.Tool) error {
	names := make([]string, 0, len(tools))
	for _, t := range tools {
		names = append(names, t.Function.Name)
	}
	if near := capabilities.Near(names, name); len(near) > 0 {
		return fmt.Errorf("tool '%s' not found; did you mean: %s", name, strings.Join(near, ", "))
	}
	return fmt.Errorf("tool '%s' not found; call only a tool you were given", name)
}

// withExpectedShape adds the call's expected shape to a validation error so the model can correct it in one try.
func withExpectedShape(err error, params map[string]any) error {
	shape := argumentShape(params)
	if shape == "" {
		return err
	}
	return fmt.Errorf("%w; expected arguments: %s", err, shape)
}

// sanitizeToolArgs attempts to fix common JSON syntax issues in model-produced
// tool call arguments.  Returns the sanitized string or "" if no fix is possible.
// Handles the most frequent case: unescaped double quotes inside string values.
func sanitizeToolArgs(raw string, originalErr error) string {
	if raw == "" || failures.IsTruncationError(originalErr.Error()) {
		return ""
	}
	sanitized := escapeEmbeddedQuotes(raw)
	if sanitized == raw {
		return ""
	}
	if err := json.Unmarshal([]byte(sanitized), &map[string]any{}); err != nil {
		return ""
	}
	return sanitized
}

// quoteScan walks JSON text tracking string boundaries with a simple state machine: whether it is inside a string, whether that string is an object
// key, and whether the last structural token was ':' (so the next opening quote starts a value).
type quoteScan struct {
	raw        string
	out        strings.Builder
	inKey      bool
	inStr      bool
	afterColon bool
}

// escapeEmbeddedQuotes copies raw, escaping every '"' that lies inside a value string rather than at a structural position (the closing quote of a
// value is followed, after spaces, by ',', '}', ']' or the end).
func escapeEmbeddedQuotes(raw string) string {
	q := quoteScan{raw: raw}
	q.out.Grow(len(raw) + 64)
	for i := 0; i < len(raw); i++ {
		i = q.step(i)
	}
	return q.out.String()
}

// step handles the byte at i and returns the index of the last byte it consumed.
func (q *quoteScan) step(i int) int {
	b := q.raw[i]
	switch {
	case b == '\\':
		q.out.WriteByte(b)
		if i+1 < len(q.raw) {
			i++
			q.out.WriteByte(q.raw[i])
		}
	case b == '"':
		q.quote(i)
	case b == ':' && !q.inStr:
		q.afterColon = true
		q.out.WriteByte(b)
	case (b == ',' || b == '{' || b == '[') && !q.inStr:
		q.afterColon = false
		q.out.WriteByte(b)
	default:
		q.out.WriteByte(b)
	}
	return i
}

// quote handles a '"' at i: an opening quote, the end of a key, the structural close of a value, or an embedded quote that needs escaping.
func (q *quoteScan) quote(i int) {
	if !q.inStr { // opening quote: a key unless a ':' came just before
		q.inStr = true
		q.inKey = !q.afterColon
		q.afterColon = false
		q.out.WriteByte('"')
		return
	}
	q.inStr = false
	if q.inKey {
		q.inKey = false
		q.out.WriteByte('"')
		return
	}
	if q.closesValue(i) {
		q.afterColon = false
		q.out.WriteByte('"')
		return
	}
	q.out.WriteString(`\"`) // embedded quote: escape it and stay inside the string
	q.inStr = true
}

// closesValue peeks past spaces after the quote at i: a value string ends there when the next token is structural.
func (q *quoteScan) closesValue(i int) bool {
	end := i + 1
	for end < len(q.raw) && q.raw[end] == ' ' {
		end++
	}
	return end >= len(q.raw) || q.raw[end] == ',' || q.raw[end] == '}' || q.raw[end] == ']'
}

// appendToolResult marshals the tool result, truncates it (to currentResultCap: the turn's share of the
// room left, between its floor and 12,000 characters; proxy.MaxReturnChars, 3000, when no turn is sized),
// and appends as a tool-role
// message linked to the original call ID. It returns the truncated content so
// callers can reuse it (e.g. for logging) without re-marshaling (O5).
func (a *Agent) appendToolResult(history *[]proxy.Message, tc proxy.ToolCall, result any) string {
	raw, _ := json.Marshal(result)
	capChars := a.currentResultCap()
	if len(raw) > capChars {
		// The cut is final for the run, so how often and how much it drops is the data for sizing the cap from a run's budget.
		a.deps.Logger.Info("tool result cut", "tool", tc.Function.Name, "chars", len(raw), "kept", capChars)
	}
	strContent := proxy.TruncateResult(string(raw), capChars, "") + a.progressNote(tc, raw)
	*history = append(*history, proxy.Message{
		Role:       proxy.ToolRole,
		Content:    strContent,
		ToolCallID: tc.ID,
	})
	a.trackGuardrailOutcome(tc, strContent)
	a.recordLedger(tc, raw)
	return strContent
}

// progressNote is the factual line to append to a tool result when the run's results have stopped adding anything
// new (progress.Monitor), or "" — nearly always. It rides on the newest result, the only part of the history that
// is not yet cached by the model's server, and only in a chat run: an automation is not watched.
func (a *Agent) progressNote(tc proxy.ToolCall, raw []byte) string {
	if a.runS == nil || a.runS.progress == nil {
		return ""
	}
	d := a.runS.progress.Observe(progress.Call{
		Tool:     tc.Function.Name,
		Args:     tc.Function.Arguments,
		ReadOnly: toolpolicy.EffectFor(tc.Function.Name) == toolpolicy.EffectReadOnly,
	}, raw)
	if d.Changed {
		a.deps.Logger.Info("progress monitor: results added nothing new", "tool", d.Tool, "stale", d.Stale, "level", int(d.Level), "useful", d.Distinct)
	}
	return d.Note()
}

// guardrailBlockStreakLimit is the number of CONSECUTIVE guardrail-denied tool
// calls before the loop stops the model from hammering a blocked tool.
const guardrailBlockStreakLimit = 6

// Recovery temperature escalation: each time the loop breaks a blocked-tool
// streak it raises the per-turn sampling temperature by recoveryTempStep, up to
// maxRecoveryTemp, so the next sample is more exploratory (a stuck model at
// low temperature keeps re-rolling the same plan). Applies only to runs that
// already send an explicit temperature; zero-temperature runs keep the server
// default. Applied in applyRequestConfig — one flow, no new layers.
const (
	recoveryTempStep = 0.3
	maxRecoveryTemp  = 1.0
)

// trackGuardrailOutcome maintains the consecutive-denial streak on the run
// session. It keys off the result text (the guardrail denial guidance is a
// fixed phrase), so every append path is covered and an allowed call resets
// the streak and re-arms the nag.
func (a *Agent) trackGuardrailOutcome(tc proxy.ToolCall, result string) {
	if a.runS == nil {
		return
	}
	if isGuardrailDenialResult(result) {
		a.runS.guardrail.blockStreak++
		a.runS.guardrail.blockedTool = tc.Function.Name
		return
	}
	a.runS.guardrail.blockStreak = 0
	a.runS.guardrail.blockedTool = ""
	a.runS.guardrail.nagSent = false
}

// isGuardrailDenialResult reports whether a tool result is a guardrail denial
// (policy block or user denial). It matches the leading clause of the
// canonical denial guidance constants in this file (formatGuardrailError) —
// never re-typed literals.
func isGuardrailDenialResult(result string) bool {
	low := strings.ToLower(result)
	return denialGuidancePhrase(low, guardrailDeniedByPolicy) ||
		denialGuidancePhrase(low, guardrailDeniedByUser)
}

// denialGuidancePhrase matches the leading clause ("Action blocked by security
// policy") of a canonical denial-guidance sentence, so prefix-only or case-
// variant results still classify as denials.
func denialGuidancePhrase(lowResult, guidance string) bool {
	if i := strings.Index(guidance, "."); i > 0 {
		guidance = guidance[:i]
	}
	return strings.Contains(lowResult, strings.ToLower(guidance))
}
