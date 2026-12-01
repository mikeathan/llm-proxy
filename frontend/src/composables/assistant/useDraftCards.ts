import { computed, ref, type Ref } from 'vue'
import type { DraftCard, DraftReadyPayload } from '../../types/setup'

/**
 * The drafts the assistant offered in the chat (a checked proposal for an automation; only the owner saves it). A card belongs to the
 * conversation the event came from and is the same card for the same name: a replayed event (a reconnect, a reload) does not stack a
 * second one, and a redraft with the same name (the owner asked for 3 am instead of 2 am) replaces the draft still on offer, so Save
 * never writes the old one. A saved card is frozen: the automation exists. "Not now" hides that draft for the rest of the session, a
 * replay included; a changed draft of the same name shows again.
 */
export function useDraftCards(currentConversationId: Readonly<Ref<string | null>>) {
  const cards = ref<DraftCard[]>([])
  const dismissed = new Set<string>()

  const keyOf = (conversationId: string, p: DraftReadyPayload) => `${conversationId}|${p.workspace_id}|${p.name}`
  const contentOf = (p: DraftReadyPayload) => JSON.stringify([p.task, p.trigger, p.tools, p.notes ?? []])

  function offer(conversationId: string, payload: DraftReadyPayload): void {
    const key = keyOf(conversationId, payload)
    const content = contentOf(payload)
    if (dismissed.has(key + '#' + content)) return
    const existing = cards.value.find((c) => c.key === key)
    if (!existing) {
      cards.value.push({ ...payload, key, conversationId, saved: false })
      return
    }
    if (!existing.saved) Object.assign(existing, payload)
  }

  function dismiss(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) dismissed.add(key + '#' + contentOf(card))
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  /** The card's automation now exists: a later draft of the same name no longer replaces it. */
  function markSaved(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.saved = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))

  return { cards, offer, dismiss, markSaved, visible }
}
