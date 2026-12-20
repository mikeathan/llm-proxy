import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { ToolCardPayload } from '../../types/panels'
import type { ScriptDraftCard } from '../../types/agentHousekeeping'

/** The card kind the Agents stack's propose_script_source tool sends; the chat draws no other kind here. */
export const SCRIPT_DRAFT_KIND = 'script_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

interface Offered { build: string; request: string; source: string; read: string; source_kind?: 'mcp' }

/** A started build as the tool described it; anything else is null, so a card never draws a shape it does not know. */
function parseOffered(data: unknown): Offered | null {
  if (!isRecord(data) || !isText(data.build) || !data.build || !isText(data.request) || !isText(data.source) || !isText(data.read)) return null
  return { build: data.build, request: data.request, source: data.source, read: data.read, ...(data.source_kind === 'mcp' ? { source_kind: 'mcp' as const } : {}) }
}

function parseCards(data: unknown): ScriptDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is ScriptDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseOffered(c) !== null && (c.added === undefined || typeof c.added === 'boolean') && (c.placed === undefined || typeof c.placed === 'boolean') && (c.replaced === undefined || typeof c.replaced === 'boolean') && (c.offeredAt === undefined || typeof c.offeredAt === 'number') && (c.scriptId === undefined || isText(c.scriptId)))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The script builds the assistant started in the chat. One card per build id, so a replayed event never stacks a second one; a new build (a later
 * request) gets a card of its own. "Not now" hides that build; all of it is kept in this browser.
 */
export function useScriptDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<ScriptDraftCard[]>('script-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('script-drafts-dismissed', parseKeys, [], storage)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== SCRIPT_DRAFT_KIND) return
    const parsed = parseOffered(payload.data)
    if (!parsed) return
    const key = `${conversationId}|${payload.workspace_id}|${parsed.build}`
    if (dismissed.value.includes(key) || cards.value.some((c) => c.key === key)) return
    cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, offeredAt: Date.now(), ...parsed }], MAX_CARDS)
  }

  function dismiss(key: string): void {
    dismissed.value = lastOf([...dismissed.value, key], MAX_DISMISSED)
    cards.value = cards.value.filter((c) => c.key !== key)
  }

  function markAdded(key: string, scriptId?: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (!card) return
    card.added = true
    if (scriptId) card.scriptId = scriptId
  }

  function markReplaced(key: string, scriptId: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (!card) return
    card.added = true
    card.replaced = true
    card.scriptId = scriptId
  }

  function markPlaced(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.placed = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markAdded, markReplaced, markPlaced, visible }
}
