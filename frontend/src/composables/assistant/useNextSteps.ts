import { computed, getCurrentScope, onScopeDispose, ref, type Ref } from 'vue'
import type { NextStep, NextStepsPayload } from '../../types/setup'

/** How many follow-ups a conversation shows at once. */
const MAX_STEPS = 3
/** How long the chat waits for steps the server said are coming. The server always ends the wait itself within 20 s; this covers an end
 * that was lost (a dropped connection), so the line never stays up. */
const WAIT_MS = 30_000

/**
 * The follow-ups offered after a capability chat is answered ("Look closer at 10.0.0.5", "Explain port 22 on 10.0.0.5"). The model picks
 * them and the server writes them in fixed sentences from checked values (ADR-0095), so they are never the model's words. They belong
 * to the conversation the event came from, show at most three, each once, the latest offer's first, and go when the owner sends the
 * next message; an event already seen (a replay after a reconnect) is never shown again.
 *
 * A pick takes a few seconds after the answer, so the server first sends a pending event: `waiting` is true for that conversation until
 * the steps (or none) arrive, the owner sends a message, or WAIT_MS passes.
 */
export function useNextSteps(currentConversationId: Readonly<Ref<string | null>>) {
  const byConversation = ref<Record<string, NextStep[]>>({})
  const waitingFor = ref<Record<string, true>>({})
  const timers = new Map<string, ReturnType<typeof setTimeout>>()
  const seen = new Set<string>()

  function stopWaiting(conversationId: string): void {
    clearTimeout(timers.get(conversationId))
    timers.delete(conversationId)
    if (!waitingFor.value[conversationId]) return
    const { [conversationId]: _done, ...rest } = waitingFor.value
    waitingFor.value = rest
  }

  function wait(conversationId: string): void {
    stopWaiting(conversationId)
    waitingFor.value = { ...waitingFor.value, [conversationId]: true }
    timers.set(conversationId, setTimeout(() => stopWaiting(conversationId), WAIT_MS))
  }

  function offer(conversationId: string, eventId: string, payload: NextStepsPayload): void {
    if (eventId) {
      if (seen.has(eventId)) return
      seen.add(eventId)
    }
    if (payload.pending) {
      wait(conversationId)
      return
    }
    stopWaiting(conversationId)
    const list: NextStep[] = []
    for (const step of [...(payload.steps ?? []), ...(byConversation.value[conversationId] ?? [])]) {
      if (list.length >= MAX_STEPS) break
      if (step.label && step.prompt && !list.some((s) => s.prompt === step.prompt)) list.push({ label: step.label, prompt: step.prompt })
    }
    byConversation.value = { ...byConversation.value, [conversationId]: list }
  }

  function clear(conversationId: string | null): void {
    if (!conversationId) return
    stopWaiting(conversationId)
    if (!byConversation.value[conversationId]) return
    const { [conversationId]: _gone, ...rest } = byConversation.value
    byConversation.value = rest
  }

  if (getCurrentScope()) onScopeDispose(() => timers.forEach((t) => clearTimeout(t)))

  const visible = computed(() => (currentConversationId.value ? byConversation.value[currentConversationId.value] ?? [] : []))
  const waiting = computed(() => !!(currentConversationId.value && waitingFor.value[currentConversationId.value]))

  return { offer, clear, visible, waiting }
}
