import { computed, type Ref } from 'vue'
import type { DraftCard, DraftReadyPayload } from '../../types/setup'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'

/** How many drafts, and "Not now" answers, are kept across a reload; the oldest go first. */
const MAX_CARDS = 20
const MAX_DISMISSED = 100
const TRIGGERS = ['cron', 'interval', 'manual']

/** A stored draft card as offer() wrote it; anything else is dropped. */
function parseCards(data: unknown): DraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is DraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.name) && isText(c.task) && isText(c.workspace_id)
    && isRecord(c.trigger) && TRIGGERS.includes(c.trigger.type as string) && isText(c.trigger.value)
    && Array.isArray(c.tools) && c.tools.every(isText)
    && (c.notes === undefined || (Array.isArray(c.notes) && c.notes.every(isText)))
    && (c.saved === undefined || typeof c.saved === 'boolean'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The drafts the assistant offered in the chat (a checked proposal for an automation; only the owner saves it). A card belongs to the
 * conversation the event came from and is the same card for the same name: a replayed event (a reconnect, a reload) does not stack a
 * second one, and a redraft with the same name (the owner asked for 3 am instead of 2 am) replaces the draft still on offer, so Save
 * never writes the old one. A saved card is frozen: the automation exists. "Not now" hides that draft, a replay included; a changed
 * draft of the same name shows again. Cards, their saved state and "Not now" are kept in this browser (useOfferState), so a reload
 * shows a saved card as saved rather than offering Save again.
 */
export function useDraftCards(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<DraftCard[]>('draft-cards', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('draft-cards-dismissed', parseKeys, [], storage)

  const keyOf = (conversationId: string, p: DraftReadyPayload) => `${conversationId}|${p.workspace_id}|${p.name}`
  const contentOf = (p: DraftReadyPayload) => JSON.stringify([p.task, p.trigger, p.tools, p.notes ?? []])

  function offer(conversationId: string, payload: DraftReadyPayload): void {
    const key = keyOf(conversationId, payload)
    const content = contentOf(payload)
    if (dismissed.value.includes(key + '#' + content)) return
    const existing = cards.value.find((c) => c.key === key)
    if (!existing) {
      cards.value = lastOf([...cards.value, { ...payload, key, conversationId, saved: false }], MAX_CARDS)
      return
    }
    if (!existing.saved) Object.assign(existing, payload)
  }

  function dismiss(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) dismissed.value = lastOf([...dismissed.value, key + '#' + contentOf(card)], MAX_DISMISSED)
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
