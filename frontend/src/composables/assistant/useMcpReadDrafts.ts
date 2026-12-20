import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { ToolCardPayload } from '../../types/panels'
import type { McpReadDraftCard } from '../../types/agentHousekeeping'
import type { McpReadField, McpSavedRead } from '../../types/mcp'

/** The card kind the Agents stack's propose_mcp_read tool sends; the chat draws no other kind here. */
export const MCP_READ_DRAFT_KIND = 'mcp_read_draft'

const MAX_CARDS = 20
const MAX_DISMISSED = 100

function parseField(f: unknown): McpReadField | null {
  if (!isRecord(f) || !isText(f.label) || !f.label || !isText(f.path) || !f.path || (f.unit !== undefined && !isText(f.unit))) return null
  return { label: f.label, path: f.path, ...(f.unit ? { unit: f.unit } : {}) }
}

/** A read as the tool checked it; anything that is not one is null, so a card never draws a shape it does not know. */
function parseRead(r: unknown): McpSavedRead | null {
  if (!isRecord(r) || !isText(r.name) || !r.name || !isText(r.tool) || !r.tool) return null
  if (r.args !== undefined && !isRecord(r.args)) return null
  if (r.about !== undefined && !isText(r.about)) return null
  const fields = r.fields === undefined ? [] : Array.isArray(r.fields) ? r.fields.map(parseField) : null
  if (fields === null || fields.includes(null)) return null
  return {
    name: r.name, tool: r.tool, ...(r.args ? { args: r.args } : {}), ...(r.about ? { about: r.about } : {}),
    ...(fields.length ? { fields: fields as McpReadField[] } : {}),
  }
}

interface Offered { server: string; read: McpSavedRead }

function parseOffered(data: unknown): Offered | null {
  if (!isRecord(data) || !isText(data.server) || !data.server) return null
  const read = parseRead(data.read)
  return read ? { server: data.server, read } : null
}

function parseCards(data: unknown): McpReadDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is McpReadDraftCard =>
    isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseOffered(c) !== null && (c.saved === undefined || typeof c.saved === 'boolean'))
}

const parseKeys = (data: unknown): string[] | null => (Array.isArray(data) ? data.filter(isText) : null)

/**
 * The MCP reads the assistant drafted in the chat (the exact call, already tried once; only the owner saves it, with a step-up). One open card per read
 * name in a conversation, so a replayed event does not stack a second one and a redraft replaces the one still on offer; a saved card is frozen;
 * "Not now" hides that draft; all of it is kept in this browser.
 */
export function useMcpReadDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<McpReadDraftCard[]>('mcp-read-drafts', parseCards, [], storage)
  const dismissed = useOfferState<string[]>('mcp-read-drafts-dismissed', parseKeys, [], storage)
  const contentOf = (c: Pick<McpReadDraftCard, 'server' | 'read'>) => JSON.stringify([c.server, c.read])

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== MCP_READ_DRAFT_KIND) return
    const parsed = parseOffered(payload.data)
    if (!parsed) return
    const base = `${conversationId}|${payload.workspace_id}|${parsed.server}|${parsed.read.name}`
    const content = contentOf(parsed)
    const same = cards.value.filter((c) => c.key === base || c.key.startsWith(base + '#'))
    if (dismissed.value.some((d) => d.startsWith(base + '#') && d.endsWith('#' + content))) return
    if (same.some((c) => contentOf(c) === content)) return
    const open = same.find((c) => !c.saved)
    if (open) {
      open.read = parsed.read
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

  function markSaved(key: string): void {
    const card = cards.value.find((c) => c.key === key)
    if (card) card.saved = true
  }

  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, markSaved, visible }
}
