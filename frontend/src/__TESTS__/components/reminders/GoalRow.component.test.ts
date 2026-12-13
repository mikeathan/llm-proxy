import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import GoalRow from '../../../components/reminders/GoalRow.vue'
import type { GoalItem } from '../../../types/goals'

const goal = (over: Partial<GoalItem> = {}): GoalItem => ({
  id: 'g1', workspace: 'ws', title: 'Flat hunt', outcome: 'Find a flat under 1200', status: 'active', every_minutes: 1440,
  deadline: '2099-01-03T09:00:00Z', created_at: '2099-01-01T09:00:00Z', next_tick_at: '2099-01-02T09:00:00Z', ...over,
})
const mountRow = (item: GoalItem, extra: Record<string, unknown> = {}) => mount(GoalRow, { props: { item, ...extra }, global: { stubs: { Icon: true } } })

describe('GoalRow', () => {
  it('shows the name, the state in words, the cue and the newest note', () => {
    const w = mountRow(goal({ last: { at: '2099-01-01T12:00:00Z', summary: 'Found two flats.' } }))
    expect(w.get('[data-test="goal-title"]').text()).toBe('Flat hunt')
    expect(w.text()).toContain('Working')
    expect(w.get('[data-test="goal-cue"]').text()).toContain('Looks again')
    expect(w.get('[data-test="goal-last"]').text()).toContain('Found two flats.')
  })

  it('offers the buttons of its state and says which goal each is for', async () => {
    const w = mountRow(goal({ status: 'proposed' }))
    expect(w.get('[data-test="goal-approve"]').attributes('aria-label')).toBe('Start it: Flat hunt')
    await w.get('[data-test="goal-approve"]').trigger('click')
    await w.get('[data-test="goal-dismiss"]').trigger('click')
    expect(w.emitted('act')).toEqual([['approve'], ['dismiss']])
    expect(mountRow(goal({ status: 'paused' })).find('[data-test="goal-resume"]').exists()).toBe(true)
  })

  it('has no buttons on a finished goal', () => {
    const w = mountRow(goal({ status: 'achieved' }))
    for (const a of ['pause', 'resume', 'confirm', 'approve']) expect(w.find(`[data-test="goal-${a}"]`).exists()).toBe(false)
  })

  it('a goal that asks a question shows it with an answer box and not the verdict buttons', async () => {
    const w = mountRow(goal({ status: 'waiting_for_you', question: 'Which district?' }))
    expect(w.get('[data-test="goal-question"]').text()).toBe('Which district?')
    expect(w.find('[data-test="goal-confirm"]').exists()).toBe(false)
    await w.get('[data-test="goal-answer"]').setValue('  District X ')
    await w.get('form').trigger('submit')
    expect(w.emitted('steer')).toEqual([['District X']])
    expect((w.get('[data-test="goal-answer"]').element as HTMLTextAreaElement).value).toBe('')
  })

  it('a goal that looks done asks to confirm or reopen', async () => {
    const w = mountRow(goal({ status: 'waiting_for_you' }))
    await w.get('[data-test="goal-confirm"]').trigger('click')
    await w.get('[data-test="goal-reopen"]').trigger('click')
    expect(w.emitted('act')).toEqual([['confirm'], ['reopen']])
  })

  it('opens its details on demand, asks for them once, and keeps "give up" in there', async () => {
    const detail = goal({ success_check: 'Two rooms', constraints: 'No agencies', journal: [{ at: '2099-01-01T10:00:00Z', kind: 'steer', summary: 'Also district Y' }] })
    const w = mountRow(goal(), { detail })
    expect(w.find('[data-test="goal-details"]').exists()).toBe(false)
    expect(w.find('[data-test="goal-abandon"]').exists()).toBe(false)
    const toggle = w.get('[data-test="goal-details-toggle"]')
    expect(toggle.attributes('aria-expanded')).toBe('false')
    await toggle.trigger('click')
    expect(w.emitted('open')).toHaveLength(1)
    expect(toggle.attributes('aria-expanded')).toBe('true')
    const d = w.get('[data-test="goal-details"]').text()
    expect(d).toContain('Find a flat under 1200')
    expect(d).toContain('Two rooms')
    expect(d).toContain('No agencies')
    expect(d).toContain('Checks every day')
    expect(w.get('[data-test="goal-journal"]').text()).toContain('Also district Y')
    await w.get('[data-test="goal-abandon"]').trigger('click')
    expect(w.emitted('act')).toEqual([['abandon']])
  })

  it('sends the owner\'s steering words trimmed, and not an empty note', async () => {
    const w = mountRow(goal())
    await w.get('[data-test="goal-details-toggle"]').trigger('click')
    await w.get('[data-test="goal-steer"]').setValue('   ')
    await w.get('[data-test="goal-details"] form').trigger('submit')
    expect(w.emitted('steer')).toBeUndefined()
    await w.get('[data-test="goal-steer"]').setValue(' Try Y ')
    await w.get('[data-test="goal-details"] form').trigger('submit')
    expect(w.emitted('steer')).toEqual([['Try Y']])
  })

  it('disables the buttons while a change is under way', () => {
    const w = mountRow(goal(), { busy: true })
    expect(w.get('[data-test="goal-pause"]').attributes('disabled')).toBeDefined()
  })
})
