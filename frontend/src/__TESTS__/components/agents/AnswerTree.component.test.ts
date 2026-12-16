import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import AnswerTree from '../../../components/agents/AnswerTree.vue'

// A Garmin hrv answer: a list of nights inside an object, beside a plain value.
const hrv = {
  hrvSummaries: [
    { calendarDate: '2026-12-10', weeklyAvg: 45, lastNightAvg: 41, baseline: { low: 40 } },
    { calendarDate: '2026-12-11', weeklyAvg: 46, lastNightAvg: 52, baseline: { low: 40 } },
  ],
  userProfilePk: 46861733,
  device: { name: 'fenix', battery: { level: 80 } },
}

describe('AnswerTree', () => {
  it('opens on the answer’s own keys, with a list of objects as a table', () => {
    const w = mount(AnswerTree, { props: { value: hrv, path: 'answer' } })
    // No wrapper row for the answer itself: its keys are the first thing seen.
    expect(w.find('summary').text()).toContain('hrvSummaries')
    expect(w.get('[data-test="answer-table-toggle"]').attributes('aria-pressed')).toBe('true')
    expect(w.findAll('[data-test="answer-cell"]').length).toBeGreaterThan(0)
  })

  it('names a folded item by its first text and numbers, and writes plain values without quotes', async () => {
    const w = mount(AnswerTree, { props: { value: hrv, path: 'answer' } })
    await w.get('[data-test="answer-table-toggle"]').trigger('click')
    const previews = w.findAll('[data-test="answer-preview"]').map((p) => p.text())
    expect(previews).toContain('2026-12-10 · weeklyAvg 45 · lastNightAvg 41')
    const leaf = w.findAll('[data-test="answer-leaf"]').find((l) => l.text().includes('userProfilePk'))!
    expect(leaf.text()).toContain('46861733')
    expect(leaf.text()).not.toContain('"')
  })

  it('picks a value with its path and marks it picked', async () => {
    const w = mount(AnswerTree, { props: { value: { totalSteps: 7412 }, path: 'answer', picked: ['answer.totalSteps'] } })
    expect(w.get('[data-test="answer-leaf"]').attributes('aria-pressed')).toBe('true')
    await w.get('[data-test="answer-leaf"]').trigger('click')
    expect(w.emitted('unpick')).toEqual([['answer.totalSteps']])
  })
})
