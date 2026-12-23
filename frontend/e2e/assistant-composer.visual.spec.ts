import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// The message box (phone and roomy screen): one rounded box with a steady border, round actions drawn 36px that answer a 44px touch, one action
// at a time (send when idle; stop alone while a run goes; queue beside stop once something is written), no glow and no cut-off dots.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_composer'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-11-30T15:40:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'List the files in my statements folder', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'Here is what is in the folder.' },
  ],
}
const live = (running: boolean) => [{ id: CONV, snippet: 'List the files in my statements folder', updated_at: '2026-11-30T15:40:00Z', source: 'manual', running }]

// A run is started the way a person starts one: by sending. The stream stays quiet, so it never ends.
async function startRun(page: Page) {
  await box(page).fill('List the files in my statements folder')
  await action(page, 'Send').click()
  await expect(action(page, 'Stop the run')).toBeVisible()
}

async function open(page: Page, running: boolean) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: live(running),
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/conversation/message': { conversation_id: CONV, status: 'running' },
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: 'event: ping\ndata: {}\n\n' }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

const box = (page: Page) => page.getByRole('textbox', { name: 'Message the assistant' })
const action = (page: Page, name: string) => page.getByRole('button', { name, exact: true })

test('idle: a muted send until something is typed, then a filled one; every action answers a 44px touch', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the round actions are a phone design')
  await open(page, false)
  await expect(action(page, 'Send')).toBeDisabled()
  await lookAt(page, info, 'composer-idle')
  await box(page).fill('What is in my statements folder?')
  await expect(action(page, 'Send')).toBeEnabled()
  await expectTapArea(action(page, 'Send'))
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'composer-typing')
})

test('running: stop alone with an empty box, queue beside it once something is written', async ({ page }, info) => {
  await open(page, false)
  await startRun(page)
  await expect(action(page, 'Queue message to send when the run finishes')).toHaveCount(0)
  await lookAt(page, info, 'composer-running')
  await box(page).fill('then summarise the oldest three')
  await expect(action(page, 'Queue message to send when the run finishes')).toBeVisible()
  if (info.project.name === 'mobile') await expectTapArea(action(page, 'Stop the run'))
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'composer-running-text')
})

// The owner's report (2026-12-23): the line sat on the box and started at its edge, not where the text in it starts.
test('a line above the box starts where its text does, with room between them', async ({ page }, info) => {
  await open(page, false)
  await box(page).fill('Build a script over the list read of nodeherder that sums the readings')
  const line = page.locator('[data-test="job-suggestion"]')
  await expect(line).toBeVisible()
  const words = (await line.locator('span').boundingBox())!
  const frame = (await page.locator('[data-test="composer-actions"]').boundingBox())!
  expect(frame.y - (words.y + words.height)).toBeGreaterThanOrEqual(8)
  if (info.project.name === 'desktop') {
    const text = await box(page).evaluate((el) => el.getBoundingClientRect().x + parseFloat(getComputedStyle(el).paddingLeft))
    expect(Math.abs(words.x - text)).toBeLessThan(2)
  }
  await expectNoSidewaysScroll(page)
  await page.screenshot({ path: info.outputPath('line.png') })
})

test('the box keeps one steady border while a run goes (no glow drawn around part of it)', async ({ page }) => {
  await open(page, false)
  await startRun(page)
  const border = await page.locator('[data-test="composer-actions"]').evaluate((el) => getComputedStyle(el).borderTopColor)
  expect(border).not.toBe('rgba(0, 0, 0, 0)')
  expect(border).not.toBe('transparent')
})
