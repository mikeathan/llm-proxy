import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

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
    { name: 'pihole', about: 'Ad blocker totals for today', url: 'http://pi.hole', host: 'pi.hole', enabled: true, auth_kind: 'bearer', has_secret: true, category: 'network',
      reads: [{ name: 'summary', path: '/api/stats/summary', fields: [{ label: 'Blocked', path: 'queries.blocked' }, { label: 'Share', path: 'queries.percent_blocked', unit: '%' }] }], tool: 'source__pihole' },
    { name: 'home', url: 'http://homeassistant.local:8123', host: 'homeassistant.local:8123', enabled: false, auth_kind: 'none', has_secret: false, category: 'home',
      reads: [{ name: 'states', path: '/api/states' }], tool: 'source__home' },
    { name: 'garmin', url: 'https://personal.connectapi.garmin.com', host: 'personal.connectapi.garmin.com', enabled: true, auth_kind: 'exchange', has_secret: true, category: 'health', panels_only: true, every: 900,
      reads: [{ name: 'today', path: '/usersummary-service/v2/dailysummaries?startDate={date:today}&endDate={date:today}' }], tool: 'source__garmin' },
    { name: 'jellyfin', url: 'http://192.168.50.10:8096', host: '192.168.50.10:8096', enabled: true, auth_kind: 'header', auth_header: 'Authorization', has_secret: true, category: 'media',
      reads: [{ name: 'counts', path: '/Items/Counts' }, { name: 'playing', path: '/Sessions' }], tool: 'source__jellyfin' },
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
  // A piece with a problem draws the problem and nothing else of its kind (the failed Rooms table has no table).
  await expect(card.locator('[data-test="panel-table-scroll"]')).toHaveCount(0)
  await expect(page.getByRole('img', { name: /^Today: 7 points/ })).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-card', true)
})

test('Agents · Tools lists the sources as a rail and opens one beside it, and keeps the key out', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': SOURCES, '/panels': PANELS,
    '/sources/test': { ok: true, read: 'summary', answer: { queries: { blocked: 1234, percent_blocked: 12.5 } }, values: [{ label: 'Blocked', value: 1234 }, { label: 'Share', value: 12.5, unit: '%' }], sample: '{"queries":{"blocked":1234}}' } } })
  await page.goto('agents/tools?section=sources')
  await expect(page.locator('[data-test="source-rail-item"]')).toHaveCount(4)
  // Grouped under their category headings, in the fixed order.
  await expect(page.locator('[data-test="source-group"] h3')).toHaveCount(4)
  await expect(page.locator('[data-test="source-group"] h3').first()).toContainText('Health & fitness')
  // A desktop opens the first source beside the rail; a phone starts on the list alone.
  await expect(page.locator('[data-test="source-form"]')).toHaveCount(info.project.name === 'desktop' ? 1 : 0)
  await lookAt(page, info, 'agents-sources-list', true)
  await page.getByRole('link', { name: /pihole/ }).click()
  await expect(page.locator('[data-test="source-form"] h3')).toHaveText('pihole')
  await expect(page.locator('[data-test="source-save-row"]')).toHaveCount(0)
  await page.locator('[data-test="source-read-test"]').click()
  await expect(page.locator('[data-test="source-test"]')).toContainText('1234')
  await expect(page.locator('[data-test="source-secret"]')).toHaveValue('')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'agents-sources', true)
})

test('the Sources rail marks a source whose read failed its test, and folds what was removed with the time under each name', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': SOURCES, '/panels': PANELS,
    '/sources/test': { ok: false, read: 'summary', problem: 'The service answered 401: the key was refused.' },
    '/agents/changes': { changes: ['nodeherder-power-amp-sensors-long-name', 'old-pihole'].map((name, i) => ({ at: new Date(Date.now() - (i + 1) * 3_600_000).toISOString(), kind: 'source', name, action: 'removed', undoable: true })) } } })
  // A phone shows the list alone; a desktop the list beside pihole.
  await page.goto(info.project.name === 'desktop' ? 'agents/tools?section=sources&source=pihole' : 'agents/tools?section=sources')
  await page.locator('[data-test="removed-items"] summary').click()
  await expect(page.locator('[data-test="removed-row"]')).toHaveCount(2)
  // In the narrow rail the time sits under the name, so Restore keeps its place and a long name its room.
  const [name, when] = await Promise.all([page.locator('[data-test="removed-row"] span[title]').first().boundingBox(), page.locator('[data-test="removed-when"]').first().boundingBox()])
  expect(when!.y).toBeGreaterThan(name!.y)
  if (info.project.name === 'desktop') {
    await page.locator('[data-test="source-read-test"]').click()
    await expect(page.locator('[data-test="source-rail-item"][data-state="failing"]')).toHaveCount(1)
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'agents-sources-rail-states', true)
})

// A known service (ADR-0146): a new source offers the gallery; picking Garmin fills the address, the key-for-a-token sign-in, the reads with date
// places and the Use section (every 15 minutes, panels only), and says where to make the key.
const GARMIN = {
  id: 'garmin', title: 'Garmin Connect', about: 'Your own Garmin health and activity data: daily summary, sleep, HRV, Body Battery, stress, VO2 max and recent activities.',
  key_help: 'In Garmin Connect, open Settings, Personal API, and create a key (choose how long it lasts). It is shown once: paste it here.',
  key_url: 'https://connect.garmin.com/app/settings/personalApiToken',
  note: 'Kept for dashboard panels only: the assistant does not read it in a chat unless you switch that on. The key is traded for a token that lasts a day, kept in memory only.',
  entry: { name: 'garmin', about: 'Garmin Connect: my daily health and activity data', url: 'https://personal.connectapi.garmin.com', host: 'personal.connectapi.garmin.com', enabled: true, category: 'health',
    auth_kind: 'exchange', token_path: '/personalapitoken-service/personal-api/personal-api-key/token', token_scheme: 'ApiKey', has_secret: false, every: 900, panels_only: true, tool: 'source__garmin',
    reads: [
      { name: 'today', about: "today's daily summary", path: '/usersummary-service/v2/dailysummaries?startDate={date:today}&endDate={date:today}' },
      { name: 'sleep', about: "last night's sleep", path: '/sleep-service/sleep/dailySleep?date={date:today}' },
      { name: 'hrv', about: 'heart rate variability of the last 7 nights', path: '/hrv-service/hrv/daily/{date:-6}/{date:today}' },
    ] },
}

test('a new source starts from a known service and fills in Garmin', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': { ...SOURCES, presets: [GARMIN] }, '/panels': PANELS } })
  await page.goto('agents/tools?section=sources&source=new')
  await expect(page.locator('[data-test="source-preset"]')).toHaveCount(1)
  // The add screen is a choice first: no form until a known service or Any HTTP service is picked.
  await expect(page.locator('[data-test="source-connection"]')).toHaveCount(0)
  await expect(page.locator('[data-test="source-any"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-presets', true)
  await page.locator('[data-test="source-preset-use"]').click()
  await expect(page.locator('[data-test="source-presets"]')).toHaveCount(0)
  await expect(page.locator('[data-test="source-preset-help"]')).toContainText('Personal API')
  await expect(page.locator('[data-test="source-url"]')).toHaveValue('https://personal.connectapi.garmin.com')
  await expect(page.locator('[data-test="source-token-scheme"]')).toHaveValue('ApiKey')
  await expect(page.locator('[data-test="source-chat"] input[role="switch"]')).not.toBeChecked()
  await expect(page.locator('[data-test="source-date-hint"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-preset-garmin', true)
})

// A cloud service that signs in as its phone app does (ADR-0149): the chooser lists it under Cloud services; picking Blueair asks only for the
// account, says which host each secret goes to, keeps the three steps folded, and a test shows each step before the read.
const BLUEAIR_SIGN_IN = {
  secrets: ['email', 'password'], values: [{ name: 'app_key', value: 'public-app-key' }], limited: [229],
  steps: [
    { name: 'login', method: 'POST', url: 'https://accounts.eu1.gigya.com/accounts.login', body: 'form',
      fields: [{ name: 'apikey', value: '{value:app_key}' }, { name: 'loginID', value: '{secret:email}' }, { name: 'password', value: '{secret:password}' }, { name: 'targetEnv', value: 'mobile' }],
      results: [{ name: 'session_token', path: 'sessionInfo.sessionToken' }, { name: 'session_secret', path: 'sessionInfo.sessionSecret' }],
      errors: [{ path: 'errorCode', equals: '206001', says: 'Your Blueair account is not fully set up: open the Blueair app, finish setting it up, then test again.' }] },
    { name: 'jwt', method: 'POST', url: 'https://accounts.eu1.gigya.com/accounts.getJWT', body: 'form',
      fields: [{ name: 'oauth_token', value: '{step:session_token}' }, { name: 'secret', value: '{step:session_secret}' }, { name: 'targetEnv', value: 'mobile' }],
      results: [{ name: 'id_token', path: 'id_token' }] },
    { name: 'token', method: 'POST', url: 'https://api.example.com/prod/c/login',
      headers: [{ name: 'idtoken', value: '{step:id_token}' }, { name: 'Authorization', value: 'Bearer {step:id_token}' }],
      results: [{ name: 'access_token', path: 'access_token' }, { name: 'user_id', from: 'claim', path: 'access_token.username', plain: true }] },
  ],
  send: [{ name: 'Authorization', value: 'Bearer {step:access_token}' }],
}
const BLUEAIR = {
  id: 'blueair', title: 'Blueair air purifier', about: 'Your Blueair purifiers from the Blueair cloud (EU accounts): fan speed, mode, filter life, and the air quality they measure.',
  key_help: 'Sign in with the email and password of your Blueair app account. They are sent only to Blueair\'s sign-in service, shown next to each.', key_url: '',
  note: 'Kept for dashboard panels only, read at most every 5 minutes. The sign-in is kept in memory only.',
  entry: { name: 'blueair', about: 'Blueair: my air purifier', url: 'https://api.example.com/prod', host: 'api.example.com', enabled: true, category: 'home',
    auth_kind: 'steps', has_secret: false, every: 300, panels_only: true, tool: 'source__blueair', sign_in: BLUEAIR_SIGN_IN,
    reads: [{ name: 'devices', about: 'the purifiers on the account', path: '/c/registered-devices', fields: [{ label: 'Device', path: 'devices[0].uuid' }] }] },
}

test('a cloud service signs in with steps: the account first, where each secret goes, and a test step by step', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': { ...SOURCES, presets: [GARMIN, BLUEAIR] }, '/panels': PANELS,
    '/sources/test': { ok: true, read: 'devices', values: [{ label: 'Device', value: 'a1b2c3' }], answer: { devices: [{ uuid: 'a1b2c3', name: 'Bedroom' }] },
      steps: [{ name: 'login', ok: true, found: ['session_token', 'session_secret'] }, { name: 'jwt', ok: true, found: ['id_token'] }, { name: 'token', ok: true, found: ['access_token', 'user_id'], plain: { user_id: 'u-42' } }] } } })
  await page.goto('agents/tools?section=sources&source=new')
  await expect(page.locator('[data-test="source-presets"]')).toContainText('Cloud services')
  await page.getByRole('button', { name: /Blueair/ }).click()
  const account = page.locator('[data-test="sign-in-account"]')
  await expect(account).toContainText('Sent only to accounts.eu1.gigya.com')
  await expect(page.locator('[data-test="source-preset-key"]')).toHaveCount(0)
  await expect(page.locator('[data-test="sign-in-steps"]')).toBeHidden()
  if (info.project.name === 'mobile') {
    await page.locator('[data-test="sign-in-show-password"]').scrollIntoViewIfNeeded()
    await expectTapArea(page.locator('[data-test="sign-in-show-password"]'))
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-cloud-account', true)
  await page.locator('[data-test="sign-in-secret-email"]').fill('me@example.com')
  await page.locator('[data-test="sign-in-secret-password"]').fill('correct horse')
  await page.getByRole('button', { name: /How it signs in/ }).click()
  await expect(page.locator('[data-test="sign-in-step-0"]')).toBeVisible()
  await page.locator('[data-test="sign-in-step-0"] button[aria-expanded]').first().click()
  await expect(page.locator('[data-test="sign-in-step-0"] [data-test="sign-in-step-url"]')).toHaveValue('https://accounts.eu1.gigya.com/accounts.login')
  if (info.project.name === 'mobile') {
    // A phone moves a step from inside the open card, so its header keeps room for the name.
    const down = page.locator('[data-test="sign-in-step-0"] [data-test="sign-in-step-moves"] [data-test="sign-in-step-down"]')
    await down.scrollIntoViewIfNeeded()
    await expectTapArea(down)
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-cloud-steps', true)
  await page.locator('[data-test="source-test-all"]').click()
  await expect(page.locator('[data-test="sign-in-outcome-2"]')).toContainText('u-42')
  await expect(page.locator('[data-test="sign-in-outcomes"]')).not.toContainText('correct horse')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-cloud-test', true)
})

// An owner-written sign-in (ADR-0149): an address with a {value:} place is no URL to the browser, so no box may hold a native check that
// would stop Save without a word while its step is folded away. Save sends the steps and the secrets.
test('an owner-written sign-in with a region in its address saves with the steps folded', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/mcp/servers': { enabled: true, servers: [] }, '/sources': { ...SOURCES, presets: [] }, '/panels': PANELS } })
  await page.goto('agents/tools?section=sources&source=new')
  await page.locator('[data-test="source-any"]').click()
  await page.locator('[data-test="source-name"]').fill('purifier')
  await page.locator('[data-test="source-url"]').fill('https://api.example.com')
  if (info.project.name === 'mobile') await page.locator('[data-test="source-auth-select"]').selectOption('steps')
  else await page.getByRole('radio', { name: 'Sign-in steps' }).click()
  const step = page.locator('[data-test="sign-in-step-0"]')
  await step.locator('[data-test="sign-in-step-url"]').fill('https://accounts.{value:region}.example.com/login')
  await step.locator('[data-test="sign-in-results"]').getByLabel('Name, row 1').fill('access_token')
  await step.locator('[data-test="sign-in-results"]').getByLabel('Where, row 1').fill('access_token')
  await page.locator('[data-test="sign-in-values-add"]').click()
  await page.locator('[data-test="sign-in-values"]').getByLabel('Name, row 1').fill('region')
  await page.locator('[data-test="sign-in-values"]').getByLabel('Value, row 1').fill('eu1')
  await page.getByRole('button', { name: /How it signs in/ }).click()
  await expect(page.locator('[data-test="sign-in-steps"]')).toBeHidden()
  await page.locator('[data-test="sign-in-secret-email"]').fill('admin')
  await page.locator('[data-test="sign-in-secret-password"]').fill('pw')
  await page.locator('[data-test="source-read-add"]').click()
  await page.locator('[data-test="source-read-name"]').fill('devices')
  await page.locator('[data-test="source-read-path"]').fill('/devices')
  const saved = page.waitForRequest((r) => r.method() === 'POST' && new URL(r.url()).pathname.endsWith('/admin/api/sources'))
  await page.locator('[data-test="source-save"]').click()
  const body = (await saved).postDataJSON()
  expect(body).toMatchObject({ auth_kind: 'steps', secrets: { email: 'admin', password: 'pw' } })
  expect(body.sign_in.steps[0].url).toBe('https://accounts.{value:region}.example.com/login')
  await expectNoSidewaysScroll(page)
})

// Web services found on the network (plan http-sources-from-the-network): the chooser lists them first, recognised ones first; a service already
// saved is a quiet link; picking the air filter fills the address and looks for its endpoints at once, and the usual device paths that answered
// are offered. Device names are the owner's; nothing a device said is shown as a name.
const NET_DEVICE = (ip: string, name: string, ports: number[], vendor?: string) => ({ mac: `aa:bb:cc:00:00:${ip.split('.').pop()}`, ip, name, vendor, open_ports: ports, first_seen: '2026-12-01T00:00:00Z', last_seen: '2026-12-16T10:00:00Z', ports_scanned_at: '2026-12-16T09:00:00Z', approved: true, randomized: false, new: false })
const FOUND_DEVICES = { devices: [
  NET_DEVICE('192.168.50.20', 'Living room air filter', [80]), NET_DEVICE('192.168.50.21', 'hass', [22, 8123]), NET_DEVICE('192.168.50.10', 'nas', [22, 445, 8096, 5001]),
  NET_DEVICE('192.168.50.40', '', [80], 'Espressif'), NET_DEVICE('192.168.50.1', 'Router', [53, 80, 443]),
], gateway: { changed: false }, baselined: true, updated_at: '2026-12-16T09:00:00Z' }
const FOUND_NEARBY = { enabled: true, running: false, last_look: '2026-12-16T09:30:00Z', devices: [
  { ip: '192.168.50.30', names: ['wled-desk'], services: ['_wled._tcp', '_http._tcp'], ports: [80], name: 'Desk light', first_heard: '2026-12-16T09:00:00Z', last_heard: '2026-12-16T09:30:00Z', known: true, new: false },
] }
const PROBED = { ok: true, found: { spec_path: '', probed: true, reads: [
  { path: '/measures/current', name: 'air-now', about: 'AirGradient air monitor: current readings (particles, CO2, temperature, humidity)' },
  { path: '/status', name: 'status', about: 'Status (Shelly Gen 1 and many other devices)' },
], locked: [{ path: '/api/', name: 'home-assistant', about: 'Home Assistant: API check (needs a long-lived access token)' }] } }

test('a new source can start from a web service found on the network, and its endpoints are looked for at once', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/sources/discover': PROBED, '/sources': { ...SOURCES, presets: [GARMIN] }, '/panels': PANELS, '/netaudit/devices': FOUND_DEVICES, '/netaudit/nearby': FOUND_NEARBY } })
  await page.goto('agents/tools?section=sources&source=new')
  const found = page.locator('[data-test="source-found"]')
  await expect(found.locator('[data-test="source-found-item"]')).toHaveCount(6)
  await expect(found.locator('[data-test="source-found-use"]').first()).toContainText('Usually WLED light')
  await expect(found.locator('[data-test="source-found-added"]')).toContainText('Jellyfin')
  await expect(found.locator('[data-test="source-found-more"]')).toHaveText('Show all 8')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-found', true)
  await found.locator('[data-test="source-found-use"]', { hasText: 'Living room air filter' }).click()
  await expect(page.locator('[data-test="source-url"]')).toHaveValue('http://192.168.50.20')
  await expect(page.locator('[data-test="source-discover-found"]')).toHaveText('No API description. 2 usual device paths answered with data:')
  await expect(page.locator('[data-test="source-probe-locked"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'source-found-probed', true)
})

// The Panels page (ADR-0147; plan panels-page-tidy): the panels as rows that say how each stands, one row per source to start from, and New
// panel; then the builder opened on Garmin, its read list, a week read explored as a table and two of its values on the panel.
const WEEK = Array.from({ length: 7 }, (_, i) => ({ calendarDate: `2026-12-${10 + i}`, totalSteps: [9120, 6004, 11875, 7412, 8033, 10210, 5120][i], restingHeartRate: 50 + (i % 3), sleepingSeconds: 24000 + i * 600 }))
const GARMIN_SOURCE = { ...SOURCES.sources[2], reads: [{ name: 'today', path: '/usersummary-service/v2/dailysummaries?startDate={date:today}&endDate={date:today}' }, { name: 'week', about: 'daily summaries of the last 7 days', path: '/usersummary-service/v2/dailysummaries?startDate={date:-6}&endDate={date:today}' }] }

test('Agents · Tools · Panels lists the panels and the sources to start from, and makes a panel in the builder', async ({ page }, info) => {
  const sources = { ...SOURCES, sources: [SOURCES.sources[0], GARMIN_SOURCE] }
  await mockAdminApi(page, { answers: {
    '/mcp/servers': { enabled: true, servers: [] }, '/sources': sources, '/panels': { ...PANELS, panels: [PANEL, { id: 'weather', title: 'Weather', every: 21600, pieces: [{ kind: 'number', title: 'Now', tool: 'weather', path: 'temp' }] }] }, '/panels/data': VIEW,
    '/agents/changes': { changes: ['nodeherder-silence-check', 'media-stack-health', 'nodeherder-power-amp-sensors'].map((name, i) => ({ at: new Date(Date.now() - (i + 1) * 3_600_000).toISOString(), kind: 'panel', name, action: 'removed', undoable: true })) },
    '/sources/test': { ok: true, read: 'week', asked: '/usersummary-service/v2/dailysummaries?startDate=2026-12-10&endDate=2026-12-16', size: 1830, answer: WEEK },
    '/panels/preview': { id: '', title: 'garmin week', every: 900, fetched_at: '2026-12-16T09:00:00Z', pieces: [
      { kind: 'chart', title: 'Total steps', points: WEEK.map((d) => ({ x: d.calendarDate, y: d.totalSteps })) },
      { kind: 'number', title: 'Resting heart rate', number: 52 },
    ] },
  } })
  await page.goto('agents/tools?section=panels')
  await expect(page.locator('[data-test="panel-row"]')).toHaveCount(2)
  await expect(page.locator('[data-test="panel-row"]').first()).toHaveAttribute('data-health', 'failing')
  // Each column starts at the same place on every row, whatever the title's or the source's length (the middle text once wandered).
  const lefts = (sel: string) => page.locator(sel).evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().left)))
  // On a phone the cells wrap under the title, so the check is for wider screens.
  for (const sel of info.project.name === 'mobile' ? [] : ['[data-test="panel-row"] [data-test="panel-origin"]:first-child', '[data-test="panel-row"] [data-test="panel-every"]', '[data-test="panel-row"] [data-test="panel-edit"]']) {
    const xs = await lefts(sel)
    expect(xs).toHaveLength(2)
    expect(new Set(xs).size).toBe(1)
  }
  // The row's ⋯ menu opens whole past the list's edge (the list once hid its overflow and cut the menu in half).
  await page.locator('[data-test="panel-row"]').first().locator('[data-test="panel-menu"]').click()
  const remove = page.getByRole('button', { name: 'Remove' }).last()
  await expect(remove).toBeVisible()
  const at = (await remove.boundingBox())!
  expect(await page.evaluate(([x, y]) => document.elementFromPoint(x!, y!)?.closest('button')?.textContent?.trim(), [at.x + at.width / 2, at.y + at.height / 2])).toBe('Remove')
  await lookAt(page, info, 'agents-panels-menu', true)
  await page.keyboard.press('Escape')
  // What was removed is folded under one line; open, each row's Restore sits at the same place, whatever the name's length.
  await page.locator('[data-test="removed-items"] summary').click()
  await expect(page.locator('[data-test="removed-row"]')).toHaveCount(3)
  const restores = await page.locator('[data-test="removed-restore"]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().right)))
  expect(new Set(restores).size).toBe(1)
  await page.locator('[data-test="panels-sources"] summary').click()
  await expect(page.locator('[data-test="panels-source"]')).toHaveCount(2)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'agents-panels', true)

  await page.locator('[data-test="panels-source"][data-source="garmin"] [data-test="panels-source-build"]').click()
  await expect(page.locator('[data-test="panel-builder"]')).toBeVisible()
  await expect(page.locator('[data-test="builder-read-item"]')).toHaveCount(2)
  await page.locator('[data-test="builder-read-item"][data-read="week"]').click()
  // A list of objects opens as a table.
  await expect(page.locator('[data-test="answer-table-toggle"]')).toHaveAttribute('aria-pressed', 'true')
  await page.locator('[data-test="answer-column-chart"]').first().click()
  await page.locator('[data-test="answer-cell"]').nth(4 * 6 + 2).click()
  await expect(page.locator('[data-test="builder-piece"]')).toHaveCount(2)
  await expect(page.locator('[data-test="builder-preview"]')).toContainText('Resting heart rate')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-builder', true)
})

const WORKSPACE = 'workspace-1'
const CONV = 'conv_panel'
const liveBody = (card: { kind: string; data: unknown }) => [
  'event: ping\ndata: {}\n\n',
  `event: agent_update\ndata: ${JSON.stringify({ id: 'ev-card-1', type: 'tool_card', channel: 'assistant', conversation_id: CONV, payload: { kind: card.kind, data: card.data, workspace_id: WORKSPACE } })}\n\n`,
].join('')

async function openChat(page: Page, card: { kind: string; data: unknown } = { kind: 'panel_draft', data: PANEL }) {
  await mockAdminApi(page, { answers: {
    '/dispatcher/workspaces': [{ id: WORKSPACE }],
    [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'TV energy', updated_at: '2026-12-02T09:00:00Z', source: 'manual', running: true }],
    [`/conversation/sessions/${WORKSPACE}/${CONV}`]: { id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-02T09:00:00Z',
      history: [{ role: 'user', content: 'Make me a panel with the TV power and today\'s energy' }, { role: 'assistant', content: 'Here is a panel you can add:' }] },
    '/active-runs': { holders: [], queued: [], lanes: [] },
    [`/dispatcher/workspaces/${WORKSPACE}/tree`]: { entries: [], truncated: false },
    '/panels/preview': VIEW,
  } })
  await page.route('**/dispatcher/workspaces/*/live*', (route) => route.fulfill({ status: 200, contentType: 'text/event-stream', body: liveBody(card) }))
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

const BOARD = {
  title: 'Home network',
  sections: [
    { title: 'Today', panels: [{ ...PANEL, id: 'ads', title: 'Ads blocked' }, { ...PANEL, id: 'dns', title: 'DNS queries' }, { ...PANEL, id: 'up', title: 'Uptime of the router in the loft' }] },
    { panels: [{ ...PANEL, id: 'speed', title: 'Broadband speed over the last week' }] },
  ],
}

test('the assistant\'s board is a draft card: sections and panel titles as text, one Add board, nothing is saved', async ({ page }, info) => {
  await openChat(page, { kind: 'board_draft', data: BOARD })
  const card = page.locator('[data-test="board-draft-card"]')
  await expect(card).toBeVisible()
  await expect(card.locator('[data-test="board-draft-title"]')).toHaveText('Home network')
  await expect(card.locator('[data-test="board-draft-panel"]')).toHaveCount(4)
  await expect(card.locator('[data-test="board-draft-add"]')).toHaveText('Add board')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'board-draft', true)
})

// One card with every kind of reading, to see how a card adapts to its data (hardening 2026-12-05): a percent has a meter, a ranking has bars,
// numbers line up in a table, a chart says its last, low and high, a lone point is a number, an ISO time reads as how long ago, long text folds.
const ADAPT_PANEL = { id: 'house', title: 'House', every: 60, pieces: [{ kind: 'number', title: 'Disk', tool: 'source__home', path: 'disk', unit: '%' }] }
const LONG = 'The ground floor is warm and the upstairs is a little cooler than usual because the loft hatch was left open overnight. ' .repeat(4)
const ADAPT_VIEW = {
  id: 'house', title: 'House', every: 60, fetched_at: '2026-12-02T16:00:00Z',
  pieces: [
    { kind: 'number', title: 'Disk', number: 63.4, unit: '%' },
    { kind: 'number', title: 'Films', number: 12873 },
    { kind: 'status', title: 'Heating', value: 'on', ok: true },
    { kind: 'text', title: 'Last backup', value: '2026-12-02T09:30:00Z' },
    { kind: 'list', title: 'Plays this week', items: [{ label: 'Alien', value: '14' }, { label: 'Heat', value: '9' }, { label: 'Ronin', value: '3' }] },
    { kind: 'table', title: 'Rooms', columns: ['Room', 'Temp', 'Humidity', 'Last seen'], rows: [['Kitchen', '21.5', '48', '2026-12-02T09:30:00Z'], ['Loft', '17', '52', '2026-12-01T22:05:00Z'], ['Hall', '19.25', '', '2025-11-20T08:00:00Z']], keys: [[null, 21.5, 48, null], [null, 17, 52, null], [null, 19.25, null, null]] },
    { kind: 'chart', title: 'Power today', unit: 'kWh', points: [0.1, 0.3, 0.2, 0.6, 0.9, 0.7, 1.1].map((y, i) => ({ x: `${8 + i}:00`, y })) },
    { kind: 'chart', title: 'Only one reading', points: [{ x: '8:00', y: 4.5 }] },
    { kind: 'text', title: 'Note', value: LONG },
  ],
}

test('a card adapts to the data it shows: meter, bars, aligned numbers, chart summary, time, folded text', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-house', cols: 12, rows: 1 }] }] },
    '/panels': { enabled: true, panels: [ADAPT_PANEL], tools: [] }, '/panels/data': ADAPT_VIEW,
  } })
  await page.goto('')
  const card = page.locator('[data-test="panel-card"]')
  await expect(card).toHaveAttribute('data-state', 'ready')
  await expect(card.locator('[data-test="piece-meter"]')).toHaveCount(1)
  await expect(card.locator('[data-test="piece-meter"]')).toHaveAttribute('aria-valuenow', '63')
  await expect(card).toContainText('12,873')
  await expect(card.locator('[data-test="piece-bar"]')).toHaveCount(3)
  // A timestamp in a table cell reads as a date and clock, not as ISO text; another year shows its year.
  await expect(card.locator('td', { hasText: '2025' })).toHaveCount(1)
  await expect(card.locator('td', { hasText: /\dT\d/ })).toHaveCount(0)
  await expect(card.locator('[data-test="piece-time"]')).not.toHaveText('2026-12-02T09:30:00Z')
  await expect(card.locator('td.text-right')).toHaveCount(6)
  // The chart is framed so it can be read: a rounded axis with the unit, its first and last time beneath, the last value marked, and no repeated headline number.
  await expect(card.locator('[data-test="chart-summary"]')).toHaveCount(0)
  await expect(card.locator('[data-test="chart-frame"]')).toContainText('1.5 kWh')
  await expect(card.locator('[data-test="chart-frame"]')).toContainText('0 kWh')
  await expect(card.locator('[data-test="chart-frame"]')).toContainText('8:00')
  await expect(card.locator('[data-test="chart-frame"]')).toContainText('14:00')
  await expect(card.locator('[data-test="chart-last"]')).toHaveCount(1)
  await expect(card.locator('[data-test="chart-plot"]')).toHaveCount(1)
  const toggle = card.locator('[data-test="piece-text-toggle"]')
  await expect(toggle).toHaveText('Show all')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-card-adaptive', true)
  await toggle.click()
  await expect(toggle).toHaveText('Show less')
})
