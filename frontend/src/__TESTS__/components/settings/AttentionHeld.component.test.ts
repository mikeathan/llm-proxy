import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AttentionHeld from '../../../components/settings/AttentionHeld.vue'
import { AttentionService } from '../../../services/attentionService'
import type { HeldList } from '../../../types/attention'

vi.mock('../../../services/attentionService', () => ({ AttentionService: { held: vi.fn() } }))
enableAutoUnmount(afterEach)

const list = (over: Partial<HeldList>): HeldList => ({ enabled: true, digest_at: '08:00', items: [], ...over })
async function show(l: HeldList) {
  vi.mocked(AttentionService.held).mockResolvedValue(l)
  const w = mount(AttentionHeld, { global: { stubs: { Icon: true } } })
  await flushPromises()
  return w
}

beforeEach(() => { vi.mocked(AttentionService.held).mockReset() })

describe('AttentionHeld', () => {
  it('lists what waits, with why and when the digest comes', async () => {
    const w = await show(list({ items: [{ source: 'agent', topic: 'backup', body: 'Backup finished', reason: 'quiet hours', held_at: '2026-12-12T23:30:00Z', count: 3 }] }))
    expect(w.text()).toContain('1 message waiting')
    expect(w.text()).toContain('08:00')
    expect(w.text()).toContain('Backup finished')
    expect(w.text()).toContain('quiet hours')
    expect(w.text()).toContain('3 like this')
    expect(w.findAll('button')).toHaveLength(0)
  })

  const none = (w: Awaited<ReturnType<typeof show>>) => expect(w.find('[data-test="attention-held"]').exists()).toBe(false)

  it('says nothing while nothing waits', async () => none(await show(list({}))))

  it('says nothing while the policy is off', async () => none(await show(list({ enabled: false, items: [{ source: 'agent', body: 'x', reason: 'quiet hours', held_at: '2026-12-12T23:30:00Z', count: 1 }] }))))

  it('says nothing when the list cannot be read', async () => {
    vi.mocked(AttentionService.held).mockImplementation(() => Promise.reject(new Error('down')))
    const w = mount(AttentionHeld, { global: { stubs: { Icon: true } } })
    await flushPromises()
    none(w)
  })

  it('counts more than one', async () => {
    const item = { source: 'agent', body: 'a', reason: 'daily limit', held_at: '2026-12-12T23:30:00Z', count: 1 }
    const w = await show(list({ items: [item, { ...item, body: 'b' }] }))
    expect(w.text()).toContain('2 messages waiting')
  })

  it('shows a running mute even when nothing waits, and says the digest follows it', async () => {
    const w = await show(list({ muted_until: '2026-12-13T14:00:00Z' }))
    expect(w.find('[data-test="attention-muted"]').text()).toContain('Muted until')
    expect(w.find('[data-test="attention-muted"]').text()).toContain('/unmute')
    expect(w.text()).toContain('Nothing is waiting')
  })

  it('says the digest comes after the mute ends while one runs', async () => {
    const item = { source: 'agent', body: 'a', reason: 'muted', held_at: '2026-12-12T23:30:00Z', count: 1 }
    const w = await show(list({ muted_until: '2026-12-13T14:00:00Z', items: [item] }))
    expect(w.text()).toContain('1 message waiting. They arrive with the next digest, which waits for the mute to end.')
  })

  it('shows no mute line when none runs, or when the policy is off', async () => {
    const item = { source: 'agent', body: 'a', reason: 'daily limit', held_at: '2026-12-12T23:30:00Z', count: 1 }
    expect((await show(list({ items: [item] }))).find('[data-test="attention-muted"]').exists()).toBe(false)
    none(await show(list({ enabled: false, muted_until: '2026-12-13T14:00:00Z' })))
  })
})
