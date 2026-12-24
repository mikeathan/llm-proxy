import { ref, shallowRef, computed, watch, getCurrentScope, onScopeDispose } from 'vue'
import { AssistantService } from '../../services/assistant/assistantService'
import { useAssistantSSE } from './useAssistantSSE'
import { useSetupCards } from './useSetupCards'
import { useDraftCards } from './useDraftCards'
import { usePanelDrafts } from './usePanelDrafts'
import { useWatchDrafts } from './useWatchDrafts'
import { useBoardDrafts } from './useBoardDrafts'
import { useScriptDrafts } from './useScriptDrafts'
import { useWidgetDrafts } from './useWidgetDrafts'
import { useMcpReadDrafts } from './useMcpReadDrafts'
import { useSourceDrafts } from './useSourceDrafts'
import { usePlacesMaps } from './usePlacesMaps'
import type { ToolCardPayload } from '../../types/panels'
import { useNextSteps } from './useNextSteps'
import type { DraftReadyPayload, NextStepsPayload, SetupNeededPayload } from '../../types/setup'
import { useMessageBuilder } from '../../utils/message/messageBuilder'
import { buildSegmentsFromHistory } from '../../utils/message/turnGrouper'
import type { SessionLifecyclePayload } from '../../types/assistant'
import type { AssistantMessage, RunChoice, RunEnd, ChatRunOutcome, SessionBrief } from '../../types/assistant'
import { LIFECYCLE_PHASES } from '../../types/dispatcher'
import { clearRunningFlags, reconcileRunningSessions } from '../../utils/assistant/running'
import { useAppBanner } from '../ui/useAppBanner'

const { show: showBanner, clear: clearBanner } = useAppBanner()

const loading = ref(false)
const currentSessionId = ref<string | null>(null)
const messages = ref<AssistantMessage[]>([])
const sessions = ref<SessionBrief[]>([])
const activeWorkspaceId = ref<string | null>(null)
// The prompt profile the open conversation runs under ('' = it never chose: the workspace's or the default applies).
const conversationProfile = ref('')
// Whether the composer's "Use helpers" switch is on. It lasts for the open conversation (a follow-up question keeps
// it) and is off for any other: a new chat, or one opened from the list.
const helpersOn = ref(false)
// Whether the composer's 3D scene chip is on: it lasts for the open conversation, like helpers.
const sceneOn = ref(false)

const runningSessions = computed(() => sessions.value.filter((s) => s.running))

// Which chat run is the latest and how it ended. `loading` cannot say: it is toggled by fetching sessions and deleting
// them while a run is still live. A queued message waits on a token and is sent only when that run ended as completed.
const runToken = ref(0)
const runEnd = shallowRef<RunEnd | null>(null)

function startRun() {
  runToken.value++
}

// The first ending of a run wins: an error is followed by a completed lifecycle, which must not turn it into a success.
function endRun(outcome: ChatRunOutcome) {
  if (runEnd.value?.token === runToken.value) return
  runEnd.value = { token: runToken.value, outcome }
}

/**
 * The open conversation's id, read-only. For a caller that only needs to know what is
 * open (the ask panel, to resume it): unlike useAssistant() it creates no live
 * connection and no message builder, so it can be read from anywhere.
 */
export const openConversationId = computed(() => currentSessionId.value)

// lastRunningConversationId holds the most recent backend-reported running
// conversation ID for the active workspace. It is applied after every
// fetchSessions so a page refresh immediately marks the correct session as
// running, independent of the /active-runs poll cadence.
let lastRunningConversationId = ''

// Conversations deleted while they were on screen. The server stops their run, and what that run still sends as it ends must not put the
// conversation back in the list or on the page.
const deletedConversations = new Set<string>()

// reconcileRunning heals sticky `running` flags. When the authoritative
// backend reports nothing is executing for the workspace, any locally-flagged
// running session is cleared so the "running" indicator cannot get stuck on
// after a missed completion event.
function reconcileRunning(assistantRunning: boolean) {
  if (!assistantRunning) {
    // Nothing is running — also forget the last reported running conversation so
    // a later fetchSessions / poll cannot re-mark a finished session as running.
    lastRunningConversationId = ''
    if (sessions.value.some((s) => s.running)) {
      sessions.value = clearRunningFlags(sessions.value)
    }
  }
}

// reconcileRunningConversation applies the backend-reported running
// conversation (from /active-runs) to the session list. A non-empty id marks
// exactly that session as running; an empty id (nothing running) clears every
// running flag AND resets lastRunningConversationId. Previously the stale id was
// never cleared, so a finished session kept being re-marked running and
// loadSession took the running branch against an empty `recent` (blank screen).
function reconcileRunningConversation(conversationId: string) {
  lastRunningConversationId = conversationId || ''
  if (!lastRunningConversationId) {
    if (sessions.value.some((s) => s.running)) {
      sessions.value = clearRunningFlags(sessions.value)
    }
    return
  }
  const next = reconcileRunningSessions(sessions.value, lastRunningConversationId)
  if (next !== sessions.value) sessions.value = next
}

// isRunningNow asks the backend whether this conversation is the workspace's running assistant run. The session list's
// running flag comes from the /active-runs poll (every POLL_INTERVAL_MS) and from session_started, so right after a page
// load or a click it can still say "not running" for a run that is: opening that from disk shows a finished turn with
// nothing streaming. An unreachable endpoint answers null: the caller keeps the list's flag (no flag means the disk snapshot).
async function isRunningNow(workspaceId: string, sessionId: string): Promise<boolean | null> {
  try {
    const runs = await AssistantService.getActiveRuns(workspaceId)
    return runs.assistant_running && runs.assistant_conversation_id === sessionId
  } catch {
    return null // unanswered: the caller keeps what it already believes
  }
}

export function useAssistant() {
  // finalizeOn:'lifecycle' mirrors automation: the builder finalizes from the
  // SSE lifecycle{completed} event (which carries the full answer), so chat and
  // automation share one completion path and the answer is never lost.
  const builder = useMessageBuilder(messages, { finalizeOn: 'lifecycle' })

  // A refusal only the owner can fix is offered as a card in this conversation (see useSetupCards).
  const setup = useSetupCards(currentSessionId)
  // A checked draft of an automation is offered the same way, for the owner to save (see useDraftCards).
  const drafts = useDraftCards(currentSessionId)
  // A card a stack's tool asked for: a proposed panel (usePanelDrafts) or a drafted HTTP source (useSourceDrafts); each takes only its own kind.
  const panelDrafts = usePanelDrafts(currentSessionId)
  const sourceDrafts = useSourceDrafts(currentSessionId)
  const placesMaps = usePlacesMaps(currentSessionId)
  const watchDrafts = useWatchDrafts(currentSessionId)
  const boardDrafts = useBoardDrafts(currentSessionId)
  const scriptDrafts = useScriptDrafts(currentSessionId)
  const widgetDrafts = useWidgetDrafts(currentSessionId)
  const mcpReadDrafts = useMcpReadDrafts(currentSessionId)
  // What to do next after a capability chat, as chips under the last answer (see useNextSteps).
  const nextSteps = useNextSteps(currentSessionId)

  // Each card kind takes only its own; the live event and the cards kept on a loaded session go the same way, and a card already held is not stacked again.
  function offerToolCard(conversationId: string, payload: ToolCardPayload): void {
    panelDrafts.offer(conversationId, payload)
    sourceDrafts.offer(conversationId, payload)
    placesMaps.offer(conversationId, payload)
    watchDrafts.offer(conversationId, payload)
    boardDrafts.offer(conversationId, payload)
    scriptDrafts.offer(conversationId, payload)
    widgetDrafts.offer(conversationId, payload)
    mcpReadDrafts.offer(conversationId, payload)
  }

  const sse = useAssistantSSE(
    () => activeWorkspaceId.value || '',
    (ev) => {
      // Conversation scoping: the workspace SSE socket is shared, so events
      // from a PREVIOUS run (stale "model is starting" notices, assistant
      // messages — e.g. replayed after a reconnect) must never render into the
      // active conversation. Drop content events that carry a conversation_id
      // different from the one we are showing; while no conversation is open
      // yet (fresh chat before the POST returns), keep only lifecycle events —
      // session_started for the new run arrives first and establishes the id.
      const cid = (ev as { conversation_id?: string }).conversation_id
        ?? (ev.type === 'lifecycle' ? (ev.payload as unknown as SessionLifecyclePayload | undefined)?.conversation_id : undefined)
      if (cid && deletedConversations.has(cid)) return
      if (cid && currentSessionId.value && cid !== currentSessionId.value) return
      if (cid && !currentSessionId.value && ev.type !== 'lifecycle') return
      if (ev.type === 'setup_needed') {
        if (currentSessionId.value) setup.offer(currentSessionId.value, ev.payload as SetupNeededPayload)
        return
      }
      if (ev.type === 'draft_ready') {
        if (currentSessionId.value) drafts.offer(currentSessionId.value, ev.payload as DraftReadyPayload)
        return
      }
      if (ev.type === 'tool_card') {
        if (currentSessionId.value) offerToolCard(currentSessionId.value, ev.payload as ToolCardPayload)
        return
      }
      if (ev.type === 'next_steps') {
        if (currentSessionId.value) nextSteps.offer(currentSessionId.value, ev.id ?? '', ev.payload as NextStepsPayload)
        return
      }
      // An early run failure (e.g. no model configured) is terminal on the SSE
      // bus — no lifecycle{completed} will follow, so clear the loading state
      // that sendMessage() set, otherwise the UI hangs on a spinner forever.
      if (ev.type === 'error') {
        loading.value = false
        endRun('failed')
      }
      builder.handleEvent(ev)
    },
    applySessionUpdate,
  )

  // Every useAssistant() call owns its own live connection and message builder,
  // while messages / sessions / currentSessionId are shared module state. A chat
  // that unmounts (the user moves to another page) must therefore stop listening:
  // otherwise its connection stays open, and when the chat is opened again the old
  // and the new connection each feed their own builder into the same messages —
  // steps appear twice and the two builders reset each other's turn. The run itself
  // is unaffected: it lives on the server, and the next connect() replays it.
  if (getCurrentScope()) onScopeDispose(() => sse.disconnect())

  const liveEvents = sse.liveEvents
  const pendingDecision = sse.pendingDecision
  const sseConnected = sse.isConnected
  const connectSSE = () => sse.connect()
  const thinking = builder.thinking
  const liveReasoning = builder.liveReasoning
  const paused = builder.paused
  const phase = builder.phase
  // modelBusy is the client-side Wait / Cancel prompt: the local model is
  // serving another run, so the caller is waiting rather than failing.
  const modelBusy = builder.modelBusy
  const dismissModelBusy = builder.dismissModelBusy

  // submitDecision resolves a pending guardrail approval. The SSE surface only
  // *reports* the block; the backend waits (bounded by GuardrailApprovalTimeout)
  // on the decision channel, so without this POST an assistant run stalls until
  // the timeout instead of continuing when the user answers the banner.
  // Mirrors automation's useLiveConsole.submitDecision.
  const submitDecision = async (allow: boolean, persist: boolean) => {
    if (!pendingDecision.value) return
    const id = pendingDecision.value.decision_id
    try {
      await AssistantService.submitGuardrailDecision(id, allow, persist)
    } catch (err) {
      console.error("Failed to submit guardrail decision", err)
      return
    }
    pendingDecision.value = null
  }

  const cancel = async () => {
    const ws = activeWorkspaceId.value
    if (!ws) return
    // Recorded the moment the user asks, not when the request returns: the server's completed event can arrive before its
    // answer, and a stopped run must never read as a completed one (a queued message would then be sent).
    endRun('stopped')
    // Cancel by workspace — conversation_id is optional.  When the user
    // stops the first send before the response returns a session_id, we
    // still need the cancel signal to reach the backend.  The cancel
    // response may carry back the real session_id; we use it to keep the
    // cancelled turn in the same conversation as the next send.
    try {
      const resp = await AssistantService.cancelAgent(ws, currentSessionId.value ?? '')
      if (resp.conversation_id && !currentSessionId.value) {
        currentSessionId.value = resp.conversation_id
        const lastUser = [...messages.value].reverse().find(m => m.role === 'user')
        sessions.value.unshift({
          id: resp.conversation_id,
          snippet: (lastUser?.content ?? '').substring(0, 80),
          updated_at: new Date().toISOString(),
        })
      }
    } catch (err) {
      console.warn('cancel agent request failed', err)
    }
    // Do NOT abort the original HTTP request.  The cancel signal causes
    // the in-flight `await AssistantService.sendMessage(...)` to resolve
    // with the cancel response, which contains `conversation_id` and is
    // the only place the frontend learns the session id when the first
    // send is cancelled.  Aborting would discard it.
    sse.disconnect()
    builder.reset()
    loading.value = false
  }

  // readSessions replaces the list with the server's, keeping what only this page knows (which conversation is running). It throws on failure.
  const readSessions = async (workspaceId: string) => {
    // Preserve in-memory running state — the disk doesn't store it and
    // SSE events update it faster than ListSessions re-reads.
    // Capture after the API call so SSE events that arrived during the
    // request are reflected (avoids a race between connectSSE and fetch).
    const result = await AssistantService.listSessions(workspaceId)
    const runningIds = new Set(sessions.value.filter(s => s.running).map(s => s.id))
    sessions.value = (result || []).map(s => ({
      ...s,
      running: s.running ?? runningIds.has(s.id)
    }))
    // Mark the backend-reported running conversation (if any) so a page
    // refresh immediately shows the correct session as running — the
    // per-session flag is not persisted, so this restores it from the
    // authoritative /active-runs source without waiting for the poll. Before the
    // poll has answered there is nothing to restore: an unknown id must not clear
    // the flag session_started just set (the poll clears a finished run's flag).
    if (lastRunningConversationId) reconcileRunningConversation(lastRunningConversationId)
  }

  const fetchSessions = async (workspaceId: string) => {
    loading.value = true
    clearBanner()
    try {
      await readSessions(workspaceId)
    } catch (err) {
      showBanner({ severity: 'error', message: err instanceof Error ? err.message : 'Failed to fetch sessions' })
      console.error(err)
    } finally {
      loading.value = false
    }
  }

  // refreshSessions is the list's quiet re-read, for when a run has just ended and the list must show how it ended (the Failed tag): it leaves the busy
  // state and the banner alone, so it cannot mark a run that is still going as finished.
  const refreshSessions = async (workspaceId: string) => {
    try {
      await readSessions(workspaceId)
    } catch (err) {
      console.error(err)
    }
  }

  const loadSession = async (workspaceId: string, sessionId: string) => {
    builder.reset()
    // Running session: reconstruct the live turn from the backend's `recent`
    // replay rather than the disk snapshot. Disk checkpoints persist committed
    // tool cycles but NOT in-flight streaming/reasoning, and replaying `recent`
    // on top of the disk snapshot would duplicate already-committed tool calls.
    // The backend retains session_started in `recent` (published after setupRun
    // clears it), so reconnecting replays the full current run — session_started
    // pushes the user anchor, then tool/reasoning/message/upstream/error events
    // rebuild the turn — followed by live events. `loading` starts false so the
    // replayed session_started sets it (and would otherwise skip the anchor);
    // sse.reset() clears the dedup set so the replayed events are accepted.
    // The list's flag can outlive the run (a missed completed event, or a turn that answered and only has next steps left): the server clears its
    // replay when the turn ends, so streaming a conversation it no longer runs would show a blank page for ever. The server's answer decides; an
    // unanswered request keeps the flag.
    const flagged = !!sessions.value.find(s => s.id === sessionId)?.running
    loading.value = true // the check below is a request: the screen is busy, not showing a stale conversation as settled
    const asked = await isRunningNow(workspaceId, sessionId)
    let runningNow = asked ?? flagged
    if (asked === true) reconcileRunningConversation(sessionId)
    else if (asked === false && flagged) {
      if (lastRunningConversationId === sessionId) lastRunningConversationId = ''
      sessions.value = clearRunningFlags(sessions.value)
    }
    if (runningNow) {
      currentSessionId.value = sessionId
      conversationProfile.value = ''
      helpersOn.value = false
      sceneOn.value = false
      messages.value = []
      loading.value = false
      sse.reset()
      connectSSE()
      return
    }

    loading.value = true
    clearBanner()
    sse.reset()
    try {
      const session = await AssistantService.getSession(workspaceId, sessionId)
      if (!session) {
        showBanner({ severity: 'error', message: 'Session not found' })
        newSession()
        return
      }
      currentSessionId.value = session.id
      conversationProfile.value = session.profile ?? ''
      helpersOn.value = false
      sceneOn.value = false
      messages.value = buildSegmentsFromHistory(session.history || [])
      // Drive the (now historical) turn's bubble into its done state so the
      // result and the expandable reasoning/tool-call inset render — the same
      // as a finished live run. builder.reset() above left phase='idle', which
      // would hide the already-loaded answer. The running-session branch
      // returns before here, so live SSE still owns phase for in-flight runs.
      phase.value = 'done'
      // The cards the conversation's tools offered, kept with it: a tab that missed the live event (stalled, backgrounded) still gets them.
      for (const card of session.cards ?? []) offerToolCard(session.id, card)
      // Apply every cancelled turn's marker so all of them are shown as
      // "Response interrupted" in the UI.  Older sessions may still have
      // the legacy metadata keys; honour them as a fallback.
      const indices = session.cancelled_indices
      if (Array.isArray(indices)) {
        for (const idx of indices) {
          if (typeof idx === 'number' && messages.value[idx]) {
            messages.value[idx].canceled = true
          }
        }
      }
      const legacyMsgIdx = session.metadata?.canceled_message_index
      if (typeof legacyMsgIdx === 'number' && messages.value[legacyMsgIdx]) {
        messages.value[legacyMsgIdx].canceled = true
      }
      const legacyUserIdx = session.metadata?.canceled_user_message_index
      if (typeof legacyUserIdx === 'number' && messages.value[legacyUserIdx]) {
        messages.value[legacyUserIdx].canceled = true
      }
      if (messages.value.length === 0) {
        console.warn('Loaded session has empty history', sessionId)
      }
    } catch (err) {
      console.error('Failed to load session, starting fresh:', err)
      newSession()
    } finally {
      loading.value = false
    }
  }

  const newSession = () => {
    currentSessionId.value = null
    conversationProfile.value = ''
    helpersOn.value = false
    sceneOn.value = false
    messages.value = []
    sse.reset()
  }

  // closeDeleted leaves a conversation that no longer exists: its run is over (the server stopped it before deleting) and the page is a new chat.
  const closeDeleted = () => {
    if (currentSessionId.value) deletedConversations.add(currentSessionId.value)
    if (loading.value) endRun('stopped')
    if (lastRunningConversationId === currentSessionId.value) lastRunningConversationId = ''
    builder.reset()
    newSession()
  }

  // openWorkspace is the chat's open sequence (mount or workspace switch): a
  // clean slate, the session list, then either the conversation in the URL or
  // the live stream. Each path connects to the live stream exactly once: loading
  // a running conversation connects itself (it rebuilds the turn from the
  // server's replay), and connecting first would replay the run twice with the
  // turn cleared in between.
  const openWorkspace = async (workspaceId: string, conversationId: string | null) => {
    activeWorkspaceId.value = workspaceId
    newSession()
    await fetchSessions(workspaceId)
    if (conversationId) {
      await loadSession(workspaceId, conversationId)
      return
    }
    connectSSE()
  }

  // choice is what the operator picked for this message: a registry model (empty runs the primary) and a prompt
  // profile (empty keeps the conversation's own). A profile picked here is the conversation's from now on.
  const sendMessage = async (workspaceId: string, text: string, choice: RunChoice = {}) => {
    if (!text.trim()) return

    if (activeWorkspaceId.value !== workspaceId) {
      activeWorkspaceId.value = workspaceId
    }

    // For new conversations (no active session), clear stale messages
    // so previous session data doesn't leak into the new chat
    if (!currentSessionId.value) {
      messages.value = []
    }

    messages.value.push({ role: 'user', content: text })
    // The follow-ups were about the last answer; a new message moves on.
    nextSteps.clear(currentSessionId.value)

    startRun()
    loading.value = true
    clearBanner()

    sse.reset()
    builder.reset()
    sse.connect()
    builder.resetPauseTimer()

    // Wait for SSE connection before sending the agent request so
    // tool_call/tool_result events arrive live instead of all at
    // once from the recent buffer after the agent finishes
    if (!sseConnected.value) {
      await new Promise<void>((resolve) => {
        const stop = watch(sseConnected, (connected) => {
          if (connected) {
            stop()
            resolve()
          }
        })
        setTimeout(() => { stop(); resolve() }, 5000)
      })
    }

    try {
      // The POST no longer returns the finished answer — the backend starts a
      // detached background run and responds 202 {status:"running"} immediately.
      // The run survives page refreshes / client disconnects; it is observed
      // live over the SSE event bus. We do NOT pass an AbortSignal: aborting
      // the fetch must not cancel the run (the cancel button does that via
      // /assistant/cancel). We also must NOT disconnect SSE or finalize here —
      // the SSE lifecycle{completed} event drives finalization, and keeping SSE
      // connected lets a refresh reconnect and resume streaming.
      const response = await AssistantService.sendMessage({
        workspace_id: workspaceId,
        conversation_id: currentSessionId.value || undefined,
        message: text,
        model: choice.model || undefined,
        profile: choice.profile || undefined,
        agent: choice.agent || undefined,
        use_helpers: choice.useHelpers || undefined,
        use_scene: choice.useScene || undefined,
        tool_hint: choice.toolHint || undefined,
        job: choice.job || undefined,
      })

      if (!currentSessionId.value && response.conversation_id) {
        currentSessionId.value = response.conversation_id
        sessions.value.unshift({
          id: response.conversation_id,
          snippet: text.substring(0, 80),
          updated_at: new Date().toISOString(),
        })
      }

      if (response.canceled) {
        // Mark the current turn's messages by scanning from the end for the
        // last user message (the one we just sent) and any assistant messages
        // after it.  This avoids relying on backend indices that are offset
        // by the system prompt not present in messages.value during the live
        // state.
        const msgs = messages.value
        for (let i = msgs.length - 1; i >= 0; i--) {
          const m = msgs[i]
          if (!m) continue
          if (m.role === 'user') {
            m.canceled = true
            for (let j = i + 1; j < msgs.length; j++) {
              const a = msgs[j]
              if (a && a.role === 'assistant') a.canceled = true
            }
            break
          }
        }
      }

      // The builder finalizes from the SSE lifecycle{completed} event
      // (finalizeOn:'lifecycle', Hermes-aligned) — the same path automation
      // uses, so the answer can never be lost. Do NOT disconnect SSE or reset
      // the builder here: the run is still live and streaming. Keep loading=true
      // so the UI reflects the in-flight run.

    } catch (err) {
      // A navigation abort leaves the run alive: keep loading=true and SSE
      // connected so streaming continues / a refresh can reconnect. Only a real
      // (non-abort) failure ends the run.
      if ((err as any)?.name !== 'AbortError') {
        showBanner({ severity: 'error', message: err instanceof Error ? err.message : 'Failed to send message' })
        console.error(err)
        // Clear loading here because no session_completed will arrive.
        loading.value = false
        endRun('failed')
      }
      sse.disconnect()
      builder.reset()
    } finally {
      // Keep loading=true on a successful send — the bubble stays alive through
      // the whole slow phase and is cleared by session_completed in
      // applySessionUpdate, not here. Only a non-abort error clears loading.
    }
  }

  // Deleting marks the page busy; a run of another conversation is not on this page, so only the open one's run ends with its delete.
  const deleteSession = async (workspaceId: string, sessionId: string) => {
    const running = loading.value
    loading.value = true
    clearBanner()
    try {
      await AssistantService.deleteSession(workspaceId, sessionId)
      sessions.value = sessions.value.filter(s => s.id !== sessionId)
      if (currentSessionId.value === sessionId) {
        loading.value = running
        closeDeleted()
      } else if (!currentSessionId.value && messages.value.length > 0) {
        messages.value = []
      }
    } catch (err) {
      showBanner({ severity: 'error', message: err instanceof Error ? err.message : 'Failed to delete session' })
      console.error(err)
    } finally {
      loading.value = false
    }
  }

  // deleteAllSessions empties the workspace in one request, the open conversation included. It reports whether it did.
  const deleteAllSessions = async (workspaceId: string): Promise<boolean> => {
    clearBanner()
    try {
      await AssistantService.deleteAllSessions(workspaceId)
    } catch (err) {
      showBanner({ severity: 'error', message: err instanceof Error ? err.message : 'Failed to delete sessions' })
      console.error(err)
      return false
    }
    sessions.value = []
    lastRunningConversationId = ''
    closeDeleted()
    loading.value = false
    return true
  }

  // deleteSessionsByIds removes a specific set of sessions and resyncs the
  // list once, rather than mutating per call.
  const deleteSessionsByIds = async (workspaceId: string, ids: string[]) => {
    if (ids.length === 0) return
    const running = loading.value
    loading.value = true
    clearBanner()
    try {
      for (const id of ids) {
        await AssistantService.deleteSession(workspaceId, id)
      }
      const removed = new Set(ids)
      sessions.value = sessions.value.filter((s) => !removed.has(s.id))
      if (currentSessionId.value && removed.has(currentSessionId.value)) {
        loading.value = running
        closeDeleted()
      }
      await fetchSessions(workspaceId)
    } catch (err) {
      showBanner({ severity: 'error', message: err instanceof Error ? err.message : 'Failed to delete sessions' })
      console.error(err)
    } finally {
      loading.value = false
    }
  }

  function applySessionUpdate(p: SessionLifecyclePayload) {
    if (p.workspace_id && p.workspace_id !== activeWorkspaceId.value) return
    const cid = p.conversation_id
    if (!cid || deletedConversations.has(cid)) return
    const idx = sessions.value.findIndex(s => s.id === cid)
    if (p.phase === LIFECYCLE_PHASES.sessionStarted) {
      if (currentSessionId.value === null) {
        currentSessionId.value = cid
      }
      // Webhook-triggered sessions bypass sendMessage(), so the user
      // message never enters messages.value.  Push it here so groupTurns()
      // can create the turn.  The loading guard prevents this during
      // manual sends where sendMessage() already pushed it.
      if (p.snippet && !loading.value) {
        currentSessionId.value = cid
        builder.reset()
        builder.resetPauseTimer()
        startRun()
        loading.value = true
        messages.value = []
        messages.value.push({ role: 'user', content: p.snippet })
      }
      if (idx === -1) {
        sessions.value.unshift({
          id: cid,
          snippet: p.snippet ?? "",
          updated_at: new Date().toISOString(),
          running: true,
          source: p.source,
        })
      } else {
        const existing = sessions.value[idx]
        if (existing) sessions.value[idx] = { ...existing, running: true, snippet: p.snippet ?? existing.snippet, source: p.source ?? existing.source }
      }
    } else if (p.phase === LIFECYCLE_PHASES.sessionProgress) {
      if (idx !== -1) {
        const existing = sessions.value[idx]
        // Keep the stable title set on session_started. Progress events
        // carry transient step text ("Step N: ..."), not the title.
        if (existing) sessions.value[idx] = { ...existing, snippet: existing.snippet }
      }
    }
    else if (p.phase === LIFECYCLE_PHASES.sessionCompleted) {
      // The run is done — forget the running conversation immediately so a
      // later fetchSessions / /active-runs poll cannot re-mark it running.
      lastRunningConversationId = ''
      if (idx !== -1) {
        const existing = sessions.value[idx]
        if (existing) sessions.value[idx] = { ...existing, running: false }
      }
      if (cid === currentSessionId.value) {
        loading.value = false
        endRun('completed')
      }
    }
  }

  const cancelSession = async (workspaceId: string, sessionId: string) => {
    try {
      await AssistantService.cancelAgent(workspaceId, sessionId)
    } catch (err) {
      console.warn('cancel session failed', err)
    }
  }

  return {
    loading,
    runToken,
    runEnd,
    currentSessionId,
    messages,
    sessions,
    liveEvents,
    pendingDecision,
    submitDecision,
    setupCards: setup.visible,
    dismissSetup: setup.dismiss,
    draftCards: drafts.visible,
    dismissDraft: drafts.dismiss,
    markDraftSaved: drafts.markSaved,
    panelDraftCards: panelDrafts.visible,
    dismissPanelDraft: panelDrafts.dismiss,
    markPanelDraftAdded: panelDrafts.markAdded,
    watchDraftCards: watchDrafts.visible,
    dismissWatchDraft: watchDrafts.dismiss,
    markWatchDraftStarted: watchDrafts.markStarted,
    boardDraftCards: boardDrafts.visible,
    dismissBoardDraft: boardDrafts.dismiss,
    markBoardDraftAdded: boardDrafts.markAdded,
    widgetDraftCards: widgetDrafts.visible,
    dismissWidgetDraft: widgetDrafts.dismiss,
    markWidgetDraftAdded: widgetDrafts.markAdded,
    rebuildWidgetDraft: widgetDrafts.rebuild,
    retryWidgetDraft: widgetDrafts.retry,
    undoWidgetDraftChange: widgetDrafts.goBack,
    scriptDraftCards: scriptDrafts.visible,
    dismissScriptDraft: scriptDrafts.dismiss,
    markScriptDraftAdded: scriptDrafts.markAdded,
    markScriptDraftPlaced: scriptDrafts.markPlaced,
    markScriptDraftReplaced: scriptDrafts.markReplaced,
    mcpReadDraftCards: mcpReadDrafts.visible,
    dismissMcpReadDraft: mcpReadDrafts.dismiss,
    markMcpReadDraftSaved: mcpReadDrafts.markSaved,
    sourceDraftCards: sourceDrafts.visible,
    dismissSourceDraft: sourceDrafts.dismiss,
    placesMapCards: placesMaps.visible,
    dismissPlacesMap: placesMaps.dismiss,
    nextSteps: nextSteps.visible,
    nextStepsWaiting: nextSteps.waiting,
    sseConnected,
    connectSSE,
    thinking,
    liveReasoning,
    paused,
    phase,
    modelBusy,
    dismissModelBusy,
    cancel,
    fetchSessions,
    refreshSessions,
    loadSession,
    newSession,
    openWorkspace,
    conversationProfile,
    helpersOn,
    sceneOn,
    sendMessage,
    deleteSession,
    deleteAllSessions,
    deleteSessionsByIds,
    cancelSession,
    activeWorkspaceId,
    runningSessions,
    reconcileRunning,
    reconcileRunningConversation,
  }
}
