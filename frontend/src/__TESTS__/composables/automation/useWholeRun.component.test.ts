import { beforeEach, describe, expect, it, vi } from 'vitest'
import { flushPromises } from '@vue/test-utils'
import { effectScope, ref } from 'vue'
import type { AutomationRun } from '../../../types/dispatcher'

const api = vi.hoisted(() => ({ getActivityRun: vi.fn() }))
vi.mock('../../../services/automation/dispatcherService', () => ({ DispatcherService: api }))
import { useWholeRun } from '../../../composables/automation/useWholeRun'

const run = (id: string) => ({ id, output: `report ${id}` }) as AutomationRun

describe('useWholeRun', () => {
  beforeEach(() => api.getActivityRun.mockReset())
  const start = (open: Parameters<typeof useWholeRun>[0]) => effectScope().run(() => useWholeRun(open))!

  it('reads the open run whole, in its workspace', async () => {
    api.getActivityRun.mockResolvedValue(run('a'))
    const c = start(() => ({ id: 'a', workspace: 'ws' }))
    await flushPromises()
    expect(api.getActivityRun).toHaveBeenCalledWith('a', 'ws')
    expect(c.whole.value?.output).toBe('report a')
  })
  it('drops the reply for a run that is no longer open', async () => {
    let late!: (r: AutomationRun) => void
    api.getActivityRun.mockReturnValueOnce(new Promise((r) => (late = r))).mockResolvedValueOnce(run('b'))
    const id = ref('a')
    const c = start(() => ({ id: id.value }))
    id.value = 'b'
    await flushPromises()
    late(run('a'))
    await flushPromises()
    expect(c.whole.value?.id).toBe('b')
  })
  it('says why it could not be read, and reads it again', async () => {
    api.getActivityRun.mockRejectedValueOnce(new Error('gone')).mockResolvedValueOnce(run('a'))
    const c = start(() => ({ id: 'a' }))
    await flushPromises()
    expect(c.error.value).toContain('gone')
    await c.reload()
    expect(c.error.value).toBe('')
    expect(c.whole.value?.id).toBe('a')
  })
})
