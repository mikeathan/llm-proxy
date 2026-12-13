import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// "Make this a goal" in a chat: the Goal button (the More menu on a phone) reads what the chat started from and opens the Reminders page's
// new-goal form with the owner's own words filled in. The owner still reads it and presses Start goal; nothing is started by the hand-off.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_goal'
const ASK = 'Find me a flat under 1200 with two rooms, near the tram'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-11-30T15:40:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: ASK, run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'Two districts fit. Want me to keep looking?' },
  ],
}

async function open(page: Page) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: ASK, updated_at: '2026-11-30T15:40:00Z', source: 'manual', running: false }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      [`/conversation/sessions/${WORKSPACE}/${CONV}/goal-draft`]: { workspace: WORKSPACE, outcome: ASK },
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/reminders': { open: [], recent: [] }, '/followups': { items: [] }, '/goals': { items: [] },
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: 'event: ping\ndata: {}\n\n' }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

// A phone shows the tools in the More menu; a roomy screen shows the Goal button beside Automate.
async function pressGoal(page: Page, phone: boolean) {
  if (phone) {
    await page.getByRole('button', { name: 'Commands and memory' }).click()
    await page.locator('[data-test="more-goal"]').click()
  } else {
    await page.locator('[data-test="tools-goal"]').click()
  }
}

test('Goal opens the new-goal form on Reminders with the owner\'s words, and starts nothing', async ({ page }, info) => {
  const phone = info.project.name === 'mobile'
  await open(page)
  let created = false
  await page.route('**/admin/api/goals', (route) => { if (route.request().method() === 'POST') created = true; return route.fallback() })
  await pressGoal(page, phone)
  const outcome = page.locator('[data-test="goal-outcome"]')
  await expect(outcome).toHaveValue(ASK)
  await expect(page).not.toHaveURL(/goal=/)
  expect(created).toBe(false)
  await expectNoSidewaysScroll(page)
  await lookAt(page.locator('[data-test="goals"]'), info, 'goal-from-chat')
})

test('the Goal control is a touch target on a phone', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'touch sizes')
  await open(page)
  await page.getByRole('button', { name: 'Commands and memory' }).click()
  await expectTapArea(page.locator('[data-test="more-goal"]'))
})
