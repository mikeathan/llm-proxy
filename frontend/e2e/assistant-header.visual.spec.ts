import { expect, test } from '@playwright/test'
import { lookAt, mockAdminApi } from './support/adminApi'

// One bar on a wide screen (audit 2026-11-26, N8): a workspace page's section links sit in the app header's strip, the
// Assistant section has no Monitor button, and a phone has no second door (the Ask field) beside its tab bar.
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

test('the section links share the header row on a desktop, and Assistant has no Monitor', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'wide layout')
  await open(page, 'workspaces/workspace-1/assistant')
  const header = page.getByRole('banner')
  const sections = page.getByRole('navigation', { name: 'Workspace sections' })
  await expect(sections).toBeVisible()
  const bar = (await header.boundingBox())!
  const links = (await sections.boundingBox())!
  expect(links.y).toBeGreaterThanOrEqual(bar.y)
  expect(links.y + links.height).toBeLessThanOrEqual(bar.y + bar.height)
  await expect(page.getByRole('button', { name: 'Monitor' })).toHaveCount(0)
  // The chat strip is the next thing below the bar: no second row between them.
  const chat = (await page.locator('.chat-header').boundingBox())!
  expect(chat.y - (bar.y + bar.height)).toBeLessThan(24)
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
