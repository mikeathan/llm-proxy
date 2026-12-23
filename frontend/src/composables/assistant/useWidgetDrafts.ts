import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import { isPiece } from '../../domain/panels'
import type { PanelPiece, ToolCardPayload } from '../../types/panels'
import type { WidgetDraftCard } from '../../types/widgets'

/** The card kind the Agents stack's propose_widget tool sends; the chat draws no other kind here. */
export const WIDGET_DRAFT_KIND = 'widget_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

type Offered = Pick<WidgetDraftCard, 'build' | 'title' | 'request' | 'replaces' | 'replaces_title' | 'replaces_reads' | 'readings' | 'every'>

const optText = (v: unknown) => v === undefined || isText(v)

/** The calls a widget would be given the answers of: a list the card can show whole, or none. */
const optReadings = (v: unknown): v is PanelPiece[] | undefined => v === undefined || (Array.isArray(v) && v.every(isPiece))

/** A started build as the tool described it; anything else is null, so a card never draws a shape it does not know. */
function parseOffered(data: unknown): Offered | null {
  if (!isRecord(data) || !isText(data.build) || !data.build || !isText(data.title) || !isText(data.request) || !optText(data.replaces) || !optText(data.replaces_title)) return null
  // A reading this page cannot show is one the owner could not approve, so the whole card is refused rather than shown without it.
  if (!optReadings(data.readings) || (data.every !== undefined && typeof data.every !== 'number')) return null
  return {
    build: data.build, title: data.title, request: data.request,
    ...(data.replaces ? { replaces: data.replaces as string, replaces_title: (data.replaces_title as string | undefined) || (data.replaces as string) } : {}),
    ...(data.replaces && data.replaces_reads === true ? { replaces_reads: true } : {}),
    ...(data.readings?.length ? { readings: data.readings, ...(data.every ? { every: data.every as number } : {}) } : {}),
  }
}

function parseCards(data: unknown): WidgetDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is WidgetDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseOffered(c) !== null && (c.added === undefined || typeof c.added === 'boolean') && optText(c.change) && optText(c.before))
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

  // The card goes on with another build. The build it leaves is noted as handled, or the chat's own event for it, replayed, would bring its card back.
  function follow(key: string, build: string, rest: Pick<WidgetDraftCard, 'change' | 'before'>): void {
    const card = cards.value.find((c) => c.key === key)
    if (!card) return
    dismissed.value = lastOf([...dismissed.value, key], MAX_DISMISSED)
    const { change: _change, before: _before, ...kept } = card
    const next: WidgetDraftCard = { ...kept, ...rest, build, key: `${card.conversationId}|${card.workspace_id}|${build}` }
    cards.value = cards.value.map((c) => (c === card ? next : c))
  }

  /** The owner asked for a change of the draft: the card follows the new build and keeps the one it came from. */
  function rebuild(key: string, build: string, change: string): void {
    follow(key, build, { change, before: cards.value.find((c) => c.key === key)?.build })
  }

  /** A build that failed is tried again: the card follows the new one, which is of the same change. */
  function retry(key: string, build: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) follow(key, build, { ...(card.change ? { change: card.change } : {}), ...(card.before ? { before: card.before } : {}) })
  }

  /** Back to the build the last change was made from. */
  function goBack(key: string): void {
    const before = cards.value.find((c) => c.key === key)?.before
    if (before) follow(key, before, {})
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markAdded, rebuild, retry, goBack, visible }
}
