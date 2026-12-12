import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { useAttentionHeld } from '../../../composables/reminders/useAttentionHeld'
import { AttentionService } from '../../../services/attentionService'

vi.mock('../../../services/attentionService', () => ({ AttentionService: { held: vi.fn() } }))

const Probe = defineComponent({ setup() { const { held } = useAttentionHeld(); return () => h('p', held.value ? `${held.value.items.length} held` : 'none') } })

enableAutoUnmount(afterEach)
beforeEach(() => { vi.mocked(AttentionService.held).mockReset() })

describe('useAttentionHeld', () => {
  it('reads the held list once when the component opens', async () => {
    vi.mocked(AttentionService.held).mockResolvedValue({ enabled: true, digest_at: '08:00', items: [{ source: 'a', body: 'x', reason: 'muted', held_at: '2026-12-12T23:00:00Z', count: 1 }] })
    const w = mount(Probe)
    await flushPromises()
    expect(w.text()).toBe('1 held')
    expect(AttentionService.held).toHaveBeenCalledTimes(1)
  })

  it('answers none when the read fails, never an error', async () => {
    vi.mocked(AttentionService.held).mockRejectedValue(new Error('down'))
    const w = mount(Probe)
    await flushPromises()
    expect(w.text()).toBe('none')
  })
})
