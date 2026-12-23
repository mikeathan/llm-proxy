import { describe, expect, it, vi, beforeEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { memoryStorage } from '../../../helpers/memoryStorage'
import type { SessionBrief } from '../../../../types/assistant'

const today = new Date().toISOString()
const SESSIONS: SessionBrief[] = [
  { id: 'c1', snippet: 'Plan the NAS migration', updated_at: today },
  { id: 'c2', snippet: 'Summarise the logs', updated_at: today, running: true },
  { id: 'h1', snippet: 'From telegram', updated_at: today, source: 'webhook-telegram' },
]

async function mountList(sessions: SessionBrief[] = SESSIONS, workspaceId = 'ws') {
  // Pins persist through usePersistedState; a fresh module per test keeps the
  // singleton's state from leaking between tests.
  vi.resetModules()
  const { default: ChatSessionList } = await import('../../../../components/AgentIde/assistant/ChatSessionList.vue')
  const handlers = { onLoad: vi.fn(), onDelete: vi.fn(), onRename: vi.fn(), onCancel: vi.fn() }
  const w = mount(ChatSessionList, {
    props: { sessions, currentSessionId: 'c1', workspaceId },
    attrs: handlers,
    global: { stubs: { Icon: true, teleport: true } },
  })
  const button = (name: RegExp) => w.findAll('button').find((b) => name.test(b.attributes('aria-label') ?? '') || name.test(b.text()))
  const headings = () => w.findAll('[data-test="session-group"]').map((g) => g.text())
  // A row's action: open the ⋯ menu named after the conversation, then pick from it.
  const act = async (title: string, item: string) => {
    await w.get(`button[aria-label="Actions for ${title}"]`).trigger('click')
    await w.get(`[data-test="session-${item}"]`).trigger('click')
  }
  const search = async (text: string) => {
    if (!w.find('input[type="search"]').exists()) await w.get('[data-test="sessions-search"]').trigger('click')
    await w.get('input[type="search"]').setValue(text)
  }
  return { w, button, act, search, headings, ...handlers }
}

describe('ChatSessionList', () => {
  beforeEach(() => {
    vi.stubGlobal('localStorage', memoryStorage())
  })

  it('groups conversations, marks the open one and a running one in words', async () => {
    const { w, headings } = await mountList()
    expect(headings()).toEqual(['Today', 'Webhook'])
    expect(w.get('[aria-current="true"]').text()).toContain('Plan the NAS migration')
    expect(w.text()).toContain('Running')
  })

  it('says in words that a conversation ended in a failure, and a running one is not called failed', async () => {
    const { w } = await mountList([
      { id: 'f1', snippet: 'Check the router', updated_at: today, failed: true },
      { id: 'f2', snippet: 'Still going', updated_at: today, failed: true, running: true },
    ])
    expect(w.text().match(/Failed/g)).toHaveLength(1)
    expect(w.text()).toContain('Running')
  })

  it('opens a conversation', async () => {
    const { button, onLoad } = await mountList()
    await button(/^summarise the logs/i)!.trigger('click')
    expect(onLoad).toHaveBeenCalledWith('c2')
  })

  it('asks to delete every chat from the list menu', async () => {
    const { w } = await mountList()
    await w.get('[data-test="sessions-menu"]').trigger('click')
    await w.get('[data-test="sessions-clear"]').trigger('click')
    expect(w.emitted('clear-all')).toHaveLength(1)
  })

  it('searches conversation titles, and closing the search shows them all again', async () => {
    const { w, headings, search } = await mountList()
    expect(w.find('input[type="search"]').exists()).toBe(false)
    await search('nas')
    expect(headings()).toEqual(['Today'])
    expect(w.text()).not.toContain('Summarise the logs')
    await search('nothing like this')
    expect(w.text()).toMatch(/no chat matches/i)
    await w.get('[data-test="sessions-search"]').trigger('click')
    expect(headings()).toEqual(['Today', 'Webhook'])
  })

  it('pins a conversation to the top, per workspace, and remembers it', async () => {
    const first = await mountList()
    await first.act('Summarise the logs', 'pin')
    expect(first.headings()[0]).toBe('Pinned')
    await first.w.get('button[aria-label="Actions for Summarise the logs"]').trigger('click')
    expect(first.w.get('[data-test="session-pin"]').text()).toBe('Unpin')

    // A fresh page load reads the stored pins back; another workspace has its own.
    const again = await mountList()
    expect(again.headings()[0]).toBe('Pinned')
    const other = await mountList(SESSIONS, 'ws-2')
    expect(other.headings()[0]).toBe('Today')
  })

  it('deletes and stops from the row menu, and offers Stop only on a running one', async () => {
    const { w, act, onDelete, onCancel } = await mountList()
    await act('Plan the NAS migration', 'delete')
    expect(onDelete).toHaveBeenCalledWith('c1')
    await act('Summarise the logs', 'stop')
    expect(onCancel).toHaveBeenCalledWith('c2')
    await w.get('button[aria-label="Actions for Plan the NAS migration"]').trigger('click')
    expect(w.find('[data-test="session-stop"]').exists()).toBe(false)
  })

  it('renames inline', async () => {
    const { w, act, onRename } = await mountList()
    await act('Plan the NAS migration', 'rename')
    const input = w.get('input[aria-label="Conversation title"]')
    await input.setValue('NAS move')
    await input.trigger('keydown', { key: 'Enter' })
    expect(onRename).toHaveBeenCalledWith('c1', 'NAS move')
  })

  it('says when the workspace has no conversation yet', async () => {
    const { w } = await mountList([])
    expect(w.text()).toMatch(/no chats yet/i)
    expect(w.find('[data-test="sessions-search"]').exists()).toBe(false)
  })
})
