import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// A new chat (Feature Builder, A7): on a roomy screen it is the capability home, by area; on a phone nothing is listed until the
// owner asks, by the button, the + menu or /can. Geometry is read from the page: happy-dom cannot measure any of it.
const CAPABILITIES = {
  ready: 7, needs_you: 1, off: 2,
  areas: [
    { id: 'files', title: 'Files', summary: 'workspace-1 and 1 granted folder', items: [
      { label: 'Read and change files in the workspace', tool: 'read_file', status: 'ready' },
      { label: 'Look in a folder you granted', tool: 'read_file', status: 'ready', detail: '/Users/me/Documents/notes' },
    ] },
    { id: 'network', title: 'Network', summary: 'ranges: 192.168.1.0/24', items: [
      { label: 'Scan a device or address', tool: 'network_scan', status: 'ready', detail: 'ranges: 192.168.1.0/24' },
      { label: 'Read what the last audit found', tool: 'network_findings', status: 'ready' },
      { label: 'Services and versions', status: 'off', fix: 'Switch it on in the network audit settings.', fix_to: 'scan_profiles' },
    ] },
    { id: 'computer', title: 'This computer', summary: 'checks only, never changes', items: [
      { label: 'Check this computer for changes', tool: 'host_check', status: 'needs_you', fix: 'A guardrail setting turns this off. You can change it in Settings, Agent Guardrails.', fix_to: 'guardrails' },
      { label: 'Look for secrets in agent files', tool: 'agent_secrets_check', status: 'ready' },
    ] },
    { id: 'reminders', title: 'Reminders', summary: 'in plain words', items: [{ label: 'Remind me at a time', tool: 'schedule_reminder', status: 'ready' }] },
  ],
}

// Shaped like vertex's panel on 2026-12-01: every line ready, so every line is a button (the tallest kind of line).
const ready = (label: string) => ({ label, status: 'ready', try: label })
const LIVE_SHAPED = {
  ready: 8, needs_you: 0, off: 0,
  areas: [
    { id: 'files', title: 'Files', summary: 'workspace-1 and 1 granted folder', items: [ready('Read and change files in the workspace'), ready('Look in a folder you granted')] },
    { id: 'network', title: 'Network', summary: 'ranges: 10.99.99.5/32, 192.168.50.0/24', items: [ready('Scan a device or address'), ready('Read what the last audit found'), ready('Start my network audit now')] },
    { id: 'computer', title: 'This computer', summary: 'checks only, never changes', items: [ready('Check this computer for changes'), ready('Look for secrets in agent files')] },
    { id: 'reminders', title: 'Reminders', summary: 'in plain words', items: [ready('Remind me at a time')] },
  ],
}

async function open(page: Page, capabilities: object = CAPABILITIES) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: 'workspace-1' }],
      '/conversation/sessions/workspace-1': [],
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/capabilities': capabilities,
      '/commands': { commands: [{ name: 'can', usage: '/can', summary: 'What I can do here', examples: [] }] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto('workspaces/workspace-1/assistant')
  await page.evaluate(() => document.fonts.ready)
}

test('a roomy screen opens on what the assistant can do, by area', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'roomy layout')
  await open(page)
  await expect(page.locator('[data-test="home-area"]')).toHaveCount(4)
  await expect(page.locator('[data-test="chat-empty"]')).toContainText('Network')
  // Centred, not parked at the bottom: the heading is well above the message box and below the top of the page.
  const heading = (await page.locator('[data-test="chat-empty"] h3').boundingBox())!
  const box = (await page.locator('textarea[aria-label="Message the assistant"]').boundingBox())!
  expect(heading.y).toBeGreaterThan(80)
  expect(heading.y + heading.height).toBeLessThan(box.y - 60)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-desktop')

  // The tools row opens the same list as a panel on the right, not a bottom sheet across the screen.
  await page.locator('[data-test="tools-capabilities"]').click()
  const sheet = page.locator('[data-test="capability-sheet"] [role="dialog"]')
  await expect(sheet).toBeVisible()
  const panel = (await sheet.boundingBox())!
  expect(panel.x + panel.width).toBeGreaterThan(1400)
  expect(panel.width).toBeLessThan(420)
  await lookAt(page, info, 'sheet-desktop')
})

// The owner's report (2026-12-01): on a laptop the empty chat scrolled. The home must fit the chat area on the default desktop and on a
// 1366x768 and a 1280x720 laptop, with no scroll bar and no jump-to-bottom arrow.
for (const viewport of [{ width: 1440, height: 900 }, { width: 1366, height: 768 }, { width: 1280, height: 720 }]) {
  test.describe(`a ${viewport.width}x${viewport.height} screen`, () => {
    test.use({ viewport })
    test('the capability home fits without scrolling', async ({ page }, info) => {
      test.skip(info.project.name !== 'desktop', 'roomy layout')
      await open(page, LIVE_SHAPED)
      await expect(page.locator('[data-test="home-area"]')).toHaveCount(4)
      const area = page.locator('.message-container')
      const fit = await area.evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight }))
      expect(fit.scroll).toBeLessThanOrEqual(fit.client)
      await expect(page.locator('.scroll-to-bottom')).toHaveCount(0)
    })
  })
}

test('a phone lists nothing by default: one button opens the sheet, /can opens it too', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await expect(page.locator('[data-test="home-area"]')).toHaveCount(0)
  const button = page.locator('[data-test="home-open"]')
  await expect(button).toContainText('What can I do here?')
  expect((await button.boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'home-phone')

  await button.click()
  const sheet = page.locator('[data-test="capability-sheet"]')
  await expect(sheet.locator('[data-test="capability-area"]')).toHaveCount(4)
  // The first area that waits on the owner starts open, the others folded.
  await expect(sheet.locator('[data-test="capability-area"][open]')).toHaveCount(1)
  await expect(sheet.locator('[data-test="capability-area"][open]')).toContainText('A guardrail setting turns this off')
  await lookAt(page, info, 'sheet-phone')
  await page.keyboard.press('Escape')
  await expect(sheet).toHaveCount(0)

  await page.getByLabel('Message the assistant').fill('/can')
  await page.getByLabel('Message the assistant').press('Enter')
  await expect(sheet).toBeVisible()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('')
  await page.keyboard.press('Escape')

  // Picking it from the slash menu types '/can ' (with the space) and Enter sends it: the same sheet, no stray text left behind.
  await page.getByLabel('Message the assistant').fill('/')
  await page.locator('[data-test="slash-command-can"]').click()
  await page.getByLabel('Message the assistant').press('Enter')
  await expect(sheet).toBeVisible()
  await expect(page.getByLabel('Message the assistant')).toHaveValue('')
})

test('the + menu on a phone opens the same list', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page)
  await page.getByRole('button', { name: 'Commands and memory' }).click()
  await page.locator('[data-test="more-capabilities"]').click()
  await expect(page.locator('[data-test="capability-sheet"]')).toBeVisible()
})
