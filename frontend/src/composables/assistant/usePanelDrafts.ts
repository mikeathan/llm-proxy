import { computed, type Ref } from 'vue'
import { parsePanelDef } from '../../domain/panels'
import { isRecord, isText, lastOf, noteOf, useOfferState } from './useOfferState'
import type { PanelDraftCard, PanelDef, ToolCardPayload } from '../../types/panels'

/** The card kind the Agents stack's propose_panel tool sends; the chat draws no other kind. */
export const PANEL_DRAFT_KIND = 'panel_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

function parseCards(data: unknown): PanelDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is PanelDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parsePanelDef(c.panel) !== null
    && (c.added === undefined || typeof c.added === 'boolean') && (c.note === undefined || isText(c.note))
    && (c.replaces === undefined || (isRecord(c.replaces) && isText(c.replaces.id) && isText(c.replaces.title))))
}

/** The saved panel a draft replaces, from the card's data (the tool adds replaces and replaces_title beside the panel). */
function replacesOf(data: unknown): PanelDraftCard['replaces'] {
  if (!isRecord(data) || !isText(data.replaces) || !data.replaces) return undefined
  return { id: data.replaces, title: isText(data.replaces_title) ? data.replaces_title : data.replaces }
}

/** The panel alone, without the draft's own fields, as it is saved. */
function panelOnly(panel: PanelDef): PanelDef {
  const { replaces: _r, replaces_title: _t, note: _n, ...rest } = panel as PanelDef & { replaces?: unknown; replaces_title?: unknown; note?: unknown }
  return rest
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The panels the assistant proposed in the chat (a checked panel; only the owner adds it, with the passphrase). Works as useDraftCards does:
 * one open card per panel id in a conversation, so a replayed event does not stack a second one and a redraft replaces the one still on
 * offer; an added card is frozen, and a later, different draft of the same panel (a change asked for after it was added) gets a card of its
 * own; "Not now" hides that draft; all of it is kept in this browser. A card of a kind the chat does not know, or data that is not a panel,
 * is dropped.
 */
export function usePanelDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<PanelDraftCard[]>('panel-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('panel-drafts-dismissed', parseKeys, [], storage)

  const contentOf = (c: Pick<PanelDraftCard, 'panel'>) => JSON.stringify(c.panel)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== PANEL_DRAFT_KIND) return
    const parsed = parsePanelDef(payload.data)
    if (!parsed) return
    const panel = panelOnly(parsed)
    const replaces = replacesOf(payload.data)
    const note = noteOf(payload.data)
    const base = `${conversationId}|${payload.workspace_id}|${panel.id}`
    const content = contentOf({ panel })
    const same = cards.value.filter((c) => c.key === base || c.key.startsWith(base + '#'))
    if (dismissed.value.some((d) => d.startsWith(base + '#') && d.endsWith('#' + content))) return
    // A replayed event, or the draft already added: nothing new.
    if (same.some((c) => contentOf(c) === content)) return
    const open = same.find((c) => !c.added)
    if (open) {
      open.panel = panel
      open.replaces = replaces
      open.note = note
      return
    }
    const key = same.length ? `${base}#${same.length + 1}` : base
    cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, panel, ...(replaces ? { replaces } : {}), ...(note ? { note } : {}) }], MAX_CARDS)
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
