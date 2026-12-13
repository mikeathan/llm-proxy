import { describe, expect, it } from 'vitest'
import { goalCue, goalLimits } from '../../../utils/reminders/goals'
import { goalEveryWords, GOAL_ACTIONS, GOAL_STATUS_TAG } from '../../../constants/goals'
import type { GoalItem, GoalStatus } from '../../../types/goals'

const NOW = Date.parse('2026-12-14T09:00:00Z')
const goal = (over: Partial<GoalItem> = {}): GoalItem => ({
  id: 'g', workspace: 'ws', title: 'Flat', outcome: 'find one', status: 'active', every_minutes: 1440, deadline: '2027-01-03T09:00:00Z', created_at: '2026-12-10T09:00:00Z', ...over,
})

describe('goalCue', () => {
  it('says in plain words what each state is doing or waiting for', () => {
    expect(goalCue(goal({ status: 'proposed' }), NOW)).toContain('Nothing has started')
    expect(goalCue(goal({ next_tick_at: '2026-12-14T14:00:00Z' }), NOW)).toBe('Looks again in 5 hours')
    expect(goalCue(goal({ status: 'running' }), NOW)).toBe('Checking now')
    expect(goalCue(goal({ status: 'paused', note: 'Its deadline passed.' }), NOW)).toBe('Paused. Its deadline passed.')
    expect(goalCue(goal({ status: 'waiting_for_you', question: 'Which?' }), NOW)).toBe('Waiting for your answer')
    expect(goalCue(goal({ status: 'waiting_for_you' }), NOW)).toContain('It looks done')
    expect(goalCue(goal({ status: 'blocked', note: 'No progress in 3 checks in a row.' }), NOW)).toBe('No progress in 3 checks in a row. Tell it what to change, or start it again.')
    expect(goalCue(goal({ status: 'achieved' }), NOW)).toBe('Done')
  })
  it('never fails for a state without extra data', () => {
    for (const status of Object.keys(GOAL_STATUS_TAG) as GoalStatus[]) expect(goalCue(goal({ status }), NOW).length).toBeGreaterThan(0)
  })
})

describe('goal words', () => {
  it('writes the interval and the schedule in words', () => {
    expect([60, 360, 1440, 4320, 10080].map(goalEveryWords)).toEqual(['every hour', 'every 6 hours', 'every day', 'every 3 days', 'every 7 days'])
    expect(goalLimits(goal())).toMatch(/^Checks every day · stops /)
  })
  it('offers only the moves the server allows, and nothing on a finished goal', () => {
    expect(GOAL_ACTIONS.proposed.main).toEqual(['approve', 'dismiss'])
    expect(GOAL_ACTIONS.waiting_for_you.main).toEqual(['confirm', 'reopen'])
    for (const s of ['achieved', 'abandoned', 'dismissed'] as GoalStatus[]) expect([...GOAL_ACTIONS[s].main, ...GOAL_ACTIONS[s].more]).toEqual([])
  })
})
