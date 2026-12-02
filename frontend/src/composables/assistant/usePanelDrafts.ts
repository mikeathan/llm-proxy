import { computed, type Ref } from 'vue'
import { parsePanelDef } from '../../domain/panels'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { PanelDraftCard, ToolCardPayload } from '../../types/panels'

/** The card kind the Agents stack's propose_panel tool sends; the chat draws no other kind. */
export const PANEL_DRAFT_KIND = 'panel_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

function parseCards(data: unknown): PanelDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is PanelDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parsePanelDef(c.panel) !== null
    && (c.added === undefined || typeof c.added === 'boolean'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The panels the assistant proposed in the chat (a checked panel; only the owner adds it, with the passphrase). Works as useDraftCards does:
 * one card per panel id in a conversation, so a replayed event does not stack a second one and a redraft replaces the one still on offer; an
 * added card is frozen; "Not now" hides that draft; all of it is kept in this browser. A card of a kind the chat does not know, or data that
 * is not a panel, is dropped.
 */
export function usePanelDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<PanelDraftCard[]>('panel-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('panel-drafts-dismissed', parseKeys, [], storage)

  const contentOf = (c: Pick<PanelDraftCard, 'panel'>) => JSON.stringify(c.panel)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== PANEL_DRAFT_KIND) return
    const panel = parsePanelDef(payload.data)
    if (!panel) return
    const key = `${conversationId}|${payload.workspace_id}|${panel.id}`
    if (dismissed.value.includes(key + '#' + contentOf({ panel }))) return
    const existing = cards.value.find((c) => c.key === key)
    if (!existing) {
      cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, panel }], MAX_CARDS)
      return
    }
    if (!existing.added) existing.panel = panel
  }

  function dismiss(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) dismissed.value = lastOf([...dismissed.value, key + '#' + contentOf(card)], MAX_DISMISSED)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  function markAdded(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.added = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markAdded, visible }
}
