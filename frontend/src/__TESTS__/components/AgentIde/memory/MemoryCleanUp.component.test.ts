import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { flushPromises, mount, type VueWrapper } from '@vue/test-utils'
import MemoryCleanUp from '../../../../components/AgentIde/memory/MemoryCleanUp.vue'
import { MemoryService } from '../../../../services/memory/memoryService'
import type { ArchivedMemory, DuplicateGroup, StaleMemory } from '../../../../types/memory'

const toast = vi.hoisted(() => ({ error: vi.fn(), warn: vi.fn(), undoable: vi.fn() }))
vi.mock('../../../../composables/useToast', () => ({ useToast: () => toast }))

const stale = (id: number, title: string): StaleMemory => ({
  id, workspace_id: 'ws', memory_type: 'long_term', title, content: `content of ${title}`, source: 'agent',
  created_at: '2026-09-01 10:00:00', updated_at: '2026-09-01 10:00:00', reason: 'never used',
})
const gone = (id: number, title: string): ArchivedMemory => ({ ...stale(id, title), archived_at: '2026-12-01 10:00:00', run: 'r1', reason: 'never used' })

const mounted: VueWrapper[] = []
async function mountView(proposals: StaleMemory[], archived: ArchivedMemory[] = [], groups: DuplicateGroup[] = []) {
  vi.spyOn(MemoryService, 'stale').mockResolvedValue({ proposals, after_days: 30 })
  vi.spyOn(MemoryService, 'archived').mockResolvedValue(archived)
  vi.spyOn(MemoryService, 'duplicates').mockResolvedValue(groups)
  const w = mount(MemoryCleanUp, { props: { workspaceId: 'ws' }, global: { stubs: { Icon: true } } })
  mounted.push(w)
  await flushPromises()
  return w
}

describe('MemoryCleanUp', () => {
  beforeEach(() => vi.clearAllMocks())

  it('offers the copies of a repeated fact for archiving, never the one it keeps, with Undo', async () => {
    const group: DuplicateGroup = { keep: stale(1, 'keeper'), copies: [stale(2, 'copy')], reason: 'says the same as another fact' }
    const w = await mountView([], [], [group])
    expect(w.find('[data-test="cleanup-empty"]').exists()).toBe(false)
    expect(w.get('[data-test="cleanup-group"]').text()).toContain('content of keeper')
    const archive = vi.spyOn(MemoryService, 'archiveDuplicates').mockResolvedValue({ run: 'run-3', archived: [2], skipped: [] })
    const restore = vi.spyOn(MemoryService, 'restore').mockResolvedValue({ restored: 1, skipped: [] })
    await w.get('[data-test="cleanup-archive-copies"]').trigger('click')
    await flushPromises()
    expect(archive).toHaveBeenCalledWith('ws', [2])
    toast.undoable.mock.calls[0]![1]()
    await flushPromises()
    expect(restore).toHaveBeenCalledWith('ws', { run: 'run-3' })
  })

  afterEach(() => { mounted.splice(0).forEach((w) => w.unmount()); vi.restoreAllMocks() })

  it('says so when there is nothing to clean up', async () => {
    const w = await mountView([])
    expect(w.get('[data-test="cleanup-empty"]').text()).toBe('Nothing to clean up.')
    expect(w.find('[data-test="cleanup-archived"]').exists()).toBe(false)
  })

  it('archives only the ticked facts, then offers Undo for the whole run', async () => {
    const w = await mountView([stale(1, 'alpha'), stale(2, 'beta')])
    const archive = vi.spyOn(MemoryService, 'archive').mockResolvedValue({ run: 'run-9', archived: [2], skipped: [] })
    const restore = vi.spyOn(MemoryService, 'restore').mockResolvedValue({ restored: 1, skipped: [] })
    expect(w.get('[data-test="cleanup-archive"]').attributes('disabled')).toBeDefined()
    await w.findAll('[data-test="cleanup-list"] input')[1]!.setValue(true)
    await w.get('[data-test="cleanup-archive"]').trigger('click')
    await flushPromises()
    expect(archive).toHaveBeenCalledWith('ws', [2])
    expect(toast.undoable).toHaveBeenCalledOnce()
    toast.undoable.mock.calls[0]![1]()
    await flushPromises()
    expect(restore).toHaveBeenCalledWith('ws', { run: 'run-9' })
  })

  it('tells the operator about facts that were skipped because they changed since the list was drawn', async () => {
    const w = await mountView([stale(1, 'alpha')])
    vi.spyOn(MemoryService, 'archive').mockResolvedValue({ run: '', archived: [], skipped: [1] })
    await w.findAll('[data-test="cleanup-list"] input')[0]!.setValue(true)
    await w.get('[data-test="cleanup-archive"]').trigger('click')
    await flushPromises()
    expect(toast.warn).toHaveBeenCalledWith(expect.stringContaining('1 fact not archived'))
    expect(toast.undoable).not.toHaveBeenCalled()
  })

  it('Keep sends just that fact', async () => {
    const w = await mountView([stale(1, 'alpha'), stale(2, 'beta')])
    const keep = vi.spyOn(MemoryService, 'keep').mockResolvedValue({ kept: 1 })
    await w.findAll('[data-test="cleanup-keep"]')[1]!.trigger('click')
    await flushPromises()
    expect(keep).toHaveBeenCalledWith('ws', [2])
  })

  it('lists archived facts and restores one by id', async () => {
    const w = await mountView([], [gone(7, 'old fact')])
    expect(w.get('[data-test="cleanup-archived"]').text()).toContain('Archived (1)')
    const restore = vi.spyOn(MemoryService, 'restore').mockResolvedValue({ restored: 1, skipped: [] })
    await w.get('[data-test="cleanup-restore"]').trigger('click')
    await flushPromises()
    expect(restore).toHaveBeenCalledWith('ws', { ids: [7] })
  })

  it('shows the reason a restore was refused', async () => {
    const w = await mountView([], [gone(7, 'old fact')])
    vi.spyOn(MemoryService, 'restore').mockResolvedValue({ restored: 0, skipped: [7] })
    await w.get('[data-test="cleanup-restore"]').trigger('click')
    await flushPromises()
    expect(toast.warn).toHaveBeenCalledWith(expect.stringContaining('saved again'))
  })
})
