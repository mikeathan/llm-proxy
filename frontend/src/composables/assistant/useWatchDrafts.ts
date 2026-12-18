import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { ToolCardPayload } from '../../types/panels'
import type { ValueWatch, WatchDraftCard, WatchOp } from '../../types/agentHousekeeping'

/** The card kind the Agents stack's propose_watch tool sends; the chat draws no other kind here. */
export const WATCH_DRAFT_KIND = 'watch_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100
const OPS: readonly WatchOp[] = ['above', 'below', 'changes', 'moves']

/** A watch as the tool checked it; anything that is not one is null, so a card never draws a shape it does not know. */
function parseWatch(w: unknown): ValueWatch | null {
  if (!isRecord(w) || !isText(w.id) || !w.id || !isText(w.label) || !isText(w.source) || !isText(w.read) || !isText(w.field)) return null
  if (!OPS.includes(w.op as WatchOp) || typeof w.every !== 'number' || typeof w.enabled !== 'boolean') return null
  if (w.value !== undefined && typeof w.value !== 'number') return null
  return w as unknown as ValueWatch
}

interface Offered { watch: ValueWatch; now: string; channels: string[] }

function parseOffered(data: unknown): Offered | null {
  if (!isRecord(data)) return null
  const watch = parseWatch(data.watch)
  if (!watch || !isText(data.now) || !Array.isArray(data.channels) || !data.channels.every(isText)) return null
  return { watch, now: data.now, channels: data.channels }
}

function parseCards(data: unknown): WatchDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is WatchDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseOffered(c) !== null && (c.started === undefined || typeof c.started === 'boolean'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The watches the assistant proposed in the chat (a checked watch with the number now; only the owner starts it). Works as usePanelDrafts does: one open
 * card per watch name in a conversation, so a replayed event does not stack a second one and a redraft replaces the one still on offer; a started card is
 * frozen, and a later, different draft gets a card of its own; "Not now" hides that draft; all of it is kept in this browser.
 */
export function useWatchDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<WatchDraftCard[]>('watch-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('watch-drafts-dismissed', parseKeys, [], storage)
  const contentOf = (c: Pick<WatchDraftCard, 'watch'>) => JSON.stringify(c.watch)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== WATCH_DRAFT_KIND) return
    const parsed = parseOffered(payload.data)
    if (!parsed) return
    const base = `${conversationId}|${payload.workspace_id}|${parsed.watch.id}`
    const content = contentOf(parsed)
    const same = cards.value.filter((c) => c.key === base || c.key.startsWith(base + '#'))
    if (dismissed.value.some((d) => d.startsWith(base + '#') && d.endsWith('#' + content))) return
    if (same.some((c) => contentOf(c) === content)) return
    const open = same.find((c) => !c.started)
    if (open) {
      open.watch = parsed.watch
      open.now = parsed.now
      open.channels = parsed.channels
      return
    }
    const key = same.length ? `${base}#${same.length + 1}` : base
    cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, ...parsed }], MAX_CARDS)
  }

  function dismiss(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) dismissed.value = lastOf([...dismissed.value, key + '#' + contentOf(card)], MAX_DISMISSED)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  function markStarted(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.started = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markStarted, visible }
}
