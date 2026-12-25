import { describe, expect, it } from 'vitest'
import { ageSentence, weekSentence } from '../../../utils/netaudit/standing'
import type { NetworkStanding } from '../../../types/netaudit'

const standing = (over: Partial<NetworkStanding> = {}): NetworkStanding => ({
  tracked: 3, oldest_days: 90, median_days: 10, over_month: 1, came_back: 1, week: { opened: 2, resolved: 3 }, previous: { opened: 0, resolved: 0 },
  trend: 'better', history_since: '2026-10-01T03:00:00Z', enough: true, ...over,
})

describe('standing sentences', () => {
  it('says how long the open problems have lasted', () => {
    expect(ageSentence(standing())).toBe('Half have been open 10 days or more, the oldest 90.')
    expect(ageSentence(standing({ tracked: 1, median_days: 1, oldest_days: 1 }))).toBe('Open for 1 day.')
    expect(ageSentence(standing({ tracked: 0 }))).toBe('')
  })

  it('counts the last week, and says nothing without a history', () => {
    expect(weekSentence(standing())).toBe('Last 7 days: 2 new, 3 gone.')
    expect(weekSentence(standing({ history_since: undefined }))).toBe('')
  })
})
