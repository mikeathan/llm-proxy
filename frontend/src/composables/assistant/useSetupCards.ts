import { computed, type Ref } from 'vue'
import type { SetupCard, SetupKind, SetupNeededPayload } from '../../types/setup'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'

/** How many cards, and "Not now" answers, are kept across a reload; the oldest go first. */
const MAX_CARDS = 30
const MAX_DISMISSED = 100
const KINDS: readonly SetupKind[] = ['scan_range', 'folder']

/** A stored card as offer() wrote it; anything else is dropped. */
function parseCards(data: unknown): SetupCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is SetupCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && KINDS.includes(c.kind as SetupKind)
    && (c.target === undefined || isText(c.target)) && (c.mode === undefined || c.mode === 'read' || c.mode === 'write'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The setup cards offered in the chat (a tool was refused something only the owner can grant). A card belongs to the conversation the
 * event came from and is the same card for the same block, so a replayed event (a reconnect, a reload) does not stack a second one.
 * The cards and "Not now" are kept in this browser (useOfferState): a reload shows the cards again, and a dismissed one stays gone.
 * A card checks what it offers when it is shown, so one granted since says so.
 */
export function useSetupCards(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<SetupCard[]>('setup-cards', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('setup-cards-dismissed', parseKeys, [], storage)

  const keyOf = (conversationId: string, p: SetupNeededPayload) => `${conversationId}|${p.kind}|${p.mode ?? ''}|${p.target ?? ''}`

  function offer(conversationId: string, payload: SetupNeededPayload): void {
    const key = keyOf(conversationId, payload)
    if (dismissed.value.includes(key) || cards.value.some((c) => c.key === key)) return
    cards.value = lastOf([...cards.value, { ...payload, key, conversationId }], MAX_CARDS)
  }

  function dismiss(key: string): void {
    dismissed.value = lastOf([...dismissed.value.filter((k) => k !== key), key], MAX_DISMISSED)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  /** The cards of the conversation on screen. */
  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))

  return { cards, offer, dismiss, visible }
}
