import { flushPromises } from '@vue/test-utils'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { effectScope, ref, type EffectScope } from 'vue'
import { useBuildWritten } from '../../../composables/lab/useBuildWritten'
import { LabService } from '../../../services/lab/labService'
import type { ScriptBuildView } from '../../../types/agentHousekeeping'

vi.mock('../../../services/lab/labService', () => ({ LabService: { written: vi.fn() } }))
const written = vi.mocked(LabService.written)
const view = (id = 'b1'): ScriptBuildView => ({ id, state: 'building', request: 'r', stage: 'writing', elapsed_seconds: 0 })

describe('useBuildWritten', () => {
  const build = ref<ScriptBuildView>()
  let scope: EffectScope
  let text: ReturnType<typeof useBuildWritten>['text']
  const poll = async (id?: string) => { build.value = view(id); await flushPromises() }
  beforeEach(() => {
    written.mockReset()
    build.value = undefined
    scope = effectScope()
    text = scope.run(() => useBuildWritten(() => 'e1', () => build.value))!.text
  })
  afterEach(() => { scope.stop() })

  it('asks only for what is new and puts it behind what it has', async () => {
    written.mockResolvedValueOnce({ reply: 1, from: 0, next: 4, text: '<p>é'.slice(0, 3) })
    await poll()
    written.mockResolvedValueOnce({ reply: 1, from: 4, next: 8, text: '</p>' })
    await poll()
    expect(written.mock.calls).toEqual([['e1', 0, 0], ['e1', 1, 4]])
    expect(text.value).toBe('<p></p>')
  })

  it('shows another reply from its start, and another build in place of the last', async () => {
    written.mockResolvedValueOnce({ reply: 1, from: 0, next: 3, text: 'one' })
    await poll()
    written.mockResolvedValueOnce({ reply: 2, from: 0, next: 3, text: 'two' })
    await poll()
    expect(text.value).toBe('two')
    written.mockResolvedValueOnce({ reply: 0, from: 0, next: 0, text: '' })
    await poll('b2')
    expect(written).toHaveBeenLastCalledWith('e1', 0, 0)
    expect(text.value).toBe('')
  })

  it('keeps what it has when a read fails, and drops an answer about a build that is gone', async () => {
    written.mockResolvedValueOnce({ reply: 1, from: 0, next: 3, text: 'one' })
    await poll()
    written.mockRejectedValueOnce(new Error('away'))
    await poll()
    expect(text.value).toBe('one')
    let answer = (_: { reply: number; from: number; next: number; text: string }) => {}
    written.mockReturnValueOnce(new Promise((done) => { answer = done }))
    await poll()
    await poll('b2')
    answer({ reply: 1, from: 3, next: 6, text: 'old' })
    await flushPromises()
    expect(text.value).toBe('')
  })
})
