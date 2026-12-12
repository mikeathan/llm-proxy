import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import FollowUpRow from '../../../components/reminders/FollowUpRow.vue'
import type { FollowUpItem } from '../../../types/followups'

const item = (over: Partial<FollowUpItem> = {}): FollowUpItem => ({
  id: 'fu-1', workspace: 'ws', task: 'Check whether the parcel shipped', due_at: '2099-01-01T10:00:00Z', status: 'open', ...over,
})
const mountRow = (i: FollowUpItem) => mount(FollowUpRow, { props: { item: i }, global: { stubs: { Icon: true } } })

describe('FollowUpRow', () => {
  it('shows a waiting follow-up with Snooze and Cancel, and says what each is for', () => {
    const w = mountRow(item())
    expect(w.text()).toContain('Check whether the parcel shipped')
    expect(w.text()).toContain('Waiting')
    expect(w.get('[data-test="followup-snooze"]').attributes('aria-label')).toBe('Snooze follow-up: Check whether the parcel shipped')
    expect(w.get('[data-test="followup-cancel"]').attributes('aria-label')).toBe('Cancel follow-up: Check whether the parcel shipped')
  })

  it('emits the cancel and the snooze choice in minutes, and puts the box back to its prompt', async () => {
    const w = mountRow(item())
    await w.get('[data-test="followup-cancel"]').trigger('click')
    expect(w.emitted('cancel')).toHaveLength(1)
    const select = w.get('[data-test="followup-snooze"]')
    await select.setValue('180')
    expect(w.emitted('snooze')).toEqual([[180]])
    expect((select.element as HTMLSelectElement).value).toBe('')
  })

  it('shows what a finished one found, and nothing to act on', () => {
    const w = mountRow(item({ status: 'done', result: 'It shipped on Friday.', finished_at: '2099-01-01T10:05:00Z' }))
    expect(w.get('[data-test="followup-result"]').text()).toBe('It shipped on Friday.')
    expect(w.text()).toContain('Done')
    expect(w.find('[data-test="followup-snooze"]').exists()).toBe(false)
    expect(w.find('[data-test="followup-cancel"]').exists()).toBe(false)
  })

  it('has no kind cue on the page, where the section already says it', () => {
    expect(mountRow(item()).find('[data-test="followup-kind"]').exists()).toBe(false)
  })

  it('says why one failed or was missed', () => {
    const w = mountRow(item({ status: 'missed', note: 'It came due while the service was off and was too late to run.' }))
    expect(w.text()).toContain('Missed')
    expect(w.get('[data-test="followup-note"]').text()).toContain('too late to run')
  })

  it('keeps a long failure reason to two lines and puts the whole of it in the title', () => {
    const why = 'The run did not finish: ' + 'the model stopped answering '.repeat(10).trim()
    const w = mountRow(item({ status: 'failed', note: why }))
    const note = w.get('[data-test="followup-note"]')
    expect(note.classes()).toContain('line-clamp-2')
    expect(note.attributes('title')).toBe(why)
  })

  it('shows no actions in a read-only row (the dashboard card shows and links)', () => {
    const w = mount(FollowUpRow, { props: { item: item(), readonly: true }, global: { stubs: { Icon: true } } })
    expect(w.text()).toContain('Waiting')
    expect(w.find('[data-test="followup-snooze"]').exists()).toBe(false)
    expect(w.find('[data-test="followup-cancel"]').exists()).toBe(false)
    expect(w.get('[data-test="followup-kind"]').text()).toBe('Assistant follow-up')
  })
})
