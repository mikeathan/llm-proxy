// agent_events.go — Agent event types, Observer, event notification methods,
// GuardrailDecisionCallback, and lifecycle events for UI progress reporting.
package assistant

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"sync/atomic"
	"time"

	stacksdk "llm-proxy-stacks/sdk"

	"llm-proxy/internal/core/proxy"
	"llm-proxy/models"
)

// eventIDCounter is a process-global monotonic counter for AgentEvent IDs.
// Using a single shared counter (instead of a per-Agent field) guarantees IDs
// stay unique across concurrently running agents; a per-Agent counter would let
// two runs produce colliding IDs while still avoiding per-event UUID allocation.
var eventIDCounter atomic.Uint64

type AgentEventType string

const (
	EventStepStart            AgentEventType = "step_start"
	EventMessage              AgentEventType = "message"
	EventToolCall             AgentEventType = "tool_call"
	EventToolResult           AgentEventType = "tool_result"
	EventGuardrailViolation   AgentEventType = "guardrail_violation"
	EventGuardrailBlocked     AgentEventType = "guardrail_blocked"
	EventGuardrailInvalidated AgentEventType = "guardrail_invalidated"
	// EventSetupNeeded offers the owner a button for something a tool refused until they grant it (SetupNeededPayload). Only an
	// attended web chat gets it; the owner's own click, with the passphrase, is the only thing that widens anything.
	EventSetupNeeded AgentEventType = "setup_needed"
	// EventDraftReady offers the owner a checked draft of an automation to save (DraftReadyPayload). Only an attended web chat gets it.
	EventDraftReady AgentEventType = "draft_ready"
	// EventToolCard offers the owner a card a stack's tool asked for (ToolCardPayload), such as a panel draft. Only an attended web chat
	// gets it; the screen draws only the kinds it knows.
	EventToolCard AgentEventType = "tool_card"
	// EventNextSteps offers the owner follow-ups after an attended web chat is answered (NextStepsPayload, ADR-0095).
	EventNextSteps  AgentEventType = "next_steps"
	EventError      AgentEventType = "error"
	EventReasoning  AgentEventType = "reasoning"
	EventToolStream AgentEventType = "tool_stream"
	EventLifecycle  AgentEventType = "lifecycle"
	EventUpstream   AgentEventType = "upstream"
	// EventSubagent is one coarse step of a delegated sub-agent (SubagentEvent), nested under the parent's turn. It is
	// none of the types a chat checkpoints or counts as a step, so a child never lands in the parent's saved history.
	EventSubagent AgentEventType = "subagent"
)

// IsSnapshot reports whether events of this type carry the full text streamed
// so far rather than a delta, so a newer one supersedes an older one.
func (t AgentEventType) IsSnapshot() bool {
	return t == EventReasoning || t == EventToolStream
}

// SupersedesSnapshot reports whether next is a newer snapshot of the same
// stream as prev: both are snapshot events of one type with string payloads
// (the text so far) for one conversation, with no other event between them (a
// step, tool call or message always separates two model requests). Events
// without a conversation id (automation runs share a workspace and carry none)
// or with a structured payload are never merged: nothing says they belong to one
// stream. The replay buffer, the run's event file and the in-memory run log all
// keep only the newest snapshot of a stream.
func SupersedesSnapshot(prev, next AgentEvent) bool {
	if !next.Type.IsSnapshot() || prev.Type != next.Type || next.ConversationID == "" || prev.ConversationID != next.ConversationID {
		return false
	}
	_, prevText := prev.Payload.(string)
	_, nextText := next.Payload.(string)
	return prevText && nextText
}

// EventChannel isolates event streams by producer so a frontend subscriber
// only receives events for the mode it is viewing. Assistant chat and
// automation runs share one per-workspace SSE topic; the channel discriminator
// lets the EventBus route each event to the correct subscriber set and lets the
// SSE handler serve a single channel per connection.
type EventChannel string

const (
	// ChannelAssistant is the assistant chat event stream.
	ChannelAssistant EventChannel = "assistant"
	// ChannelAutomation is the automation run event stream. Events of a run carry
	// the automation's name and are routed to AutomationStream(name); the bare
	// channel only holds an event published without one.
	ChannelAutomation EventChannel = "automation"
)

// AutomationStream is the stream one automation's events are routed to. Streams
// are per automation because a workspace runs several (the heartbeat among them):
// a console must only ever show the run of the automation it belongs to.
func AutomationStream(automation string) EventChannel {
	return EventChannel(string(ChannelAutomation) + ":" + automation)
}

// Lifecycle phase constants for the AgentEvent lifecycle payload.
// Used to communicate session state changes to the frontend via SSE.
const (
	PhaseSessionStarted  = "session_started"
	PhaseSessionProgress = "session_progress"
	// PhaseSessionCompleted fires when a task completes — the model responds to
	// a tool result with a final assistant message and stops calling tools.
	PhaseSessionCompleted = "session_completed"
	// PhaseAgentThinking is emitted at the start of every LLM call to signal the
	// UI that the agent is working (reasoning compute or pre-token wait) before
	// any response content arrives. It carries NO content — the frontend shows a
	// neutral "thinking…" status, never fabricated reasoning text.
	PhaseAgentThinking = "agent_thinking"
	// PhaseStillThinking is emitted periodically while a call is still running
	// but has not advanced (silent-stall liveness). It carries NO content — a
	// payload of {elapsed} only. agent_thinking remains one-shot; this phase
	// repeats on the heartbeat cadence while the stall persists.
	PhaseStillThinking = "still_thinking"
)

// User-facing status message constants. Emitted as EventMessage payloads (Role
// "system") so the assistant panel shows progress during otherwise-silent
// phases. Centralized here — the single home for this UI status/emoji copy.
const (
	// MsgGeneratingPlan is shown while the plan-and-execute strategy runs its
	// synchronous pre-loop plan-generation LLM call.
	MsgGeneratingPlan = "🧠 Generating execution plan…"
	// MsgGuardrailLoopBlocked is shown when the guardrail-blocked tool loop
	// guard stops a model from hammering a denied tool (tool name is %s).
	MsgGuardrailLoopBlocked = "⚠️ %s keeps being blocked. Stopping retries — switch tools or finalize."
	// MsgAgentThinking is the liveness status shown before the first token of a
	// call arrives.
	MsgAgentThinking = "🤖 Agent is thinking..."
	// MsgUnreadableToolCall is the final answer when the model's last reply was a
	// tool call the assistant could not read and nothing else is worth showing.
	MsgUnreadableToolCall = "The model replied with a tool call the assistant could not read, so this run did not finish. " +
		"Try again, or pick another model. If it keeps happening with this model, set its tool call format to native: Models, Edit, then Tool format."
	// MsgFallbackWarning is shown when the selected model cannot call tools and
	// the run drops to fallback mode (%s = the underlying error).
	MsgFallbackWarning = "⚠️ WARNING: The selected model does not support tool calling. Fallback mode engaged (tools disabled). %s"
	// MsgToolWarning is a non-fatal tool failure (e.g. a delivery connector
	// being down): %s = tool name, %s = reason. The run continues.
	MsgToolWarning = "⚠️ TOOL WARNING: %s failed: %s (run continues)."
	// MsgPrefillDisabled is shown once when the server rejects the assistant
	// prefill because thinking mode is active.
	MsgPrefillDisabled = "⚙️ Response prefill was disabled — the model rejected the prefill (thinking mode active on the server). For faster execution, set `prefill: false` on this model."
	// MsgModelCompatWarning is shown when the model keeps emitting invalid tool
	// calls (%s = the alternative `tool_call_format` value to suggest).
	MsgModelCompatWarning = "⚠️ The model is not generating valid tool calls after multiple attempts. Try setting `tool_call_format: \"%s\"` for this model."
	// MsgExecutionComplete is published when an automation run finishes; the
	// webhook monitor matches on it to fetch the run output.
	MsgExecutionComplete = "✔ Execution complete."
)

type AgentEvent struct {
	ID             string         `json:"id"`
	Type           AgentEventType `json:"type"`
	Channel        EventChannel   `json:"channel"`              // producer stream: assistant | automation
	ConversationID string         `json:"conversation_id"`      // assistant session id (empty for automation)
	Automation     string         `json:"automation,omitempty"` // automation that produced it (automation channel only)
	Payload        any            `json:"payload"`
	Timestamp      time.Time      `json:"timestamp"`
}

// GuardrailBlockedPayload is sent with EventGuardrailBlocked when the agent
// pauses and waits for user approval.
type GuardrailBlockedPayload struct {
	DecisionID  string `json:"decision_id"`
	Tool        string `json:"tool"`
	Args        string `json:"args"`
	Reason      string `json:"reason"`
	Category    string `json:"category"` // "terminal", "filesystem", "network", "search", "communication"
	WorkspaceID string `json:"workspace_id"`
	// Remember is what "Allow and remember" would change, in words (one line per
	// change). Empty when there is nothing to remember; RememberReason then says why.
	// Both come from the plan the save applies, so the prompt matches the save.
	Remember       []string `json:"remember,omitempty"`
	RememberReason string   `json:"remember_reason,omitempty"`
}

// SetupNeededPayload is sent with EventSetupNeeded. Every field comes from the tool's typed refusal (models.SetupNeeded), never from text the
// model wrote; Target is a canonical block, or empty when the request named nothing that could be added. A refusal that names several
// blocks is several events.
type SetupNeededPayload struct {
	Kind   string `json:"kind"`
	Target string `json:"target,omitempty"`
	// Mode is what a folder card asks for ("read" or "write"); empty for a scan range.
	Mode        string `json:"mode,omitempty"`
	WorkspaceID string `json:"workspace_id"`
}

// DraftReadyPayload is sent with EventDraftReady. It is the draft_setup tool's checked draft, never text the model wrote around it; the
// card's Save goes through the same route as the Automations page.
type DraftReadyPayload struct {
	models.SetupDraft
	WorkspaceID string `json:"workspace_id"`
}

// ToolCardPayload is sent with EventToolCard: the kind and the data the stack's tool checked, never text the model wrote around them.
type ToolCardPayload struct {
	Kind        string          `json:"kind"`
	Data        json.RawMessage `json:"data"`
	WorkspaceID string          `json:"workspace_id"`
}

// NextStepsPayload is sent with EventNextSteps after an attended chat is answered: steps the code wrote from the model's checked picks
// (ADR-0095), never text the model wrote. Pending is the first of the two events a pick sends, when it starts: the chat shows that steps
// are coming. The second always follows, with the steps or none, so the wait always ends.
type NextStepsPayload struct {
	Steps       []models.NextStep `json:"steps"`
	Pending     bool              `json:"pending,omitempty"`
	WorkspaceID string            `json:"workspace_id"`
}

// GuardrailDecision is the user's response to a guardrail block.
type GuardrailDecision struct {
	Allow   bool `json:"allow"`   // false = cancel this tool call
	Persist bool `json:"persist"` // update workspace override so future calls pass
}

// GuardrailInvalidatedPayload is sent when a pending guardrail decision is
// auto-resolved (context cancelled, e.g. automation stopped).  The frontend
// uses decision_id to clear the matching approval prompt.
type GuardrailInvalidatedPayload struct {
	DecisionID string `json:"decision_id"`
	Reason     string `json:"reason"` // "context_cancelled"
}

// Upstream notice values the UI keys on (frontend UpstreamEventPayload): one source for every publisher.
const (
	UpstreamEventRetry          = "retry"
	UpstreamReasonModelStarting = "model_starting"
)

// UpstreamEventPayload describes a transient upstream LLM failure that is being
// retried. It is observational: the retry/backoff policy is unchanged, and the
// UI uses this to surface a live "retrying…" notice instead of silent stalls.
type UpstreamEventPayload struct {
	Event       string `json:"event"`                // "retry"
	Reason      string `json:"reason"`               // "transport" | "status" | "model_starting" | "model_busy"
	Attempt     int    `json:"attempt"`              // 1-based attempt being retried
	MaxAttempts int    `json:"max_attempts"`         // total attempts (incl. first)
	Error       string `json:"error,omitempty"`      // transport error text
	ErrClass    string `json:"err_class,omitempty"`  // transport error bucket ("connection-closed", "timeout", "tls", ...)
	Status      int    `json:"status,omitempty"`     // upstream HTTP status
	ElapsedMs   int64  `json:"elapsed_ms,omitempty"` // time since this LLM call started
}

// GuardrailDecisionCallback is called by the agent when a guardrail blocks a
// tool call. The agent blocks until the callback returns. The callback should
// respect ctx cancellation to avoid hanging during shutdown.
type GuardrailDecisionCallback func(ctx context.Context, payload GuardrailBlockedPayload) (GuardrailDecision, error)

type Observer func(AgentEvent)

func (a *Agent) notify(t AgentEventType, payload any) {
	if a.deps.Observer != nil {
		a.deps.Observer(AgentEvent{
			ID:             strconv.FormatUint(eventIDCounter.Add(1), 10),
			Type:           t,
			Channel:        a.config.Channel,
			ConversationID: a.config.ConversationID,
			Payload:        payload,
			Timestamp:      time.Now(),
		})
	}
}

// Named Notification Wrappers

// notifySystem emits a plain system-role message event — the shared shape of
// the informational notifications below.
func (a *Agent) notifySystem(content string) {
	a.notify(EventMessage, proxy.Message{Role: "system", Content: content})
}

// notifySystemf renders a Msg* copy constant with its arguments and emits it as
// a system-role message. Callers pass a Msg* const as format, never a literal.
func (a *Agent) notifySystemf(format string, args ...any) {
	a.notifySystem(fmt.Sprintf(format, args...))
}

func (a *Agent) notifyStepStart(step int) {
	a.notify(EventStepStart, map[string]int{"step": step})
}

// noteSetupNeeded offers the owner the card for a refusal only they can fix. Only an attended web chat gets it: an unattended run and a
// connector chat have nobody to click, and keep the plain refusal text. The same block is offered once per run.
// It reports whether the owner has a card for it (now or earlier in the run), so the refusal the model reads can say so.
func (a *Agent) noteSetupNeeded(ctx context.Context, err error) bool {
	var need *models.SetupNeeded
	if !errors.As(err, &need) || !a.attendedWebChat(ctx) {
		return false
	}
	targets := need.Targets
	if len(targets) == 0 {
		targets = []string{""}
	}
	for _, target := range targets {
		if _, offered := a.setupOffered.LoadOrStore(string(need.Kind)+" "+string(need.Mode)+" "+target, true); offered {
			continue
		}
		a.notify(EventSetupNeeded, SetupNeededPayload{Kind: string(need.Kind), Target: target, Mode: string(need.Mode), WorkspaceID: a.config.WorkspaceID})
	}
	return true
}

// noteDraft offers the owner the card for a draft the tool built. It follows noteSetupNeeded's rule: an unattended run, a connector chat
// and a non-web channel have nobody to click and send nothing.
// It reports whether a card was sent, so the text the model reads can say the owner has a Save button.
func (a *Agent) noteDraft(ctx context.Context, d models.SetupDraft) bool {
	if !a.attendedWebChat(ctx) {
		return false
	}
	a.notify(EventDraftReady, DraftReadyPayload{SetupDraft: d, WorkspaceID: a.config.WorkspaceID})
	return true
}

// draftCardNote is added to the model's text when the owner has a card: without it the model sends them to the Automations page.
const draftCardNote = "\nThe owner has a Save button for this draft on a card in this chat; you cannot press it."

// offerDraft is the tool result the model reads. A draft_setup result also becomes the owner's card (noteDraft); the model gets only the
// text, never the structure, and a failed call is passed through as it is.
func (a *Agent) offerDraft(ctx context.Context, result any, err error) any {
	draft, ok := result.(models.DraftResult)
	if !ok || err != nil {
		return result
	}
	if a.noteDraft(ctx, draft.Draft) {
		return draft.Text + draftCardNote
	}
	return draft.Text
}

// toolCardNote is added to the model's text when the owner has the card. The last part is there because a small model otherwise saved "User has a dashboard
// panel ..." of a panel nobody had added, and later chats read it (4 of 8 chats, LFM2.5 24B, 2026-12-23).
const toolCardNote = "\nThe owner has this on a card in this chat, with its own buttons; you cannot press them. The chat keeps the card, so there is nothing to save to memory."

// offerCard is the tool result the model reads for a stack tool that asked for a card: the card goes to the owner of an attended web chat,
// and the model gets only the text. Any other result, and a failed call, passes through as it is.
func (a *Agent) offerCard(ctx context.Context, result any, err error) any {
	card, ok := result.(models.ToolCardResult)
	if !ok || err != nil {
		return result
	}
	if !a.attendedWebChat(ctx) || card.Kind == stacksdk.DraftReplyCard { // a reply is told by the run's end, not drawn (finishDraft)
		return card.Text
	}
	a.notify(EventToolCard, ToolCardPayload{Kind: card.Kind, Data: card.Data, WorkspaceID: a.config.WorkspaceID})
	return card.Text + toolCardNote
}

// attendedWebChat reports whether someone is watching this run in the web chat and can press a button: not an unattended run, not a
// connector chat, not another channel.
func (a *Agent) attendedWebChat(ctx context.Context) bool {
	return a.config.Channel == ChannelAssistant && !models.IsUnattendedRun(ctx) && models.OriginConnector(ctx) == ""
}

// resetSetupOffered forgets the cards offered, at the start of a run (beside the tool-failure state), so a later run offers its own.
func (a *Agent) resetSetupOffered() {
	a.setupOffered.Range(func(k, _ any) bool { a.setupOffered.Delete(k); return true })
}

func (a *Agent) notifyToolCall(tc proxy.ToolCall) {
	a.notify(EventToolCall, tc)
}

func (a *Agent) notifyToolResult(id, name string, result any) {
	a.notify(EventToolResult, map[string]any{"id": id, "name": name, "result": result})
}

func (a *Agent) notifyGuardrailViolation(tool string, err error) {
	a.notify(EventGuardrailViolation, map[string]string{
		"tool":  tool,
		"error": err.Error(),
	})
}

// notifyUpstream surfaces a transient upstream retry to the UI. It maps a
// proxy.RetryInfo to the UpstreamEventPayload wire shape and is invoked from
// the retry observer wired in Agent.Execute. It never blocks the retry loop.
func (a *Agent) notifyUpstream(info proxy.RetryInfo) {
	payload := UpstreamEventPayload{
		Event:       UpstreamEventRetry,
		Attempt:     info.Attempt,
		MaxAttempts: info.MaxAttempts,
		ElapsedMs:   info.ElapsedMs,
	}
	if info.Reason == proxy.RetryReasonStatus {
		payload.Reason = "status"
		payload.Status = info.Status
	} else if info.Reason == proxy.RetryReasonModelStarting {
		// The upstream model is still loading — the proxy polls until it is
		// ready. Distinct reason so the UI can explain it instead of showing a
		// generic transport error.
		payload.Reason = UpstreamReasonModelStarting
		payload.Status = info.Status
	} else if info.Reason == proxy.RetryReasonModelBusy {
		// The upstream proxy refused to switch the local model because a run is
		// using it — deliberate, with its own explanation. The UI names the
		// situation instead of showing a generic upstream failure.
		payload.Reason = "model_busy"
		payload.Status = info.Status
		payload.Error = info.Error
	} else {
		payload.Reason = "transport"
		payload.Error = info.Error
		payload.ErrClass = info.ErrClass
	}
	a.notify(EventUpstream, payload)
}

// notifyLifecycle emits a structured lifecycle event to the UI so the user
// sees what phase the agent is in: thinking, stuck_detected, fallback_started,
// fallback_waiting, fallback_completed, etc.
func (a *Agent) notifyLifecycle(phase string, extra map[string]any) {
	payload := map[string]any{"phase": phase}
	for k, v := range extra {
		payload[k] = v
	}
	a.notify(EventLifecycle, payload)
}

// notifyAgentThinking signals the UI that the agent has begun an LLM call and is
// working (reasoning compute / pre-token wait) before any response content
// arrives. It carries NO content — the frontend shows a neutral "thinking…"
// status, never fabricated reasoning text. Emitted once per call so even opaque
// providers (no readable reasoning stream) get a working indicator.
func (a *Agent) notifyAgentThinking() {
	a.notifyLifecycle(PhaseAgentThinking, map[string]any{})
}

func (a *Agent) notifyModelCompatWarning(useNativeTools bool) {
	suggest := "xml"
	if !useNativeTools {
		suggest = "native"
	}
	a.notifySystemf(MsgModelCompatWarning, suggest)
}

// notifyGuardrailLoopBlocked surfaces the guardrail-blocked tool loop guard to
// the UI (status copy centralized in this file's const block).
func (a *Agent) notifyGuardrailLoopBlocked(tool string) {
	a.notifySystemf(MsgGuardrailLoopBlocked, tool)
}
