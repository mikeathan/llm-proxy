import { describe, it, expect, vi, beforeEach, afterEach } from 'vitest'
import { enableAutoUnmount, flushPromises, mount } from '@vue/test-utils'
import RemindersPanel from '../../../components/reminders/RemindersPanel.vue'
import { ReminderService } from '../../../services/reminders/reminderService'
import { FollowUpService } from '../../../services/reminders/followUpService'
import type { ReminderItem, ReminderList } from '../../../types/reminders'
import type { FollowUpItem } from '../../../types/followups'

vi.mock('../../../services/reminders/reminderService', () => ({ ReminderService: { list: vi.fn() } }))
vi.mock('../../../services/reminders/followUpService', () => ({ FollowUpService: { list: vi.fn() } }))

const followUp = (over: Partial<FollowUpItem>): FollowUpItem => ({ id: 'fu-1', workspace: 'workspace-1', task: 'Check the parcel', due_at: '2099-10-12T07:00:00Z', status: 'open', ...over })

const item = (over: Partial<ReminderItem>): ReminderItem => ({
  id: 1, message: 'Call the bank', fire_at: '2099-10-12T08:00:00Z', timezone: 'Europe/London', connector: '', channel: 'telegram', status: 'scheduled', ...over,
})

async function mountPanel(list: ReminderList) {
  vi.mocked(ReminderService.list).mockResolvedValue(list)
  return mountAndSettle()
}

async function mountFailing(message: string) {
  vi.mocked(ReminderService.list).mockRejectedValue(new Error(message))
  return mountAndSettle()
}

async function mountAndSettle() {
  const w = mount(RemindersPanel, { global: { stubs: { Icon: true, BrandMark: true } } })
  await flushPromises()
  return w
}

enableAutoUnmount(afterEach)

beforeEach(() => {
  vi.mocked(ReminderService.list).mockReset()
  vi.mocked(FollowUpService.list).mockReset()
  vi.mocked(FollowUpService.list).mockResolvedValue({ items: [] })
})

describe('RemindersPanel', () => {
  it('lists upcoming reminders with their channel', async () => {
    const w = await mountPanel({ open: [item({}), item({ id: 2, message: 'Standup', cron: '0 9 * * 1', channel: 'in-app' })], recent: [] })
    expect(w.text()).toContain('Call the bank')
    expect(w.text()).toContain('telegram')
    expect(w.text()).toContain('Standup')
    expect(w.text()).toContain('Web UI')
    expect(w.text()).not.toContain('in-app')
    expect(w.text()).toContain('Every Monday at 09:00')
  })

  it('marks a paused reminder as paused, with no action buttons in the summary', async () => {
    const w = await mountPanel({ open: [item({ id: 8, message: 'Standup', cron: '0 9 * * 1', status: 'paused' })], recent: [] })
    expect(w.text()).toMatch(/paused/i)
    expect(w.findAll('button')).toHaveLength(0)
  })

  it('shows the message as plain text, never as markup', async () => {
    const w = await mountPanel({ open: [item({ message: '<img src=x onerror=alert(1)>' })], recent: [] })
    expect(w.find('img').exists()).toBe(false)
    expect(w.text()).toContain('<img src=x onerror=alert(1)>')
  })

  it('tells missed and failed reminders apart from sent ones', async () => {
    const w = await mountPanel({
      open: [],
      recent: [
        item({ id: 3, status: 'done', message: 'Sent one' }),
        item({ id: 4, status: 'missed', message: 'Missed one' }),
        item({ id: 5, status: 'failed', message: 'Failed one', last_error: 'connector down' }),
      ],
    })
    expect(w.text()).toMatch(/sent/i)
    expect(w.text()).toMatch(/missed/i)
    expect(w.text()).toMatch(/failed/i)
    expect(w.text()).toContain('connector down')
  })

  it('invites the user to ask the assistant when there is nothing', async () => {
    const w = await mountPanel({ open: [], recent: [] })
    expect(w.text()).toMatch(/no reminders/i)
    expect(w.text()).toMatch(/remind me/i)
  })

  it('reports a failed load instead of an empty list', async () => {
    const w = await mountFailing('failed to list reminders')
    expect(w.text()).toContain('failed to list reminders')
    expect(w.text()).not.toMatch(/no reminders/i)
  })

  it("shows the assistant's waiting follow-ups among the upcoming, soonest first, with no actions", async () => {
    vi.mocked(FollowUpService.list).mockResolvedValue({ items: [followUp({ due_at: '2099-10-12T07:00:00Z' }), followUp({ id: 'fu-2', task: 'Old one', status: 'done', due_at: '2099-10-11T07:00:00Z' })] })
    const w = await mountPanel({ open: [item({ fire_at: '2099-10-12T08:00:00Z' })], recent: [] })
    const text = w.text()
    expect(text).toContain('Check the parcel')
    expect(text).not.toContain('Old one')
    expect(text.indexOf('Check the parcel')).toBeLessThan(text.indexOf('Call the bank'))
    expect(w.findAll('button')).toHaveLength(0)
    expect(w.find('[data-test="followup-snooze"]').exists()).toBe(false)
  })

  it('is not empty when only a follow-up is waiting', async () => {
    vi.mocked(FollowUpService.list).mockResolvedValue({ items: [followUp({})] })
    const w = await mountPanel({ open: [], recent: [] })
    expect(w.text()).toContain('Check the parcel')
    expect(w.text()).not.toContain('No reminders')
  })

  it('still lists the reminders when the follow-ups cannot be read', async () => {
    vi.mocked(FollowUpService.list).mockRejectedValue(new Error('down'))
    const w = await mountPanel({ open: [item({})], recent: [] })
    expect(w.text()).toContain('Call the bank')
  })
})
