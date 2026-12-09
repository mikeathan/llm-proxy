import { ref, type Ref } from 'vue'
import type { AssistantMessage, HelperProgress, Segment } from '../../types/assistant'
import { LIFECYCLE_PHASES, type AgentEvent, type SubagentEvent, type UpstreamEventPayload } from '../../types/dispatcher'
import { describeToolStep } from '../assistant/toolSteps'
import { getToolCallPayload, getToolResPayload, getViolationPayload } from '../dispatcher'
import type { InsetPhase } from '../../types/inset'
import type { MessageBuilderOptions } from '../../types/message'
import { MODEL_BUSY_NOTICE, MODEL_STARTING_NOTICE, STUCK_RESTART_NOTICE, TRANSPORT_ERROR_LABEL, UPSTREAM_RETRYING_TEMPLATE } from '../../constants/labels'
import { LENGTH_CONTINUATION_PREFIX } from './turnGrouper'

// Tool-call markup patterns, hoisted to module scope: stripToolCallXml runs on
// every stream event (10–100/sec during a stream) and the finalize guard on
// every message event, so the regexes are created once instead of per call.
const EMPTY_TOOL_CALL_RE = /<tool_call>\s*<\/tool_call>/gi
const EMPTY_TOOL_RESULT_RE = /<tool_result>\s*<\/tool_result>/gi
const TOOL_CALL_MARKUP_RE = /<tool_call|\[TOOL_CALLS\]/i

// The tool whose step a sub-agent's progress nests under.
const DELEGATE_TOOL = 'delegate_task'
const HELPER_END_STATUSES: readonly HelperProgress['status'][] = ['done', 'busy', 'refused', 'failed', 'stopped']

// A content-only message whose content is tool-call markup — a malformed or
// failed <tool_call> attempt streamed as visible text (the backend cuts this
// from the live stream via FilterStreamingMarkup, but message/lifecycle
// payloads carry the full content) — is NOT a final answer. Finalizing on it
// would render raw JSON as the result and suppress the real answer (observed:
// Qwen3.6-35B-A3B emitting <tool_call>{"list_directory", {"path": "."}}).
function containsToolCallMarkup(content: string): boolean {
  return TOOL_CALL_MARKUP_RE.test(content)
}

function stripToolCallXml(text: string): string {
  return text
    .replace(EMPTY_TOOL_CALL_RE, '')
    .replace(EMPTY_TOOL_RESULT_RE, '')
    .trim()
}

function safeParseArgs(raw: string): string {
  try {
    const parsed = JSON.parse(raw)
    return JSON.stringify(parsed)
  } catch {
    return raw
  }
}

// upstreamRetryMessage formats the inline "retrying" notice from an upstream
// retry event. A model still starting upstream is polled (not a bounded
// retry), so it is explained as such instead of showing a "(1/0)" attempt
// chip. All copy comes from constants/labels.ts — no inline strings.
function upstreamRetryMessage(p: UpstreamEventPayload): string {
  if (p?.reason === 'model_starting') {
    return MODEL_STARTING_NOTICE
  }
  if (p?.reason === 'model_busy') {
    // A remote proxy refused the switch because a run holds the model. The
    // server's explanation is already a complete, human sentence — show it as-is
    // rather than wrapping it in a second "model in use" prefix.
    return p.error || MODEL_BUSY_NOTICE
  }
  const attempt = p?.attempt ?? 0
  const max = p?.max_attempts ?? 0
  const reason = p?.reason === 'status'
    ? `status ${p.status ?? ''}`
    : (p?.err_class ? `${p.err_class}: ${p.error ?? TRANSPORT_ERROR_LABEL}` : (p?.error ?? TRANSPORT_ERROR_LABEL))
  return UPSTREAM_RETRYING_TEMPLATE
    .replace('{attempt}', String(attempt))
    .replace('{max}', String(max))
    .replace('{reason}', reason)
}

// Adaptive streaming-flush cadence. Each flush re-runs markdown on the ENTIRE
// accumulated live reasoning and swaps its DOM subtree, so the per-flush cost
// grows with the reasoning length (O(n²) over a phase). Short reasoning keeps
// the tight 100ms interval for a responsive stream; as the text grows the
// interval widens toward 250ms, cutting flush frequency ~2.5x exactly where
// the re-parse cost is highest. Pure + O(1), so it stays trivially testable.
const FLUSH_INTERVAL_MIN_MS = 100
const FLUSH_INTERVAL_MAX_MS = 250
const FLUSH_INTERVAL_RAMP_CHARS = 4000

function flushIntervalMs(textLength: number): number {
  const ramp = Math.min(textLength / FLUSH_INTERVAL_RAMP_CHARS, 1)
  return Math.round(
    FLUSH_INTERVAL_MIN_MS + (FLUSH_INTERVAL_MAX_MS - FLUSH_INTERVAL_MIN_MS) * ramp,
  )
}

export function useMessageBuilder(
  messages: Ref<AssistantMessage[]>,
  options: MessageBuilderOptions = {},
) {
  const opts = { source: 'chat' as const, finalizeOn: 'explicit' as const, ...options }
  let finalized = false
  let lastReply = ''

  let assistantIdx: number | null = null
  let lastClean = ''
  let reasoningBuffer = ''
  let reasoningCommitted = ''
  let currentToolArgs = ''
  let inReasoningPhase = false

  const streaming = ref(false)
  const thinking = ref(false)
  const liveReasoning = ref('')
  const paused = ref(false)
  const phase = ref<InsetPhase>('idle')
  // modelBusy carries the server's explanation when a local model is held by
  // another run. The chat surfaces a Wait / Cancel prompt for it; it is cleared
  // as soon as the stream resumes (the model freed) or the run ends.
  const modelBusy = ref<string | null>(null)
  const dismissModelBusy = () => { modelBusy.value = null }
  let pauseTimer: ReturnType<typeof setTimeout> | null = null

  // Streaming flush throttle. tool_stream events arrive every 10–50ms; each
  // one that touched liveReasoning.value + forceUpdate() triggered a full
  // markdown re-parse and template re-render. We buffer the text and flush at
  // most once per interval, using the adaptive cadence (flushIntervalMs): 100ms
  // for short reasoning, widening to 250ms as the text grows so the O(n²)
  // markdown re-parse + DOM swap of the live block stays bounded. The flush
  // ONLY updates the liveReasoning ref — it deliberately does NOT replace the
  // message object (no forceUpdate). That keeps the turns computed frozen during
  // pure text streaming, so committed turns never re-render or re-parse markdown
  // (the memoized-list pattern ChatGPT/Gemini use). forceUpdate() runs only on
  // segment mutations (tool_call/tool_result/commitReasoning/guardrail), where
  // the turn genuinely changes. All branch logic (reasoningBuffer,
  // commitReasoning, lastClean) stays immediate — only the reactive mirror is
  // deferred.
  let pendingText = ''
  let flushTimer: ReturnType<typeof setTimeout> | null = null

  function scheduleFlush(text: string) {
    pendingText = text
    if (flushTimer) return
    flushTimer = setTimeout(flushLiveReasoning, flushIntervalMs(pendingText.length))
  }

  function flushLiveReasoning() {
    flushTimer = null
    liveReasoning.value = pendingText
  }

  function clearPendingFlush() {
    if (flushTimer) {
      clearTimeout(flushTimer)
      flushTimer = null
    }
    pendingText = ''
  }

  // Transition helper — idempotent: re-setting the same phase is a no-op, and
  // transitions never move backward (done is terminal until reset()).
  function setPhase(next: InsetPhase) {
    if (phase.value === 'done') return
    if (phase.value === next) return
    phase.value = next
  }

  function resetPauseTimer() {
    if (pauseTimer) clearTimeout(pauseTimer)
    pauseTimer = setTimeout(() => { paused.value = true }, 200)
  }

  // Find the index where a new assistant message should be inserted.
  // Normal (fresh session): messages are [system, user], so the slot
  // is right after the last user message = end of array.
  //
  // Loaded history: session loaded mid-run already has completed
  // assistant + tool turns after the user message.  Inserting at
  // the user boundary would place new live events before existing
  // turns, scrambling the order.  Instead, append at the end.
  function findAssistantSlot(): number {
    for (let i = messages.value.length - 1; i >= 0; i--) {
      if (messages.value[i]?.role === 'user') {
        const candidate = i + 1
        if (candidate < messages.value.length) {
          return messages.value.length
        }
        return candidate
      }
    }
    return messages.value.length
  }

  function assistantMessage(): AssistantMessage | undefined {
    if (assistantIdx === null) return undefined
    if (assistantIdx >= messages.value.length) return undefined
    return messages.value[assistantIdx]
  }

  function getSegments(): Segment[] {
    const m = assistantMessage()
    if (!m) return []
    if (!m.segments) m.segments = []
    return m.segments
  }

  function ensureAssistant(): AssistantMessage {
    if (assistantMessage()) return assistantMessage()!
    assistantIdx = findAssistantSlot()
    const newMsg: AssistantMessage = {
      role: 'assistant',
      content: '',
      segments: [],
    }
    messages.value.splice(assistantIdx, 0, newMsg)
    return newMsg
  }

  function commitReasoning() {
    if (reasoningBuffer) {
      reasoningCommitted = reasoningCommitted
        ? reasoningCommitted + '\n\n' + reasoningBuffer
        : reasoningBuffer
      const segments = getSegments()
      segments.push({ kind: 'reasoning', text: reasoningBuffer })
      reasoningBuffer = ''
      clearPendingFlush()
      liveReasoning.value = ''
    }
  }

  function forceUpdate() {
    const idx = assistantIdx
    if (idx !== null && idx < messages.value.length) {
      messages.value[idx] = { ...messages.value[idx] } as AssistantMessage
    }
  }

  // Mark every pending upstream notice as resolved. Called when the stream
  // resumes (tool_stream/reasoning) after a retry so a recovered retry reads as
  // resolved rather than leaving a stale "retrying…" chip. Resolves ALL pending
  // notices — a turn may stack several sequential retries before recovery.
  function resolvePendingNotices() {
    // A busy wait ends the same way a retry does: the stream resumes (or the run
    // fails). Either way the Wait / Cancel prompt is moot.
    modelBusy.value = null
    const segments = getSegments()
    let changed = false
    for (let i = 0; i < segments.length; i++) {
      const seg = segments[i]
      if (seg && seg.kind === 'notice' && seg.status === 'pending') {
        segments[i] = { ...seg, status: 'resolved' }
        changed = true
      }
    }
    if (changed) forceUpdate()
  }

  // Surface a transient upstream LLM failure (currently being retried) as an
  // inline notice so the user sees why the turn is paused instead of a silent
  // stall. Observational only — the retry is still running, so we deliberately
  // do NOT touch phase/streaming/thinking flags.
  function handleUpstreamNotice(p: UpstreamEventPayload) {
    ensureAssistant()
    const message = upstreamRetryMessage(p)
    // A residency refusal is actionable, not just informational: the client is
    // waiting for another run to free the local model. Surface it as a Wait /
    // Cancel prompt in addition to the inline retry chip.
    if (p?.reason === 'model_busy') {
      modelBusy.value = message
    }
    const segments = getSegments()
    const last = segments[segments.length - 1]
    if (last && last.kind === 'notice' && last.status === 'pending') {
      // Collapse consecutive retries into the existing notice so a long retry
      // storm doesn't stack an unbounded run of identical chips.
      segments[segments.length - 1] = { ...last, message }
      forceUpdate()
      return
    }
    segments.push({ kind: 'notice', message, status: 'pending' })
    forceUpdate()
  }

  // The backend cut a stream that was looping in its thinking and is asking again. Keep what already streamed (it is
  // part of the record, and the retry would otherwise replace it with no explanation) and say why the turn paused. The
  // notice resolves when the restarted stream resumes, like an upstream retry's. Nothing to say once the turn is done.
  function handleStuckRestart() {
    if (finalized) return
    ensureAssistant()
    commitReasoning()
    lastClean = ''
    const segments = getSegments()
    const last = segments[segments.length - 1]
    if (!(last && last.kind === 'notice' && last.status === 'pending')) {
      segments.push({ kind: 'notice', message: STUCK_RESTART_NOTICE, status: 'pending' })
    }
    forceUpdate()
  }

  // Render a terminal run failure as a visible error segment and clear the
  // transient streaming flags. Terminal: the run ended before any
  // lifecycle{completed} will fire, so drive the bubble to 'done' and let the
  // owning composable clear loading.
  function handleRunError(message: string) {
    ensureAssistant()
    getSegments().push({ kind: 'error', message })
    // A pending upstream retry notice is moot once the run has failed; resolve
    // it so no stale "retrying…" chip lingers next to the error.
    resolvePendingNotices()
    streaming.value = false
    thinking.value = false
    setPhase('done')
    forceUpdate()
  }

  function handleEvent(ev: AgentEvent) {
    switch (ev.type) {
      case 'tool_stream':
        inReasoningPhase = false
        paused.value = false
        streaming.value = true
        thinking.value = true
        if (phase.value === 'idle') setPhase('thinking')
        resolvePendingNotices()
        handleToolStream(ev.payload as string)
        resetPauseTimer()
        return
      case 'reasoning':
        inReasoningPhase = true
        paused.value = false
        streaming.value = true
        thinking.value = true
        if (phase.value === 'idle') setPhase('thinking')
        resolvePendingNotices()
        handleToolStream(ev.payload as string)
        resetPauseTimer()
        return
      case 'tool_call':
        if (phase.value === 'thinking' || phase.value === 'idle') setPhase('working')
        resolvePendingNotices() // a retry that goes straight to a tool call has recovered too
        handleToolCall(getToolCallPayload(ev))
        streaming.value = false
        thinking.value = false
        return
      case 'tool_result':
        handleToolResult(getToolResPayload(ev))
        streaming.value = false
        thinking.value = false
        return
      case 'subagent':
        // Progress inside a delegate step: it changes no phase and no pause timer, like tool_result.
        handleSubagent(ev.payload as unknown as SubagentEvent)
        return
      case 'guardrail_violation':
        handleGuardrailViolation(getViolationPayload(ev))
        streaming.value = false
        thinking.value = false
        return
      case 'error': {
        // Early run failures (e.g. no model configured) arrive on the SSE bus
        // before the agent starts; render them as a visible error segment. The
        // backend payload is {error: <classified summary>, hint?: <next step>}
        // — show the hint under the summary so the user gets an actionable
        // message instead of a raw upstream error dump.
        const p = ev.payload as { error?: string; hint?: string } | undefined
        const summary = p?.error ?? 'Unknown error'
        const hint = p?.hint
        handleRunError(hint ? `${summary}\n\n${hint}` : summary)
        return
      }
      case 'upstream':
        handleUpstreamNotice(ev.payload as UpstreamEventPayload)
        return
      case 'message':
        // A message with content and no tool calls signals the final answer
        // (Hermes: "no tool calls + substantive content = done"). Finalize from
        // the answer itself so completion never depends on a follow-up
        // lifecycle/HTTP signal that may not arrive for some models.
        const msg = ev.payload as AssistantMessage
        // The backend's note after an answer was cut by the output cap: the fragment just shown was not the whole answer, so
        // the turn stays open and the note is kept between the fragments for groupTurns to join them (as a reload does).
        if (msg.role === 'user' && msg.content.startsWith(LENGTH_CONTINUATION_PREFIX)) {
          finalized = false
          messages.value.push(msg)
          phase.value = 'generating' // done is terminal for setPhase, and the first fragment finalized the turn
          return
        }
        if (msg.role === 'assistant' && msg.content && !containsToolCallMarkup(msg.content) && (!msg.tool_calls || msg.tool_calls.length === 0)) {
          if (!finalized && (phase.value === 'thinking' || phase.value === 'working' || phase.value === 'idle')) {
            setPhase('generating')
          }
          lastReply = msg.content
          finalize(msg.content)
        }
        handleMessage(msg)
        streaming.value = false
        thinking.value = false
        return
      case 'lifecycle': {
        const p = ev.payload as Record<string, any>
        // Neutral "working" status at the start of an LLM call, before any
        // response content arrives. Opaque providers (no readable reasoning
        // stream) rely on this to show a spinner/"thinking…" instead of a blank
        // gap. Carries no content, so it can never be mistaken for model output.
        // Idempotent: only flips from idle; a later `reasoning` event fills the
        // inset with real text.
        // `still_thinking` is the repeating silent-stall variant (heartbeat). It
        // is a strict subset of agent_thinking's behaviour EXCEPT it never re-
        // enters thinking after done — the heartbeat keeps re-emitting, so acting
        // after done would re-show the spinner on a finished turn.
        if (p?.phase === LIFECYCLE_PHASES.agentThinking || p?.phase === LIFECYCLE_PHASES.stillThinking) {
          if (phase.value === 'idle') {
            thinking.value = true
            setPhase('thinking')
          } else if (p?.phase === LIFECYCLE_PHASES.agentThinking && phase.value === 'done') {
            thinking.value = true
          }
          return
        }
        if (p?.phase === LIFECYCLE_PHASES.stuckDetected) {
          handleStuckRestart()
          return
        }
        if (opts.finalizeOn === 'lifecycle' && p?.phase === LIFECYCLE_PHASES.completed && !finalized) {
          // NOTE: do NOT pre-set finalized here — finalize() is idempotent and
          // sets it itself; pre-setting made finalize() early-return, silently
          // disabling the lifecycle completion path (the UI would stick on
          // "thinking" with no finalize ever running).
          const content = typeof p.content === 'string' && p.content ? p.content : lastReply
          // Defense-in-depth: a completed lifecycle whose content is tool-call
          // markup (the backend salvaged a truncated stream, e.g. after an
          // upstream outage) must never render raw JSON as the answer — fall
          // back to the last clean reply (which the message path already
          // guards against markup).
          finalize(containsToolCallMarkup(content) ? lastReply : content)
        }
        return
      }
    }
  }

  function handleToolStream(text: string) {
    const clean = stripToolCallXml(text)
    if (!clean) return

    ensureAssistant()

    if (clean.startsWith(lastClean)) {
      reasoningBuffer = clean
      scheduleFlush(clean)
    } else if (inReasoningPhase) {
      reasoningBuffer = clean
      scheduleFlush(clean)
      inReasoningPhase = false
    } else {
      commitReasoning()
      reasoningBuffer = clean
      lastClean = clean
      scheduleFlush(clean)
    }
    lastClean = clean
  }

  function handleToolCall(tc: { function: { name: string; arguments: string } }) {
    ensureAssistant()
    commitReasoning()

    currentToolArgs = safeParseArgs(tc.function.arguments)
    const segments = getSegments()
    segments.push({
      kind: 'tool_call',
      name: tc.function.name,
      args: currentToolArgs,
      status: 'running',
    })
    forceUpdate()
  }

  function handleToolResult(tr: { name: string, result: any, error?: string }) {
    ensureAssistant()
    const segments = getSegments()
    for (let i = segments.length - 1; i >= 0; i--) {
      const s = segments[i]
      if (s && s.kind === 'tool_call' && s.name === tr.name && s.status === 'running') {
        if (tr.error) {
          s.status = 'error'
          s.error = String(tr.error)
        } else {
          s.status = 'success'
          s.result = typeof tr.result === 'string' ? tr.result : JSON.stringify(tr.result, null, 2)
        }
        forceUpdate()
        break
      }
    }
  }

  // The delegate step children report into: the newest one still running.
  function runningDelegateStep(segments: Segment[]): Extract<Segment, { kind: 'tool_call' }> | null {
    for (let i = segments.length - 1; i >= 0; i--) {
      const s = segments[i]
      if (s && s.kind === 'tool_call' && s.name === DELEGATE_TOOL && s.status === 'running') return s
    }
    return null
  }

  // A delegated sub-agent's progress: one helper entry per child run, on the running delegate step.
  function handleSubagent(ev: SubagentEvent) {
    const step = runningDelegateStep(getSegments())
    if (!step) return
    const helpers = (step.helpers ??= [])
    let helper = helpers.find((h: HelperProgress) => h.runId === ev.run_id)
    if (!helper) {
      helper = { runId: ev.run_id, agent: ev.agent, task: ev.kind === 'started' ? ev.detail ?? '' : '', steps: 0, lastStep: '', status: 'running' }
      helpers.push(helper)
    }
    if (ev.kind === 'tool_call') {
      const view = describeToolStep(ev.tool ?? '', ev.detail ?? '')
      helper.steps++
      helper.lastStep = view.target ? `${view.verb} ${view.target}` : view.verb
    } else if (ev.kind === 'done') {
      const status = ev.detail as HelperProgress['status']
      helper.status = HELPER_END_STATUSES.includes(status) ? status : 'failed'
    }
    forceUpdate()
  }

  // Synchronous guardrail rejections (e.g. path/workspace boundary) are emitted
  // as `guardrail_violation` events with NO preceding tool_call/tool_result
  // events (the backend denies before notifying the tool call). Surface them as
  // their own segment so the user sees the block in the live chat inset.
  function handleGuardrailViolation(payload: { tool: string; error: string }) {
    ensureAssistant()
    const segments = getSegments()
    segments.push({ kind: 'guardrail', tool: payload.tool, error: payload.error })
    forceUpdate()
  }

  function handleMessage(payload: AssistantMessage) {
    if (payload.role !== 'assistant') return

    commitReasoning()
    lastClean = ''
  }

  function finalize(reply: string) {
    if (finalized) return
    finalized = true
    // The final answer may arrive via the lifecycle `content`, the HTTP reply,
    // the SSE message event (lastReply), or the reasoning stream
    // (liveReasoning / reasoningCommitted). Use whichever carried it so the
    // answer is never lost (Hermes: the substantive final answer must survive)
    // and is rendered exactly once in the result area. Capture the throttled
    // buffer before clearing it — it may hold the final unflushed chunk.
    const pending = pendingText
    clearPendingFlush()
    const answer = reply || lastReply || pending || liveReasoning.value || reasoningCommitted
   
    // Clear transient streaming flags but PRESERVE phase='done' so the final
    // answer renders in the result area. Callers must not reset() right after
    // finalize — that would clobber the done state and hide the answer.
    streaming.value = false
    thinking.value = false
    paused.value = false
    liveReasoning.value = ''
    modelBusy.value = null
    resolvePendingNotices() // a finished turn has nothing left to retry
    const m = assistantMessage()
    if (m) {
      m.content = reasoningCommitted
    }
    assistantIdx = null
    messages.value.push({ role: 'assistant', content: answer })
    phase.value = 'done'
  }

  function reset() {
    if (pauseTimer) { clearTimeout(pauseTimer); pauseTimer = null }
    clearPendingFlush()
    assistantIdx = null
    lastClean = ''
    reasoningBuffer = ''
    reasoningCommitted = ''
    liveReasoning.value = ''
    inReasoningPhase = false
    currentToolArgs = ''
    streaming.value = false
    thinking.value = false
    paused.value = false
    phase.value = 'idle'
    finalized = false
    lastReply = ''
    modelBusy.value = null
  }

  return { handleEvent, finalize, reset, streaming, thinking, liveReasoning, paused, phase, resetPauseTimer, modelBusy, dismissModelBusy }
}
