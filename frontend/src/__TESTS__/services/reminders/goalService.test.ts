import { afterEach, describe, expect, it, vi } from 'vitest'
import { GoalService } from '../../../services/reminders/goalService'
import * as http from '../../../services/httpClient'

const reply = (status: number, body: unknown) => new Response(JSON.stringify(body), { status })
afterEach(() => vi.restoreAllMocks())

describe('GoalService', () => {
  it('reads the list, and treats a 503 as "goals are off", not as an error', async () => {
    const fetch = vi.spyOn(http, 'apiFetch').mockResolvedValueOnce(reply(200, { items: [{ id: 'a' }] })).mockResolvedValueOnce(reply(503, { error: 'goals are not available' }))
    expect(await GoalService.list()).toEqual({ items: [{ id: 'a' }], available: true })
    expect(await GoalService.list()).toEqual({ items: [], available: false })
    expect(fetch).toHaveBeenCalledWith('/admin/api/goals')
  })

  it('shows the server\'s own reason when a change is refused', async () => {
    vi.spyOn(http, 'apiFetch').mockResolvedValue(reply(409, { error: 'the goal is not in a state that allows that: paused' }))
    await expect(GoalService.act('g1', 'pause')).rejects.toThrow('the goal is not in a state that allows that: paused')
  })

  it('posts each action and steering note to the goal\'s own route', async () => {
    const fetch = vi.spyOn(http, 'apiFetch').mockImplementation(async () => reply(200, { id: 'g 1' }))
    await GoalService.act('g 1', 'confirm')
    await GoalService.steer('g 1', 'Try district Y')
    await GoalService.create({ workspace: 'ws', title: '', outcome: 'o', success_check: '', constraints: '', check_every_hours: 24, days: 30 })
    expect(fetch.mock.calls.map((c) => [c[0], (c[1] as RequestInit).method])).toEqual([
      ['/admin/api/goals/g%201/confirm', 'POST'], ['/admin/api/goals/g%201/steer', 'POST'], ['/admin/api/goals', 'POST'],
    ])
    expect((fetch.mock.calls[1]![1] as RequestInit).body).toBe(JSON.stringify({ text: 'Try district Y' }))
  })
})
