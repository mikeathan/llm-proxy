import { computed, type Ref } from 'vue'
import { isRecord, isText, lastOf, useOfferState } from './useOfferState'
import type { SourceDraft, SourceDraftCard, ToolCardPayload } from '../../types/panels'

/** The card kind the Agents stack's propose_source tool sends. */
export const SOURCE_DRAFT_KIND = 'source_draft'

const MAX_CARDS = 20
const AUTH_KINDS = ['none', 'bearer', 'basic', 'header', 'query']

const isReadShape = (r: unknown) => isRecord(r) && isText(r.name) && isText(r.path)
  && (r.fields === undefined || (Array.isArray(r.fields) && r.fields.every((f) => isRecord(f) && isText(f.label) && isText(f.path))))

/** A drafted source as the card carries it; anything else is null, so a card never draws a shape it does not know. */
export function parseSourceDraft(data: unknown): SourceDraft | null {
  if (!isRecord(data) || !isText(data.name) || !data.name || !isText(data.url) || !isText(data.host) || !AUTH_KINDS.includes(data.auth_kind as string)) return null
  if (!Array.isArray(data.reads) || !data.reads.every(isReadShape)) return null
  return {
    name: data.name, url: data.url, host: data.host, auth_kind: data.auth_kind as SourceDraft['auth_kind'],
    ...(isText(data.about) ? { about: data.about } : {}), ...(isText(data.auth_header) ? { auth_header: data.auth_header } : {}),
    reads: data.reads as SourceDraft['reads'], changes: data.changes === true,
  }
}

function parseCards(data: unknown): SourceDraftCard[] | null {
  if (!Array.isArray(data)) return null
  return data.filter((c): c is SourceDraftCard => isRecord(c) && isText(c.key) && isText(c.conversationId) && isText(c.workspace_id) && parseSourceDraft(c.source) !== null)
}

/**
 * The sources the assistant drafted in the chat (a checked entry with no key). One card per source name in a conversation; a redraft
 * replaces it. Its button opens the form on Agents · Tools, filled in; nothing is saved from the chat. Kept in this browser.
 */
export function useSourceDrafts(currentConversationId: Readonly<Ref<string | null>>, storage?: Storage) {
  const cards = useOfferState<SourceDraftCard[]>('source-drafts', parseCards, [], storage)

  function offer(conversationId: string, payload: ToolCardPayload): void {
    if (payload.kind !== SOURCE_DRAFT_KIND) return
    const source = parseSourceDraft(payload.data)
    if (!source) return
    const key = `${conversationId}|${payload.workspace_id}|${source.name}`
    const existing = cards.value.find((c) => c.key === key)
    if (existing) existing.source = source
    else cards.value = lastOf([...cards.value, { key, conversationId, workspace_id: payload.workspace_id, source }], MAX_CARDS)
  }

  const dismiss = (key: string) => { cards.value = cards.value.filter((c) => c.key !== key) }
  const visible = computed(() => cards.value.filter((c) => c.conversationId === currentConversationId.value))
  return { cards, offer, dismiss, visible }
}
