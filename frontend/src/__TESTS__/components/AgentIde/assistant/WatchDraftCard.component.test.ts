import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import WatchDraftCard from '../../../../components/AgentIde/assistant/WatchDraftCard.vue'
import type { WatchDraftCard as Card } from '../../../../types/agentHousekeeping'

const watches = vi.hoisted(() => ({ list: vi.fn(), add: vi.fn(), remove: vi.fn() }))
vi.mock('../../../../services/agents/housekeepingService', () => ({ WatchesService: watches, ChangesService: { list: vi.fn(), undo: vi.fn() }, IdleService: { list: vi.fn(), keep: vi.fn() } }))
const sourcesService = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../../services/agents/sourcesService', () => ({ SourcesService: sourcesService }))
const push = vi.hoisted(() => vi.fn())
vi.mock('vue-router', () => ({ useRouter: () => ({ push }) }))

const card = (over: Partial<Card> = {}): Card => ({
  key: 'a|ws|system-disk', conversationId: 'a', workspace_id: 'ws', now: '84', channels: ['telegram'],
  watch: { id: 'system-disk', label: 'System disk', source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above', value: 80, every: 900, enabled: true },
  ...over,
})
const answer = (over: Record<string, unknown> = {}) => ({ enabled: true, watches: [], channels: ['telegram'], max: 20, ...over })

async function mountCard(c: Card = card()) {
  const w = mount(WatchDraftCard, { props: { card: c }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

async function reloadWatches() {
  const { useWatches } = await import('../../../../composables/agents/useWatches')
  await useWatches().load(true)
}

describe('WatchDraftCard', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    sourcesService.list.mockResolvedValue({ enabled: true, sources: [] })
    watches.list.mockResolvedValue(answer())
    watches.add.mockResolvedValue({})
    await reloadWatches()
  })

  it('says the watch in one sentence with the number now and where the message goes, and offers one primary action', async () => {
    const w = await mountCard()
    expect(w.get('[data-test="watch-draft-sentence"]').text()).toBe('Tell me when System disk goes above 80%, checked every 15 minutes.')
    expect(w.get('[data-test="watch-draft-now"]').text()).toContain('Now 84%')
    expect(w.get('[data-test="watch-draft-now"]').text()).toContain('telegram')
    expect(w.text()).toContain('not started yet')
    expect(w.findAll('[data-test="watch-draft-start"]')).toHaveLength(1)
    expect(w.get('[data-test="watch-draft-start"]').text()).toBe('Start watching')
  })

  it('starts the checked watch as it is, then says where to stop it', async () => {
    const w = await mountCard()
    await w.get('[data-test="watch-draft-start"]').trigger('click')
    await flushPromises()
    expect(watches.add).toHaveBeenCalledWith(card().watch)
    expect(w.emitted('started')).toHaveLength(1)
    expect(w.get('[data-test="watch-draft-started"]').text()).toContain('Watching')
    expect(w.text()).toContain('Agents')
    expect(w.find('[data-test="watch-draft-start"]').exists()).toBe(false)
  })

  it('says why it cannot start when no connector is switched on', async () => {
    watches.list.mockResolvedValue(answer({ channels: [] }))
    await reloadWatches()
    const w = await mountCard()
    expect(w.get('[data-test="watch-draft-start"]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="watch-draft-why"]').text()).toContain('connector')
  })

  it('says why it cannot start when the list is full', async () => {
    watches.list.mockResolvedValue(answer({ max: 1, watches: [{ id: 'other', label: 'o', source: 's', read: 'r', field: 'f', op: 'above', value: 1, every: 300, enabled: true }] }))
    await reloadWatches()
    const w = await mountCard()
    expect(w.get('[data-test="watch-draft-start"]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="watch-draft-why"]').text()).toContain('1 watches')
  })

  it('does not offer Start twice: a watch already there on the same number and line is the started state', async () => {
    watches.list.mockResolvedValue(answer({ watches: [{ ...card().watch, id: 'older' }] }))
    await reloadWatches()
    const w = await mountCard()
    expect(w.find('[data-test="watch-draft-start"]').exists()).toBe(false)
    expect(w.find('[data-test="watch-draft-started"]').exists()).toBe(true)
  })

  it('shows a refused save inline and keeps the button', async () => {
    watches.add.mockRejectedValue(new Error('no'))
    const w = await mountCard()
    await w.get('[data-test="watch-draft-start"]').trigger('click')
    await flushPromises()
    expect(w.get('[data-test="watch-draft-error"]').attributes('role')).toBe('alert')
    expect(w.find('[data-test="watch-draft-start"]').exists()).toBe(true)
    expect(w.emitted('started')).toBeUndefined()
  })

  it('draws the model-written label as text, never as markup', async () => {
    const w = await mountCard(card({ watch: { ...card().watch, label: '<img src=x onerror=alert(1)>' } }))
    expect(w.find('img').exists()).toBe(false)
    expect(w.get('[data-test="watch-draft-sentence"]').text()).toContain('<img src=x onerror=alert(1)>')
  })

  it('Not now dismisses it', async () => {
    const w = await mountCard()
    await w.get('[data-test="watch-draft-dismiss"]').trigger('click')
    expect(w.emitted('dismiss')).toHaveLength(1)
  })
})
