import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { ToolCardPayload } from '../../types/panels'
import type { WidgetDraftCard } from '../../types/widgets'

/** The card kind the Agents stack's propose_widget tool sends; the chat draws no other kind here. */
export const WIDGET_DRAFT_KIND = 'widget_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

type Offered = Pick<WidgetDraftCard, 'build' | 'title' | 'request' | 'replaces' | 'replaces_title'>

const optText = (v: unknown) => v === undefined || isText(v)

/** A started build as the tool described it; anything else is null, so a card never draws a shape it does not know. */
function parseOffered(data: unknown): Offered | null {
  if (!isRecord(data) || !isText(data.build) || !data.build || !isText(data.title) || !isText(data.request) || !optText(data.replaces) || !optText(data.replaces_title)) return null
  return {
    build: data.build, title: data.title, request: data.request,
    ...(data.replaces ? { replaces: data.replaces as string, replaces_title: (data.replaces_title as string | undefined) || (data.replaces as string) } : {}),
  }
}

function parseCards(data: unknown): WidgetDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is WidgetDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseOffered(c) !== null && (c.added === undefined || typeof c.added === 'boolean'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/** The widget builds the assistant started in the chat: one card per build, so a replayed event never stacks a second one. "Not now" hides that build. */
export function useWidgetDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<WidgetDraftCard[]>('widget-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('widget-drafts-dismissed', parseKeys, [], storage)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== WIDGET_DRAFT_KIND) return
    const parsed = parseOffered(payload.data)
    if (!parsed) return
    const key = `${conversationId}|${payload.workspace_id}|${parsed.build}`
    if (dismissed.value.includes(key) || cards.value.some((c) => c.key === key)) return
    cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, ...parsed }], MAX_CARDS)
  }

  function dismiss(key: string): void {
    dismissed.value = lastOf([...dismissed.value, key], MAX_DISMISSED)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  function markAdded(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.added = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markAdded, visible }
}
