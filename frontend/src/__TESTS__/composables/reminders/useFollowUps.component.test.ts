import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { defineComponent, h } from 'vue'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'

const svc = vi.hoisted(() => ({ list: vi.fn(), cancel: vi.fn(), snooze: vi.fn() }))
vi.mock('../../../services/reminders/followUpService', () => ({ FollowUpService: svc }))

import { useFollowUps } from '../../../composables/reminders/useFollowUps'
import { POLL_INTERVAL_MS } from '../../../constants/api'

enableAutoUnmount(afterEach)

const ITEM = { id: 'fu-1', workspace: 'ws', task: 'check', due_at: '2099-01-01T00:00:00Z', status: 'open' }

function consumer() {
  let api!: ReturnType<typeof useFollowUps>
  mount(defineComponent({ setup() { api = useFollowUps(); return () => h('div') } }))
  return () => api
}

beforeEach(() => {
  vi.useFakeTimers()
  vi.clearAllMocks()
  svc.list.mockResolvedValue({ items: [ITEM] })
})
afterEach(() => vi.useRealTimers())

describe('useFollowUps', () => {
  it('loads on mount and refreshes while the page is open', async () => {
    const api = consumer()
    await flushPromises()
    expect(api().items.value).toEqual([ITEM])
    await vi.advanceTimersByTimeAsync(POLL_INTERVAL_MS)
    expect(svc.list).toHaveBeenCalledTimes(2)
  })

  it('leaves the list empty, without an error, when it cannot be read', async () => {
    svc.list.mockRejectedValue(new Error('down'))
    const api = consumer()
    await flushPromises()
    expect(api().items.value).toEqual([])
    expect(api().actionError.value).toBe('')
  })

  it('reloads after a cancel and reports why a change was refused', async () => {
    svc.cancel.mockResolvedValue(undefined)
    const api = consumer()
    await flushPromises()
    expect(await api().cancel('fu-1')).toBe(true)
    expect(svc.list).toHaveBeenCalledTimes(2)
    svc.snooze.mockRejectedValue(new Error('that follow-up has already run or was cancelled'))
    expect(await api().snooze('fu-1', 10)).toBe(false)
    expect(api().actionError.value).toContain('already run')
  })
})
