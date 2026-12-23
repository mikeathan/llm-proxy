import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// A phone pass with realistic, awkward data: long names and messages, a recurring reminder, a failed one. The data is invented; the shapes are the
// server's. Each page must stay inside the screen (no sideways scroll) at both widths.
const at = (hours: number) => new Date(Date.now() + hours * 3_600_000).toISOString()
const reminder = (id: number, message: string, over: Record<string, unknown> = {}) => ({
  id, message, fire_at: at(id * 5), timezone: 'Europe/London', connector: '', channel: 'in-app', status: 'scheduled', ...over,
})
const REMINDERS = {
  open: [
    reminder(1, 'Call the boiler engineer about the annual service and ask whether the thermostat firmware update from last winter is still pending'),
    reminder(2, 'Take the bins out', { cron: '0 19 * * 1', until: at(24 * 90) }),
    reminder(4, 'Pay the quarterly estimate', { cron: '0 9 1 */3 *', status: 'paused' }),
    reminder(3, 'Renew the domain for example-long-hostname-that-keeps-going.co.uk', { channel: 'telegram', connector: 'telegram' }),
  ],
  recent: [reminder(9, 'Send the invoice', { status: 'failed', last_error: 'telegram: the chat was not found, so the message could not be delivered', fire_at: at(-30) }), reminder(8, 'Water the plants', { status: 'fired', fire_at: at(-52) })],
}

test('Reminders keep inside a phone screen with long messages, a recurring one and a failed one', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/reminders': REMINDERS, '/reminders/events': { items: [], now: Date.now() } } })
  await page.goto('reminders')
  await expect(page.getByText('Take the bins out')).toBeVisible()
  await expectNoSidewaysScroll(page)
  // Every icon-only action in a row is a finger-sized target on a phone (the area around it answers for it).
  if (testInfo.project.name === 'mobile') {
    for (const button of await page.locator('main button[aria-label]').all()) {
      const label = await button.getAttribute('aria-label')
      await button.evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await expectTapArea(button).catch((e) => { throw new Error(`${e.message}: ${label}`) })
    }
  }
  await lookAt(page, testInfo, 'reminders-phone-pass', true)
})

test('Workspaces keep inside a phone screen with long workspace names', async ({ page }, testInfo) => {
  const names = ['home-network-audit-and-weekly-security-report', 'a-very-long-workspace-name-that-someone-typed-without-any-spaces-at-all', 'notes']
  await mockAdminApi(page, { answers: { '/dispatcher/workspaces': names.map((id) => ({ id })), '/dispatcher/automations': [] } })
  await page.goto('workspaces')
  await expect(page.locator('a:visible', { hasText: 'notes' }).first()).toBeVisible()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    for (const button of await page.locator('main button[aria-label^="Delete workspace"]:visible').all()) {
      await button.scrollIntoViewIfNeeded()
      await expectTapArea(button)
    }
  }
  await lookAt(page, testInfo, 'workspaces-phone-pass', true)
})

// Every destination, with the shared default answers: nothing sideways, and every icon-only button in the page is a finger-sized target.
for (const path of ['models', 'agents', 'radio', 'network', 'settings', 'activity', 'automations', 'reminders', 'workspaces']) {
  test(`${path} on a phone: inside the screen, icon buttons finger-sized`, async ({ page }, testInfo) => {
    test.skip(testInfo.project.name !== 'mobile')
    await mockAdminApi(page)
    await page.goto(path)
    await page.waitForLoadState('networkidle')
    await expectNoSidewaysScroll(page)
    for (const button of await page.locator('main button[aria-label]:visible').all()) {
      const label = await button.getAttribute('aria-label')
      await button.evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await expectTapArea(button).catch((e) => { throw new Error(`${e.message}: ${label}`) })
    }
  })
}
