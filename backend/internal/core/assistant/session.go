// session.go — runSession struct (encapsulates one Execute call), turn
// execution, no-tool-call heuristics and the main agentic loop body. How a run
// ends is in session_finalize.go; tool calls written as text, in session_contenttools.go.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"llm-proxy/internal/core/assistant/failures"
	"llm-proxy/internal/core/assistant/progress"
	"llm-proxy/internal/core/assistant/prompts"
	"llm-proxy/internal/core/assistant/repetition"
	"llm-proxy/internal/core/assistant/toolpolicy"
	"llm-proxy/internal/core/assistant/usage"
	"llm-proxy/internal/core/proxy"
	"llm-proxy/internal/platform/memory"
	"llm-proxy/models"
)

const (
	sessionMaxSieveRetries        = 3    // consecutive context-overflow errors before giving up
	sessionMinHistoryForSieve     = 2    // fewer messages and the sieve can't operate
	sessionModelCompatNotifyAfter = 5    // consecutive parse errors before suggesting model swap
	sessionWriteTrimThreshold     = 1000 // chars above which write_file content is replaced with a stub
	sessionPreviewMaxLen          = 500  // chars for parse-error content preview in log
	sessionTruncationFeedbackLen  = 400  // chars above which truncated content gets a guidance message
	sessionParseErrorEscalation   = 2    // same-error-kind streak before escalating feedback
	sessionMinMonologueLen        = 10   // chars below which repetition check is skipped
	sessionMaxSyntaxParseRetries  = 3    // consecutive server-side JSON syntax errors before giving up
	// Max control-plane messages to skip when resolving conversation adjacency.
	// Normal recovery inserts 1–3; this is a safety cap only.
	sessionControlWalkCap = 8

	MinAnswerContentLength = 20  // chars threshold for meaningful assistant content
	MemoryFlushRatio       = 0.7 // context budget fraction that triggers memory flush

	// postToolNudgeMax is the number of times handleNoToolCalls will re-nag the
	// model immediately after a tool result before forcing a tools-disabled
	// finalization turn. Re-armed on every successful tool turn.
	postToolNudgeMax = 2
	// loopCutNagMax is how many reasoning-loop cuts per stretch of progress go straight to the nag recovery, with the
	// native tools offered, before the retry chain (XML retry, non-streaming call) is used as it always was.
	loopCutNagMax = 1

	// lengthContinuationMax bounds how many times a finish_reason="length"
	// final answer is nudged to continue where it left off before the partial
	// is accepted as-is. Mirrors Hermes's length-continuation (which allows 4);
	// we keep it tighter to bound total turns while still repairing the common
	// single-cutoff case (a report truncated once by the output cap).
	lengthContinuationMax = 2

	// signOffRatio: a natural-completion answer at least this many times shorter than the report saved from a
	// housekeeping-tool turn is a sign-off, not the report (keepReportOverSignOff).
	signOffRatio = 2

	// maxStopGuardAttempts bounds the number of times a stop guard may nudge the
	// run past a natural-completion candidate before the guard must allow
	// finalization. Dedicated counter — never finalizeAttempts (owned by the
	// empty-turn recovery ladder). A guard must never nag perpetually.
	maxStopGuardAttempts = 2
)

// runSession encapsulates the mutable state of one Agent.Execute call.
// Fields replace the old pointer-to-primitive pattern (was *int, *bool, *string).
// The former flat bag is grouped into cohesive clusters (recovery, guardrail,
// finalize, sieve, prompt, stopGuard) so each concern can be reasoned about and
// reset on its own. hardCapTriggered is irreversible and gates the forced
// completion at MaxSteps*2, so it stays flat: no cluster reset may clear it.
type runSession struct {
	agent *Agent
	ctx   context.Context

	// turnTools is what the last request offered, so a continuation can be measured against the window it would use.
	turnTools []proxy.Tool

	history []proxy.Message
	// request is what the owner asked for in this chat and answers what they answered since (ownerWords), read before a sieve can cut them.
	request string
	answers []string
	// narrows is the words behind the card of the chat's last turn, where request only asks for less of it (draftFirst).
	narrows map[string]any
	// silent says that this run's model failed before it said or did anything: then only a card is made for it, since a question would hide the failure.
	silent bool
	// record is what this run produced, copied out of history as it grew (see flush). history is the working copy the sieves
	// compact and pad with their own notes; record is append-only and is what Execute returns after the caller's messages.
	record []proxy.Message
	// mark is how many leading messages of history are already accounted for: the caller's, the sieve's own, or copied to record.
	mark             int
	steps            int
	modelTime        time.Duration // of the model's own turns after the first (timeTurn)
	rd               repetition.Detector
	hardCapTriggered bool

	recovery  recoveryState
	guardrail guardrailState
	finalize  finalizeState
	sieve     sieveState
	ledger    runLedger         // deterministic record of finished tool calls, rendered by the sieves
	progress  *progress.Monitor // notices read-only results that add nothing; nil outside a chat run
	// requestSize is the size of the request the last turn sent, and toolCap the cap on each result of the tool turn in
	// progress (0 outside one): see resultCapFor.
	requestSize requestSize
	toolCap     int
	prompt      promptState
	stopGuard   stopGuardState
}

// recoveryState tracks the parse-error / empty-turn recovery ladder.
type recoveryState struct {
	parseErrorStreak    int
	lastParseErrorKind  string
	totalErrorStreak    int
	modelCompatNotified bool
	syntaxParseStreak   int // consecutive server-side tool-arg JSON syntax failures
	// postToolNudgeCount re-arms on every successful tool turn (reset below), so
	// a model that emits empty responses after running tools is nudged
	// repeatedly until it produces a report.
	postToolNudgeCount int
	// intentNudges counts the nudges sent after a turn that only announced its next action (unfulfilledIntentMax);
	// it re-arms with every successful tool turn like the other recovery counters.
	intentNudges int
	// loopCutNags counts the loop cuts routed to the nag recovery instead of the retry chain (loopCutNagMax).
	loopCutNags int
}

// reset clears the recovery streaks. hardCapTriggered lives outside this
// cluster because it is irreversible.
func (r *recoveryState) reset() { *r = recoveryState{} }

// guardrailState tracks the guardrail-blocked tool loop guard: consecutive tool
// calls denied by the guardrail engine (policy block or user denial). A model
// that keeps retrying a blocked tool with NEW arguments is invisible to the
// args-keyed spiral detector, so the streak is tracked on the result text
// (appendToolResult); past guardrailBlockStreakLimit the next turn injects a
// targeted nag and raises the sampling temperature to break the rut.
type guardrailState struct {
	blockStreak    int
	blockedTool    string
	nagSent        bool
	tempEscalation float64
}

// finalizeState tracks the deterministic finalization ladder: tools-disabled
// turns and length-continuation stitching.
type finalizeState struct {
	finalizeAttempts int  // how many deterministic tools-disabled finalization turns fired
	textOnlyNextTurn bool // next executeTurn runs with tools disabled (ToolChoiceNone)
	// lengthContinuationCount tracks finish_reason="length" continuation nudges
	// injected for a truncated final answer (bounded by lengthContinuationMax).
	// truncatedParts accumulates the partial report fragments so the completed
	// answer is the full stitched text, matching Hermes's _join_truncated_parts.
	lengthContinuationCount int
	truncatedParts          []string
}

// sieveState tracks physical-context sieve retries and no-tool starvation.
type sieveState struct {
	sieveStreak     int
	cutOffs         int // tool calls cut off by the window in this run; never reset, so repeats end the run
	starvationCount int
	warnedAdvisory  bool
	contextWarned   bool // the one-time "wrap up now" sieve warning has been sent this run
}

// promptState tracks per-run prompt/request overrides.
type promptState struct {
	memoryFlushSent      bool                 // prevents repeated pre-sieve nudges across turns
	memoryBlock          string               // frozen <memory> block for the whole run (hot_memory.go)
	memoryCap            int                  // the run's cap on the memory block and recall together, fixed with it (elasticMemoryChars); 0 before the snapshot
	hotIDs               map[int64]bool       // facts in memoryBlock, so recall does not repeat them
	indexShown           []memory.MemoryEntry // the index facts that made it into memoryBlock, for crediting the ones the answer read (index_credit.go)
	memoryChanges        string               // what was saved, edited or removed since the chat's memory snapshot, for the run's user message (memory_snapshot.go)
	recallBlock          string               // frozen <recalled_memory> block for the run's user message (recall_memory.go)
	recallAnchor         string               // the run's user message, which recallBlock is appended to
	toolText             string               // the names and descriptions of the run's tools, as evidence for index credit (index_credit.go)
	saveReminder         string               // MemorySaveReminder, appended beside the same message in the operator's own memory chats
	prefillDisabled      bool                 // runtime override to skip prefill on retry
	lastContentWithTools string               // content saved from a turn that had both text and tool calls
}

// stopGuardState holds the configured stop guards (evaluator-optimizer, Phase
// 3; nil for plain react — with no guards maybeNudge always allows
// finalization) and their dedicated bounded attempt counter (cap
// maxStopGuardAttempts), never finalizeAttempts which handleNoToolCalls owns
// for its tools-disabled finalization turn.
type stopGuardState struct {
	guards   []StopGuard
	attempts int
}

// newRunSession takes the run's working copy of the history. A call or result without its partner — a sieve cut
// from an older build, saved with the conversation — is dropped here, once, so the run, its size measurements and
// the conversation it saves all see the same clean history (proxy.RepairToolPairing). The sieves keep it clean
// from then on.
func newRunSession(agent *Agent, ctx context.Context, history []proxy.Message) *runSession {
	if agent.config.UseNativeTools {
		history = proxy.RepairToolPairing(history)
	}
	s := &runSession{
		agent:   agent,
		ctx:     ctx,
		history: append([]proxy.Message{}, history...),
	}
	s.request, s.answers = ownerWords(s.history, agent.jobMessage)
	s.mark = len(s.history) // the caller's own messages are not the run's output
	// Only a chat run is watched: an automation is unattended, and its behaviour is not changed by this monitor.
	if agent.config.Channel == ChannelAssistant {
		s.progress = progress.New(progress.ForSteps(agent.config.MaxSteps))
	}
	return s
}

// flush copies what the run appended to history since the last flush into record, as it is now: the sieves cut old results in
// place, so a copy taken later would hold the cut text.
func (s *runSession) flush() {
	s.mark = min(s.mark, len(s.history))
	s.record = append(s.record, s.history[s.mark:]...)
	s.mark = len(s.history)
}

// reshape replaces the working history with what shape returns (a sieve, a shrink to the server's window). The run's own
// messages are recorded first, before shape can cut them, and what shape adds (the sieve's note, ledger and warning) is
// marked as accounted for, so it is sent to the model but never saved with the conversation.
func (s *runSession) reshape(shape func([]proxy.Message) []proxy.Message) {
	s.flush()
	s.history = shape(s.history)
	s.mark = len(s.history)
}

// produced is the history Execute returns: the caller's messages unchanged, then everything the run produced, in order. A
// caller that saves updated[len(input):] gets exactly the new messages whatever the sieves did to the working copy.
func (s *runSession) produced(input []proxy.Message) []proxy.Message {
	s.flush()
	out := make([]proxy.Message, 0, len(input)+len(s.record))
	out = append(out, input...)
	return append(out, s.record...)
}

// stuckNag is the nudge after a stalled analysis: tool-first profiles are told to call a tool, answer-first ones to answer.
func (s *runSession) stuckNag(escalated bool) string {
	answerFirst := s.agent.config.Profile.AnswerFirst
	switch {
	case answerFirst && escalated:
		return prompts.AnswerFirstStuckEscalatedNag
	case answerFirst:
		return prompts.AnswerFirstStuckNag
	case escalated:
		return prompts.ReasoningStuckEscalatedNag
	default:
		return prompts.ReasoningStuckNag
	}
}

// emptyTurnNag is the nudge after a turn with neither a tool call nor a usable answer.
func (s *runSession) emptyTurnNag() string {
	if s.agent.config.Profile.AnswerFirst {
		return prompts.AnswerFirstNagPrompt
	}
	return prompts.AutomationNagPrompt
}

func (s *runSession) handleContextSizeError(cause error) error {
	s.sieve.sieveStreak++
	if t := usage.FromContext(s.ctx); t != nil {
		t.AddContextOverflow()
	}
	if s.sieve.sieveStreak >= sessionMaxSieveRetries {
		return fmt.Errorf("agent execution failed: model stuck in reasoning loop after %d sieve retries", s.sieve.sieveStreak)
	}
	if errors.Is(cause, errTurnOutOfRoom) {
		if err := s.fixedPartFillsLimit(); err != nil {
			return err
		}
	}
	// A rejection that says how big the request was and what window the server enforces is answered by cutting to
	// that window in one step; anything else falls back to keeping a fixed tail of the conversation.
	if handled, err := s.shrinkToReportedWindow(cause); handled {
		return err
	}
	// First sieve uses reactive (keep 2 + 6 messages),
	// subsequent attempts use aggressive (keep 2 + 3 messages)
	if s.sieve.sieveStreak == 1 {
		s.reshape(s.agent.applyReactiveSieve)
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: s.stuckNag(false),
		})
	} else {
		if len(s.history) <= sessionMinHistoryForSieve {
			return fmt.Errorf("agent execution failed: cannot recover from reasoning loop")
		}
		s.reshape(s.agent.applyAggressiveSieve)
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: s.stuckNag(true),
		})
	}
	return nil
}

// fixedPartFillsLimit is ErrPromptTooLarge when the part of the request the sieves cannot cut (the head system message and the tools
// the last turn offered, as sent) is alone over the limit: cutting the conversation cannot make room, so another turn would only think
// until the window ends again. Nil otherwise.
func (s *runSession) fixedPartFillsLimit() error {
	if len(s.history) == 0 || s.history[0].Role != proxy.SystemRole {
		return nil
	}
	if size := s.agent.measureRequest(s.history[:1], s.turnTools); size.over() {
		return fmt.Errorf("%w: the system prompt and tools alone are %d characters, over the %d this model's window allows, so no part of the conversation can be cut to make room",
			models.ErrPromptTooLarge, size.chars, size.limit)
	}
	return nil
}

// handleToolCallParseError injects recovery feedback for server-side tool-arg
// JSON failures. Returns true when the session should stop retrying (capped
// syntax streak) — caller exits with best available answer or stall error.
func (s *runSession) handleToolCallParseError(err error) (giveUp bool) {
	switch {
	case failures.IsJSONSyntaxError(err):
		s.recovery.syntaxParseStreak++
		s.agent.deps.Logger.Warn("server-side tool call JSON parse error (syntax), sending JSON-escaped hint",
			"error", err, "streak", s.recovery.syntaxParseStreak)
		if s.recovery.syntaxParseStreak >= sessionMaxSyntaxParseRetries {
			return true
		}
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: prompts.AutomationJSONSyntaxPrompt,
		})
	default:
		s.agent.deps.Logger.Warn("server-side tool call JSON parse error, sending length feedback to model", "error", err)
		s.recovery.totalErrorStreak++
		if s.recovery.totalErrorStreak >= sessionModelCompatNotifyAfter && !s.recovery.modelCompatNotified {
			s.recovery.modelCompatNotified = true
			s.agent.notifyModelCompatWarning(s.agent.config.UseNativeTools)
		}
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: prompts.AutomationContentTooLongPrompt,
		})
	}
	return false
}

func (s *runSession) resetParseErrorState() {
	s.recovery.reset()
	// starvationCount belongs to the sieve cluster; sieveStreak is intentionally
	// left alone, and hardCapTriggered is irreversible.
	s.sieve.starvationCount = 0
}

// maybeNudge consults the configured stop guards at the natural-completion
// branch. Returns ("", false) when finalization should proceed — either no
// guards are configured (plain react), the guard budget is exhausted, or every
// guard allows completion. Returns (nudge, true) when a guard refuses to let
// the run finalize and the caller must inject the nudge and continue the loop.
// Guards never fire on forced completion, fallback answers, or error/stall
// paths — the hook only sits on the successful-natural-completion branch.
func (s *runSession) maybeNudge() (string, bool) {
	if len(s.stopGuard.guards) == 0 || s.stopGuard.attempts >= maxStopGuardAttempts {
		return "", false
	}
	for _, g := range s.stopGuard.guards {
		nudge, err := g.Nudge(s)
		if err != nil {
			// A failing guard must not corrupt the run: log and allow the
			// finalization to proceed rather than failing the whole task.
			s.agent.deps.Logger.Warn("stop guard evaluation failed, allowing finalization", "error", err)
			continue
		}
		if nudge == "" {
			continue
		}
		s.stopGuard.attempts++
		return nudge, true
	}
	return "", false
}

// trimLargeWriteContent replaces write_file/append_file response content with a stub
// when the model includes a long prose preamble alongside the file write call.
// The tool result feedback is what matters — the preamble wastes context.
func (s *runSession) trimLargeWriteContent(turnMsg *proxy.Message) {
	if len(turnMsg.Content) <= sessionWriteTrimThreshold {
		return
	}
	hasWrite := false
	for _, tc := range turnMsg.ToolCalls {
		if tc.Function.Name == models.ToolFileWrite {
			hasWrite = true
			break
		}
	}
	if hasWrite {
		turnMsg.Content = fmt.Sprintf(prompts.AutomationTrimmedContentMessage, models.ToolFileWrite)
	}
}

// stripThinkBlocks removes Qwen3/Ollama <think>, <reasoning>, and
// <REASONING_SCRATCHPAD> blocks (tags + content) from a string.
// Local models that do not use structured reasoning_content may emit
// reasoning inline within <think> tags. Stripping yields the visible
// answer text. Multiple blocks are handled iteratively.
func stripThinkBlocks(content string) string {
	// Open/close pairs in matching order. Only balanced pairs are
	// removed — unclosed opening tags are left in place (they are
	// truncated output, not reasoning blocks).
	pairs := [][2]string{
		{"<think", "</think>"},
		{"<reasoning", "</reasoning>"},
		{"<reasoning_scratchpad", "</reasoning_scratchpad>"},
	}
	result := content
	for {
		changed := false
		lower := strings.ToLower(result)
		for _, p := range pairs {
			start := strings.Index(lower, p[0])
			if start == -1 {
				continue
			}
			end := strings.Index(lower[start:], p[1])
			if end == -1 {
				continue
			}
			result = result[:start] + result[start+end+len(p[1]):]
			changed = true
			break // restart with new lower string
		}
		if !changed {
			break
		}
	}
	return strings.TrimSpace(result)
}

// hasOnlyHousekeepingTools returns true when every tool in the batch is
// a post-response side-effect (toolpolicy.EffectHousekeeping: memory_update,
// automation_journal), not a work-horse tool.  Caller uses this to decide
// whether turn content is a final answer or mid-task narration.
func (s *runSession) hasOnlyHousekeepingTools(calls []proxy.ToolCall) bool {
	if len(calls) == 0 {
		return false
	}
	for _, tc := range calls {
		if toolpolicy.EffectFor(tc.Function.Name) != toolpolicy.EffectHousekeeping {
			return false
		}
	}
	return true
}

// checkTaskCompletion determines if an assistant message signals task completion.
//
// A turn is complete when the assistant:
//   - Has no tool calls (not planning to act further)
//   - Produces non-empty visible content (≥MinAnswerContentLength chars after stripping reasoning tags)
//   - The content is not an unparsed tool-call attempt
//   - The run has produced at least one tool result in history (the model
//     actually did work, not just first-turn text)
//
// Unlike the Phase 2 design, completion does NOT require the immediately-
// preceding message to be a tool result. Reasoning-only turns (empty content,
// large ReasoningContent) between tool results and the final answer do not
// block completion — the gate is "any tool result in history," not adjacency.
//
// This matches Hermes Agent's proven completion model (conversation_loop.py):
// no tool calls + substantive content = done.
func checkTaskCompletion(msg proxy.Message, history []proxy.Message, answerFirst bool) (string, bool) {
	if len(msg.ToolCalls) > 0 {
		return "", false
	}

	// Strip reasoning tags — Qwen3/Ollama put <think> in content.
	// If nothing substantive remains, this is NOT a final answer.
	stripped := stripThinkBlocks(msg.Content)
	if len(stripped) < MinAnswerContentLength {
		return "", false
	}

	// Guard: text must not contain unparsed tool-call markers.
	if hasToolCallMarker(stripped) {
		return "", false
	}

	// Guard: a turn whose last line is a bare ReAct Action marker is a
	// truncated tool-call attempt — the model wrote the marker the format
	// places before every tool call, then stopped (EOS/stream end) before
	// emitting the call. That is mid-task narration, not a final answer;
	// finalizing would record an incomplete run as "completed".
	if endsWithBareActionMarker(stripped) {
		return "", false
	}

	// An answer-first profile accepts a plain text first turn: answering from knowledge is its normal path.
	if answerFirst {
		return stripped, true
	}

	// The run must have produced at least one tool result anywhere
	// in history (after the system prompt).  This prevents premature
	// first-turn text from being treated as completion.
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == proxy.ToolRole {
			return stripped, true
		}
	}

	return "", false
}

// hasToolResult reports whether history contains a ToolRole message. Used to
// distinguish a legitimate long final answer (real work happened) from the
// runaway tool-free joke-loop, so the no-tool content cap can be relaxed.
func hasToolResult(history []proxy.Message) bool {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == proxy.ToolRole {
			return true
		}
	}
	return false
}

// isRepeatedCallNag reports the nags sent for a call the model repeats unchanged (the earlier result restated, or the wording for when it is gone).
func isRepeatedCallNag(content string) bool {
	return strings.HasPrefix(content, prompts.RepeatedCallNagPrefix) || content == prompts.RepeatedCallNagNoResult
}

// isWordedNag reports the nags whose text carries something of the run (a repeated call's result, the name of a tool), so only their start is fixed.
func isWordedNag(content string) bool {
	return isRepeatedCallNag(content) || strings.HasPrefix(content, prompts.NothingDraftedNudgePrefix)
}

// IsAgentControlMessage reports messages the agent injects for recovery, sieve,
// or format correction. Closed allowlist only — never match real user/task text
// by open-ended keyword heuristics. When adding a new inject site, register it here.
func IsAgentControlMessage(m proxy.Message) bool {
	if isStuckPlaceholder(m) {
		return true
	}
	if m.Role != proxy.UserRole {
		return false
	}
	content := m.Content
	switch content {
	case prompts.AutomationNagPrompt,
		prompts.AnswerFirstNagPrompt,
		prompts.AnswerFirstStuckNag,
		prompts.AnswerFirstStuckEscalatedNag,
		prompts.AutomationFinalizePrompt,
		prompts.LoopStopFinalizePrompt,
		prompts.AutomationReadFileNagPrompt,
		prompts.ReadFileRepeatedGapNagPrompt,
		prompts.AutomationDuplicateNagPrompt,
		prompts.ToolErrorNagPrompt,
		prompts.ReasoningStuckNag,
		prompts.ReasoningStuckEscalatedNag,
		prompts.SieveSystemNote,
		prompts.PreSieveMemoryNudge,
		prompts.AutomationContentTooLongPrompt,
		prompts.AutomationJSONSyntaxPrompt,
		prompts.AutomationJSONPlanPrompt,
		prompts.AutomationXMLModeGuide,
		prompts.EvaluatorReviewPrompt,
		prompts.LengthContinuationPrompt:
		return true
	}
	if isWordedNag(content) {
		return true
	}
	if strings.HasPrefix(content, prompts.RetrySignal) || strings.HasPrefix(content, prompts.SieveLedgerHeader) ||
		strings.HasPrefix(content, prompts.ContextSieveWarningPrefix) {
		return true
	}
	// ParseError.Feedback / escalation — owned prefixes with dynamic tool lists.
	if strings.HasPrefix(content, "STOP writing text") ||
		strings.HasPrefix(content, "FORMAT ERROR:") ||
		strings.HasPrefix(content, "TOOL ERROR:") ||
		strings.HasPrefix(content, "THIRD ATTEMPT") {
		return true
	}
	return false
}

// isStuckPlaceholder is the empty/stuck assistant artifact returned by
// handleEmptyStream for native-only models (ReasoningContent "[stuck]").
func isStuckPlaceholder(m proxy.Message) bool {
	if m.Role != proxy.AssistantRole || len(m.ToolCalls) > 0 {
		return false
	}
	if strings.TrimSpace(m.Content) != "" {
		return false
	}
	return strings.TrimSpace(m.ReasoningContent) == "[stuck]"
}

// previousConversationMessage returns the nearest prior non-control message.
// Used so natural completion sees tool adjacency through recovery pollution.
// Walk is capped; if only control messages are found, returns nil (do not complete).
func previousConversationMessage(history []proxy.Message) *proxy.Message {
	limit := sessionControlWalkCap
	for i := len(history) - 1; i >= 0 && limit > 0; i-- {
		if IsAgentControlMessage(history[i]) {
			limit--
			continue
		}
		return &history[i]
	}
	return nil
}

func (s *runSession) run() (string, []proxy.Message, error) {
	s.agent.runS = s
	// Only clear the back-pointer when run() exits (not panics).
	defer func() { s.agent.runS = nil; s.agent.deferred, s.agent.tight = nil, nil }()

	// Decide which tool schemas this run sends whole, before memory is sized: memory takes what the fixed part leaves.
	s.agent.deferToolSchemas(s.ctx)

	// Freeze hot memory once per run, before any strategy builds a request, so a
	// delegating strategy (plan-execute -> react) never re-snapshots.
	s.agent.snapshotHotMemory(s.ctx)
	s.agent.snapshotRecall(s.ctx)

	// Resolve and dispatch to the configured loop strategy. The runS
	// back-pointer setup/teardown lives here (exactly once per Execute); a
	// strategy that internally delegates to another strategy (e.g. plan-execute
	// falling back to react) does not re-enter this setup.
	// Emit a one-time "working" signal before any strategy runs so the UI is
	// never blank at dispatch, even for strategies that begin with a long
	// synchronous pre-loop LLM call. Carries no content (neutral thinking
	// indicator); the loop body emits its own per-turn feedback.
	s.agent.notifyAgentThinking()

	if reply, ok := s.draftFirst(); ok {
		return s.completeWith(reply)
	}

	strategy := resolveLoopStrategy(s.agent)
	reply, history, err := strategy.Run(s.ctx, s)
	if err != nil && s.ctx.Err() == nil { // the model stalled or failed; a panel it was asked for can still be made
		s.silent = !s.agent.drafts.modelTried() && len(s.agent.drafts.toldCalls()) == 0
		if done, made, endErr := s.endUnfinishedDraft(); done && endErr == nil {
			s.agent.deps.Logger.Warn("the run failed, and its panel was finished without the model", "error", err)
			reply, history, err = made, s.history, nil
		}
	}
	if err == nil {
		s.agent.creditIndexAnswer(reply)
	}
	return reply, history, err
}

// generatePlan runs plan generation under a bounded per-call timeout and emits
// a "planning" UI signal first so the assistant panel is never blank during the
// synchronous pre-loop LLM call. Centralized here so every loop strategy (present
// or future) that needs a pre-loop plan gets the same timeout + feedback
// guarantees — strategies compose this primitive, never reimplement it.
func (s *runSession) generatePlan(ctx context.Context, tools []proxy.Tool, task string) (*ExecutionPlan, error) {
	s.agent.notifyAgentThinking()
	s.agent.notify(EventMessage, proxy.Message{
		Role:    "system",
		Content: MsgGeneratingPlan,
	})
	planCtx, cancel := context.WithTimeout(ctx, AgentTurnTimeout)
	defer cancel()
	strategy := NewExecutionPlanStrategy(s.agent.deps.Client, tools, s.agent.deps.Logger,
		withApplyRequest(s.agent.applyRequestConfig),
		withOnReasoning(func(reasoning string) { s.agent.notify(EventReasoning, reasoning) }),
		withOnLifecycle(func(phase string, extra map[string]any) { s.agent.notifyLifecycle(phase, extra) }),
	)
	return strategy.Generate(planCtx, task)
}

// checkForcedCompletion ends the run after MaxSteps*2 using the fallback chain.
// Returns (true, reply, err) when the loop must stop.
func (s *runSession) checkForcedCompletion() (bool, string, error) {
	if s.steps < s.agent.config.MaxSteps*2 || s.hardCapTriggered {
		return false, "", nil
	}
	s.hardCapTriggered = true
	if done, reply, err := s.endUnfinishedDraft(); done || err != nil {
		return true, reply, err
	}
	s.agent.deps.Logger.Warn("forced completion after excessive steps",
		"maxSteps", s.agent.config.MaxSteps, "steps", s.steps)
	if content := s.resolveFallbackAnswer(); content != "" {
		reply, _, err := s.completeWith(content)
		return true, reply, err
	}
	return true, "", fmt.Errorf("agent exceeded max steps (%d) without producing a final answer", s.agent.config.MaxSteps)
}

// handleTurnError processes executeTurn failures. cont=false means return to caller.
// cont=true with nil err means continue the agent loop.
func (s *runSession) handleTurnError(err error) (done bool, reply string, outErr error) {
	// A turn refused before it was sent (fitTurnOutput): no sieve can make room, and its wording must not be read as a server overflow.
	if errors.Is(err, models.ErrPromptTooLarge) {
		return true, "", err
	}
	s.sieve.starvationCount++
	if s.sieve.starvationCount >= DefaultStarvationLimit {
		return true, "", fmt.Errorf("agent stalled: %w", err)
	}
	if failures.IsContextSizeError(err) {
		if sieveErr := s.handleContextSizeError(err); sieveErr != nil {
			return true, "", sieveErr
		}
		return false, "", nil // continue loop
	}
	if failures.IsToolCallParseError(err) {
		if !s.handleToolCallParseError(err) {
			return false, "", nil // continue loop with recovery prompt
		}
		if content := s.resolveFallbackAnswer(); content != "" {
			s.agent.deps.Logger.Warn("giving up after repeated server-side tool JSON parse errors; using fallback answer",
				"streak", s.recovery.syntaxParseStreak, "chars", len(content))
			reply, _, completeErr := s.completeWith(content)
			return true, reply, completeErr
		}
		return true, "", fmt.Errorf("agent stalled: server-side tool call JSON parse failed %d times: %w",
			s.recovery.syntaxParseStreak, err)
	}
	return true, "", err
}

// noteContentWithTools keeps the content-with-tools fallback current.
// Content-with-tools fallback: only save when every tool in this turn
// is housekeeping (memory, todo, etc.).  When substantive tools are
// present (read_file, write_file, terminal, ...), the assistant text
// is mid-task narration ("I'll scan the directory now"), not a final
// answer.  Hermes-aligned: _last_content_with_tools only for housekeeping.
// A turn with a substantive tool also drops text saved earlier: the run went
// on working after it, so it is no longer the report. A later housekeeping
// turn's much shorter narration ("recording this in the journal") does not
// replace a saved report — the same signOffRatio rule as keepReportOverSignOff.
func (s *runSession) noteContentWithTools(turnMsg proxy.Message) {
	if !s.hasOnlyHousekeepingTools(turnMsg.ToolCalls) {
		s.prompt.lastContentWithTools = ""
		return
	}
	stripped := stripThinkBlocks(turnMsg.Content)
	if len(stripped) < MinAnswerContentLength || len(s.prompt.lastContentWithTools) >= signOffRatio*len(stripped) {
		return
	}
	s.prompt.lastContentWithTools = stripped
}

// stopOnLoop ends a run a repetition detector stopped. A chat run that already did tool work answers from it: one
// tools-off turn (finalizeReport, with its own fallbacks) in place of an error and nothing for the user to read. An
// automation (nobody reads it live; a loop is a failure it must report), a run with no tool work, and a
// finalization that yields no answer from the model all keep the detector's error. It only ever replaces a failure, so a run that
// would have succeeded is never changed.
func (s *runSession) stopOnLoop(loopErr error) (done bool, reply string, err error) {
	if done, reply, err := s.endUnfinishedDraft(); done || err != nil {
		return done, reply, err
	}
	if s.agent.config.Channel != ChannelAssistant || s.finalize.finalizeAttempts > 0 || !s.hasToolResults() {
		return true, "", loopErr
	}
	s.agent.deps.Logger.Warn("repetition detector stopped the run; answering from what it found", "error", loopErr)
	report, finErr := s.finalizeReport(s.ctx, prompts.LoopStopFinalizePrompt)
	// Only an answer the model wrote counts: finalizeReport's last resort, a summary synthesized from tool
	// counts, is no better for a chat user than the error that says the model kept repeating itself.
	if finErr != nil || strings.TrimSpace(report) == "" || strings.TrimSpace(report) != strings.TrimSpace(s.bestAvailableAnswer()) {
		return true, "", loopErr
	}
	reply, _, completeErr := s.completeWith(report)
	return true, reply, completeErr
}

// hasToolResults reports whether the run has a tool result to answer from.
func (s *runSession) hasToolResults() bool {
	return slices.ContainsFunc(s.history, func(m proxy.Message) bool { return m.Role == proxy.ToolRole })
}

// handleToolTurn runs duplicate detection, tool execution, and salvage completion.
// readFileRepeatNag is the nag for a read_file call the model repeats. When the most recent tool result left part of
// a file out (it carries the NOT SHOWN marker), the repeat is the model trying to read the rest and the nag says how;
// otherwise the model already has the file and the code-task nag applies.
func readFileRepeatNag(history []proxy.Message) string {
	for i := len(history) - 1; i >= 0; i-- {
		if history[i].Role == proxy.ToolRole {
			if strings.Contains(history[i].Content, prompts.FileGapMarkerLead) {
				return prompts.ReadFileRepeatedGapNagPrompt
			}
			break
		}
	}
	return prompts.AutomationReadFileNagPrompt
}

// maxRepeatedResult bounds the earlier result a repeated-call nag restates, in bytes.
const maxRepeatedResult = 900

// repeatedCallNag is the nag for a call that repeats an earlier one (same tool, same arguments) whose result is still in the history: it restates that
// result, cut. The nag for automations says the command "succeeded", which a refused call did not. Empty when no earlier result is found.
func repeatedCallNag(history []proxy.Message, tc proxy.ToolCall) string {
	for i := len(history) - 1; i >= 0; i-- {
		m := history[i]
		if m.Role != proxy.AssistantRole {
			continue
		}
		for _, c := range m.ToolCalls {
			if c.Function.Name != tc.Function.Name || c.Function.Arguments != tc.Function.Arguments {
				continue
			}
			for _, r := range history[i+1:] {
				if r.Role == proxy.ToolRole && r.ToolCallID == c.ID && r.Content != "" {
					out := r.Content
					if len(out) > maxRepeatedResult {
						out = strings.ToValidUTF8(out[:maxRepeatedResult], "") + " ..."
					}
					return prompts.RepeatedCallNagPrefix + out + prompts.RepeatedCallNagSuffix
				}
			}
		}
	}
	return ""
}

// repeatedCallNagOrNoResult is the nag for a repeated call: the earlier result restated, or, when the sieve has cut it, wording that does not claim the
// call succeeded. A repeated memory save keeps the detector's own nag (a save is idempotent, so "it succeeded" is true of it).
func repeatedCallNagOrNoResult(history []proxy.Message, tc proxy.ToolCall, detectorNag string) string {
	if restated := repeatedCallNag(history, tc); restated != "" {
		return restated
	}
	if tc.Function.Name == models.ToolMemoryUpdate {
		return detectorNag
	}
	return prompts.RepeatedCallNagNoResult
}

// lastCallNotRun reports whether the last call of a turn was skipped because an earlier one of the same turn failed. The model is told to call it again if
// it still needs it, so doing that is not a repeat.
func lastCallNotRun(history []proxy.Message, calls []proxy.ToolCall) bool {
	if len(calls) == 0 {
		return false
	}
	id := calls[len(calls)-1].ID
	for i := len(history) - 1; i >= 0 && history[i].Role != proxy.AssistantRole; i-- {
		if history[i].Role == proxy.ToolRole && history[i].ToolCallID == id {
			return strings.HasPrefix(strings.TrimPrefix(history[i].Content, `"`), prompts.ToolCallNotExecutedPrefix)
		}
	}
	return false
}

// done=true means return from run(); done=false means continue the loop.
func (s *runSession) handleToolTurn(turnMsg proxy.Message, toolsList []proxy.Tool) (done bool, reply string, err error) {
	if cutOffToolCall(turnMsg) {
		// The turn ran out of room (finish_reason "length") in the middle of a call's arguments. It is an overflow, not a
		// call: running it only fails, and keeping it in the history would put arguments the server cannot parse into
		// every later request. Drop the turn and shrink the conversation, as for a rejected-too-large request.
		s.agent.deps.Logger.Warn("turn cut off inside a tool call (finish_reason=length): dropping it and shrinking the conversation",
			"tool_calls", len(turnMsg.ToolCalls))
		s.sieve.cutOffs++
		if s.sieve.cutOffs >= sessionMaxSieveRetries {
			// handleToolTurn is only reached after a turn that worked, which resets sieveStreak, so repeats are counted here.
			return true, "", fmt.Errorf("agent stalled: a tool call was cut off by the context window %d times: the request leaves too little room for it", s.sieve.cutOffs)
		}
		return false, "", s.handleContextSizeError(errors.New("tool call cut off by the output or context cap"))
	}
	s.resetParseErrorState()

	isDuplicate, nagPrompt, dupErr := s.rd.Check(s.agent.deps.Logger, turnMsg.ToolCalls)
	if dupErr != nil {
		return s.stopOnLoop(dupErr)
	}
	if isDuplicate {
		nag := nagPrompt
		if len(turnMsg.ToolCalls) > 0 && turnMsg.ToolCalls[0].Function.Name == models.ToolFileRead {
			nag = readFileRepeatNag(s.history)
		} else if len(turnMsg.ToolCalls) > 0 {
			nag = repeatedCallNagOrNoResult(s.history, turnMsg.ToolCalls[0], nagPrompt)
		}
		s.history = append(s.history, turnMsg)
		s.agent.notify(EventMessage, turnMsg)
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: nag,
		})
		return false, "", nil
	}

	if isAlternating, altErr := s.rd.CheckAlternating(); isAlternating {
		return s.stopOnLoop(altErr)
	}
	if isCycle, cycleErr := s.rd.CheckSequenceRepeat(); isCycle {
		return s.stopOnLoop(cycleErr)
	}
	if isSameTarget, tgtErr := s.rd.CheckSameTarget(turnMsg.ToolCalls); isSameTarget {
		return s.stopOnLoop(tgtErr)
	}

	s.trimLargeWriteContent(&turnMsg)

	s.noteContentWithTools(turnMsg)

	s.history = append(s.history, turnMsg)

	salvaged, err := s.agent.processToolCalls(s.ctx, turnMsg, &s.history, toolsList)
	if lastCallNotRun(s.history, turnMsg.ToolCalls) {
		s.rd.LastCallNotRun()
	}
	if err != nil {
		return true, "", err
	}
	if salvaged != "" {
		if turnMsg.Content == "" || len(salvaged) > len(turnMsg.Content) {
			turnMsg.Content = salvaged
		}
		// The salvaged text is the agent's final answer, delivered as a
		// tool-call payload (e.g. a truncated write_file). Drop the tool
		// calls so the emitted/persisted message is a pure text reply —
		// otherwise the frontend renders a (failed) tool card and the
		// history-reconstruction logic skips the EventMessage with
		// ToolCalls, losing the report on reopen.
		turnMsg.ToolCalls = nil
		// turnMsg was appended by value above; update the persisted copy so
		// the report (and cleared ToolCalls) survive into the saved session.
		if n := len(s.history); n > 0 {
			s.history[n-1] = turnMsg
		}
		s.agent.notify(EventMessage, turnMsg)
		reply, _, completeErr := s.completeWith(salvaged)
		return true, reply, completeErr
	}

	s.agent.notify(EventMessage, turnMsg)
	if q := s.agent.asked; q != nil {
		return s.endWithQuestion(*q)
	}
	if reply, ok := s.tellDraftReply(); ok {
		reply, _, err = s.completeWith(reply)
		return true, reply, err
	}
	if s.draftingIsStuck() {
		if done, reply, err := s.endUnfinishedDraft(); done || err != nil {
			return done, reply, err
		}
	}
	if done, reply, err := s.endOfRedrafts(); done || err != nil {
		return done, reply, err
	}
	// Tool results emitted; completion is detected on the next text turn.
	return false, "", nil
}

// nudgeAnnouncedAction catches a turn that ends by announcing an action it did not take ("Let me fetch the pricing page"), which is not a report:
// it is kept, and the model is nudged to make the call, or to finish if it already has what it needs.
func (s *runSession) nudgeAnnouncedAction(turnMsg proxy.Message) bool {
	if !s.intentGuardApplies() || !endsWithUnfulfilledIntent(stripThinkBlocks(turnMsg.Content)) || len(turnMsg.ToolCalls) != 0 {
		return false
	}
	s.recovery.intentNudges++
	s.agent.deps.Logger.Warn("turn ended on an announced action with no tool call, nudging", "nudge", s.recovery.intentNudges)
	s.history = append(s.history, turnMsg)
	s.agent.notify(EventMessage, turnMsg)
	s.history = append(s.history, proxy.Message{Role: proxy.UserRole, Content: prompts.UnfulfilledIntentNudge})
	return true
}

// completeNaturally ends the run with the model's answer, unless something is still owed: a panel it was asked for, or what a stop guard wants.
func (s *runSession) completeNaturally(turnMsg proxy.Message, content string) (done bool, reply string, err error) {
	if s.nudgeMissingDraft(turnMsg) {
		return false, "", nil
	}
	if done, reply, err := s.endUnfinishedDraft(); done || err != nil {
		return done, reply, err // in the place of what the model says it made
	}
	turnMsg.Content = s.agent.withDraftNotice(s.ctx, turnMsg.Content)
	s.history = append(s.history, turnMsg)
	s.agent.notify(EventMessage, turnMsg)
	// Stop-guard hook (evaluator-optimizer): a guard may refuse to let
	// the run finalize, injecting a self-review nudge to continue the
	// loop. Fires only on successful natural completion — never on
	// forced completion, fallback answers, or error/stall returns.
	// With no guards configured maybeNudge always allows finalization.
	if nudge, guardNudged := s.maybeNudge(); guardNudged {
		s.history = append(s.history, proxy.Message{Role: proxy.UserRole, Content: nudge})
		return false, "", nil
	}
	// A truncated final answer was completed by one or more
	// length-continuation turns — stitch the fragments so the report
	// is the full text, not just the last fragment (Hermes
	// _join_truncated_parts). Runs after the guard check so a
	// guard-nudged continuation keeps the fragments for a later stitch.
	reply, _, completeErr := s.completeWith(s.agent.withDraftNotice(s.ctx, s.stitchTruncated(s.keepReportOverSignOff(content))))
	return true, reply, completeErr
}

// handleTextTurn handles natural completion or no-tool recovery feedback.
func (s *runSession) handleTextTurn(turnMsg proxy.Message, parseErr *proxy.ParseError, toolsList []proxy.Tool) (done bool, reply string, err error) {
	// finish_reason="length": the model hit its output-token cap while writing
	// a content-only turn. This is a truncated final answer, NOT a complete
	// one — do not let checkTaskCompletion finalize a cut-off report. Nudge a
	// bounded continuation (mirroring Hermes's length-continuation); the
	// fragments are stitched at completion by stitchTruncated.
	if s.maybeContinueTruncated(turnMsg, parseErr) {
		return false, "", nil
	}

	// When parseErr has XMLFound, the model attempted a tool call but failed —
	// do not treat accompanying plan text as a final answer.
	if parseErr == nil || !parseErr.XMLFound {
		if s.nudgeAnnouncedAction(turnMsg) {
			return false, "", nil
		}
		if content, ok := checkTaskCompletion(turnMsg, s.history, s.agent.config.Profile.AnswerFirst); ok {
			return s.completeNaturally(turnMsg, content)
		}
	}

	s.sieve.starvationCount++
	if s.sieve.starvationCount >= DefaultStarvationLimit {
		return true, "", fmt.Errorf("agent stalled: no tool calls in %d consecutive turns", s.sieve.starvationCount)
	}
	reply, shouldExit, err := s.handleNoToolCalls(turnMsg, parseErr, toolsList)
	if err != nil {
		return true, "", err
	}
	if shouldExit {
		if done, finished, err := s.endUnfinishedDraft(); done || err != nil {
			return done, finished, err
		}
		// Terminal paths return a real deliverable (finalization report,
		// fallback answer, premature-termination text). Seal via the shared
		// completion path so the "completed" lifecycle fires exactly once on
		// success (SPEC-010 §V), matching the natural-completion branch.
		reply, _, completeErr := s.completeWith(reply)
		return true, reply, completeErr
	}
	return false, "", nil
}

// executeTurn runs one LLM call, parses tool calls from content, validates
// them, and deduplicates.  A non-nil parseErr means the model produced
// malformed XML/native tool calls — the caller decides whether to escalate.
func (a *Agent) executeTurn(ctx context.Context, history *[]proxy.Message) (proxy.Message, *proxy.ParseError, []proxy.Tool, error) {
	if a.runS != nil {
		a.runS.injectGuardrailBlockedNag(history)
	}

	turnCtx, turnCancel := context.WithTimeout(ctx, AgentTurnTimeout)
	defer turnCancel()

	toolsList, err := a.deps.Provider.ListTools(turnCtx)
	if err != nil {
		return proxy.Message{}, nil, nil, fmt.Errorf("failed to list tools: %w", err)
	}

	// The physical sieve must measure the REAL request size — the prepared
	// messages include the system-prompt enrichment (tool reference/manual,
	// hot memory) that raw history omits. Measuring only raw history
	// under-counts the request by several KB, so the sieve could fire too late
	// and let the prompt overflow the serving context (2026-08-30 smoke-test
	// run: context grew to ~27.7 KB with the sieve never firing, then the
	// server 400'd "context too long").
	size := a.measureRequest(*history, toolsList)
	a.noteRequestSize(size)
	a.sieveShort.Store(false)
	if size.over() {
		a.sieveForRequest(history, size.overhead())
		if err := a.blindTurn(); err != nil {
			return proxy.Message{}, nil, nil, err
		}
	}

	// Finalization turn: run ONE turn with tools disabled so the model is
	// forced to deliver a text report. Reset immediately so it fires once.
	toolsList, toolChoice := a.takeFinalizationTurn(toolsList)

	if a.runS != nil {
		a.runS.turnTools = toolsList
	}
	// The room the window leaves after this request: refuse a turn that cannot fit its answer, lower the cap of one that can barely.
	defer a.turnCap.Store(0)
	if err := a.fitTurnOutput(a.measureRequest(*history, toolsList)); err != nil {
		return proxy.Message{}, nil, nil, err
	}
	msg, err := a.computeNextResponse(turnCtx, *history, toolsList, toolChoice)
	if err != nil {
		return proxy.Message{}, nil, nil, err
	}

	a.deps.Logger.Debug("raw model response",
		"content_len", len(msg.Content),
		"content", msg.Content,
		"native_tool_calls", len(msg.ToolCalls),
	)

	parseErr := a.handleContentToolCalls(&msg)
	turnMsg := msg

	// Only warn when the model genuinely attempted a tool call and it was
	// malformed (XMLFound=true). A plain-text turn with no tool-call markers
	// and no native tool calls is a normal final answer — not a parse error.
	// The spurious WARN previously fired on every final report.
	if parseErr != nil && parseErr.XMLFound {
		contentPreview := ""
		if len(msg.Content) > 0 {
			contentPreview = msg.Content
			if len(contentPreview) > sessionPreviewMaxLen {
				contentPreview = contentPreview[:sessionPreviewMaxLen]
			}
		}
		a.deps.Logger.Warn("tool call parse error",
			"xml_found", parseErr.XMLFound,
			"json_error", parseErr.JSONError,
			"tool_name", parseErr.ToolName,
			"content_preview", contentPreview,
		)
	}

	parseErr = normalizeToolCalls(&turnMsg, toolsList, parseErr)
	return turnMsg, parseErr, toolsList, nil
}

// takeFinalizationTurn is the turn's tools and tool choice: the list as given, or, when the run asked for its finalization turn,
// no tools and ToolChoiceNone. It clears the request so the turn fires once.
func (a *Agent) takeFinalizationTurn(tools []proxy.Tool) ([]proxy.Tool, proxy.ToolChoice) {
	if a.runS == nil || !a.runS.finalize.textOnlyNextTurn {
		return tools, ""
	}
	a.runS.finalize.textOnlyNextTurn = false
	return nil, proxy.ToolChoiceNone
}

// injectGuardrailBlockedNag implements the guardrail-blocked tool loop guard: a
// model that keeps re-calling a blocked tool (each attempt with new arguments)
// never triggers the args-keyed spiral detector. Once the denial streak crosses
// the limit, inject a targeted "stop using this tool" nag and raise the sampling
// temperature for this turn to break the rut. One-shot per streak (re-armed on
// any allowed tool call); skipped on the tools-disabled finalization turn where
// no tools run.
func (s *runSession) injectGuardrailBlockedNag(history *[]proxy.Message) {
	if s.finalize.textOnlyNextTurn || s.guardrail.nagSent || s.guardrail.blockStreak < guardrailBlockStreakLimit {
		return
	}
	s.guardrail.nagSent = true
	s.guardrail.tempEscalation += recoveryTempStep
	if s.guardrail.tempEscalation > maxRecoveryTemp {
		s.guardrail.tempEscalation = maxRecoveryTemp
	}
	tool := s.guardrail.blockedTool
	if tool == "" {
		tool = "that tool"
	}
	*history = append(*history, proxy.Message{
		Role:    proxy.UserRole,
		Content: fmt.Sprintf(prompts.GuardrailBlockedNagPrompt, tool),
	})
	s.agent.notifyGuardrailLoopBlocked(tool)
	s.agent.deps.Logger.Warn("guardrail-blocked tool loop: nagging model to switch tools",
		"tool", tool, "streak", s.guardrail.blockStreak, "temp", s.guardrail.tempEscalation)
}

// normalizeToolCalls validates each parsed tool call and drops duplicates within
// the turn. A validation failure clears the turn's tool calls and returns the
// ParseError so the caller escalates instead of executing a malformed call.
// priorErr is returned unchanged when the turn parsed no tool calls — a parse
// error with zero calls is the caller's to report.
func normalizeToolCalls(turnMsg *proxy.Message, toolsList []proxy.Tool, priorErr *proxy.ParseError) *proxy.ParseError {
	if len(turnMsg.ToolCalls) == 0 {
		return priorErr
	}
	var parseErr *proxy.ParseError
	for _, tc := range turnMsg.ToolCalls {
		if valErr := proxy.ValidateToolCall(tc, toolsList); valErr != nil {
			if pe, ok := valErr.(*proxy.ParseError); ok {
				parseErr = pe
			}
			break
		}
	}
	if parseErr != nil {
		parseErr.XMLFound = true
		turnMsg.ToolCalls = nil
		if len(turnMsg.Content) > sessionTruncationFeedbackLen && failures.IsTruncationError(parseErr.JSONError) {
			turnMsg.Content = "[Large response truncated — see next message for guidance.]"
		}
		return parseErr
	}

	uniqueCalls := make([]proxy.ToolCall, 0, len(turnMsg.ToolCalls))
	seenInTurn := make(map[string]bool)
	for _, tc := range turnMsg.ToolCalls {
		callKey := tc.Function.Name + ":" + tc.Function.Arguments
		if !seenInTurn[callKey] {
			seenInTurn[callKey] = true
			uniqueCalls = append(uniqueCalls, tc)
		}
	}
	turnMsg.ToolCalls = uniqueCalls
	return nil
}

func (s *runSession) handleNoToolCalls(
	turnMsg proxy.Message,
	parseErr *proxy.ParseError,
	toolsList []proxy.Tool,
) (string, bool, error) {
	if len(s.history) == 0 || s.history[len(s.history)-1].Content != turnMsg.Content {
		s.history = append(s.history, turnMsg)
		s.agent.notify(EventMessage, turnMsg)
	}

	if s.agent.isPrematureTermination(turnMsg, s.history) {
		s.agent.deps.Logger.Warn("premature termination detected", "step", s.steps)
		return turnMsg.Content, true, nil
	}

	if parseErr != nil {
		reply, done := s.handleParseErrorFeedback(parseErr, toolsList, turnMsg.Content)
		if done {
			return reply, true, nil
		}
	}

	if len(toolsList) == 0 && strings.TrimSpace(turnMsg.Content) != "" {
		return turnMsg.Content, true, nil
	}

	// Genuinely no content: empty turn, possibly after tool results.
	// Check content-with-tools fallback first — the model may have
	// written its answer alongside the previous tool calls.
	if s.prompt.lastContentWithTools != "" {
		content := s.prompt.lastContentWithTools
		s.prompt.lastContentWithTools = ""
		s.agent.deps.Logger.Info("using content-with-tools fallback as final answer",
			"chars", len(content))
		return content, true, nil
	}

	// Empty-turn recovery ladder (model-agnostic, bounded, re-arming).
	// A model that returns an empty turn after doing work is nudged, then
	// forced into one tools-disabled finalization turn, then terminated with
	// the best answer available. The nudge counter is cleared on every
	// successful tool turn (resetParseErrorState), so this re-arms.

	// (1) Re-armed nudge: inject the nag prompt up to postToolNudgeMax times.
	if s.recovery.postToolNudgeCount < postToolNudgeMax {
		s.recovery.postToolNudgeCount++
		s.history = append(s.history, proxy.Message{
			Role:    proxy.UserRole,
			Content: s.emptyTurnNag(),
		})
		s.agent.deps.Logger.Warn("no tool calls - re-arming nudge",
			"step", s.steps, "nudge", s.recovery.postToolNudgeCount)
		return "", false, nil
	}

	// (2) Deterministic finalization: force ONE text-only turn (tools disabled).
	// Delegated to finalizeReport — the shared primitive plan-execute also uses —
	// so the two completion paths cannot drift. finalizeAttempts is exhausted →
	// step (3) terminal. Exactly one finalization turn — no loop.
	if s.finalize.finalizeAttempts < 1 {
		report, err := s.finalizeReport(s.ctx)
		if err != nil {
			return "", false, err
		}
		return report, true, nil
	}

	// (3) Terminal: best real answer we have, or an honest empty note.
	if content := s.bestAvailableAnswer(); content != "" {
		return content, true, nil
	}
	return "", true, nil
}

// handleParseErrorFeedback handles the parse-error branch of handleNoToolCalls.
// When XMLFound is false and the message has substantive content, it trusts the
// model's completion. Otherwise, it injects parse-error guidance feedback.
func (s *runSession) handleParseErrorFeedback(parseErr *proxy.ParseError, toolsList []proxy.Tool, content string) (string, bool) {
	if !parseErr.XMLFound && strings.TrimSpace(content) != "" {
		// A turn ending on a bare ReAct Action marker line is a truncated
		// tool-call attempt — never trust it as a completion.
		if !endsWithBareActionMarker(content) {
			return content, true
		}
	}
	if len(toolsList) == 0 {
		return "", true
	}
	s.recovery.totalErrorStreak++
	if s.recovery.totalErrorStreak >= sessionModelCompatNotifyAfter && !s.recovery.modelCompatNotified {
		s.recovery.modelCompatNotified = true
		s.agent.notifyModelCompatWarning(s.agent.config.UseNativeTools)
	}
	availableNames := proxy.AvailableToolNames(toolsList)
	feedback := parseErr.Feedback(availableNames)
	s.agent.deps.Logger.Debug("injecting parse-error feedback", "error", parseErr.Error(), "feedback", feedback)
	s.history = append(s.history, proxy.Message{
		Role:    proxy.UserRole,
		Content: feedback,
	})
	return "", false
}

// cutOffToolCall reports a turn that ended on the output or context cap with a call whose arguments are not JSON: the
// model was writing the call when it ran out of room. A cut-off write that carries enough content is not one: the salvage in
// processToolCalls recovers it as the report (trySalvageWriteContent).
func cutOffToolCall(turn proxy.Message) bool {
	if turn.FinishReason != "length" {
		return false
	}
	cut := false
	for _, tc := range turn.ToolCalls {
		if trySalvageWriteContent(tc) != "" {
			return false
		}
		if strings.TrimSpace(tc.Function.Arguments) != "" && !json.Valid([]byte(tc.Function.Arguments)) {
			cut = true
		}
	}
	return cut
}
