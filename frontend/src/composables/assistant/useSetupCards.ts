import { computed, ref, type Ref } from 'vue'
import type { SetupCard, SetupNeededPayload } from '../../types/setup'

/**
 * The setup cards offered in the chat (a tool was refused something only the owner can grant). A card belongs to the conversation the
 * event came from and is the same card for the same block, so a replayed event (a reconnect, a reload) does not stack a second one.
 * "Not now" hides it for the rest of the session, a replay included.
 */
export function useSetupCards(currentConversationId: Readonly<Ref<string | null>>) {
  const cards = ref<SetupCard[]>([])
  const dismissed = new Set<string>()

  const keyOf = (conversationId: string, p: SetupNeededPayload) => `${conversationId}|${p.kind}|${p.mode ?? ''}|${p.target ?? ''}`

  function offer(conversationId: string, payload: SetupNeededPayload): void {
    const key = keyOf(conversationId, payload)
    if (dismissed.has(key) || cards.value.some((c) => c.key === key)) return
    cards.value.push({ ...payload, key, conversationId })
  }

  function dismiss(key: string): void {
    dismissed.add(key)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  /** The cards of the conversation on screen. */
  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))

  return { cards, offer, dismiss, visible }
}
