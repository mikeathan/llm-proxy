import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import PieceWatch from '../../../components/panels/PieceWatch.vue'
import type { PanelPiece, PieceView } from '../../../types/panels'

const watches = vi.hoisted(() => ({ list: vi.fn(), add: vi.fn(), remove: vi.fn() }))
vi.mock('../../../services/agents/housekeepingService', () => ({ WatchesService: watches, ChangesService: { list: vi.fn(), undo: vi.fn() }, IdleService: { list: vi.fn(), keep: vi.fn() } }))
const sourcesService = vi.hoisted(() => ({ list: vi.fn() }))
vi.mock('../../../services/agents/sourcesService', () => ({ SourcesService: sourcesService }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn(), undoable: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const source = { name: 'nas', url: 'http://n', host: 'n', enabled: true, auth_kind: 'none', has_secret: false, tool: 'source__nas',
  reads: [{ name: 'usage', path: '/u', fields: [{ label: 'Used', path: 'used' }] }] }
const piece: PanelPiece = { kind: 'number', title: 'Disk', tool: 'source__nas', args: { read: 'usage' }, path: 'used' }
const view: PieceView = { kind: 'number', title: 'Disk', number: 412 }
const answer = (over: Record<string, unknown> = {}) => ({ enabled: true, watches: [], channels: ['telegram'], max: 20, ...over })

async function mountWatch(p: PanelPiece | undefined = piece, placement: 'face' | 'settings' = 'settings') {
  const w = mount(PieceWatch, { props: { piece: p, view, placement }, global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

describe('PieceWatch', () => {
  beforeEach(async () => {
    vi.clearAllMocks()
    sourcesService.list.mockResolvedValue({ enabled: true, sources: [source] })
    watches.list.mockResolvedValue(answer())
    watches.add.mockResolvedValue({})
    watches.remove.mockResolvedValue(undefined)
    // The page-wide lists are module state: read them again for each test.
    const { useSourceReads } = await import('../../../composables/agents/useSourceReads')
    await useSourceReads().load(true)
  })

  it('offers nothing under a number that no source read picks', async () => {
    expect((await mountWatch({ ...piece, tool: 'mcp__nh__status' })).find('[data-test="piece-watch"]').exists()).toBe(false)
    expect((await mountWatch({ ...piece, path: 'other' })).find('[data-test="piece-watch"]').exists()).toBe(false)
  })

  it('asks one question, pre-filled with the number as it is now, and saves the path of the value', async () => {
    const w = await mountWatch()
    await w.get('[data-test="piece-watch-open"]').trigger('click')
    expect((w.get('[data-test="piece-watch-value"]').element as HTMLInputElement).value).toBe('412')
    expect(w.text()).toContain('Now 412')
    await w.get('[data-test="piece-watch-value"]').setValue(500)
    await w.get('[data-test="piece-watch-form"]').trigger('submit')
    await flushPromises()
    expect(watches.add).toHaveBeenCalledWith({ id: 'disk', label: 'Disk', source: 'nas', read: 'usage', field: 'used', op: 'above', value: 500, every: 3600, enabled: true })
    expect(toast.success).toHaveBeenCalledWith('Disk is watched')
  })

  it('watches a number of this computer with the percent as its unit, saved under the core source', async () => {
    const machine: PanelPiece = { kind: 'number', title: 'System disk', tool: 'machine', path: 'disks.system.used_percent', unit: '%' }
    const w = await mountWatch(machine)
    await w.get('[data-test="piece-watch-open"]').trigger('click')
    expect(w.text()).toContain('%')
    expect(w.find('[data-test="piece-watch-unit"]').exists()).toBe(false)
    await w.get('[data-test="piece-watch-value"]').setValue('80')
    await w.get('[data-test="piece-watch-form"]').trigger('submit')
    await flushPromises()
    expect(watches.add).toHaveBeenCalledWith(expect.objectContaining({ source: '@core', read: 'machine', field: 'disks.system.used_percent', op: 'above', value: 80 }))
  })

  it('takes a move as a percent of the last look, starting at 5 and never in the field unit', async () => {
    sourcesService.list.mockResolvedValue({ enabled: true, sources: [{ ...source, reads: [{ name: 'usage', path: '/u', fields: [{ label: 'Used', path: 'used', unit: 'GB' }] }] }] })
    const { useSourceReads } = await import('../../../composables/agents/useSourceReads')
    await useSourceReads().load(true)
    const w = await mountWatch()
    await w.get('[data-test="piece-watch-open"]').trigger('click')
    await w.get('[data-test="piece-watch-op"]').setValue('moves')
    expect((w.get('[data-test="piece-watch-value"]').element as HTMLInputElement).value).toBe('5')
    expect(w.find('[data-test="piece-watch-unit"]').exists()).toBe(false)
    await w.get('[data-test="piece-watch-value"]').setValue('0')
    expect(w.get('[data-test="piece-watch-save"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="piece-watch-value"]').setValue('7')
    await w.get('[data-test="piece-watch-form"]').trigger('submit')
    await flushPromises()
    expect(watches.add).toHaveBeenCalledWith(expect.objectContaining({ op: 'moves', value: 7 }))
  })

  it('takes a size in a unit the person types and saves it in bytes', async () => {
    sourcesService.list.mockResolvedValue({ enabled: true, sources: [{ ...source, reads: [{ name: 'usage', path: '/u', fields: [{ label: 'Used', path: 'used', unit: 'GB' }] }] }] })
    const { useSourceReads } = await import('../../../composables/agents/useSourceReads')
    await useSourceReads().load(true)
    const w = await mountWatch()
    await w.get('[data-test="piece-watch-open"]').trigger('click')
    expect((w.get('[data-test="piece-watch-value"]').element as HTMLInputElement).value).toBe('')
    expect(w.get('[data-test="piece-watch-save"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="piece-watch-value"]').setValue('500')
    await w.get('[data-test="piece-watch-form"]').trigger('submit')
    await flushPromises()
    expect(watches.add).toHaveBeenCalledWith(expect.objectContaining({ field: 'used', op: 'above', value: 5e11 }))
  })

  it('keeps the card face to what already watches, and starts a watch only in the settings', async () => {
    const face = await mountWatch(piece, 'face')
    expect(face.find('[data-test="piece-watch"]').exists()).toBe(false)
    expect(face.find('[data-test="piece-watch-open"]').exists()).toBe(false)
    expect((await mountWatch(piece, 'settings')).get('[data-test="piece-watch-open"]').text()).toBe('Watch Disk')
  })

  it('shows what watches the number, with the last look, and stops it', async () => {
    watches.list.mockResolvedValue(answer({ watches: [{ id: 'disk', label: 'Disk', source: 'nas', read: 'usage', field: 'used', op: 'above', value: 500, every: 3600, enabled: true, shown: '412' }] }))
    const { useWatches } = await import('../../../composables/agents/useWatches')
    await useWatches().load()
    const w = await mountWatch(piece, 'face')
    expect(w.get('[data-test="piece-watch-row"]').text()).toContain('Watching · goes above 500')
    expect(w.get('[data-test="piece-watch-row"]').text()).toContain('last 412')
    await w.get('[data-test="piece-watch-stop"]').trigger('click')
    await flushPromises()
    expect(watches.remove).toHaveBeenCalledWith('disk')
  })

  it('says why it cannot start when no connector is switched on', async () => {
    watches.list.mockResolvedValue(answer({ channels: [] }))
    const { useWatches } = await import('../../../composables/agents/useWatches')
    await useWatches().load()
    const w = await mountWatch()
    expect(w.get('[data-test="piece-watch-open"]').attributes('disabled')).toBeDefined()
    expect(w.get('[data-test="piece-watch-why"]').text()).toContain('No connector is switched on')
  })
})
