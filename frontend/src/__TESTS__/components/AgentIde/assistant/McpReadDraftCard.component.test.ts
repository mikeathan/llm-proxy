import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import McpReadDraftCard from '../../../../components/AgentIde/assistant/McpReadDraftCard.vue'
import { stagedDrafts } from '../../../../composables/assistant/useComposerDraft'
import type { McpReadDraftCard as Card } from '../../../../types/agentHousekeeping'

const api = vi.hoisted(() => ({ list: vi.fn(), update: vi.fn() }))
vi.mock('../../../../services/mcp/mcpService', () => ({ McpApiService: api }))

const server = (over: Record<string, unknown> = {}) => ({ name: 'nodeherder', url: 'http://x/mcp', enabled: true, trust: 'allow', auth_kind: 'none', has_secret: false, status: 'ready', tools: [], disabled_tools: [], ...over })
const card = (over: Partial<Card> = {}): Card => ({
  key: 'a|ws|nodeherder|garden', conversationId: 'a', workspace_id: 'ws', server: 'nodeherder',
  read: { name: 'garden', tool: 'query_device', args: { target_name: 'Garden temperature', metrics: ['temperature'] }, about: 'The garden temperature' }, ...over,
})

// The servers are shared state that drops when the last consumer unmounts, so each test starts from a fresh read of the list.
const mounted: Array<{ unmount: () => void }> = []

async function mountCard(c: Card = card()) {
  const w = mount(McpReadDraftCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  mounted.push(w)
  await flushPromises()
  return w
}

describe('McpReadDraftCard', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    stagedDrafts.value = {}
    api.list.mockResolvedValue({ enabled: true, servers: [server()] })
    api.update.mockResolvedValue({})
  })

  afterEach(() => {
    while (mounted.length) mounted.pop()!.unmount()
  })

  it('shows the exact call as text, says nothing is saved, and offers one primary action', async () => {
    const w = await mountCard()
    expect(w.get('[data-test="mcp-read-draft-call"]').text()).toBe('nodeherder · garden · query_device')
    expect(w.get('[data-test="mcp-read-draft-args"]').text()).toContain('"target_name": "Garden temperature"')
    expect(w.text()).toContain('not saved yet')
    expect(w.text()).toContain('passphrase')
    expect(w.findAll('[data-test="mcp-read-draft-save"]')).toHaveLength(1)
  })

  it('saves the draft after the reads the server holds now, then offers to build the script', async () => {
    api.list.mockResolvedValue({ enabled: true, servers: [server({ reads: [{ name: 'list', tool: 'list_integrations' }] })] })
    const w = await mountCard()
    await w.get('[data-test="mcp-read-draft-save"]').trigger('click')
    await flushPromises()
    const body = api.update.mock.calls[0]![0]
    expect(body.name).toBe('nodeherder')
    expect(body.reads.map((r: { name: string }) => r.name)).toEqual(['list', 'garden'])
    expect(body.reads[1].args).toEqual({ target_name: 'Garden temperature', metrics: ['temperature'] })
    expect(w.emitted('saved')).toHaveLength(1)
    expect(w.find('[data-test="mcp-read-draft-save"]').exists()).toBe(false)
    await w.get('[data-test="mcp-read-draft-build"]').trigger('click')
    expect(stagedDrafts.value.ws).toEqual({ text: 'The garden read of nodeherder is saved. Build the script I asked for over it.', tool: 'propose_script_source' })
  })

  it('sends one write for a double press', async () => {
    const w = await mountCard()
    const save = w.get('[data-test="mcp-read-draft-save"]')
    await save.trigger('click')
    await save.trigger('click')
    await flushPromises()
    expect(api.update).toHaveBeenCalledTimes(1)
  })

  it('says why when the save is refused, and keeps the card open', async () => {
    api.update.mockRejectedValue(new Error('The passphrase was wrong.'))
    const w = await mountCard()
    await w.get('[data-test="mcp-read-draft-save"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="mcp-read-draft-error"]').text()).toContain('passphrase')
    expect(w.emitted('saved')).toBeUndefined()
    expect(w.find('[data-test="mcp-read-draft-save"]').exists()).toBe(true)
  })

  it('does not overwrite a read that took the name meanwhile, or save to a server that is gone', async () => {
    api.list.mockResolvedValue({ enabled: true, servers: [server({ reads: [{ name: 'garden', tool: 'other' }] })] })
    const w = await mountCard()
    await w.get('[data-test="mcp-read-draft-save"]').trigger('click')
    await flushPromises()
    expect(api.update).not.toHaveBeenCalled()
    expect(w.get('[data-test="mcp-read-draft-error"]').text()).toContain('already has a read named garden')
    api.list.mockResolvedValue({ enabled: true, servers: [] })
    await w.get('[data-test="mcp-read-draft-save"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="mcp-read-draft-error"]').text()).toContain('no longer listed')
  })

  it('shows a card whose call is already saved as saved, after a reload', async () => {
    api.list.mockResolvedValue({ enabled: true, servers: [server({ reads: [{ name: 'garden', tool: 'query_device', args: { target_name: 'Garden temperature', metrics: ['temperature'] } }] })] })
    const w = await mountCard()
    expect(w.find('[data-test="mcp-read-draft-saved"]').exists()).toBe(true)
    expect(w.find('[data-test="mcp-read-draft-save"]').exists()).toBe(false)
  })

  it('draws the call as text, never as markup', async () => {
    const w = await mountCard(card({ read: { name: 'x', tool: '<img src=x onerror=alert(1)>', args: { a: '<b>bold</b>' } } }))
    expect(w.find('img').exists()).toBe(false)
    expect(w.find('b').exists()).toBe(false)
  })
})
