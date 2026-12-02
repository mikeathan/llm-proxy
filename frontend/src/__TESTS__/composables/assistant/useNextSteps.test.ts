import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ref } from 'vue'
import { useNextSteps } from '../../../composables/assistant/useNextSteps'
import { nextTick } from 'vue'
import { memoryStorage } from '../../helpers/memoryStorage'
import type { NextStepsPayload } from '../../../types/setup'

const payload = (...labels: string[]): NextStepsPayload => ({
  workspace_id: 'workspace-1',
  steps: labels.map((label) => ({ label, prompt: label + '.' })),
})

describe('useNextSteps', () => {
  it('shows the steps of the conversation on screen, at most three, each once, the latest first', () => {
    const current = ref<string | null>('conv-1')
    const s = useNextSteps(current)
    s.offer('conv-1', 'ev-1', payload('Look closer at 10.0.0.5', 'Run this scan every night'))
    s.offer('conv-1', 'ev-2', payload('Run this scan every night', 'Scan every device for services', 'A fourth'))
    s.offer('conv-2', 'ev-3', payload('Elsewhere'))
    expect(s.visible.value.map((x) => x.label)).toEqual(['Run this scan every night', 'Scan every device for services', 'A fourth'])
    current.value = 'conv-2'
    expect(s.visible.value.map((x) => x.label)).toEqual(['Elsewhere'])
  })

  it('a new message clears them, and a replayed event does not bring them back', () => {
    const s = useNextSteps(ref('conv-1'))
    s.offer('conv-1', 'ev-1', payload('Look closer at 10.0.0.5'))
    s.clear('conv-1')
    expect(s.visible.value).toEqual([])
    s.offer('conv-1', 'ev-1', payload('Look closer at 10.0.0.5'))
    expect(s.visible.value).toEqual([])
    s.offer('conv-1', 'ev-2', payload('Run this scan every night'))
    expect(s.visible.value.map((x) => x.prompt)).toEqual(['Run this scan every night.'])
  })

  describe('the wait while steps are picked', () => {
    beforeEach(() => vi.useFakeTimers())
    afterEach(() => vi.useRealTimers())

    const pending: NextStepsPayload = { workspace_id: 'workspace-1', steps: null, pending: true }

    it('waits from the pending event until the steps arrive, in that conversation only', () => {
      const current = ref<string | null>('conv-1')
      const s = useNextSteps(current)
      s.offer('conv-1', 'ev-1', pending)
      expect(s.waiting.value).toBe(true)
      current.value = 'conv-2'
      expect(s.waiting.value).toBe(false)
      current.value = 'conv-1'
      s.offer('conv-1', 'ev-2', payload('Check this computer for changes'))
      expect(s.waiting.value).toBe(false)
      expect(s.visible.value.map((x) => x.label)).toEqual(['Check this computer for changes'])
    })

    it('an end with no steps (null from a failed pick) ends the wait and shows nothing', () => {
      const s = useNextSteps(ref('conv-1'))
      s.offer('conv-1', 'ev-1', pending)
      s.offer('conv-1', 'ev-2', { workspace_id: 'workspace-1', steps: null })
      expect(s.waiting.value).toBe(false)
      expect(s.visible.value).toEqual([])
    })

    it('a new message ends the wait, and a lost end times out', () => {
      const s = useNextSteps(ref('conv-1'))
      s.offer('conv-1', 'ev-1', pending)
      s.clear('conv-1')
      expect(s.waiting.value).toBe(false)
      s.offer('conv-1', 'ev-2', pending)
      vi.advanceTimersByTime(29_999)
      expect(s.waiting.value).toBe(true)
      vi.advanceTimersByTime(1)
      expect(s.waiting.value).toBe(false)
    })
  })

  // A reload (a second instance on the same storage) shows the steps again under the answer; a step sent away stays gone.
  it('keeps the steps on offer across a reload, and forgets them once the owner sends a message', async () => {
    const storage = memoryStorage()
    useNextSteps(ref('a'), storage).offer('a', 'e1', payload('Look closer'))
    await nextTick()
    const after = useNextSteps(ref('a'), storage)
    expect(after.visible.value.map((s) => s.label)).toEqual(['Look closer'])
    after.clear('a')
    await nextTick()
    expect(useNextSteps(ref('a'), storage).visible.value).toEqual([])
  })

  it('drops stored steps it cannot read', () => {
    const storage = memoryStorage({ 'admin-ui:assistant.next-steps': JSON.stringify({ version: 1, data: { a: [{ label: 1 }], b: 'x' } }) })
    expect(useNextSteps(ref('a'), storage).visible.value).toEqual([])
  })
})
