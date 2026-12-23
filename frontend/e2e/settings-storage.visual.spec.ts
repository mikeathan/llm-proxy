import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// Settings · Storage: the data folder in groups (this service, one group per stack, your workspaces), one line a row, where-to-remove behind an (i), the
// files nothing describes folded into one quiet group; and Settings · Stacks, the way back to a stack switched fully off. The data is invented
// from a real data folder's shape; the Newsroom row carries the two clear buttons.
const KB = 1024
const MB = KB * 1024
const row = (id: string, title: string, owner: string, bytes: number, over: Record<string, unknown> = {}) => ({ id, title, owner, entries: [title], bytes, described: true, ...over })
const STORAGE = {
  root: '/var/lib/llm-proxy', total: 19 * MB, free: 212 * 1024 * MB, size: 460 * 1024 * MB, level: 'ok',
  rows: [
    row('logs', 'Logs', 'core', 3.8 * MB, { clean: 'Clear runtime data (Settings → Safety → Limits & reset).' }),
    row('meta', 'Conversations and workspace state', 'core', 1 * MB, { clean: 'Delete a conversation from its menu; Clear runtime data removes every conversation (Settings → Safety → Limits & reset).' }),
    row('network', 'Network module records', 'core', 177.5 * KB, { clean: 'A factory reset removes the device list, the fingerprints and the decoy record (Settings → Safety → Limits & reset).' }),
    row('database', 'Memory and ledger database', 'core', 152 * KB),
    row('settings', 'Settings, keys and sign-in', 'core', 27.9 * KB, { clean: 'A factory reset puts the settings, the registry, the secrets and the key back to their defaults (Settings → Safety → Limits & reset).' }),
    row('model-stats', 'Model use counts', 'core', 3.6 * KB),
    row('dashboard', 'Dashboard boards', 'core', 3.3 * KB),
    row('legacy', 'Old files no version reads now; they can be deleted', 'core', 45 * KB),
    row('stack:newsroom:briefs-pool.json', 'Articles collected for briefs', 'newsroom', 2 * MB, { entries: ['briefs-pool.json'] }),
    row('stack:newsroom:watches.json', 'Watches, feed and read list', 'newsroom', 124.9 * KB, { entries: ['watches.json'] }),
    row('stack:newsroom:briefs.json', 'Brief topics and editions', 'newsroom', 71.2 * KB, { entries: ['briefs.json'] }),
    row('stack:radio:radio.db', 'Radio devices and events heard nearby', 'radio', 1000 * KB, { entries: ['radio.db'], cap_bytes: 20 * MB, records: 153 }),
    row('stack:network:network-dns-checks.json', 'DNS check history', 'network', 476.4 * KB, { entries: ['network-dns-checks.json'] }),
    row('stack:reminders:reminders.db', 'Reminders', 'reminders', 56 * KB, { entries: ['reminders.db'] }),
    row('other:.cache', '.cache', '', 4.2 * MB, { described: false }),
    row('other:mystery.bin', 'mystery.bin', '', 2 * KB, { described: false }),
  ],
  workspaces: row('workspaces', 'Workspaces', 'people', 498.4 * KB),
}
const STACK = (id: string, title: string, on: number) => ({ id, title, purpose: `${title} does its job.`, on, total: 4, stopped: 0, blocked: 0 })

test('Storage reads as groups with one line a row, and the unrecognised files stay folded until asked for', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/system/storage': STORAGE } })
  await page.goto('settings/storage')
  await expect(page.locator('[data-test="storage-group-core"]')).toBeVisible()
  await expect(page.locator('[data-test="storage-group-newsroom"]')).toContainText('watches.json')
  await expect(page.locator('[data-test="storage-row-other:.cache"]')).toHaveCount(0)
  await expect(page.getByText('Not described')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await page.locator('[data-test="storage-group-other"] button').click()
  await expect(page.locator('[data-test="storage-row-other:.cache"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  // The comparison comes before any look-at screenshot: a full-page look-at resizes the page and would change what is compared.
  await expect(page).toHaveScreenshot('settings-storage.png', { fullPage: true })
  await lookAt(page, testInfo, 'storage-other-open', true)
})

test('an (i) on a row opens where it can be removed, and it fits the screen', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/system/storage': STORAGE } })
  await page.goto('settings/storage')
  const tip = page.locator('[data-test="storage-row-logs"] [data-test="info-tip-button"]')
  await tip.click()
  const text = page.getByRole('tooltip')
  await expect(text).toContainText('Clear runtime data')
  // Never off the left or the right edge of the screen (an overflow to the left does not widen the page, so the sideways-scroll check cannot see it).
  const box = await text.boundingBox()
  const width = page.viewportSize()!.width
  expect(box!.x).toBeGreaterThanOrEqual(0)
  expect(box!.x + box!.width).toBeLessThanOrEqual(width)
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') await expectTapArea(tip)
  await lookAt(page, testInfo, 'storage-tip')
})

test('Settings has a Stacks section: the way back to a stack that is off', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/stacks': { stacks: [STACK('network', 'Network', 0), STACK('agents', 'Agents', 2), STACK('newsroom', 'Newsroom', 1)] } } })
  await page.goto('settings/stacks')
  await expect(page.locator('[data-test="stack-network"]')).toContainText('Off: none of its 4 modules is on')
  await expect(page.getByRole('link', { name: 'Add a stack' })).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-stacks.png', { fullPage: true })
  await lookAt(page, testInfo, 'stacks', true)
})

// Settings on a phone (audit 2026-12-09, U2): the sections as a list instead of two rows of tabs, and each section its own page with a way back.
test('On a phone, Settings opens on the list of sections and each section has a way back', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'mobile', 'the list is the phone layout; wider screens keep the tabs')
  await mockAdminApi(page, { answers: { '/system/storage': STORAGE } })
  await page.goto('settings')
  const menu = page.locator('[data-test="settings-menu"]')
  await expect(menu).toBeVisible()
  await expect(page.locator('.settings-tab')).toHaveCount(0)
  for (const row of await menu.getByRole('link').all()) expect((await row.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-menu.png', { fullPage: true })
  await lookAt(page, testInfo, 'settings-menu', true)
  await menu.getByRole('link', { name: 'Storage & logging' }).click()
  await expect(page.getByRole('heading', { level: 1 })).toHaveText('Storage & logging')
  await page.locator('[data-test="settings-back"]').click()
  await expect(menu).toBeVisible()
})

// One quiet save model: a page that is only read has no Save button; an edit brings the bar, and it stays in reach at the bottom of the screen.
test('Save appears only with an edit, and stays at the bottom of the screen', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/system/storage': STORAGE } })
  await page.goto('settings/storage')
  await expect(page.locator('[data-test="storage-group-core"]')).toBeVisible()
  await expect(page.getByRole('button', { name: 'Save settings' })).toHaveCount(0)
  await page.getByLabel('Workspaces directory').fill('/srv/workspaces')
  const save = page.getByRole('button', { name: 'Save settings' })
  await expect(save).toBeVisible()
  await page.mouse.wheel(0, -10_000) // back at the top of a long page, Save is still on screen
  await expect(save).toBeInViewport()
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'settings-save-bar')
})

test('Backup: one line and two actions, and a line while a restore waits for its restart', async ({ page }, testInfo) => {
  const pending = { pending: true, backup: { format: 1, created: '2026-12-09T20:15:00Z', version: 'v0.198.0', entries: ['settings.yml', 'meta'], files: 212, bytes: 4 * MB } }
  await mockAdminApi(page, { answers: { '/system/storage': STORAGE, '/system/restore': pending } })
  await page.goto('settings/storage')
  const card = page.locator('[data-test="backup-card"]')
  await expect(card).toContainText('API keys and sign-in are never in it')
  await expect(card.locator('[data-test="backup-pending"]')).toContainText('goes in place at the next restart')
  await card.scrollIntoViewIfNeeded()
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    for (const b of await card.getByRole('button').all()) expect((await b.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  }
  await expect(card).toHaveScreenshot('settings-backup.png')
  await lookAt(page, testInfo, 'settings-backup')
})
