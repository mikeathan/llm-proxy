import { describe, expect, it, vi, beforeEach } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { ref } from 'vue'

const service = vi.hoisted(() => ({ get: vi.fn() }))
vi.mock('../../../services/admin/capabilityService', () => ({ CapabilityService: service }))

import { useCapabilityPanel } from '../../../composables/assistant/useCapabilityPanel'
import type { CapabilityPanel } from '../../../types/capabilities'

const panelFor = (ready: number): CapabilityPanel => ({ areas: [], ready, needs_you: 0, off: 0 })

describe('useCapabilityPanel', () => {
  beforeEach(() => vi.clearAllMocks())

  it('loads for the workspace and again when asked', async () => {
    service.get.mockResolvedValue(panelFor(3))
    const { panel, load } = useCapabilityPanel(ref('ws'), ref(true))
    await flushPromises()
    expect(service.get).toHaveBeenCalledWith('ws', '')
    expect(panel.value?.ready).toBe(3)
    service.get.mockResolvedValue(panelFor(5))
    await load()
    expect(panel.value?.ready).toBe(5)
  })

  it('shares a read already on its way instead of asking twice (the home screen and the sheet at once)', async () => {
    let resolve: (p: CapabilityPanel) => void = () => {}
    service.get.mockImplementationOnce(() => new Promise<CapabilityPanel>((r) => { resolve = r }))
    const { panel, load } = useCapabilityPanel(ref('ws'), ref(true))
    const second = load()
    resolve(panelFor(4))
    await second
    expect(service.get).toHaveBeenCalledTimes(1)
    expect(panel.value?.ready).toBe(4)
    service.get.mockResolvedValue(panelFor(6))
    await load()
    expect(service.get).toHaveBeenCalledTimes(2)
    expect(panel.value?.ready).toBe(6)
  })

  it('reads the panel again for the agent profile the chat runs with', async () => {
    service.get.mockResolvedValue(panelFor(3))
    const profile = ref('general')
    useCapabilityPanel(ref('ws'), ref(true), profile)
    await flushPromises()
    expect(service.get).toHaveBeenLastCalledWith('ws', 'general')
    profile.value = 'operator'
    await flushPromises()
    expect(service.get).toHaveBeenLastCalledWith('ws', 'operator')
  })

  it('drops a late answer for a workspace the chat has left', async () => {
    let resolveOld: (p: CapabilityPanel) => void = () => {}
    service.get.mockImplementationOnce(() => new Promise<CapabilityPanel>((r) => { resolveOld = r }))
    const ws = ref('old')
    const { panel } = useCapabilityPanel(ws, ref(true))
    service.get.mockResolvedValueOnce(panelFor(9))
    ws.value = 'new'
    await flushPromises()
    expect(panel.value?.ready).toBe(9)
    resolveOld(panelFor(1))
    await flushPromises()
    expect(panel.value?.ready).toBe(9)
  })

  it('says so when the list cannot be loaded, and keeps nothing stale', async () => {
    service.get.mockRejectedValue(new Error('boom'))
    const { panel, error, loading } = useCapabilityPanel(ref('ws'), ref(true))
    await flushPromises()
    expect(panel.value).toBeNull()
    expect(error.value).toContain('boom')
    expect(loading.value).toBe(false)
  })

  it('fetches nothing while nothing shows it, and again each time it is wanted', async () => {
    service.get.mockResolvedValue(panelFor(3))
    const wanted = ref(false)
    const ws = ref('a')
    const { panel } = useCapabilityPanel(ws, wanted)
    await flushPromises()
    expect(service.get).not.toHaveBeenCalled()
    wanted.value = true
    await flushPromises()
    expect(service.get).toHaveBeenCalledTimes(1)
    expect(panel.value?.ready).toBe(3)
    wanted.value = false
    ws.value = 'b'
    await flushPromises()
    expect(service.get).toHaveBeenCalledTimes(1)
    expect(panel.value).toBeNull()
    service.get.mockResolvedValue(panelFor(7))
    wanted.value = true
    await flushPromises()
    expect(service.get).toHaveBeenLastCalledWith('b', '')
    expect(panel.value?.ready).toBe(7)
  })
})
