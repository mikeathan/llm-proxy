import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, mockAdminApi } from './support/adminApi'
import { AUTOMATIONS } from './support/automationFixtures'

// Activity: every run of every automation, newest first, at both widths. A baseline of a page used most on a phone (review 2026-12-09, U6).
const NOW = new Date('2026-11-26T16:00:00Z')
const RUNS = AUTOMATIONS.flatMap((a) => a.history.map((r) => ({ ...r, automation_name: a.name })))
  .sort((a, b) => b.timestamp.localeCompare(a.timestamp))

async function open(page: Page) {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: 'workspace-1' }],
      '/dispatcher/automations': AUTOMATIONS,
      '/dispatcher/activity': RUNS,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('activity')
  await page.evaluate(() => document.fonts.ready)
}

test('Activity lists every run, newest first, a failed one marked', async ({ page }) => {
  await open(page)
  await expect(page.getByRole('heading', { name: 'Activity', level: 1 })).toBeVisible()
  await expect(page.getByText('The local model would not start').filter({ visible: true }).first()).toBeVisible()
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('activity.png', { fullPage: true })
})
