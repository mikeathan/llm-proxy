import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The folder setup card (Feature Builder A7): a file tool was refused a place outside the workspace and the granted folders, and the chat
// offers exactly that folder, read or change, with a button that asks for the passphrase. A long path must wrap, not push the screen sideways.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_folder'
const FOLDER = '/home/mikeathan/Documents/projects/a-very-long-folder-name-for-the-quarterly-statements/2026'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-11-30T15:40:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'List the files in my statements folder', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'I cannot open that folder yet. It is outside this workspace, and I may not widen my own access.' },
  ],
}
// A run is going in this conversation (the one the live stream serves), which is when a card is offered.
const SESSIONS = [{ id: CONV, snippet: 'List the files in my statements folder', updated_at: '2026-11-30T15:40:00Z', source: 'manual', running: true }]
const HELD = { grants: [{ path: '/home/mikeathan/Downloads', mode: 'read' }], platform: 'linux' }
const OFFERED = { verdicts: [{ path: FOLDER, mode: 'read', change: 'added' }], widens: true, refused: false }
const REFUSED = { verdicts: [{ path: '/home/mikeathan/.ssh', mode: 'read', change: 'added', refused: 'it holds keys and passwords' }], widens: false, refused: true }

const liveBody = (payload: Record<string, unknown>) => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-folder-1', type: 'setup_needed', channel: 'assistant', conversation_id: CONV, payload: { kind: 'folder', workspace_id: WORKSPACE, ...payload } })}\n\n`,
].join('')

async function open(page: Page, { folder = FOLDER, mode = 'read', preview = OFFERED as unknown } = {}) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: SESSIONS,
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/grants/preview': preview,
      '/grants': HELD,
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody({ target: folder, mode }) }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

const card = (page: Page) => page.locator('[data-test="setup-card"]')
const box = (page: Page) => page.getByRole('textbox', { name: 'Message the assistant' })

test('the card names the folder and what it may do, above the message box and inside the screen', async ({ page }, info) => {
  await open(page)
  await expect(card(page)).toHaveAttribute('data-state', 'offered')
  await expect(page.locator('[data-test="setup-folder"]')).toContainText(FOLDER)
  await expect(page.locator('[data-test="setup-mode"]')).toContainText('read files in')
  await expect(page.locator('[data-test="setup-add"]')).toContainText('passphrase')
  await expectNoSidewaysScroll(page)
  const c = (await card(page).boundingBox())!
  const b = (await box(page).boundingBox())!
  const viewport = page.viewportSize()!
  expect(c.y + c.height).toBeLessThanOrEqual(b.y)
  expect(c.x).toBeGreaterThanOrEqual(0)
  expect(c.x + c.width).toBeLessThanOrEqual(viewport.width)
  expect((await page.locator('[data-test="setup-add"]').boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await lookAt(page, info, 'folder-offered')
})

test('a change request says it may change files, and adding saves the grants read again plus the folder', async ({ page }, info) => {
  await open(page, { mode: 'write' })
  await expect(page.locator('[data-test="setup-mode"]')).toContainText('read and change files in')
  const save = page.waitForRequest((r) => r.url().endsWith('/grants') && r.method() === 'PUT')
  await page.locator('[data-test="setup-add"]').click()
  expect((await save).postDataJSON()).toEqual({
    workspace: WORKSPACE,
    grants: [{ path: '/home/mikeathan/Downloads', mode: 'read' }, { path: FOLDER, mode: 'write' }],
  })
  await expect(card(page)).toHaveAttribute('data-state', 'added')
  await lookAt(page, info, 'folder-added')
  await page.locator('[data-test="setup-retry"]').click()
  await expect(box(page)).toHaveValue(`I allowed changes in ${FOLDER}. Please try that again.`)
  await expect(card(page)).toHaveCount(0)
  await expectNoSidewaysScroll(page)
})

test('a folder that can never be granted is said so, with no way to add it', async ({ page }, info) => {
  await open(page, { folder: '/home/mikeathan/.ssh', preview: REFUSED })
  await expect(card(page)).toHaveAttribute('data-state', 'refused')
  await expect(page.locator('[data-test="setup-refused"]')).toContainText('keys and passwords')
  await expect(page.locator('[data-test="setup-add"]')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'folder-refused')
})

test('"Not now" removes the card, and the replayed event does not bring it back', async ({ page }) => {
  await open(page)
  await page.locator('[data-test="setup-dismiss"]').click()
  await expect(card(page)).toHaveCount(0)
  await page.waitForTimeout(3500)
  await expect(card(page)).toHaveCount(0)
})
