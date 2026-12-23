import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises, mount } from '@vue/test-utils'
import { defineComponent } from 'vue'
import type { ModelDownload } from '../../../types/modelHub'

vi.mock('../../../services/modelHubService', () => ({ ModelHubService: { downloads: vi.fn(), start: vi.fn(), pause: vi.fn(), remove: vi.fn(), resume: vi.fn(), file: vi.fn() } }))
const refresh = vi.fn()
vi.mock('../../../composables/models/useModels', () => ({ useModels: () => ({ refresh }) }))
const toast = { success: vi.fn(), error: vi.fn(), info: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const d = (x: Partial<ModelDownload> = {}): ModelDownload => ({ id: 'd1', repo: 'o/m', label: 'Q4', state: 'running', path: '/m/o/m/a.gguf', size_bytes: 10, held_bytes: 5, added_at: '', ...x })

describe('useModelDownloads', () => {
  // The list is shared by the whole app, so each test starts from a fresh module.
  async function setup(first: ModelDownload[]) {
    vi.resetModules()
    const { ModelHubService } = await import('../../../services/modelHubService')
    const { useModelDownloads } = await import('../../../composables/models/useModelDownloads')
    const api = vi.mocked(ModelHubService)
    api.downloads.mockResolvedValue(first)
    let c!: ReturnType<typeof useModelDownloads>
    const w = mount(defineComponent({ setup() { c = useModelDownloads(); return () => null } }))
    await flushPromises()
    return { api, c, w }
  }
  beforeEach(() => { vi.useFakeTimers(); vi.clearAllMocks() })
  afterEach(() => vi.useRealTimers())

  it('reads again every second while one is on its way, and stops after', async () => {
    const { api, w } = await setup([d()])
    await vi.advanceTimersByTimeAsync(1000)
    expect(api.downloads.mock.calls.length).toBeGreaterThanOrEqual(2)
    api.downloads.mockResolvedValue([d({ state: 'done', held_bytes: 10 })])
    await vi.advanceTimersByTimeAsync(1000)
    const calls = api.downloads.mock.calls.length
    await vi.advanceTimersByTimeAsync(5000)
    expect(api.downloads.mock.calls.length).toBe(calls)
    expect(toast.success).toHaveBeenCalledTimes(1)
    expect(refresh).toHaveBeenCalledTimes(1)
    w.unmount()
  })
  it('does not announce downloads that were finished before the page opened', async () => {
    const { w } = await setup([d({ state: 'done' })])
    expect(toast.success).not.toHaveBeenCalled()
    w.unmount()
  })
  it('a list read before a change does not undo it', async () => {
    const { api, c, w } = await setup([d()])
    let answer!: (v: ModelDownload[]) => void
    api.downloads.mockReturnValueOnce(new Promise((r) => (answer = r)))
    const reading = c.refresh()
    api.pause.mockResolvedValue([d({ state: 'stopped' })])
    await c.pause('d1')
    answer([d()])
    await reading
    expect(c.downloads.value[0]!.state).toBe('stopped')
    w.unmount()
  })
  it('keeps a resumed download in its place in the list', async () => {
    const { api, c, w } = await setup([d({ state: 'stopped' }), d({ id: 'd2', state: 'done' })])
    api.resume.mockResolvedValue(d({ state: 'queued' }))
    await c.resume('d1')
    expect(c.downloads.value.map((x) => `${x.id} ${x.state}`)).toEqual(['d1 queued', 'd2 done'])
    api.start.mockResolvedValue(d({ id: 'd3', state: 'queued' }))
    await c.start('o/m', 'c')
    expect(c.downloads.value.map((x) => x.id)).toEqual(['d1', 'd2', 'd3'])
    w.unmount()
  })
  it('says why a download was refused, and frees its button', async () => {
    const { api, c, w } = await setup([])
    api.start.mockRejectedValue(new Error('there is not enough room'))
    expect(await c.start('o/m', 'a.gguf')).toBe(false)
    expect(toast.error).toHaveBeenCalledWith('There is not enough room.')
    expect(c.busyIds.value.size).toBe(0)
    w.unmount()
  })
})
