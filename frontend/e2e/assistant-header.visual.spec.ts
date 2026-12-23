import { expect, test } from '@playwright/test'
import { lookAt, mockAdminApi } from './support/adminApi'

// One bar on a wide screen (audit 2026-11-26, N8): a workspace page's section links sit in the app header's strip, the
// Assistant page names its chat there instead, with no Monitor button (ADR-0168), and a phone has no second door (the Ask field) beside its tab bar.
async function open(page: import('@playwright/test').Page, path: string) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: 'workspace-1' }],
      '/conversation/sessions/workspace-1': [],
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.goto(path)
  await page.evaluate(() => document.fonts.ready)
}

test('the chat has the whole page under one bar on a desktop: no section links, no Monitor, its state in the header', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'wide layout')
  await open(page, 'workspaces/workspace-1/assistant')
  const header = page.getByRole('banner')
  await expect(header.locator('[data-test="chat-status"]')).toHaveText('Ready')
  await expect(page.getByRole('navigation', { name: 'Workspace sections' })).toHaveCount(0)
  await expect(page.getByRole('button', { name: 'Monitor' })).toHaveCount(0)
  // The chat starts right below the bar and ends at the bottom of the screen: no second row, and the page itself does not scroll.
  const bar = (await header.boundingBox())!
  const chat = (await page.locator('.chat-area').boundingBox())!
  expect(chat.y - (bar.y + bar.height)).toBeLessThan(4)
  expect(chat.y + chat.height).toBeGreaterThan(page.viewportSize()!.height - 4)
  expect(await page.evaluate(() => document.documentElement.scrollHeight - innerHeight)).toBeLessThanOrEqual(0)
  await lookAt(page, info, 'assistant-one-bar')
})

test('another section keeps its Monitor button, with the links in the header', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'wide layout')
  await open(page, 'workspaces/workspace-1/memory')
  await expect(page.getByRole('banner').getByRole('navigation', { name: 'Workspace sections' })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Monitor' })).toBeVisible()
})

test('a phone has no Ask field beside its tab bar', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'phone layout')
  await open(page, 'dashboard')
  await expect(page.getByRole('button', { name: 'Ask the assistant' })).toHaveCount(0)
})
