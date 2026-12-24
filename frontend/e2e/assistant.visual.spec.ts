import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// The assistant (plan assistant-calm-mobile): a chat opens at its latest message, a phone shows one bar, the
// conversation and a one-row message box, and a failed turn says what went wrong and what to do. Geometry is read from
// the page: happy-dom cannot measure any of it (audit 2026-11-26, U1-U4).
const NOW = new Date('2026-11-26T16:00:00Z')
const WEATHER = {
  id: 'conv_weather', workspace_id: 'workspace-1', timezone: 'Europe/London', updated_at: '2026-11-26T15:40:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'What is the weather in Athens tomorrow, and should I bring an umbrella?', run: { model: 'Qwen3.6 35B A3B', duration_ms: 48_200, prompt_tokens: 9120, completion_tokens: 1430 } },
    { role: 'assistant', content: '', reasoning_content: 'Search first, then read an hourly page.', tool_calls: [{ id: 'c1', type: 'function', function: { name: 'internet_search', arguments: '{"query":"Athens weather 27 November hourly rain"}' } }] },
    { role: 'tool', tool_call_id: 'c1', content: '{"results":[{"title":"Athens hourly","url":"https://met.example/athens/hourly","snippet":"Rain from 14:00"}]}' },
    { role: 'assistant', content: '', tool_calls: [{ id: 'c2', type: 'function', function: { name: 'fetch_url', arguments: '{"url":"https://met.example/athens/hourly"}' } }] },
    { role: 'tool', tool_call_id: 'c2', content: '14:00 17°C showers 70%' },
    { role: 'assistant', content: '**Yes, take an umbrella.**\n\n| Time | Temp | Sky | Rain |\n|---|---|---|---|\n| Morning | 13–16 °C | Cloudy | 10–30% |\n| 14:00–19:00 | 15–17 °C | Showers | 70–80% |\n| Evening | 12 °C | Cloudy | 20% |\n\nThe morning stays dry; showers are likely from 2 pm to about 7 pm.' },
    { role: 'user', content: 'Remember that I prefer Celsius and short answers.', run: { model: 'Qwen3.6 35B A3B', duration_ms: 6100, completion_tokens: 80, memory_saved: ['Prefers Celsius', 'Prefers short answers'] } },
    { role: 'assistant', content: 'Noted: Celsius and short answers from now on.' },
    { role: 'user', content: 'when will opus 5.6 be released', run: { model: 'glm-5.3-flash', duration_ms: 289 } },
    { role: 'assistant', content: '', error: 'The model server rejected the request (HTTP 400): Request is missing x-opencode-session and cannot be routed efficiently.' },
  ],
}
const SESSIONS = [{ id: 'conv_weather', snippet: 'What is the weather in Athens tomorrow…', updated_at: '2026-11-26T15:40:00Z', source: 'manual' }]

async function open(page: Page, path = 'workspaces/workspace-1/assistant/conv_weather') {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: 'workspace-1' }],
      '/conversation/sessions/workspace-1': SESSIONS,
      '/conversation/sessions/workspace-1/conv_weather': WEATHER,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(path)
  await page.evaluate(() => document.fonts.ready)
}

const scroller = (page: Page) => page.locator('.message-container')
const distanceFromBottom = (page: Page) =>
  scroller(page).evaluate((el) => el.scrollHeight - el.scrollTop - el.clientHeight)

test('a chat opens at its latest message', async ({ page }, info) => {
  await open(page)
  await expect(page.locator('[data-test="run-failure"]')).toBeVisible()
  await expect.poll(() => distanceFromBottom(page)).toBeLessThan(4)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'assistant-chat')
  // A baseline of the page used most on a phone: tool cards, a table, memory saved and a failed turn (review U6).
  await expect(page).toHaveScreenshot('assistant-chat.png')
})

test('the first paint is a placeholder shaped like the page, not one word', async ({ page }) => {
  let release = () => {}
  const held = new Promise<void>((resolve) => (release = resolve))
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/dispatcher/workspaces': [{ id: 'workspace-1' }], '/conversation/sessions/workspace-1': SESSIONS, '/conversation/sessions/workspace-1/conv_weather': WEATHER } })
  // Registered last, so it answers first: the service's state is held back, as on a slow link.
  await page.route('**/admin/api/state', async (route) => {
    await held
    await route.fallback()
  })
  await page.goto('workspaces/workspace-1/assistant/conv_weather')
  const loading = page.locator('[data-test="page-loading"]')
  await expect(loading).toBeVisible()
  await expect(loading).toHaveAttribute('role', 'status')
  await expect(loading.locator('[data-test="skeleton"]')).toHaveCount(4)
  release()
  await expect(page.locator('[data-test="run-failure"]')).toBeVisible()
  await expect(loading).toHaveCount(0)
})

test('a failed turn says what went wrong and what to do, the raw error behind Details', async ({ page }) => {
  await open(page)
  const failure = page.locator('[data-test="run-failure"]')
  await expect(failure).toContainText("The model's provider turned the request down.")
  await expect(failure.getByText('x-opencode-session')).toHaveCount(0)
  await failure.getByRole('button', { name: 'Details' }).click()
  await expect(failure.locator('[data-test="run-failure-details"]')).toContainText('x-opencode-session')
})

test('the run record under the latest answer is not clipped', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'a pointer shows it on hover only')
  await open(page)
  const meta = page.locator('.turn-meta').last()
  await expect(meta).toBeVisible()
  const metaBox = (await meta.boundingBox())!
  const colBox = (await page.locator('.turn-group').last().boundingBox())!
  expect(metaBox.x).toBeGreaterThanOrEqual(colBox.x)
})

test('a phone shows one bar, the conversation and a one-row message box', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await expect(page.locator('[data-test="chat-bar-title"]')).toContainText('What is the weather in Athens')
  // The top strip steps aside on this page: the chat's bar is the first thing on screen.
  await expect(page.getByRole('banner')).toHaveCount(0)
  // Its menu holds the way to the other pages, so the tab bar steps aside too (ADR-0168).
  await expect(page.getByRole('navigation', { name: 'Primary' })).toHaveCount(0)
  const bar = (await page.locator('.chat-header').boundingBox())!
  expect(bar.y).toBeLessThan(2)
  // The message box is one row: + , the box and send share a line.
  const plus = (await page.getByRole('button', { name: 'More actions' }).boundingBox())!
  const send = (await page.getByRole('button', { name: 'Send', exact: true }).boundingBox())!
  expect(Math.abs(plus.y + plus.height / 2 - (send.y + send.height / 2))).toBeLessThan(4)
  // The conversation gets most of the screen.
  const pane = (await scroller(page).boundingBox())!
  expect(pane.height / page.viewportSize()!.height).toBeGreaterThan(0.7)
  await lookAt(page, info, 'assistant-phone')
})

test('the + menu holds the list of what it can do, commands and memory review', async ({ page }, info) => {
  await open(page)
  await page.getByRole('button', { name: 'More actions' }).click()
  const panel = page.getByRole('dialog', { name: 'More actions' })
  await expect(panel.getByRole('button', { name: /What I can do here/ })).toBeVisible()
  await expect(panel.getByRole('button', { name: /Start a command/ })).toBeVisible()
  await expect(panel.getByRole('button', { name: /Review memory/ })).toBeVisible()
  await lookAt(page, info, 'assistant-phone-more')
})

test('the conversation uses the width of a desktop, centred over a narrower message box that is as wide as a new chat\'s', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'desktop layout')
  await open(page)
  const pane = (await scroller(page).boundingBox())!
  const answer = (await page.locator('.turn-answer').first().boundingBox())!
  // The owner's report (2026-12-23): a 46 rem column left half the screen empty. It takes the room there is, up to 80 rem.
  expect(Math.round(answer.width)).toBeLessThanOrEqual(1280)
  expect(answer.width).toBeGreaterThan(Math.min(pane.width, 1280) * 0.85)
  expect(Math.abs(answer.x + answer.width / 2 - (pane.x + pane.width / 2))).toBeLessThan(12)
  const composer = (await page.locator('[data-test="composer-actions"]').boundingBox())!
  expect(Math.abs(composer.x + composer.width / 2 - (answer.x + answer.width / 2))).toBeLessThan(12)
  // The owner's second report (2026-12-23): a box as wide as the conversation is too wide to write in. It is 46 rem at most.
  expect(Math.round(composer.width)).toBeLessThanOrEqual(736)
  expect(composer.width).toBeLessThan(answer.width)
  await lookAt(page, info, 'assistant-desktop')
  // The first message does not change the size of the box.
  await page.goto('workspaces/workspace-1/assistant')
  await expect(page.getByText('What would you like to do?')).toBeVisible()
  const home = (await page.locator('[data-test="composer-actions"]').boundingBox())!
  expect(Math.abs(home.width - composer.width)).toBeLessThan(2)
})

const CHATS = Array.from({ length: 30 }, (_, i) => ({ id: i ? `c${i}` : 'conv_weather', snippet: `Chat number ${i}`, updated_at: '2026-11-26T15:40:00Z', source: 'manual' }))
async function withChats(page: Page) {
  await open(page)
  await page.route('**/conversation/sessions/workspace-1', (route) => route.fulfill({ json: CHATS }))
  await page.reload()
}

test('a desktop keeps the chats in the menu column, scrolling on their own, with every row action in reach', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'desktop layout')
  await withChats(page)
  const sidebar = page.locator('#app-sidebar')
  await expect(sidebar.locator('[data-test="session-new"]')).toBeVisible()
  await expect(sidebar.getByText('Chat number 1', { exact: true })).toBeVisible()
  // The menu above and the row below stay put: the page does not grow with the list.
  await expect(sidebar.locator('[data-test="sidebar-collapse"]')).toBeInViewport({ ratio: 1 })
  // A row at the bottom of the list still shows its whole menu.
  const last = sidebar.getByRole('button', { name: 'Actions for Chat number 29' })
  await last.scrollIntoViewIfNeeded()
  await last.click()
  await expect(page.locator('[data-test="session-delete"]')).toBeInViewport({ ratio: 1 })
  await page.keyboard.press('Escape')
  await expect(last).toBeFocused()
  await lookAt(page, info, 'assistant-sidebar')
})

// The owner's report (2026-12-23): every chat was deleted and the open one stayed on the page.
test('deleting every chat also takes the open one off the page', async ({ page }, info) => {
  await withChats(page)
  await expect(page.locator('[data-test="run-failure"]')).toBeVisible()
  if (info.project.name === 'mobile') await page.getByRole('button', { name: /^Show conversations/ }).click()
  await page.locator('[data-test="sessions-clear"]').click()
  await page.getByRole('alertdialog').getByRole('button').last().click()
  await expect(page.locator('[data-test="run-failure"]')).toHaveCount(0)
  await expect(page.getByText('What would you like to do?')).toBeVisible()
  await expect(page).toHaveURL(/\/assistant$/)
  await expect(page.getByText('Chat number 1', { exact: true })).toHaveCount(0)
})

test('a phone has one menu: the pages, the chats and Settings', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await withChats(page)
  await page.getByRole('button', { name: /^Show conversations/ }).click()
  const menu = page.getByRole('dialog', { name: 'Menu' })
  await expect(menu.getByRole('link', { name: 'Dashboard' })).toBeVisible()
  await expect.poll(async () => (await menu.boundingBox())?.x, 'the menu has slid in').toBe(0)
  await expect(menu.getByText('Chat number 1', { exact: true })).toBeVisible()
  await expectTapArea(menu.getByRole('link', { name: 'Settings' }))
  await menu.locator('[data-test="sidebar-more"]').click()
  await expect(menu.getByRole('link', { name: 'Models' })).toBeVisible()
  await expectNoSidewaysScroll(page)
  await page.keyboard.press('Escape')
  await expect(menu).toHaveCount(0)
})

// Tapping Send blurs the message box first; the tap must still send.
test.describe('on a touch phone', () => {
  test.use({ hasTouch: true, isMobile: true })

  test('a tap on Send sends, and a tap on + opens its menu', async ({ page }, info) => {
    test.skip(info.project.name !== 'mobile', 'phone layout')
    await open(page)
    const box = page.getByRole('textbox', { name: 'Message the assistant' })
    await box.tap()
    await box.fill('is it still raining?')
    await page.getByRole('button', { name: 'Send', exact: true }).tap()
    // The message left the box and joined the conversation: the tap landed on Send.
    await expect(box).toHaveValue('')
    await expect(page.locator('.turn-group').last()).toContainText('is it still raining?')

    await box.tap()
    await page.getByRole('button', { name: 'More actions' }).tap()
    await expect(page.getByRole('dialog', { name: 'More actions' })).toBeVisible()
  })
})
