import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// HTTP sources and dashboard panels (ADR-0097; sources are services with reads, ADR-0098): a panel card on Home drawn from typed pieces, the sources and panels sections of Agents · Tools,
// and the panel the assistant proposes in the chat. Text from a device is shown as text. The data is invented; the shape is the server's.
const PANEL = {
  id: 'tv-energy', title: 'TV energy', every: 60,
  pieces: [
    { kind: 'number', title: 'Power now', tool: 'mcp__nodeherder__query_device', args: { device: 'TV power socket', metric: 'power' }, path: 'value', unit: 'W' },
    { kind: 'status', title: 'Socket', tool: 'mcp__nodeherder__query_device', path: 'state', good: ['on'] },
    { kind: 'chart', title: 'Today', tool: 'mcp__nodeherder__query_device', path: 'points', x: 't', value: 'kwh' },
    { kind: 'table', title: 'Rooms', tool: 'source__home', path: 'rooms', columns: [{ label: 'Room', path: 'name' }, { label: 'Temp', path: 'c' }] },
  ],
}
const VIEW = {
  id: 'tv-energy', title: 'TV energy', every: 60, fetched_at: '2026-12-02T16:00:00Z',
  pieces: [
    { kind: 'number', title: 'Power now', number: 87.4, unit: 'W' },
    { kind: 'status', title: 'Socket', value: 'on <b>really</b>', ok: true },
    { kind: 'chart', title: 'Today', points: [0.1, 0.3, 0.2, 0.6, 0.9, 0.7, 1.1].map((y, i) => ({ x: `${8 + i}:00`, y })) },
    { kind: 'table', title: 'Rooms', problem: 'The source did not answer (HTTP 503).' },
  ],
}
const SOURCES = {
  enabled: true,
  sources: [
    { name: 'pihole', about: 'Ad blocker totals for today', url: 'http://pi.hole', host: 'pi.hole', enabled: true, auth_kind: 'bearer', has_secret: true,
      reads: [{ name: 'summary', path: '/api/stats/summary', fields: [{ label: 'Blocked', path: 'queries.blocked' }, { label: 'Share', path: 'queries.percent_blocked', unit: '%' }] }], tool: 'source__pihole' },
    { name: 'home', url: 'http://homeassistant.local:8123', host: 'homeassistant.local:8123', enabled: false, auth_kind: 'none', has_secret: false,
      reads: [{ name: 'states', path: '/api/states' }], tool: 'source__home' },
  ],
}
const PANELS = { enabled: true, panels: [PANEL], tools: [] }

test('a panel card on Home shows its pieces as text, and a piece that failed says why', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-tv-energy', cols: 6, rows: 1 }] }] },
    '/panels': PANELS, '/panels/data': VIEW,
  } })
  await page.goto('')
  const card = page.locator('[data-test="panel-card"]')
  await expect(card).toHaveAttribute('data-state', 'ready')
  await expect(card).toContainText('87.4')
  await expect(card).toContainText('on <b>really</b>')
  await expect(card.locator('b')).toHaveCount(0)
  await expect(card.locator('[data-test="piece-problem"]')).toHaveText('The source did not answer (HTTP 503).')
  await expect(page.getByRole('img', { name: /^Today: 7 points/ })).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-card', true)
})

test('Agents · Tools lists the sources as a rail and opens one beside it, and keeps the key out', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': SOURCES, '/panels': PANELS,
    '/sources/test': { ok: true, read: 'summary', answer: { queries: { blocked: 1234, percent_blocked: 12.5 } }, values: [{ label: 'Blocked', value: 1234 }, { label: 'Share', value: 12.5, unit: '%' }], sample: '{"queries":{"blocked":1234}}' } } })
  await page.goto('agents/tools?section=sources')
  await expect(page.locator('[data-test="source-rail-item"]')).toHaveCount(2)
  await expect(page.locator('[data-test="source-form"]')).toHaveCount(0)
  await lookAt(page, info, 'agents-sources-list', true)
  await page.locator('[data-test="source-rail-item"]').first().click()
  await expect(page.locator('[data-test="source-form"] h3')).toHaveText('pihole')
  await expect(page.locator('[data-test="source-save-row"]')).toHaveCount(0)
  await page.locator('[data-test="source-read-test"]').click()
  await expect(page.locator('[data-test="source-test"]')).toContainText('1234')
  await expect(page.locator('[data-test="source-secret"]')).toHaveValue('')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'agents-sources', true)
})

test('Agents · Tools lists the panels on their own part', async ({ page }) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': SOURCES, '/panels': PANELS } })
  await page.goto('agents/tools?section=panels')
  await expect(page.locator('[data-test="panel-row"]')).toContainText('TV energy')
  await expectNoSidewaysScroll(page)
})

const WORKSPACE = 'workspace-1'
const CONV = 'conv_panel'
const liveBody = () => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-card-1', type: 'tool_card', channel: 'assistant', conversation_id: CONV, payload: { kind: 'panel_draft', data: PANEL, workspace_id: WORKSPACE } })}\n\n`,
].join('')

async function openChat(page: Page) {
  await mockAdminApi(page, { answers: {
    '/dispatcher/workspaces': [{ id: WORKSPACE }],
    [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'TV energy', updated_at: '2026-12-02T09:00:00Z', source: 'manual', running: true }],
    [`/conversation/sessions/${WORKSPACE}/${CONV}`]: { id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-02T09:00:00Z',
      history: [{ role: 'user', content: 'Make me a panel with the TV power and today\'s energy' }, { role: 'assistant', content: 'Here is a panel you can add:' }] },
    '/active-runs': { holders: [], queued: [], lanes: [] },
    [`/dispatcher/workspaces/${WORKSPACE}/tree`]: { entries: [], truncated: false },
    '/panels/preview': VIEW,
  } })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody() }))
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
}

test('the assistant\'s panel is a draft card: its tools as text, Preview reads once, nothing is saved', async ({ page }, info) => {
  await openChat(page)
  const card = page.locator('[data-test="panel-draft-card"]')
  await expect(card).toBeVisible()
  await expect(card.locator('[data-test="panel-draft-title"]')).toHaveText('TV energy')
  await expect(card.locator('[data-test="panel-draft-pieces"]')).toContainText('mcp__nodeherder__query_device')
  await card.locator('[data-test="panel-draft-preview"]').click()
  await expect(card.locator('[data-test="panel-pieces"]')).toContainText('87.4')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-draft', true)
})
