import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import GoalsPanel from '../../../components/reminders/GoalsPanel.vue'
import { GoalService } from '../../../services/reminders/goalService'
import { handOffGoal } from '../../../composables/reminders/goalHandoff'
import type { GoalItem } from '../../../types/goals'

vi.mock('../../../services/reminders/goalService', () => ({ GoalService: { list: vi.fn(), get: vi.fn(), create: vi.fn(), act: vi.fn(), steer: vi.fn() } }))
vi.mock('../../../composables/ui/useActiveWorkspace', () => ({ useActiveWorkspace: () => ({ workspaces: ref([{ id: 'ws1' }]), active: ref('ws1') }) }))
const route = { query: {} as Record<string, unknown> }
const replace = vi.fn()
vi.mock('vue-router', () => ({ useRoute: () => route, useRouter: () => ({ replace }) }))
const confirm = vi.fn()
vi.mock('../../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm }) }))
const toast = { success: vi.fn(), error: vi.fn() }
vi.mock('../../../composables/useToast', () => ({ useToast: () => toast }))

const goal = (over: Partial<GoalItem> = {}): GoalItem => ({
  id: 'g1', workspace: 'ws1', title: 'Flat hunt', outcome: 'Find a flat', status: 'active', every_minutes: 1440,
  deadline: '2099-01-03T09:00:00Z', created_at: '2099-01-01T09:00:00Z', next_tick_at: '2099-01-02T09:00:00Z', ...over,
})
const mountPanel = async () => {
  const w = mount(GoalsPanel, { global: { stubs: { Icon: true, BrandMark: true } } })
  await flushPromises()
  return w
}

enableAutoUnmount(afterEach)
beforeEach(() => {
  for (const fn of Object.values(GoalService)) vi.mocked(fn).mockReset()
  confirm.mockReset()
  replace.mockReset()
  route.query = {}
  toast.success.mockReset()
})

describe('GoalsPanel', () => {
  it('is left out while the goals service is off', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: false })
    expect((await mountPanel()).find('[data-test="goals"]').exists()).toBe(false)
  })

  it('invites the first goal with an example', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: true })
    const w = await mountPanel()
    expect(w.get('[data-test="goals-empty"]').text()).toContain('find me a flat')
    expect(w.find('[data-test="goal-new"]').exists()).toBe(true)
  })

  it('lists goals in progress and folds the finished ones', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [goal(), goal({ id: 'g2', title: 'Old', status: 'achieved' })], available: true })
    const w = await mountPanel()
    const live = w.get('ul[aria-label="Goals in progress"]')
    expect(live.findAll('[data-test="goal-row"]')).toHaveLength(1)
    expect(w.text()).toContain('1 goal')
  })

  it('says why the list could not be read', async () => {
    vi.mocked(GoalService.list).mockRejectedValue(new Error('boom'))
    expect((await mountPanel()).text()).toContain('boom')
  })

  it('starts a goal from the form and closes it', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: true })
    vi.mocked(GoalService.create).mockResolvedValue(goal())
    const w = await mountPanel()
    await w.get('[data-test="goal-new"]').trigger('click')
    await w.get('[data-test="goal-outcome"]').setValue('Find a flat')
    await w.get('[data-test="goal-form"]').trigger('submit')
    await flushPromises()
    expect(GoalService.create).toHaveBeenCalledWith(expect.objectContaining({ workspace: 'ws1', outcome: 'Find a flat', check_every_hours: 24, days: 30 }))
    expect(w.find('[data-test="goal-form"]').exists()).toBe(false)
    expect(toast.success).toHaveBeenCalledWith('Goal started')
  })

  it('keeps the form open and shows the reason when the server refuses', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: true })
    vi.mocked(GoalService.create).mockRejectedValue(new Error('this workspace already has 5 goals in progress'))
    const w = await mountPanel()
    await w.get('[data-test="goal-new"]').trigger('click')
    await w.get('[data-test="goal-outcome"]').setValue('Find a flat')
    await w.get('[data-test="goal-form"]').trigger('submit')
    await flushPromises()
    expect(w.get('[data-test="goal-form-error"]').text()).toContain('5 goals in progress')
  })

  it('asks before giving a goal up, and does nothing if the owner says no', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [goal()], available: true })
    vi.mocked(GoalService.get).mockResolvedValue(goal({ journal: [] }))
    vi.mocked(GoalService.act).mockResolvedValue(goal({ status: 'abandoned' }))
    const w = await mountPanel()
    await w.get('[data-test="goal-details-toggle"]').trigger('click')
    await flushPromises()
    confirm.mockResolvedValueOnce(false)
    await w.get('[data-test="goal-abandon"]').trigger('click')
    await flushPromises()
    expect(GoalService.act).not.toHaveBeenCalled()
    confirm.mockResolvedValueOnce(true)
    await w.get('[data-test="goal-abandon"]').trigger('click')
    await flushPromises()
    expect(GoalService.act).toHaveBeenCalledWith('g1', 'abandon')
  })

  it('does not ask before a harmless change', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [goal()], available: true })
    vi.mocked(GoalService.act).mockResolvedValue(goal({ status: 'paused' }))
    const w = await mountPanel()
    await w.get('[data-test="goal-pause"]').trigger('click')
    await flushPromises()
    expect(confirm).not.toHaveBeenCalled()
    expect(GoalService.act).toHaveBeenCalledWith('g1', 'pause')
  })

  it('shows a refused change where the owner is looking', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [goal()], available: true })
    vi.mocked(GoalService.act).mockRejectedValue(new Error('the goal is not in a state that allows that: paused'))
    const w = await mountPanel()
    await w.get('[data-test="goal-pause"]').trigger('click')
    await flushPromises()
    expect(w.get('[role="alert"]').text()).toContain('not in a state')
  })

  it('opens the form with what a chat handed over, and takes the key out of the address', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: true })
    route.query = { goal: handOffGoal({ workspace: 'ws1', outcome: 'find me a flat under 1200' }) }
    const w = await mountPanel()
    expect((w.get('[data-test="goal-outcome"]').element as HTMLTextAreaElement).value).toBe('find me a flat under 1200')
    expect(replace).toHaveBeenCalledWith({ query: {} })
  })

  it('leaves the form closed for a key it no longer has (a reload), and still clears the address', async () => {
    vi.mocked(GoalService.list).mockResolvedValue({ items: [], available: true })
    route.query = { goal: 'goal-gone' }
    const w = await mountPanel()
    expect(w.find('[data-test="goal-form"]').exists()).toBe(false)
    expect(replace).toHaveBeenCalledWith({ query: {} })
  })
})
