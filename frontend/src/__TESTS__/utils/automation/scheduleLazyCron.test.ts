import { describe, it, expect, vi } from 'vitest'
import { computed, nextTick } from 'vue'
import type { Schedule } from '../../../types/schedule'

// The cron wording library is read in on first use (first-load size), so a cron described before it arrives shows the cron text
// and a computed that read it re-words itself once it lands.
describe('describeSchedule before the cron library is loaded', () => {
  it('shows the cron text first, then the words, in a computed that stays reactive', async () => {
    vi.resetModules()
    const { describeSchedule, loadCronReader } = await import('../../../utils/automation/schedule')
    const custom: Schedule = { kind: 'custom', type: 'cron', value: '0 7 * * *' }
    const words = computed(() => describeSchedule(custom))
    expect(words.value).toBe('0 7 * * *')
    await loadCronReader()
    await nextTick()
    expect(words.value).toBe('At 07:00 AM')
  })

  it('needs no library for presets, intervals and invalid fields', async () => {
    vi.resetModules()
    const { describeSchedule } = await import('../../../utils/automation/schedule')
    expect(describeSchedule({ kind: 'daily', time: '07:00' })).toBe('Every day at 07:00')
    expect(describeSchedule({ kind: 'custom', type: 'cron', value: '* * *' })).toBe('Invalid schedule: * * *')
  })
})
