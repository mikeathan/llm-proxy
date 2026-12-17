import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import { ref } from 'vue'
import { createMemoryHistory, createRouter } from 'vue-router'
import { ROUTE_NAMES } from '../../types/routes'
import type { ReminderItem, ReminderList } from '../../types/reminders'

const { listMock, editMock, removeMock, confirmMock, createMock, pauseMock, resumeMock, skipMock, snoozeMock } = vi.hoisted(() => ({
  listMock: vi.fn(), editMock: vi.fn(), removeMock: vi.fn(), confirmMock: vi.fn(),
  createMock: vi.fn(), pauseMock: vi.fn(), resumeMock: vi.fn(), skipMock: vi.fn(), snoozeMock: vi.fn(),
}))
const clearHistoryMock = vi.hoisted(() => vi.fn())
vi.mock('../../services/reminders/reminderService', () => ({
  ReminderService: { list: listMock, edit: editMock, remove: removeMock, create: createMock, pause: pauseMock, resume: resumeMock, skip: skipMock, snooze: snoozeMock, clearHistory: clearHistoryMock },
}))
const fu = vi.hoisted(() => ({ list: vi.fn(), cancel: vi.fn(), snooze: vi.fn(), remove: vi.fn(), clearFinished: vi.fn() }))
vi.mock('../../services/reminders/followUpService', () => ({ FollowUpService: fu }))
// The goals section has its own tests (GoalsPanel); here the service is off, so the section is left out.
vi.mock('../../services/reminders/goalService', () => ({ GoalService: { list: vi.fn().mockResolvedValue({ items: [], available: false }) } }))
vi.mock('../../composables/ui/useConfirm', () => ({ useConfirm: () => ({ confirm: confirmMock }) }))
vi.mock('../../composables/models/useModels', () => ({
  useModels: () => ({
    state: ref({ config: { communication: { connectors: {
      'my-telegram': { type: 'telegram', enabled: true, settings: {} },
      'off-slack': { type: 'slack', enabled: false, settings: {} },
    } } } }),
  }),
}))
vi.mock('../../services/automation/dispatcherService', () => ({ DispatcherService: { previewSchedule: vi.fn() } }))

import RemindersView from '../../views/RemindersView.vue'

const item = (over: Partial<ReminderItem>): ReminderItem => ({
  id: 1, message: 'Call the bank', fire_at: '2099-10-12T08:00:00Z', timezone: 'Europe/London',
  connector: '', channel: 'telegram', status: 'scheduled', ...over,
})

async function mountView(list: ReminderList | null, path = '/reminders') {
  if (list) listMock.mockResolvedValue(list) // null: the test has set up its own answer
  const router = createRouter({ history: createMemoryHistory(), routes: [{ path: '/reminders/:tab(modules)?', name: ROUTE_NAMES.reminders, component: { template: '<div />' } }] })
  await router.push(path)
  const w = mount(RemindersView, { global: { plugins: [router], stubs: { Icon: true, BrandMark: true, StackModules: { props: ['stack'], template: '<div data-test="stub-modules" :data-stack="stack" />' } } } })
  await flushPromises()
  return w
}
const buttonByName = (w: ReturnType<typeof mount>, name: RegExp) => w.findAll('button').find((b) => name.test(b.attributes('aria-label') ?? b.text()))

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.clearAllMocks()
  confirmMock.mockResolvedValue(true)
  fu.list.mockResolvedValue({ items: [] })
})

const followUp = (id: string, status: string, task = `note ${id}`) => ({ id, workspace: 'ws', task, due_at: '2099-01-01T10:00:00Z', status })

describe('RemindersView · follow-ups and clearing up', () => {
  const FOLLOW_UPS = [followUp('w1', 'open', 'Check the parcel'), followUp('d1', 'done'), followUp('f1', 'failed'), followUp('c1', 'cancelled')]

  it('shows the waiting follow-ups and folds every finished one under one line', async () => {
    fu.list.mockResolvedValue({ items: FOLLOW_UPS })
    const w = await mountView({ open: [], recent: [] })
    expect(w.get('[aria-label="Waiting follow-ups"]').findAll('[data-test="followup-row"]')).toHaveLength(1)
    const finished = w.get('[data-test="followups-finished"]')
    expect(finished.attributes('open')).toBeUndefined()
    expect(finished.get('summary').text()).toBe('Finished · 3')
    expect(finished.findAll('[data-test="followup-delete"]')).toHaveLength(3)
  })

  it('cancels a waiting one and deletes a finished one only after the owner confirms', async () => {
    fu.list.mockResolvedValue({ items: FOLLOW_UPS })
    fu.cancel.mockResolvedValue(undefined)
    fu.remove.mockResolvedValue(undefined)
    const w = await mountView({ open: [], recent: [] })
    confirmMock.mockResolvedValueOnce(false)
    await w.get('[data-test="followup-cancel"]').trigger('click')
    await flushPromises()
    expect(fu.cancel).not.toHaveBeenCalled()
    await w.get('[data-test="followup-cancel"]').trigger('click')
    await flushPromises()
    expect(fu.cancel).toHaveBeenCalledWith('w1')
    await w.findAll('[data-test="followup-delete"]')[0]!.trigger('click')
    await flushPromises()
    expect(fu.remove).toHaveBeenCalledWith('d1')
  })

  it('clears every finished follow-up with one confirm and keeps the waiting one', async () => {
    fu.list.mockResolvedValue({ items: FOLLOW_UPS })
    fu.clearFinished.mockResolvedValue(3)
    const w = await mountView({ open: [], recent: [] })
    fu.list.mockResolvedValue({ items: [FOLLOW_UPS[0]] })
    await w.get('[data-test="followups-clear"]').trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledTimes(1)
    expect(fu.clearFinished).toHaveBeenCalledTimes(1)
    expect(w.find('[data-test="followups-finished"]').exists()).toBe(false)
    expect(w.find('[data-test="followups-clear"]').exists()).toBe(false)
    expect(w.findAll('[data-test="followup-row"]')).toHaveLength(1)
  })

  it('quotes only the start of a long note in the confirm', async () => {
    fu.list.mockResolvedValue({ items: [followUp('d1', 'done', 'x'.repeat(2000))] })
    const w = await mountView({ open: [], recent: [] })
    confirmMock.mockResolvedValueOnce(false)
    await w.get('[data-test="followup-delete"]').trigger('click')
    await flushPromises()
    const { message } = confirmMock.mock.calls[0]![0] as { message: string }
    expect(message.length).toBeLessThan(160)
    expect(message).toContain('…')
  })

  it('opens the finished list when nothing is waiting', async () => {
    fu.list.mockResolvedValue({ items: [followUp('d1', 'done')] })
    const w = await mountView({ open: [], recent: [] })
    expect(w.get('[data-test="followups-finished"]').attributes('open')).toBeDefined()
  })

  it('clears the reminder history after the owner confirms', async () => {
    const w = await mountView({ open: [item({})], recent: [item({ id: 9, status: 'done', message: 'Sent one' })] })
    confirmMock.mockResolvedValueOnce(false)
    await w.get('[data-test="reminders-clear-history"]').trigger('click')
    await flushPromises()
    expect(clearHistoryMock).not.toHaveBeenCalled()
    clearHistoryMock.mockResolvedValue(1)
    listMock.mockResolvedValue({ open: [item({})], recent: [] })
    await w.get('[data-test="reminders-clear-history"]').trigger('click')
    await flushPromises()
    expect(clearHistoryMock).toHaveBeenCalledTimes(1)
    expect(w.text()).not.toContain('Sent one')
    expect(w.text()).toContain('Call the bank')
  })
})

describe('RemindersView', () => {
  it('is a stack page: the list and a Modules tab, which shows the switchboard of the stack instead of the list', async () => {
    const w = await mountView({ open: [item({})], recent: [] })
    expect(w.findAll('a.stack-tab').map((a) => a.text())).toEqual(['Reminders', 'Modules'])
    expect(w.text()).toContain('Call the bank')
    expect(w.find('[data-test="stub-modules"]').exists()).toBe(false)
    const m = await mountView({ open: [item({})], recent: [] }, '/reminders/modules')
    expect(m.get('[data-test="stub-modules"]').attributes('data-stack')).toBe('reminders')
    expect(m.text()).not.toContain('Call the bank')
    expect(m.text()).not.toContain('New reminder')
  })

  it('lists upcoming reminders with when, channel and repeat, and history apart', async () => {
    const w = await mountView({
      open: [item({}), item({ id: 2, message: 'Standup', cron: '0 9 * * 1', channel: 'in-app', connector: 'in-app' })],
      recent: [item({ id: 3, message: 'Old one', status: 'failed', last_error: 'connector down' }), item({ id: 4, message: 'Sent one', status: 'done' })],
    })
    expect(w.text()).toContain('Call the bank')
    expect(w.text()).toContain('telegram')
    expect(w.text()).toContain('Standup')
    expect(w.text()).toContain('Every Monday at 09:00')
    expect(w.text()).toContain('Old one')
    expect(w.text()).toContain('connector down')
    expect(w.text()).toMatch(/sent/i)
  })

  // Delivered to one connector, failed on another: the reminder is "Sent" and the failure is still shown.
  it('shows what failed on a connector for a reminder that was sent through another', async () => {
    const w = await mountView({
      open: [],
      recent: [item({ id: 5, message: 'Eye test', status: 'done', channel: 'telegram, slack', last_error: 'slack: channel not found' })],
    })
    expect(w.text()).toMatch(/sent/i)
    expect(w.text()).toContain('telegram, slack')
    expect(w.text()).toContain('slack: channel not found')
  })

  it('shows messages as plain text', async () => {
    const w = await mountView({ open: [item({ message: '<img src=x onerror=alert(1)>' })], recent: [] })
    expect(w.find('img').exists()).toBe(false)
    expect(w.text()).toContain('<img src=x onerror=alert(1)>')
  })

  it('invites the user to ask the assistant when there is nothing', async () => {
    const w = await mountView({ open: [], recent: [] })
    expect(w.text()).toMatch(/no reminders/i)
    expect(w.text()).toMatch(/remind me/i)
  })

  it('says so when the list cannot be read', async () => {
    listMock.mockRejectedValue(new Error('failed to list reminders'))
    const w = await mountView(null)
    expect(w.text()).toContain('failed to list reminders')
    expect(w.text()).not.toMatch(/no reminders/i)
  })

  it('edits a reminder: opens the form, saves, and shows the refreshed list', async () => {
    const w = await mountView({ open: [item({})], recent: [] })
    await buttonByName(w, /edit/i)!.trigger('click')
    const message = w.find('textarea')
    expect((message.element as HTMLTextAreaElement).value).toBe('Call the bank')
    // channels offered: the default (named with where it goes now), the web UI alone, and only the enabled connector types
    const channels = w.findAll('select').find((s) => s.attributes('aria-label') === 'Channel')!
    expect(channels.findAll('option').map((o) => [o.attributes('value'), o.text()])).toEqual([
      ['', 'Default: Web UI + telegram'],
      ['in-app', 'Web UI only'],
      ['telegram', 'telegram'],
    ])

    editMock.mockResolvedValue(item({ message: 'Call the bank today' }))
    listMock.mockResolvedValue({ open: [item({ message: 'Call the bank today' })], recent: [] })
    await message.setValue('Call the bank today')
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(editMock).toHaveBeenCalledWith(1, expect.objectContaining({ message: 'Call the bank today', fire_at: '2099-10-12T08:00:00.000Z', connector: '' }))
    expect(w.find('form').exists()).toBe(false)
    expect(w.text()).toContain('Call the bank today')
  })

  it("keeps the form open and shows the server's reason when the edit is refused", async () => {
    const w = await mountView({ open: [item({})], recent: [] })
    await buttonByName(w, /edit/i)!.trigger('click')
    editMock.mockRejectedValue(new Error('invalid reminder: reminder time is in the past'))
    await w.find('form').trigger('submit')
    await flushPromises()
    expect(w.find('form').exists()).toBe(true)
    expect(w.get('[role="alert"]').text()).toContain('reminder time is in the past')
  })

  it('cancelling the form changes nothing', async () => {
    const w = await mountView({ open: [item({})], recent: [] })
    await buttonByName(w, /edit/i)!.trigger('click')
    await w.findAll('button').find((b) => /^cancel$/i.test(b.text()))!.trigger('click')
    expect(w.find('form').exists()).toBe(false)
    expect(editMock).not.toHaveBeenCalled()
  })

  it('deletes only after the user confirms', async () => {
    const w = await mountView({ open: [item({})], recent: [] })
    confirmMock.mockResolvedValueOnce(false)
    await buttonByName(w, /delete/i)!.trigger('click')
    await flushPromises()
    expect(removeMock).not.toHaveBeenCalled()

    removeMock.mockResolvedValue(undefined)
    listMock.mockResolvedValue({ open: [], recent: [] })
    await buttonByName(w, /delete/i)!.trigger('click')
    await flushPromises()
    expect(confirmMock).toHaveBeenCalledWith(expect.objectContaining({ type: 'warning' }))
    expect(removeMock).toHaveBeenCalledWith(1)
    expect(w.text()).not.toContain('Call the bank')
  })

  it('deletes a finished reminder from the history', async () => {
    const w = await mountView({ open: [], recent: [item({ id: 9, status: 'done', message: 'Sent one' })] })
    removeMock.mockResolvedValue(undefined)
    await buttonByName(w, /delete/i)!.trigger('click')
    await flushPromises()
    expect(removeMock).toHaveBeenCalledWith(9)
  })

  describe('new reminder', () => {
    it('creates one from the page, in the browsers timezone', async () => {
      const w = await mountView({ open: [], recent: [] })
      await w.findAll('button').find((b) => /new reminder/i.test(b.text()))!.trigger('click')
      expect(w.find('form').exists()).toBe(true)
      createMock.mockResolvedValue(item({ id: 12, message: 'Renew passport' }))
      listMock.mockResolvedValue({ open: [item({ id: 12, message: 'Renew passport' })], recent: [] })
      await w.find('textarea').setValue('Renew passport')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(createMock).toHaveBeenCalledWith(expect.objectContaining({
        message: 'Renew passport', connector: '', timezone: Intl.DateTimeFormat().resolvedOptions().timeZone,
        fire_at: expect.stringMatching(/^\d{4}-\d{2}-\d{2}T\d{2}:\d{2}:00\.000Z$/),
      }))
      expect(w.find('form').exists()).toBe(false)
      expect(w.text()).toContain('Renew passport')
    })

    it('offers it from an empty page too, and cancelling closes it', async () => {
      const w = await mountView({ open: [], recent: [] })
      expect(w.text()).toMatch(/no reminders/i)
      await w.findAll('button').find((b) => /new reminder/i.test(b.text()))!.trigger('click')
      await w.findAll('button').find((b) => /^cancel$/i.test(b.text()))!.trigger('click')
      expect(w.find('form').exists()).toBe(false)
      expect(createMock).not.toHaveBeenCalled()
    })
  })

  describe('reschedule', () => {
    it.each(['done', 'missed', 'failed'] as const)('re-arms a %s reminder from the history', async (status) => {
      const w = await mountView({ open: [], recent: [item({ id: 9, status, message: 'Old one', fire_at: '2026-10-01T08:00:00Z' })] })
      await buttonByName(w, /reschedule/i)!.trigger('click')
      expect(w.find('button[type="submit"]').text()).toBe('Reschedule')
      editMock.mockResolvedValue(item({ id: 9 }))
      await w.find('input[type="datetime-local"]').setValue('2099-11-01T10:00')
      await w.find('form').trigger('submit')
      await flushPromises()
      expect(editMock).toHaveBeenCalledWith(9, expect.objectContaining({ message: 'Old one', fire_at: expect.stringContaining('2099-11-01') }))
    })
  })

  describe('snooze', () => {
    it('offers it on an upcoming reminder, pushes it by the choice and goes back to its prompt', async () => {
      const w = await mountView({ open: [item({ id: 4, message: 'Call the bank' })], recent: [item({ id: 8, status: 'done' })] })
      expect(w.findAll('[data-test="reminder-snooze"]')).toHaveLength(1) // not on the finished one in the history
      snoozeMock.mockResolvedValue(item({ id: 4 }))
      const select = w.get('[data-test="reminder-snooze"]')
      expect(select.findAll('option').map((o) => o.text())).toEqual(['Snooze…', '10 minutes', '1 hour', '3 hours', 'Tomorrow'])
      await select.setValue('60')
      await flushPromises()
      expect(snoozeMock).toHaveBeenCalledWith(4, 60)
      expect((select.element as HTMLSelectElement).value).toBe('')
    })

    it('is not offered on a paused reminder', async () => {
      const paused = await mountView({ open: [item({ id: 5, cron: '0 9 * * 1', status: 'paused' })], recent: [] })
      expect(paused.find('[data-test="reminder-snooze"]').exists()).toBe(false)
    })

    it('says a refusal in the page', async () => {
      const w = await mountView({ open: [item({ id: 4 })], recent: [] })
      snoozeMock.mockRejectedValue(new Error('that is past its end date'))
      await w.get('[data-test="reminder-snooze"]').setValue('180')
      await flushPromises()
      expect(w.get('[role="alert"]').text()).toContain('past its end date')
    })
  })

  describe('repeating reminders', () => {
    const standup = (over: Partial<ReminderItem> = {}) => item({ id: 5, message: 'Standup', cron: '0 9 * * 1', ...over })

    it('pauses and skips a repeating reminder, and not a one-off', async () => {
      const w = await mountView({ open: [standup(), item({ id: 6, message: 'One-off' })], recent: [] })
      expect(w.findAll('button').filter((b) => /pause reminder/i.test(b.attributes('aria-label') ?? ''))).toHaveLength(1)
      expect(w.findAll('button').filter((b) => /skip next/i.test(b.attributes('aria-label') ?? ''))).toHaveLength(1)

      pauseMock.mockResolvedValue(standup({ status: 'paused' }))
      await buttonByName(w, /pause reminder/i)!.trigger('click')
      await flushPromises()
      expect(pauseMock).toHaveBeenCalledWith(5)

      skipMock.mockResolvedValue(standup())
      await buttonByName(w, /skip next/i)!.trigger('click')
      await flushPromises()
      expect(skipMock).toHaveBeenCalledWith(5)
    })

    it('shows a paused reminder as paused and resumes it', async () => {
      const w = await mountView({ open: [standup({ status: 'paused' })], recent: [] })
      expect(w.text()).toMatch(/paused/i)
      expect(buttonByName(w, /skip next/i)).toBeUndefined() // nothing to skip while paused
      resumeMock.mockResolvedValue(standup())
      await buttonByName(w, /resume reminder/i)!.trigger('click')
      await flushPromises()
      expect(resumeMock).toHaveBeenCalledWith(5)
    })

    it("tells the user why a pause or skip was refused", async () => {
      const w = await mountView({ open: [standup()], recent: [] })
      skipMock.mockRejectedValue(new Error('that is its last occurrence: delete it instead'))
      await buttonByName(w, /skip next/i)!.trigger('click')
      await flushPromises()
      expect(w.get('[role="alert"]').text()).toContain('last occurrence')
    })
  })
})
