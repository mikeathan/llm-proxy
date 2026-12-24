import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { ToolCardPayload } from '../../types/panels'
import type { PlacesMapCard } from '../../types/places'

/** The card kind the places_nearby tool sends (backend/internal/app/places_tools.go). */
export const PLACES_MAP_KIND = 'places_map'

const MAX_CARDS = 20
/** A kept result's id, as the server makes it. */
const RESULT_ID = /^[0-9a-f]{8,64}$/

const isCard = (c: unknown): c is PlacesMapCard => isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.id) && RESULT_ID.test(c.id)
const parseCards = (data: unknown): PlacesMapCard[] | null => (Array.isArray(data) ? data.filter(isCard) : null)

/** The maps the assistant showed in the chat. A card keeps the id of the server's result and no place, so nothing about where the owner is stays in the browser. */
export function usePlacesMaps(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<PlacesMapCard[]>('places-maps', parseCards, [], storage)
  // A conversation's cards come again with every load of it; one that was hidden stays hidden.
  const hidden = useOfferState<string[]>('places-maps-hidden', (d) => (Array.isArray(d) ? d.filter(isText) : null), [], storage)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== PLACES_MAP_KIND || !isRecord(payload.data)) return
    const card = { key: `${conversationId}|${String(payload.data.id)}`, conversationId, id: payload.data.id }
    if (!isCard(card) || hidden.value.includes(card.key) || cards.value.some((c) => c.key === card.key)) return
    cards.value = lastOf([...cards.value, card], MAX_CARDS)
  }

  function dismiss(key: string): void {
    cards.value = cards.value.filter((c) => c.key !== key)
    hidden.value = lastOf([...hidden.value, key], MAX_CARDS * 5)
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, visible }
}
