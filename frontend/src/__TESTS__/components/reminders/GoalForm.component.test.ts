import { describe, expect, it } from 'vitest'
import { mount } from '@vue/test-utils'
import GoalForm from '../../../components/reminders/GoalForm.vue'

const mountForm = (over: Record<string, unknown> = {}) =>
  mount(GoalForm, { props: { workspaces: [{ value: 'ws1', label: 'ws1' }, { value: 'ws2', label: 'ws2' }], workspace: 'ws2', saving: false, error: '', ...over }, global: { stubs: { Icon: true } } })

describe('GoalForm', () => {
  it('cannot start without the one thing it needs: what the owner wants', async () => {
    const w = mountForm()
    expect(w.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="goal-outcome"]').setValue('   ')
    expect(w.get('button[type="submit"]').attributes('disabled')).toBeDefined()
    await w.get('[data-test="goal-outcome"]').setValue('Find a flat')
    expect(w.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })

  it('sends the owner\'s words trimmed, the open workspace and the defaults for how often and how long', async () => {
    const w = mountForm()
    await w.get('[data-test="goal-outcome"]').setValue('  Find a flat under 1200 ')
    await w.get('form').trigger('submit')
    expect(w.emitted('save')).toEqual([[{ workspace: 'ws2', title: '', outcome: 'Find a flat under 1200', success_check: '', constraints: '', check_every_hours: 24, days: 30 }]])
  })

  it('does not ask for a workspace when there is only one, and shows the server\'s reason', () => {
    const w = mountForm({ workspaces: [{ value: 'ws1', label: 'ws1' }], workspace: 'ws1', error: 'this workspace already has 5 goals in progress' })
    expect(w.text()).not.toContain('Workspace')
    expect(w.get('[data-test="goal-form-error"]').text()).toContain('5 goals in progress')
  })

  it('says Cancel and keeps what was typed out of the result', async () => {
    const w = mountForm()
    await w.findAll('button').find((b) => b.text() === 'Cancel')!.trigger('click')
    expect(w.emitted('cancel')).toHaveLength(1)
    expect(w.emitted('save')).toBeUndefined()
  })

  it('starts with the words a chat handed over, which the owner can still change', async () => {
    const w = mountForm({ outcome: 'find me a flat' })
    expect((w.get('[data-test="goal-outcome"]').element as HTMLTextAreaElement).value).toBe('find me a flat')
    expect(w.get('button[type="submit"]').attributes('disabled')).toBeUndefined()
  })
})
