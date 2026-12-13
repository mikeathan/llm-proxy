import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// Goals on the Reminders page: what waits on the owner comes first, each goal is one calm block (name and state, one line, the newest note, the
// buttons its state allows), and everything else is under Details. Geometry is read from the page: happy-dom cannot measure any of it.
const NOW = new Date('2026-12-14T09:00:00Z')
const at = (hours: number) => new Date(NOW.getTime() + hours * 3_600_000).toISOString()
const goal = (over: object) => ({
  workspace: 'workspace-1', outcome: 'Find a flat under 1200 in district X', every_minutes: 1440, deadline: at(24 * 20), created_at: at(-72), ...over,
})
const GOALS = {
  items: [
    goal({ id: 'g1', title: 'Which district first?', status: 'waiting_for_you', question: 'Two districts fit your budget: X and Y. Which should I look at first?', last: { at: at(-3), progress: 'some', summary: 'Found 4 flats in X and 3 in Y that match.' } }),
    goal({ id: 'g2', title: 'Flat hunt', status: 'proposed' }),
    goal({ id: 'g3', title: 'Watch the upstream bug until it is fixed in a release that we can safely upgrade to', status: 'blocked', note: 'No progress in 3 checks in a row.', last: { at: at(-30), progress: 'none', summary: 'The issue page was unchanged.' } }),
    goal({ id: 'g4', title: 'Read the weekly reading list', status: 'active', next_tick_at: at(5), last: { at: at(-19), progress: 'some', summary: 'Summarised 3 articles.' } }),
    goal({ id: 'g5', title: 'Cheaper broadband', status: 'achieved', last: { at: at(-200), progress: 'done_candidate', summary: 'Found a 29 euro plan.' } }),
  ],
}
const DETAIL = {
  ...GOALS.items[0], success_check: 'A flat with two rooms under 1200, on a quiet street.', constraints: 'No agencies. Close to the tram.',
  journal: [
    { at: at(-70), kind: 'tick', progress: 'none', summary: 'Looked at three listing sites; nothing new.' },
    { at: at(-30), kind: 'steer', summary: 'Also check the district Y listings' },
    { at: at(-3), kind: 'tick', progress: 'some', summary: 'Found 4 flats in X and 3 in Y that match.', findings: ['Rue Bleue 12, 1150', 'Rue Verte 3, 1100'] },
  ],
}

async function open(page: Page) {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/reminders': { open: [], recent: [] }, '/followups': { items: [] }, '/goals': GOALS, '/goals/g1': DETAIL, '/dispatcher/workspaces': [{ id: 'workspace-1' }, { id: 'workspace-2' }] } })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('reminders')
  await page.evaluate(() => document.fonts.ready)
}

test('the list puts what waits on the owner first and fits the screen', async ({ page }, info) => {
  await open(page)
  const rows = page.locator('[data-test="goal-row"]:visible')
  await expect(rows).toHaveCount(4)
  await expect(rows.first()).toContainText('Which district first?')
  await expect(rows.first().locator('[data-test="goal-question"]')).toContainText('Which should I look at first?')
  await expect(rows.nth(2)).toContainText('Stuck')
  await expectNoSidewaysScroll(page)
  await lookAt(page.locator('[data-test="goals"]'), info, 'goals-list')
})

test('every control is a touch target on a phone', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'touch sizes')
  await open(page)
  for (const sel of ['[data-test="goal-new"]', '[data-test="goal-details-toggle"]', '[data-test="goal-approve"]', '[data-test="goal-dismiss"]', '[data-test="goal-resume"]', '[data-test="goal-pause"]']) {
    await test.step(sel, async () => {
      // The fixed bottom bar can sit over a control at the edge of the screen: bring it to the middle first.
      await page.locator(sel).first().evaluate((el) => el.scrollIntoView({ block: 'center' }))
      await expectTapArea(page.locator(sel).first())
    })
  }
})

test('Details shows the owner\'s words, the schedule and the notes, newest first', async ({ page }, info) => {
  await open(page)
  await page.locator('[data-test="goal-details-toggle"]').first().click()
  const details = page.locator('[data-test="goal-details"]').first()
  await expect(details).toContainText('Find a flat under 1200 in district X')
  await expect(details).toContainText('A flat with two rooms')
  await expect(details).toContainText('Checks every day')
  const entries = details.locator('[data-test="goal-entry"]')
  await expect(entries).toHaveCount(3)
  await expect(entries.first()).toContainText('Rue Bleue 12, 1150')
  await expect(entries.nth(1)).toContainText('Also check the district Y listings')
  await expectNoSidewaysScroll(page)
  await lookAt(page.locator('[data-test="goals"]'), info, 'goals-details')
})

test('the new-goal form asks for one thing and fits the screen', async ({ page }, info) => {
  await open(page)
  await page.locator('[data-test="goal-new"]').click()
  await expect(page.locator('[data-test="goal-outcome"]')).toBeVisible()
  await expect(page.locator('[data-test="goal-form"] button[type="submit"]')).toBeDisabled()
  await page.locator('[data-test="goal-outcome"]').fill('Find me a flat under 1200 in district X')
  await expect(page.locator('[data-test="goal-form"] button[type="submit"]')).toBeEnabled()
  await expectNoSidewaysScroll(page)
  await lookAt(page.locator('[data-test="goals"]'), info, 'goals-form')
})
