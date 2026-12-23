import { computed, type Ref } from 'vue'
import { parsePanelDef } from '../../domain/panels'
import { isRecord, isText, lastOf, noteOf, useOfferState } from './useOfferState'
import type { BoardDraft, BoardDraftCard, ToolCardPayload } from '../../types/panels'

/** The card kind the Agents stack's propose_board tool sends; the chat draws no other kind here. */
export const BOARD_DRAFT_KIND = 'board_draft'

const MAX_CARDS = 10
const MAX_DISMISSED = 50

/** A board as the tool checked it; anything that is not one is null, so a card never draws a shape it does not know. */
function parseBoard(data: unknown): BoardDraft | null {
  if (!isRecord(data) || !isText(data.title) || !data.title.trim() || !Array.isArray(data.sections) || !data.sections.length) return null
  const sections: BoardDraft['sections'] = []
  for (const s of data.sections) {
    if (!isRecord(s) || !Array.isArray(s.panels) || !s.panels.length || (s.title !== undefined && !isText(s.title))) return null
    const panels = s.panels.map(parsePanelDef)
    if (panels.some((p) => p === null)) return null
    sections.push({ ...(isText(s.title) && s.title ? { title: s.title } : {}), panels: panels as NonNullable<(typeof panels)[number]>[] })
  }
  return { title: data.title, sections }
}

function parseCards(data: unknown): BoardDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is BoardDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseBoard(c.board) !== null
    && (c.added === undefined || typeof c.added === 'boolean') && (c.note === undefined || isText(c.note)))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The boards the assistant proposed in the chat (several checked panels laid out in sections; only the owner adds it). Works as usePanelDrafts does:
 * one open card per board title in a conversation, so a replayed event does not stack a second one and a redraft replaces the one still on offer; an
 * added card is frozen, and a later, different draft gets a card of its own; "Not now" hides that draft; all of it is kept in this browser.
 */
export function useBoardDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<BoardDraftCard[]>('board-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('board-drafts-dismissed', parseKeys, [], storage)
  const contentOf = (c: Pick<BoardDraftCard, 'board'>) => JSON.stringify(c.board)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== BOARD_DRAFT_KIND) return
    const board = parseBoard(payload.data)
    if (!board) return
    const note = noteOf(payload.data)
    const base = `${conversationId}|${payload.workspace_id}|${board.title}`
    const content = contentOf({ board })
    const same = cards.value.filter((c) => c.key === base || c.key.startsWith(base + '#'))
    if (dismissed.value.some((d) => d.startsWith(base + '#') && d.endsWith('#' + content))) return
    if (same.some((c) => contentOf(c) === content)) return
    const open = same.find((c) => !c.added)
    if (open) {
      open.board = board
      open.note = note
      return
    }
    const key = same.length ? `${base}#${same.length + 1}` : base
    cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, board, ...(note ? { note } : {}) }], MAX_CARDS)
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
