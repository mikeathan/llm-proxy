import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Reminders: upcoming, the assistant's follow-ups and the history, with the new-reminder form open. The clock is fixed so the relative times do not move.
// The data is invented; the shapes are the server's.
const NOW = new Date('2026-12-12T20:00:00Z')
const at = (hours: number) => new Date(NOW.getTime() + hours * 3600e3).toISOString()
const reminders = {
  open: [
    { id: 1, message: 'Call the bank about the standing order and the new card', fire_at: at(5), timezone: 'Europe/London', connector: '', channel: 'in-app', status: 'scheduled' },
    { id: 2, message: 'Stand-up', fire_at: at(20), cron: '0 9 * * 1-5', timezone: 'Europe/London', connector: 'telegram', channel: 'telegram', status: 'paused' },
  ],
  recent: [
    { id: 3, message: 'Eye test', fire_at: at(-30), timezone: 'Europe/London', connector: '', channel: 'in-app', status: 'missed' },
    { id: 4, message: 'Send the invoice', fire_at: at(-50), timezone: 'Europe/London', connector: 'email', channel: 'email', status: 'failed', last_error: 'smtp: connection refused by the mail server at mail.example.com:587' },
  ],
}
const followups = {
  items: [
    { id: 'fu-1', workspace: 'default', task: 'Check whether the backup finished and tell me if any file failed', due_at: at(3), status: 'open' },
    { id: 'fu-2', workspace: 'default', task: 'Look at the router logs', due_at: at(-4), status: 'failed', note: 'The run did not finish.' },
  ],
}

test('Reminders names the in-app channel as the web UI and fits the screen, with the new form open', async ({ page }, testInfo) => {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/reminders': reminders, '/followups': followups } })
  await page.goto('reminders')
  await expect(page.getByText('Call the bank about the standing order')).toBeVisible()
  await expect(page.locator('main').getByText('in-app')).toHaveCount(0)
  await expect(page.getByText('Web UI', { exact: false }).first()).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'reminders', true)
  await page.getByRole('button', { name: 'New reminder' }).click()
  await expect(page.getByLabel('Message')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'reminders-new', true)
})
