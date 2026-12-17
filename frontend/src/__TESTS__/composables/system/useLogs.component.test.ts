import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { mount } from '@vue/test-utils'
import { defineComponent, h, KeepAlive, nextTick, ref } from 'vue'

const fetchLogsMock = vi.fn()
const fetchAppLogsMock = vi.fn()
vi.mock('../../../services/monitoring/metricsService', () => ({
  MetricsApiService: {
    fetchLogs: () => fetchLogsMock(),
    fetchAppLogs: (offset?: number) => fetchAppLogsMock(offset),
    clearLogs: vi.fn(),
    clearAppLogs: vi.fn(),
  },
}))

const POLL_MS = 10_000

describe('useLogs polling lifecycle', () => {
  beforeEach(() => {
    vi.useFakeTimers()
    vi.resetModules()
    fetchLogsMock.mockReset().mockResolvedValue({ running: false, logs: '' })
    fetchAppLogsMock.mockReset().mockResolvedValue({ logs: '', offset: 0, reset: true })
  })
  afterEach(() => vi.useRealTimers())

  it('stops polling while its kept-alive view is in the background and resumes on return', async () => {
    const { useLogs } = await import('../../../composables/system/useLogs')
    const Viewer = defineComponent({ name: 'Viewer', setup() { useLogs().processLogsActive.value = true; return () => h('div') } })
    const shown = ref(true)
    mount(defineComponent({ render: () => h(KeepAlive, null, [shown.value ? h(Viewer) : h('p')]) }))
    await vi.advanceTimersByTimeAsync(POLL_MS)
    const whileShown = fetchLogsMock.mock.calls.length
    expect(whileShown).toBeGreaterThanOrEqual(2)

    shown.value = false
    await nextTick()
    await vi.advanceTimersByTimeAsync(POLL_MS * 3)
    expect(fetchLogsMock.mock.calls.length).toBe(whileShown)

    shown.value = true
    await nextTick()
    await vi.advanceTimersByTimeAsync(0)
    expect(fetchLogsMock.mock.calls.length).toBe(whileShown + 1)
  })

  it('does not read the process log while it is not on screen', async () => {
    const { useLogs } = await import('../../../composables/system/useLogs')
    const Viewer = defineComponent({ name: 'Viewer', setup() { useLogs().processLogsActive.value = false; return () => h('div') } })
    mount(Viewer)
    await vi.advanceTimersByTimeAsync(POLL_MS * 3)
    expect(fetchLogsMock).not.toHaveBeenCalled()
  })

  it('app log: asks only for bytes after its offset, appends them, and replaces on reset', async () => {
    const { useLogs } = await import('../../../composables/system/useLogs')
    fetchAppLogsMock
      .mockResolvedValueOnce({ logs: 'a\nb\n', offset: 4, reset: true })
      .mockResolvedValueOnce({ logs: 'c\n', offset: 6, reset: false })
      .mockResolvedValueOnce({ logs: '', offset: 6, reset: false })
      .mockResolvedValueOnce({ logs: 'x\n', offset: 2, reset: true })
    let api!: ReturnType<typeof useLogs>
    mount(defineComponent({ setup() { api = useLogs(); api.appLogsActive.value = true; return () => h('div') } }))
    await vi.advanceTimersByTimeAsync(0)
    expect(fetchAppLogsMock.mock.calls[0][0]).toBeUndefined()
    expect(api.appLogLines.value).toBe('a\nb\n')
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fetchAppLogsMock.mock.calls[1][0]).toBe(4)
    expect(api.appLogLines.value).toBe('a\nb\nc\n')
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(api.appLogLines.value).toBe('a\nb\nc\n')
    await vi.advanceTimersByTimeAsync(POLL_MS)
    expect(fetchAppLogsMock.mock.calls[3][0]).toBe(6)
    expect(api.appLogLines.value).toBe('x\n')
  })
})
