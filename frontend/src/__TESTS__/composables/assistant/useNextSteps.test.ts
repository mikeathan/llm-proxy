import { describe, expect, it } from 'vitest'
import { ref } from 'vue'
import { useNextSteps } from '../../../composables/assistant/useNextSteps'
import type { NextStepsPayload } from '../../../types/setup'

const payload = (...labels: string[]): NextStepsPayload => ({
  tool: 'network_scan',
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
})
