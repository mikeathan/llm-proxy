import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// Scripts: the rows on Agents · Tools · Scripts (select, switch off, rename, change, remove) and the build card's choice between adding a new script and
// replacing a saved one. Nothing scrolls sideways at either width; on a phone each control is a 44 px target. The data is invented; the shape is the server's.
const script = (id: string, title: string, over: Record<string, unknown> = {}) => ({
  id, title, request: 'the 5 largest items by size in the storage read, as a table with name and size', source: 'hollyar', read: 'storage', code: 'print(1)', tool: `script_${id}`, last_run: '2026-12-20T09:00:00Z', ...over,
})
const SCRIPTS = { enabled: true, max: 12, scripts: [script('largest', 'Largest items', { saved_at: '2026-12-21T09:00:00Z' }), script('old_total', 'A script with a rather long title that has to wrap on a phone', { off: true, saved_at: '2026-12-20T09:00:00Z' }), script('plex', 'Plex plays', { source: 'plex', gone: true })] }
const NO_PANELS = { enabled: true, panels: [], tools: [] }

const SHOWN = { ...SCRIPTS, scripts: SCRIPTS.scripts.map((s, i) => (i ? s : { ...s, panels: ['Largest files', 'Storage'] })) }

test('the Scripts rows hold every action inside the screen, each a touch target on a phone', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': { enabled: true, sources: [] }, '/panels': NO_PANELS, '/scripts': SHOWN } })
  await page.goto('agents/tools?section=scripts')
  const rows = page.locator('[data-test="saved-script-row"]')
  await expect(rows).toHaveCount(3)
  await expect(rows.nth(1).locator('[data-test="saved-script-off"]')).toHaveText('switched off')
  await rows.nth(1).locator('[data-test="saved-script-menu"]').click()
  await expect(page.locator('[data-test="saved-script-toggle"]')).toHaveText('Switch on')
  await expect(page.locator('[data-test="saved-script-rename"]')).toBeVisible()
  await expect(page.locator('[data-test="saved-script-remove"]')).toBeVisible()
  await lookAt(page, info, 'scripts-menu', true)
  await page.keyboard.press('Escape')
  await expect(rows.nth(2).locator('[data-test="saved-script-change"]')).toBeDisabled()
  await expectNoSidewaysScroll(page)
  const width = page.viewportSize()!.width
  await lookAt(page, info, 'scripts-list', true)
  for (const button of await rows.locator('button').all()) {
    const box = (await button.boundingBox())!
    expect(box.x).toBeGreaterThanOrEqual(0)
    expect(box.x + box.width).toBeLessThanOrEqual(width)
    if (info.project.name === 'mobile') expect(box.height).toBeGreaterThanOrEqual(44)
  }
  await rows.first().locator('[data-test="saved-script-menu"]').click()
  await page.locator('[data-test="saved-script-rename"]').click()
  await expect(rows.first().locator('[data-test="saved-script-title-input"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'scripts-rows', true)
  await page.locator('[data-test="saved-scripts-select"]').click()
  await page.locator('[data-test="saved-scripts-all"]').check()
  const removeAll = page.locator('[data-test="saved-scripts-remove-selected"]')
  await expect(removeAll).toHaveText('Remove 3')
  if (info.project.name === 'mobile') await expectTapArea(removeAll)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'scripts-selected', true)
})

test('a script is changed from its row: the words, then the build and its result, in the row', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': { enabled: true, sources: [] }, '/panels': NO_PANELS, '/scripts': SCRIPTS, '/scripts/build': { ...READY, expires_in_seconds: 1500 } } })
  await page.route('**/admin/api/scripts/change', (route) => route.fulfill({ status: 200, json: { ...CARD, title: 'Largest items', replaces: 'largest' } }))
  await page.goto('agents/tools?section=scripts')
  const row = page.locator('[data-test="saved-script-row"]').first()
  await row.locator('[data-test="saved-script-show"]').click()
  await row.locator('[data-test="saved-script-change"]').click()
  await row.locator('[data-test="saved-script-change-words"]').fill('show the 10 largest')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'scripts-change-form', true)
  await row.locator('[data-test="saved-script-change-build"]').click()
  const card = row.locator('[data-test="script-draft-card"]')
  await expect(card.locator('[data-test="script-draft-add"]')).toHaveText('Replace the script')
  await expect(card.locator('[data-test="draft-not-saved"]')).toContainText('25 min')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'scripts-change-ready', true)
})

const WORKSPACE = 'workspace-1'
const CONV = 'conv_script'
const CARD = { build: 'b1', request: 'the 5 largest items by size in the storage read', source: 'hollyar', read: 'storage' }
const READY = { id: 'b1', state: 'ready', request: CARD.request, elapsed_seconds: 95, code: 'print(1)', result: [{ name: 'a.mkv', size_bytes: 903300000 }] }
const liveBody = (offered: unknown) => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-script-1', type: 'tool_card', channel: 'assistant', conversation_id: CONV, payload: { kind: 'script_draft', data: offered, workspace_id: WORKSPACE } })}\n\n`,
].join('')

async function openCard(page: Page, scripts: unknown = SCRIPTS, offered: unknown = CARD, build: unknown = READY) {
  await mockAdminApi(page, { answers: {
    '/dispatcher/workspaces': [{ id: WORKSPACE }],
    [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'Change my script', updated_at: '2026-12-20T09:00:00Z', source: 'manual', running: true }],
    [`/conversation/sessions/${WORKSPACE}/${CONV}`]: { id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-20T09:00:00Z',
      history: [{ role: 'user', content: 'Change my largest items script' }, { role: 'assistant', content: 'It is being built:' }] },
    '/active-runs': { holders: [], queued: [], lanes: [] },
    [`/dispatcher/workspaces/${WORKSPACE}/tree`]: { entries: [], truncated: false },
    '/scripts/build': build,
    '/panels': NO_PANELS,
    '/scripts': scripts,
  } })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody(offered) }))
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
}

test('a ready build offers a new script or replacing one over the same source, and the choice fits the screen', async ({ page }, info) => {
  await openCard(page)
  const card = page.locator('[data-test="script-draft-card"]')
  await expect(card.locator('[data-test="script-draft-target"]')).toBeVisible()
  await expect(card.locator('[data-test="script-draft-target"] option')).toHaveText(['Add as a new script', 'Replace “Largest items”', 'Replace “A script with a rather long title that has to wrap on a phone”'])
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'script-card-new', true)
  await card.locator('[data-test="script-draft-target"]').selectOption('largest')
  await expect(card.locator('[data-test="script-draft-replace-note"]')).toContainText('Largest items')
  await expect(card.locator('[data-test="script-draft-add"]')).toHaveText('Replace the script')
  await expect(card.locator('[data-test="script-draft-title"]'), 'another request takes its own name').toHaveValue(CARD.request)
  await expectNoSidewaysScroll(page)
  await card.locator('[data-test="script-draft-add"]').scrollIntoViewIfNeeded()
  // The chat scrolls to its end once it has connected, which moves the card for a moment.
  if (info.project.name === 'mobile') await expect(() => expectTapArea(card.locator('[data-test="script-draft-add"]'))).toPass({ timeout: 10_000 })
  await lookAt(page, info, 'script-card-replace', true)
})

test('a replace that would blank a panel names it and offers Replace anyway', async ({ page }, info) => {
  await openCard(page)
  await page.route('**/admin/api/scripts', (route) => route.request().method() === 'POST'
    ? route.fulfill({ status: 409, json: { error: 'panels on this script would show nothing from the new one: Largest files, Storage', code: 'panels_blank', detail: 'Largest files, Storage' } })
    : route.fallback())
  const card = page.locator('[data-test="script-draft-card"]')
  await card.locator('[data-test="script-draft-target"]').selectOption('largest')
  await card.locator('[data-test="script-draft-add"]').click()
  await expect(card.locator('[data-test="script-draft-blank"]')).toHaveText('These panels would show nothing from the new script: Largest files, Storage. Replace anyway, or add it as a new script.')
  const force = card.locator('[data-test="script-draft-force"]')
  await expect(force).toBeVisible()
  // The buttons that settle the warning must come clear of the message box under the card, on a phone too.
  // The chat scrolls to its end once it has connected, which moves the card for a moment, so this is read until it holds.
  await expect(async () => {
    await force.scrollIntoViewIfNeeded()
    const at = (await force.boundingBox())!
    expect(await page.evaluate(([x, y]) => document.elementFromPoint(x!, y!)?.closest('button')?.getAttribute('data-test'), [at.x + at.width / 2, at.y + at.height / 2])).toBe('script-draft-force')
  }).toPass({ timeout: 5_000 })
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'script-card-blank', true)
})

const HOME_CARD = {
  build: 'b1', title: 'Home sensors', request: 'List garden temperature, attic rain sensor status, and weather alert status', source: 'hub', source_kind: 'mcp-calls', read: '',
  calls: [
    { name: 'garden-temp', server: 'hub', tool: 'query_device', args: { target_name: 'Garden temperature', metrics: ['temperature'], aggregation: 'last' }, fields: [{ label: 'temperature', path: 'data[0].value', unit: '°C' }] },
    { name: 'rain-sensor', server: 'hub', tool: 'query_device', args: { target_name: 'Attic rain sensor', metrics: ['water_leak'], aggregation: 'last' }, fields: [{ label: 'water_leak', path: 'data[0].value' }] },
  ],
}
const HOME_READY = {
  id: 'b1', state: 'ready', request: HOME_CARD.request, elapsed_seconds: 95, code: 'print(1)', result: { garden_temperature: 5.6, water_leak: false, weather_alert_status: 'none' },
  preview: [{ kind: 'number', title: 'Garden temperature', number: 5.6, unit: '°C' }, { kind: 'text', title: 'Water leak', value: 'false' }, { kind: 'text', title: 'Weather alert status', value: 'none' }],
}

test('a ready build is drawn as its panel will look, and a full list says every script is kept', async ({ page }, info) => {
  const over = { source: 'hub', source_kind: 'mcp-calls', read: '' }
  await openCard(page, { enabled: true, max: 2, scripts: [script('garden', 'Garden now', { ...over, panels: ['Garden'] }), script('old', 'Old sensors', over)] }, HOME_CARD, HOME_READY)
  const card = page.locator('[data-test="script-draft-card"]')
  await expect(card.locator('[data-test="script-draft-preview"]')).toContainText('Garden temperature')
  await expect(card.locator('[data-test="script-draft-preview"]')).toContainText('No')
  await expect(card.locator('[data-test="script-draft-target"]'), 'the one no panel shows is offered first').toHaveValue('old')
  await expect(card.locator('[data-test="script-draft-full-replace"]')).toContainText('1 of yours are on no panel')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'script-card-preview', true)
  await card.locator('[data-test="script-draft-add"]').scrollIntoViewIfNeeded()
  await lookAt(page, info, 'script-card-preview-end', true)
})
