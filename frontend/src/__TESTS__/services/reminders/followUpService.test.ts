import { describe, it, expect, vi, afterEach } from 'vitest'
import { FollowUpService } from '../../../services/reminders/followUpService'

const SAME_ORIGIN = { credentials: 'same-origin' }
afterEach(() => vi.unstubAllGlobals())

describe('FollowUpService', () => {
  it('lists the follow-ups', async () => {
    const body = { items: [{ id: 'fu-1', workspace: 'ws', task: 'check the parcel', due_at: '2026-12-06T10:00:00Z', status: 'open' }] }
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => body })
    vi.stubGlobal('fetch', fetchMock)
    expect(await FollowUpService.list()).toEqual(body)
    expect(fetchMock).toHaveBeenCalledWith('/admin/api/followups', SAME_ORIGIN)
  })

  it('cancels and snoozes by id, and reports the reason on failure', async () => {
    const fetchMock = vi.fn().mockResolvedValue({ ok: true, json: async () => ({ id: 'fu-1' }) })
    vi.stubGlobal('fetch', fetchMock)
    await FollowUpService.cancel('fu-1')
    await FollowUpService.snooze('fu-1', 60)
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/followups/fu-1/cancel')
    expect(fetchMock.mock.calls[0]![1].method).toBe('POST')
    expect(fetchMock.mock.calls[1]![0]).toBe('/admin/api/followups/fu-1/snooze')
    expect(JSON.parse(fetchMock.mock.calls[1]![1].body)).toEqual({ minutes: 60 })
    vi.stubGlobal('fetch', vi.fn().mockResolvedValue({ ok: false, status: 409, text: async () => '{"error":"that follow-up has already run or was cancelled"}' }))
    await expect(FollowUpService.cancel('fu-1')).rejects.toThrow('already run')
  })

  it('deletes a finished one by id and clears the finished, saying how many', async () => {
    const fetchMock = vi.fn()
      .mockResolvedValueOnce({ ok: true, status: 204 })
      .mockResolvedValueOnce({ ok: true, json: async () => ({ cleared: 3 }) })
    vi.stubGlobal('fetch', fetchMock)
    await FollowUpService.remove('fu-1')
    expect(await FollowUpService.clearFinished()).toBe(3)
    expect(fetchMock.mock.calls[0]![0]).toBe('/admin/api/followups/fu-1')
    expect(fetchMock.mock.calls[0]![1].method).toBe('DELETE')
    expect(fetchMock.mock.calls[1]![0]).toBe('/admin/api/followups/clear-finished')
    expect(fetchMock.mock.calls[1]![1].method).toBe('POST')
  })
})
