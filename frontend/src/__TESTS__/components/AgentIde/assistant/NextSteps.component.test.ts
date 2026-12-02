import { describe, it, expect } from 'vitest'
import { mount } from '@vue/test-utils'
import NextSteps from '../../../../components/AgentIde/assistant/NextSteps.vue'

describe('NextSteps', () => {
  it('says steps are coming while they are picked, so the answer does not look final', () => {
    const w = mount(NextSteps, { props: { steps: [], waiting: true } })
    expect(w.get('[data-test="next-steps-waiting"]').text()).toBe('Finding next steps…')
    expect(w.get('[data-test="next-steps-waiting"]').attributes('role')).toBe('status')
    expect(w.findAll('[data-test="next-step"]')).toHaveLength(0)
  })

  it('shows the steps in place of the waiting line, and a tap hands over the sentence', async () => {
    const w = mount(NextSteps, { props: { steps: [{ label: 'Check this computer', prompt: 'Check this computer for changes.' }], waiting: true } })
    expect(w.find('[data-test="next-steps-waiting"]').exists()).toBe(false)
    await w.get('[data-test="next-step"]').trigger('click')
    expect(w.emitted('use')).toEqual([['Check this computer for changes.']])
  })
})
