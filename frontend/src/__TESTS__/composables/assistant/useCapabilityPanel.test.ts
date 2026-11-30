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
    const { panel, load } = useCapabilityPanel(ref('ws'))
    await flushPromises()
    expect(service.get).toHaveBeenCalledWith('ws')
    expect(panel.value?.ready).toBe(3)
    service.get.mockResolvedValue(panelFor(5))
    await load()
    expect(panel.value?.ready).toBe(5)
  })

  it('drops a late answer for a workspace the chat has left', async () => {
    let resolveOld: (p: CapabilityPanel) => void = () => {}
    service.get.mockImplementationOnce(() => new Promise<CapabilityPanel>((r) => { resolveOld = r }))
    const ws = ref('old')
    const { panel } = useCapabilityPanel(ws)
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
    const { panel, error, loading } = useCapabilityPanel(ref('ws'))
    await flushPromises()
    expect(panel.value).toBeNull()
    expect(error.value).toContain('boom')
    expect(loading.value).toBe(false)
  })
})
