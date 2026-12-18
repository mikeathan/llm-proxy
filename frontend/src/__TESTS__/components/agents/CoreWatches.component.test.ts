import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import CoreWatches from '../../../components/agents/CoreWatches.vue'

const watches = vi.hoisted(() => ({ list: vi.fn(), add: vi.fn(), remove: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({ WatchesService: watches, ChangesService: { list: vi.fn(), undo: vi.fn() }, IdleService: { list: vi.fn(), keep: vi.fn() } }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const disk = { id: 'disk', label: 'System disk', source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above', value: 80, every: 900, enabled: true, shown: '84', crossed: true }
const nas = { id: 'nas', label: 'NAS used', source: 'nas', read: 'usage', field: 'used', op: 'above', value: 5, every: 900, enabled: true }
const answer = (list: unknown[]) => ({ enabled: true, watches: list, channels: ['telegram'], max: 20 })

async function mountList() {
  const w = mount(CoreWatches, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('CoreWatches', () => {
  beforeEach(() => {
    vi.clearAllMocks()
    watches.remove.mockResolvedValue(undefined)
  })

  it('lists only the watches on this computer, each with how its last look went and Stop', async () => {
    watches.list.mockResolvedValue(answer([nas, disk]))
    const w = await mountList()
    const rows = w.findAll('[data-test="core-watch-row"]')
    expect(rows).toHaveLength(1)
    expect(rows[0]!.text()).toContain('System disk')
    expect(rows[0]!.text()).toContain('goes above 80')
    expect(rows[0]!.text()).toContain('last 84')
    expect(w.text()).not.toContain('NAS used')
  })

  it('shows nothing when no watch is on this computer', async () => {
    watches.list.mockResolvedValue(answer([nas]))
    expect((await mountList()).find('[data-test="core-watches"]').exists()).toBe(false)
  })

  it('says a watch that cannot read, and stops a watch without the panel that showed it', async () => {
    watches.list.mockResolvedValue(answer([{ ...disk, shown: undefined, problem: 'the value is not in the answer' }]))
    const w = await mountList()
    expect(w.text()).toContain('the value is not in the answer')
    await w.get('[data-test="core-watch-stop"]').trigger('click')
    await flushPromises()
    expect(watches.remove).toHaveBeenCalledWith('disk')
    expect(toast.success).toHaveBeenCalledWith('System disk is no longer watched')
  })
})
