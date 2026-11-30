import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The setup card (Feature Builder A7): a tool was refused a scan outside the owner's ranges and the chat offers exactly that one grant,
// with a button that asks for the passphrase. The live event is a real EventSource stream, so a reconnect replays it, as in service.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_scan'
const TARGET = '10.0.0.0/24'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-11-30T15:40:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'Scan 10.0.0.0/24 for open ports', run: { model: 'Qwen3.6 35B A3B', duration_ms: 3100 } },
    { role: 'assistant', content: 'I cannot scan that yet. Your scan ranges only cover 192.168.1.0/24, and I may not widen them myself.' },
  ],
}
// A run is going in this conversation (it is the one the live stream serves), which is when a card is offered.
const SESSIONS = [{ id: CONV, snippet: 'Scan 10.0.0.0/24 for open ports', updated_at: '2026-11-30T15:40:00Z', source: 'manual', running: true }]
const HELD = { ranges: [{ cidr: '192.168.1.0/24', devices: 254 }], allow_unconfined: false, device_timeout_minutes: 0, suggestions: [] }
const OFFERED = { ranges: ['192.168.1.0/24'], added: [{ cidr: TARGET, hosts: 254 }], widens: true }
const REFUSED = { ranges: ['192.168.1.0/24'], added: [], widens: false, refused: '8.8.8.8/32: address cannot be scanned: 8.8.8.8 is not in private address space' }

const liveBody = (target: string) => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-setup-1', type: 'setup_needed', channel: 'assistant', conversation_id: CONV, payload: { kind: 'scan_range', target, workspace_id: WORKSPACE } })}\n\n`,
].join('')

async function open(page: Page, { target = TARGET, preview = OFFERED as unknown } = {}) {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: SESSIONS,
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
      '/netaudit/scope/preview': preview,
      '/netaudit/scope': HELD,
    },
  })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody(target) }))
  await page.emulateMedia({ colorScheme: 'dark' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  await page.evaluate(() => document.fonts.ready)
}

const card = (page: Page) => page.locator('[data-test="setup-card"]')
const box = (page: Page) => page.getByRole('textbox', { name: 'Message the assistant' })

test('the card offers the block with what it changes, above the message box and inside the screen', async ({ page }, info) => {
  await open(page)
  await expect(card(page)).toHaveAttribute('data-state', 'offered')
  await expect(card(page)).toContainText('Only you can add it')
  await expect(card(page)).toContainText('254 addresses')
  await expect(page.locator('[data-test="setup-add"]')).toContainText('passphrase')
  await expectNoSidewaysScroll(page)
  const c = (await card(page).boundingBox())!
  const b = (await box(page).boundingBox())!
  const viewport = page.viewportSize()!
  expect(c.y + c.height).toBeLessThanOrEqual(b.y)
  expect(c.x).toBeGreaterThanOrEqual(0)
  expect(c.x + c.width).toBeLessThanOrEqual(viewport.width)
  expect((await page.locator('[data-test="setup-add"]').boundingBox())!.height).toBeGreaterThanOrEqual(44)
  await lookAt(page, info, 'setup-offered')
})

test('adding saves the ranges read again plus the block, then offers "Scan again" for the box without sending it', async ({ page }, info) => {
  await open(page)
  const save = page.waitForRequest((r) => r.url().endsWith('/netaudit/scope') && r.method() === 'PUT')
  await page.locator('[data-test="setup-add"]').click()
  expect((await save).postDataJSON()).toEqual({ entries: ['192.168.1.0/24', TARGET] })
  await expect(card(page)).toHaveAttribute('data-state', 'added')
  await expect(page.locator('[data-test="setup-added"]')).toContainText(`${TARGET} is in your scan ranges`)
  await lookAt(page, info, 'setup-added')
  await page.locator('[data-test="setup-retry"]').click()
  await expect(box(page)).toHaveValue(`Scan ${TARGET} again`)
  await expectNoSidewaysScroll(page)
})

test('a block that can never be added is said so, with no way to add it', async ({ page }, info) => {
  await open(page, { target: '8.8.8.8/32', preview: REFUSED })
  await expect(card(page)).toHaveAttribute('data-state', 'refused')
  await expect(page.locator('[data-test="setup-refused"]')).toContainText('cannot be added')
  await expect(page.locator('[data-test="setup-add"]')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'setup-refused')
})

test('"Not now" removes the card, and the replayed event does not bring it back', async ({ page }) => {
  await open(page)
  await page.locator('[data-test="setup-dismiss"]').click()
  await expect(card(page)).toHaveCount(0)
  // The stream ends after one event and the browser reconnects, which replays it: the card stays gone.
  await page.waitForTimeout(3500)
  await expect(card(page)).toHaveCount(0)
})
