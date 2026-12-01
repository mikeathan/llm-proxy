import { computed, ref, type Ref } from 'vue'
import type { NextStep, NextStepsPayload } from '../../types/setup'

/** How many follow-ups a conversation shows at once. */
const MAX_STEPS = 3

/**
 * The follow-ups a tool offered after it ran (a chat scan: "Look closer at 10.0.0.5", "Run this scan every night"). They are the tool's
 * own fixed sentences, never the model's words. They belong to the conversation the event came from, show at most three, each once,
 * the latest tool's first (a second scan in the same run knows more than the first), and go when the owner sends the next message;
 * an event already seen (a replay after a reconnect) is never shown again.
 */
export function useNextSteps(currentConversationId: Readonly<Ref<string | null>>) {
  const byConversation = ref<Record<string, NextStep[]>>({})
  const seen = new Set<string>()

  function offer(conversationId: string, eventId: string, payload: NextStepsPayload): void {
    if (eventId) {
      if (seen.has(eventId)) return
      seen.add(eventId)
    }
    const list: NextStep[] = []
    for (const step of [...(payload.steps ?? []), ...(byConversation.value[conversationId] ?? [])]) {
      if (list.length >= MAX_STEPS) break
      if (step.label && step.prompt && !list.some((s) => s.prompt === step.prompt)) list.push({ label: step.label, prompt: step.prompt })
    }
    byConversation.value = { ...byConversation.value, [conversationId]: list }
  }

  function clear(conversationId: string | null): void {
    if (!conversationId || !byConversation.value[conversationId]) return
    const { [conversationId]: _gone, ...rest } = byConversation.value
    byConversation.value = rest
  }

  const visible = computed(() => (currentConversationId.value ? byConversation.value[currentConversationId.value] ?? [] : []))

  return { offer, clear, visible }
}
