import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The draft card (Feature Builder A6): the assistant proposes an automation, the server checked it, and only the owner's Save creates it.
// A long task and a long tool list must wrap, not push the screen sideways.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_draft'
const TASK = 'Scan 192.168.1.50 for open ports and services, compare the result with the last audit, and report every port or service that is new since last night, with what it is and why it matters.'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-01T09:00:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'Yes, every night at 2, and tell me if a new device joins', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'I can run a scan every night at 02:00. Here is the draft:' },
  ],
}
const SESSIONS = [{ id: CONV, snippet: 'Scan 192.168.1.50', updated_at: '2026-12-01T09:00:00Z', source: 'manual', running: true }]

const liveBody = () => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-draft-1', type: 'draft_ready', channel: 'assistant', conversation_id: CONV, payload: {
    name: 'nightly-scan', task: TASK, trigger: { type: 'cron', value: '0 2 * * *' }, tools: ['network_scan', 'network_findings', 'network_scan_history_with_a_long_name'],
    notes: ['This runs on a schedule, not "when a new device joins": nothing starts a run when that happens.'], workspace_id: WORKSPACE } })}\n\n`,
].join('')

async function open(page: Page) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      '/dispatcher/automations': [],
      // The form asks the server whether the schedule is valid 300 ms after it fills in; unanswered, a slow run found it invalid and disabled Create.
      '/dispatcher/schedule/preview': { valid: true, timezone: 'UTC', next_runs: [] },
      [`/conversation/sessions/${WORKSPACE}`]: SESSIONS,
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      [`/dispatcher/workspaces/${WORKSPACE}/tree`]: { entries: [], truncated: false },
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody() }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

const card = (page: Page) => page.locator('[data-test="draft-card"]')
const box = (page: Page) => page.getByRole('textbox', { name: 'Message the assistant' })

test('the draft names what runs, when and with which tools, above the message box and inside the screen', async ({ page }, info) => {
  await open(page)
  await expect(card(page)).toHaveAttribute('data-state', 'offered')
  await expect(page.locator('[data-test="draft-when"]')).toContainText('Every day at 02:00')
  await expect(page.locator('[data-test="draft-tools"]')).toContainText('network_findings')
  await expect(page.locator('[data-test="draft-note"]')).toContainText('not "when a new device joins"')
  await expectNoSidewaysScroll(page)
  const c = (await card(page).boundingBox())!
  const b = (await box(page).boundingBox())!
  const viewport = page.viewportSize()!
  expect(c.y + c.height).toBeLessThanOrEqual(b.y)
  expect(c.x).toBeGreaterThanOrEqual(0)
  expect(c.x + c.width).toBeLessThanOrEqual(viewport.width)
  expect((await page.locator('[data-test="draft-save"]').boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await lookAt(page, info, 'draft-offered')
})

test('Save writes the task file, creates the automation limited to the named tools, and shows it saved', async ({ page }, info) => {
  await open(page)
  const file = page.waitForRequest((r) => r.url().includes('/files/nightly-scan.md') && r.method() === 'PUT')
  const create = page.waitForRequest((r) => r.url().endsWith('/workspaces/' + WORKSPACE + '/automations') && r.method() === 'POST')
  await page.locator('[data-test="draft-save"]').click()
  expect((await file).postDataJSON()).toEqual({ content: TASK })
  expect((await create).postDataJSON()).toMatchObject({ name: 'nightly-scan', task_file: 'nightly-scan.md', allowed_tools: ['network_scan', 'network_findings', 'network_scan_history_with_a_long_name'] })
  await expect(card(page)).toHaveAttribute('data-state', 'saved')
  await expect(page.locator('[data-test="draft-saved"]')).toContainText('nightly-scan is on')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'draft-saved')
})

test('"Change it" opens the new-automation form with the draft filled in, and Create keeps its tools', async ({ page }, info) => {
  await open(page)
  await page.locator('[data-test="draft-change"]').click()
  await expect(page).toHaveURL(/automations\/new/)
  await expect(page.getByLabel('Name', { exact: true })).toHaveValue('nightly-scan')
  await expect(page.getByLabel('Task', { exact: true })).toHaveValue(TASK)
  await expect(page.locator('[data-test="review"]')).toContainText('network_scan, network_findings')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'draft-changed-in-form')
  const create = page.waitForRequest((r) => r.url().endsWith('/workspaces/' + WORKSPACE + '/automations') && r.method() === 'POST')
  await page.getByRole('button', { name: 'Create automation' }).click()
  expect((await create).postDataJSON()).toMatchObject({ name: 'nightly-scan', trigger: { type: 'cron', value: '0 2 * * *' }, task_file: 'nightly-scan.md', allowed_tools: ['network_scan', 'network_findings', 'network_scan_history_with_a_long_name'] })
})

test('"Not now" removes the card, and the replayed event does not bring it back', async ({ page }) => {
  await open(page)
  await page.locator('[data-test="draft-dismiss"]').click()
  await expect(card(page)).toHaveCount(0)
  await page.waitForTimeout(3500)
  await expect(card(page)).toHaveCount(0)
})
