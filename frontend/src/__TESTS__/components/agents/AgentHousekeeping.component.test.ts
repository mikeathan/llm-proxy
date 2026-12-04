import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import AgentHousekeeping from '../../../components/agents/AgentHousekeeping.vue'

const svc = vi.hoisted(() => ({
  changes: { list: vi.fn(), undo: vi.fn() },
  idle: { list: vi.fn(), keep: vi.fn() },
  watches: { list: vi.fn(), add: vi.fn(), remove: vi.fn() },
  sources: { list: vi.fn() },
}))
vi.mock('../../../services/agents/housekeepingService', () => ({ ChangesService: svc.changes, IdleService: svc.idle, WatchesService: svc.watches }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: svc.sources }))

const source = { name: 'nas', url: 'https://n.example', host: 'n.example', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__nas',
  reads: [{ name: 'disk', path: '/d', fields: [{ label: 'Used', path: 'used' }] }] }

function setup(over: { channels?: string[]; changes?: unknown[] } = {}) {
  svc.changes.list.mockResolvedValue({ changes: over.changes ?? [] })
  svc.idle.list.mockResolvedValue({ items: [{ kind: 'source', name: 'old', idle_days: 40 }], idle_after_days: 30 })
  svc.watches.list.mockResolvedValue({ enabled: true, watches: [], channels: over.channels ?? ['telegram'], max: 20 })
  svc.sources.list.mockResolvedValue({ enabled: true, sources: [source] })
  return mount(AgentHousekeeping, { global: { stubs: { Icon: true } } })
}

describe('AgentHousekeeping', () => {
  beforeEach(() => vi.clearAllMocks())

  it('offers undo only for the newest change when it can be undone', async () => {
    const w = setup({ changes: [{ at: '2026-12-04T10:00:00Z', kind: 'source', name: 'nas', action: 'changed', undoable: true }] })
    await flushPromises()
    expect(w.get('[data-test="changes-undo"]').attributes('disabled')).toBeUndefined()
    svc.changes.undo.mockResolvedValue({ undone: 'The source "nas" was changed back.' })
    await w.get('[data-test="changes-undo"]').trigger('click')
    await flushPromises()
    expect(svc.changes.undo).toHaveBeenCalledOnce()
    // the sources list is read again after an undo, so the page does not show the old item
    expect(svc.sources.list.mock.calls.length).toBeGreaterThan(1)
  })

  it('has no undo when nothing changed', async () => {
    const w = setup()
    await flushPromises()
    expect(w.get('[data-test="changes-undo"]').attributes('disabled')).toBeDefined()
    expect(w.find('[data-test="changes-empty"]').exists()).toBe(true)
  })

  it('keeps an idle item', async () => {
    const w = setup()
    await flushPromises()
    svc.idle.keep.mockResolvedValue({})
    await w.get('[data-test="idle-keep"]').trigger('click')
    expect(svc.idle.keep).toHaveBeenCalledWith('source', 'old', true)
  })

  it('says so when no connector can carry a watch message', async () => {
    const w = setup({ channels: [] })
    await flushPromises()
    expect(w.find('[data-test="watch-no-channel"]').exists()).toBe(true)
  })

  it('saves a watch built from a source read and one of its values', async () => {
    const w = setup()
    await flushPromises()
    svc.watches.add.mockResolvedValue({})
    await w.get('[data-test="watch-add"]').trigger('click')
    await w.get('[data-test="watch-label"]').setValue('Disk used')
    await w.get('[data-test="watch-source"]').setValue('nas')
    await w.get('[data-test="watch-read"]').setValue('disk')
    await w.get('[data-test="watch-field"]').setValue('used')
    await w.get('[data-test="watch-value"]').setValue('90')
    await w.get('[data-test="watch-form"]').trigger('submit')
    expect(svc.watches.add).toHaveBeenCalledWith({ id: 'disk-used', label: 'Disk used', source: 'nas', read: 'disk', field: 'used', op: 'above', value: 90, every: 3600, enabled: true })
  })
})
