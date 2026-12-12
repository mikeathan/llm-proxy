import { describe, it, expect } from 'vitest'
import { upcomingAgenda } from '../../../utils/reminders/agenda'
import type { FollowUpItem } from '../../../types/followups'
import type { ReminderItem } from '../../../types/reminders'

const reminder = (over: Partial<ReminderItem>): ReminderItem => ({ id: 1, message: 'Call the bank', fire_at: '2099-10-12T08:00:00Z', timezone: 'UTC', connector: '', channel: 'in-app', status: 'scheduled', ...over })
const followUp = (over: Partial<FollowUpItem>): FollowUpItem => ({ id: 'fu-1', workspace: 'workspace-1', task: 'Check the parcel', due_at: '2099-10-12T07:00:00Z', status: 'open', ...over })

describe('upcomingAgenda', () => {
  it('merges reminders and follow-ups, soonest first', () => {
    const out = upcomingAgenda([reminder({ id: 1, fire_at: '2099-10-12T08:00:00Z' }), reminder({ id: 2, fire_at: '2099-10-12T06:00:00Z' })], [followUp({ due_at: '2099-10-12T07:00:00Z' })])
    expect(out.map((e) => e.key)).toEqual(['reminder-2', 'followup-fu-1', 'reminder-1'])
  })

  it('keeps waiting and running follow-ups and drops the ones that ended', () => {
    const out = upcomingAgenda([], [followUp({ id: 'a', status: 'open' }), followUp({ id: 'b', status: 'running' }), followUp({ id: 'c', status: 'done' }), followUp({ id: 'd', status: 'failed' }), followUp({ id: 'e', status: 'missed' }), followUp({ id: 'f', status: 'cancelled' })])
    expect(out.map((e) => e.key).sort()).toEqual(['followup-a', 'followup-b'])
  })

  it('puts an unreadable time last instead of breaking the order', () => {
    const out = upcomingAgenda([reminder({ id: 1, fire_at: 'not a time' }), reminder({ id: 2, fire_at: '2099-10-12T06:00:00Z' })], [])
    expect(out.map((e) => e.key)).toEqual(['reminder-2', 'reminder-1'])
  })

  it('is empty when nothing is coming up', () => {
    expect(upcomingAgenda([], [])).toEqual([])
  })
})
