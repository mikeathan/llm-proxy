import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import AttentionGlance from '../../../components/reminders/AttentionGlance.vue'
import { AttentionService } from '../../../services/attentionService'
import type { HeldList } from '../../../types/attention'

vi.mock('../../../services/attentionService', () => ({ AttentionService: { held: vi.fn() } }))
enableAutoUnmount(afterEach)

const item = { source: 'agent', body: 'x', reason: 'muted', held_at: '2026-12-12T23:30:00Z', count: 1 }
const list = (over: Partial<HeldList>): HeldList => ({ enabled: true, digest_at: '08:00', items: [], ...over })
async function show(l: HeldList | Error) {
  if (l instanceof Error) vi.mocked(AttentionService.held).mockRejectedValue(l)
  else vi.mocked(AttentionService.held).mockResolvedValue(l)
  const w = mount(AttentionGlance, { global: { stubs: { RouterLink: { template: '<a data-test="glance-link"><slot /></a>' } } } })
  await flushPromises()
  return w
}
const line = (w: Awaited<ReturnType<typeof show>>) => w.find('[data-test="attention-glance"]')

beforeEach(() => { vi.mocked(AttentionService.held).mockReset() })

describe('AttentionGlance', () => {
  it('says what is muted and held, with a way to the rules', async () => {
    const w = await show(list({ muted_until: '2026-12-13T14:00:00Z', items: [item, item] }))
    expect(line(w).text()).toContain('Muted until')
    expect(line(w).text()).toContain('2 held for the next digest')
    expect(w.find('[data-test="glance-link"]').text()).toBe('Attention settings')
  })

  it('names only what is true: held without a mute, mute without held', async () => {
    expect(line(await show(list({ items: [item] }))).text()).not.toContain('Muted')
    expect(line(await show(list({ muted_until: '2026-12-13T14:00:00Z' }))).text()).not.toContain('held')
  })

  it('explains a quiet night: the hours it is inside end at a time, with or without anything held', async () => {
    const quiet = await show(list({ quiet_until: '2026-12-13T07:30:00Z' }))
    expect(line(quiet).text()).toContain('Quiet hours until')
    expect(line(quiet).text()).not.toContain('held')
    const all = await show(list({ quiet_until: '2026-12-13T07:30:00Z', muted_until: '2026-12-13T14:00:00Z', items: [item] }))
    expect(line(all).find("span").text()).toMatch(/^Quiet hours until .* · Muted until .* · 1 held for the next digest$/)
  })

  it('shows nothing while the policy is off, nothing is muted or held, or the read fails', async () => {
    expect(line(await show(list({ enabled: false, items: [item] }))).exists()).toBe(false)
    expect(line(await show(list({}))).exists()).toBe(false)
    expect(line(await show(new Error('down'))).exists()).toBe(false)
  })
})
