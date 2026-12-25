import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'
import { DEFAULT_CONFIG } from '../src/composables/models/useConfig'

// The dashboard: boards of cards. Home ships minimal (nothing a stack board repeats; the person adds more), a stack ships its own board, and a board re-flows from its
// layout menu. On a phone every card is one full-width block, one after another. Home and the Network overview are compared with baselines
// (review 2026-12-09, U6), so those two tests pin the page's clock to NOW and the fixtures are dated from it; the other screenshots are for
// looking at.
const NOW = new Date('2026-11-26T16:00:00Z')
const seen = new Date(NOW.getTime() - 5 * 60_000).toISOString()
const day = (offset: number, up: number, devices: number, findings: number) => ({
  date: new Date(NOW.getTime() - offset * 86_400_000).toISOString().slice(0, 10), devices_up: up, devices, unnamed: 3, findings, serious: findings ? 1 : 0, audited: true,
})
const OVERVIEW = {
  posture: 'attention', devices: { known: 12, unnamed: 3, new: 2, active: 9 }, findings: { scanned: true, scanned_at: seen, open: 4, serious: 1, new: 1 },
  gateway_changed: true, shared_address: false, presence: { last_check: seen },
  series: [day(4, 7, 10, 6), day(3, 8, 11, 5), day(2, 8, 11, 5), day(1, 9, 12, 4), day(0, 9, 12, 4)],
  recent: [{ kind: 'address_changed', at: seen, ip: '192.168.1.9' }, { kind: 'new_device', at: seen, ip: '192.168.1.77' }],
  next: [{ check: 'admin_service_open', title: 'An admin page is open to the whole network', fix: 'Limit the page to the one computer you manage it from, or switch it off.', severity: 'high', places: 2, key: '192.168.1.1|80|tcp|admin_service_open' }],
  next_more: 0, stopped: [],
}
const METRICS = { llm_tokens_per_sec: 42.1, load_percent: 31, mem_used_mb: 9_400, mem_total_mb: 32_000, gpu_error: 'No GPU detected' }

test('Home ships minimal: one card no stack board repeats', async ({ page }, testInfo) => {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': { boards: [] } } })
  await page.goto('dashboard')
  await page.evaluate(() => document.fonts.ready)
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
  await expect(page.locator('[data-test="board-tab"][aria-current="page"]')).toHaveText('Home')
  await expect(page.locator('[data-test="board-tab"]')).toHaveText(['Home', 'LLM and host', 'Network', 'Radio', 'Lab', 'Agents', 'Automations'])
  await expect(page.locator('[data-test="card-assistant-recent"]')).toBeVisible()
  await expect(page.locator('[data-test="dashboard-grid"] [data-card-id]')).toHaveCount(1)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'dashboard-home', true)
  await expect(page).toHaveScreenshot('dashboard-home.png', { fullPage: true })
  if (testInfo.project.name === 'mobile') {
    const grid = await page.locator('[data-test="dashboard-grid"]').boundingBox()
    for (const card of await page.locator('[data-test="dashboard-grid"] > div').all()) expect((await card.boundingBox())?.width).toBeGreaterThan((grid?.width ?? 0) - 2)
    for (const tab of await page.locator('[data-test="board-tab"]').all()) expect((await tab.boundingBox())?.height).toBeGreaterThanOrEqual(44)
    // One row of head: the title and Edit, then the tabs; the first card starts soon under the title (measured from the title, not the top,
    // because the mocked API shows a model warning above the page).
    await expectTapArea(page.locator('[data-test="arrange"]'))
    const [title, first] = [await page.getByRole('heading', { name: 'Dashboard', level: 1 }).boundingBox(), await page.locator('[data-test="dashboard-grid"] [data-card-id]').first().boundingBox()]
    expect(first!.y - title!.y).toBeLessThan(130)
  }
})

test('Network is one tab with five sub-tabs, and the overview answers "is it all right" on the first screen', async ({ page }, testInfo) => {
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': { boards: [] } } })
  await page.goto('dashboard?board=network')
  await page.evaluate(() => document.fonts.ready)
  await expect(page.locator('[data-test="board-tab"][aria-current="page"]')).toHaveText('Network')
  await expect(page.locator('[data-test="board-tab"]')).toHaveCount(7) // Network is one tab, however many views it has
  await expect(page.locator('[data-test="sub-tab"]')).toHaveText(['Overview', 'Devices', 'Traffic', 'Findings', 'Activity'])
  await expect(page.locator('[data-test="network-overview-verdict"]')).toContainText("The router's hardware address changed")
  await expect(page.locator('[data-test="network-overview-figures"] [data-test="stat-value"]').first()).toHaveText('12')
  await expect(page.locator('[data-test="network-overview-changes"]')).toContainText('192.168.1.77 appeared on the network')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'dashboard-network', true)
  await expect(page).toHaveScreenshot('dashboard-network.png', { fullPage: true })
  for (const [name, card] of [['Devices', 'network-devices'], ['Traffic', 'network-traffic'], ['Findings', 'network-findings'], ['Activity', 'network-timeline']] as const) {
    await page.locator('[data-test="sub-tab"]', { hasText: name }).click()
    await expect(page.locator('[data-test="sub-tab"][aria-current="page"]')).toHaveText(name)
    await expect(page.locator(`[data-test="card-${card}"]`)).toBeVisible()
    await expectNoSidewaysScroll(page)
    await lookAt(page, testInfo, `dashboard-network-${name.toLowerCase()}`, true)
  }
})

test('arranging: a column icon re-flows the board into columns, and As shipped puts it back', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': { boards: [] } } })
  await page.goto('dashboard?board=host')
  await expect(page.locator('[data-test="host-health-card"]')).toBeVisible() // the cards load as they are first shown
  // Every control that changes the board waits behind Edit; the column icons are for wide screens (a phone shows every card full width).
  await page.locator('[data-test="arrange"]').click()
  await expect(page.locator('[data-test="arrange"]')).toHaveText('Done')
  await expect(page.locator('[data-test="arrange-shipped"]')).toHaveAttribute('aria-pressed', 'true')
  if (testInfo.project.name === 'desktop') {
    await page.locator('[data-test="arrange-two"]').click()
    await expect(page.locator('[data-test="arrange-two"]')).toHaveAttribute('aria-pressed', 'true')
    const [a, b] = await page.locator('[data-card-id]').all()
    await expect.poll(async () => (await a!.boundingBox())!.y - (await b!.boundingBox())!.y).toBe(0) // two columns side by side, once they have glided there
    expect((await a!.boundingBox())!.x).toBeLessThan((await b!.boundingBox())!.x)
  } else {
    await expect(page.locator('[data-test="arrange-two"]')).toBeHidden()
    await page.locator('[data-test="card-remove"]').first().click()
  }
  await expect(page.locator('[data-test="arrange-shipped"]')).toHaveAttribute('aria-pressed', 'false')
  // Every card holds its own actions in its header while the board is edited.
  await expect(page.locator('[data-test="card-controls"]').first()).toBeVisible()
  await expect(page.locator('[data-test="card-remove"]').first()).toBeVisible()
  await lookAt(page, testInfo, 'dashboard-arrange', true)
  await expectNoSidewaysScroll(page)
  await page.locator('[data-test="arrange-shipped"]').click()
  await expect(page.locator('[data-test="arrange-shipped"]')).toHaveAttribute('aria-pressed', 'true')
})

// The owner's report (2026-12-16): after one column, two columns left every card in the first column. Read the cards, not the columns: the columns
// were side by side all along, the second one empty. And a layout of rows puts the first two side by side and the rest full width below.
test('arranging: one column then two spreads the cards again, and two above one wide puts the third card below at full width', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'the layout icons are for wide screens')
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': { boards: [] } } })
  await page.goto('dashboard?board=host')
  await expect(page.locator('[data-test="host-health-card"]')).toBeVisible()
  await page.locator('[data-test="arrange"]').click()
  const cards = page.locator('[data-test="card-controls"]')
  expect(await cards.count()).toBeGreaterThanOrEqual(3)
  await page.locator('[data-test="arrange-one"]').click()
  await page.locator('[data-test="arrange-two"]').click()
  await expect(page.locator('[data-test="arrange-two"]')).toHaveAttribute('aria-pressed', 'true')
  // The cards glide to their places: read them once the first two are level.
  const first = async (i: number) => (await cards.nth(i).locator('xpath=ancestor::*[@data-card-id][1]').boundingBox())!
  await expect.poll(async () => Math.abs((await first(0)).y - (await first(1)).y)).toBeLessThan(1)
  await page.waitForTimeout(250)
  const boxes = await Promise.all((await cards.all()).map((c) => c.boundingBox()))
  const lefts = [...new Set(boxes.map((box) => Math.round(box!.x)))]
  expect(lefts).toHaveLength(2)
  const top = Math.min(...boxes.map((box) => box!.y))
  expect(lefts.every((x) => boxes.some((box) => Math.round(box!.x) === x && box!.y === top))).toBe(true)
  await page.locator('[data-test="arrange-two-over-one"]').click()
  await expect(page.locator('[data-test="arrange-two-over-one"]')).toHaveAttribute('aria-pressed', 'true')
  // Here the page order is the reading order: the first row's two cards, then the rest. Measure each card's own frame (its controls sit at its right).
  const frame = (i: number) => cards.nth(i).locator('xpath=ancestor::*[starts-with(@data-test, "card-")][1]').boundingBox()
  await page.waitForTimeout(400)
  const [x, y, z] = [await frame(0), await frame(1), await frame(2)]
  expect(x!.y).toBe(y!.y)
  expect(z!.y).toBeGreaterThan(x!.y)
  expect(z!.x).toBe(x!.x)
  expect(z!.width).toBeGreaterThan(x!.width + y!.width) // full width below the two
  await lookAt(page, testInfo, 'dashboard-arrange-rows', true)
  await expectNoSidewaysScroll(page)
})

// Real layout, so happy-dom cannot stand in: making one card much taller must not stretch the card beside it, and the arrow keys on a grip move a card across the grid.
test('arranging on a wide screen: a much taller card never stretches the card beside it, and the grip keys move a card column by column', async ({ page }, testInfo) => {
  test.skip(testInfo.project.name !== 'desktop', 'the columns stack on a phone')
  const layout = { boards: [{ id: 'host', name: 'Host', sections: [{ id: 'main', name: '', columns: [6, 6] }], cards: [
    { id: 'running-now', cols: 6, rows: 1, section: 'main', column: 0 }, { id: 'recent-runs', cols: 6, rows: 1, section: 'main', column: 1 },
  ] }] }
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': layout } })
  await page.goto('dashboard?board=host')
  await expect(page.locator('[data-test="card-running-now"]')).toBeVisible()
  await page.locator('[data-test="arrange"]').click()
  const card = (id: string) => page.locator(`[data-test="card-${id}"]`)
  const box = async (id: string) => (await card(id).boundingBox())!
  // The cards load as they are first shown and change height as they do, so the neighbour's height is read once it has stopped moving (two reads 150 ms apart agree).
  const settled = async (id: string) => {
    let last = await box(id)
    for (let i = 0; i < 40; i++) {
      await page.waitForTimeout(150)
      const now = await box(id)
      if (now.height === last.height && now.width === last.width) return now
      last = now
    }
    throw new Error(`${id} never stopped changing size`)
  }
  const before = await settled('recent-runs')
  const own = card('running-now')
  // One row at a time from the keyboard, until it is far taller than its neighbour (a small difference is evened out on purpose).
  for (let i = 0; i < 8; i++) await own.locator('[data-test="card-corner"]').press('ArrowDown')
  await expect.poll(async () => (await box('running-now')).height).toBeGreaterThan(before.height + 200)
  expect((await settled('recent-runs')).height).toBeLessThanOrEqual(before.height)
  const at = await box('running-now')
  for (let i = 0; i < 3; i++) await own.locator('[data-test="card-grip"]').press('ArrowRight')
  await expect.poll(async () => (await box('running-now')).x).toBeGreaterThan(at.x + 200)
  await expect(page.locator('[data-test="card-running-now"] [data-test="card-grip"]')).toBeFocused()
  // They share columns now, so one is wholly above the other.
  const [a, b] = [await settled('running-now'), await settled('recent-runs')]
  expect(a.y >= b.y + b.height || b.y >= a.y + a.height).toBe(true)
})

// The reminders card mixes what the owner set with the assistant's own follow-ups; each follow-up says so, and neither kind has an action. For looking at.
test('the reminders card lists a follow-up among the reminders, marked as the assistant\'s, with no actions', async ({ page }, testInfo) => {
  const at = (hours: number) => new Date(NOW.getTime() + hours * 3_600_000).toISOString()
  const reminders = { open: [{ id: 1, message: 'Call the bank', fire_at: at(20), timezone: 'Europe/London', connector: '', channel: 'in-app', status: 'scheduled' }], recent: [] }
  const followUps = { items: [{ id: 'fu-1', workspace: 'workspace-1', task: 'Check whether the parcel has shipped', due_at: at(2), status: 'open' }] }
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/reminders': reminders, '/followups': followUps, '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'reminders', cols: 6, rows: 1 }] }] } } })
  await page.goto('dashboard')
  const card = page.locator('[data-test="card-reminders"]')
  await expect(card.getByText('Check whether the parcel has shipped')).toBeVisible()
  await expect(card.getByText('Assistant follow-up')).toBeVisible()
  await expect(card.getByText('Call the bank')).toBeVisible()
  await expect(card.locator('select')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(card, testInfo, 'dashboard-reminders-followup')
})

// A column is a stack: a tall card in one column leaves no hole in the next, and the card after a short one sits right under it (one gap, no more).
test('a tall card leaves no hole: the next card sits under the short one in its own column', async ({ page }) => {
  test.skip(test.info().project.name !== 'desktop', 'the columns stack on a phone')
  const layout = { boards: [{ id: 'home', name: 'Home', grid: true, sections: [{ id: 'main', name: '', columns: [12] }], cards: [
    { id: 'radio-around', cols: 4, rows: 1, section: 'main', x: 0, h: 8 },
    { id: 'reminders', cols: 4, rows: 1, section: 'main', x: 4 }, { id: 'running-now', cols: 4, rows: 1, section: 'main', x: 8 },
    { id: 'host-health', cols: 4, rows: 1, section: 'main', x: 4 }, { id: 'recent-runs', cols: 4, rows: 1, section: 'main', x: 8 },
  ] }] }
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': layout } })
  await page.goto('dashboard')
  await expect(page.locator('[data-test="card-radio-around"]')).toBeVisible()
  await expect(page.locator('[data-test="card-recent-runs"]')).toBeVisible()
  const box = async (id: string) => (await page.locator(`[data-test="card-${id}"]`).boundingBox())!
  // The cards load as they are first shown and change height as they do, so the stack is read until it settles.
  await expect.poll(async () => {
    const [radar, first, second, third, fourth] = await Promise.all(['radio-around', 'reminders', 'host-health', 'running-now', 'recent-runs'].map(box))
    const gap = (above: { y: number; height: number }, below: { y: number }) => Math.round(below.y - (above.y + above.height))
    return radar.height > 400 && gap(first, second) === 16 && gap(third, fourth) === 16 && radar.x < first.x && first.x < third.x
  }).toBe(true)
})

test('a card a stack page links to is offered when the saved board predates it', async ({ page }) => {
  const saved = { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'host-health', cols: 12, rows: 1 }] }, { id: 'network-traffic', name: 'Traffic', cards: [] }] }
  await mockAdminApi(page, { answers: { '/netaudit/overview': OVERVIEW, '/metrics': METRICS, '/dashboard': saved } })
  await page.goto('network/traffic') // an old tab address: it opens the card on the board
  await expect(page.locator('[data-test="add-wanted-card"]')).toBeVisible()
  await page.locator('[data-test="add-wanted-card"]').click()
  await expect(page.locator('[data-test="card-network-traffic"]')).toBeVisible()
  await expect(page.locator('[data-test="add-wanted-card"]')).toHaveCount(0)
})

test('the stack pages link to their own board', async ({ page }) => {
  await mockAdminApi(page)
  await page.goto('network/modules')
  await page.locator('[data-test="open-board"]').click()
  await expect(page.locator('[data-test="board-tab"][aria-current="page"]')).toHaveText('Network')
})

// The loaded model can be stopped where it is shown: the LLM and host card and the header's System stats panel. Both ask first.
test('the running model has a Stop on the host card and in System stats', async ({ page }, testInfo) => {
  const now = new Date().toISOString()
  const active = { name: 'Qwen3.6 35B A3B', provider: 'local', endpoint: 'http://127.0.0.1:8081', port: 8081, ready: true, started_at: now, last_used_at: now }
  await mockAdminApi(page, { answers: { '/metrics': METRICS, '/dashboard': { boards: [] }, '/state': { config: DEFAULT_CONFIG, models: [], available_models: [], active } } })
  await page.goto('dashboard?board=host')
  const card = page.locator('[data-test="host-health-card"]')
  await expect(card.locator('[data-test="stop-running-model"]')).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(card, testInfo, 'dashboard-host-card-stop')
  await card.locator('[data-test="stop-running-model"]').click()
  await expect(page.getByText('Stop the running model?')).toBeVisible()
  await lookAt(page, testInfo, 'dashboard-host-stop-confirm')
  await page.getByRole('button', { name: 'Cancel' }).click()
  if (testInfo.project.name === 'desktop') {
    await page.locator('button[aria-controls="host-stats-panel"]').click()
    const panel = page.locator('#host-stats-panel')
    await expect(panel.locator('[data-test="stop-running-model"]')).toBeVisible()
    await lookAt(panel, testInfo, 'host-stats-stop')
  }
})

// A follow-up that failed keeps the reason on its row: two lines at most, the whole text on hover, no sideways scroll. For looking at.
test('a failed follow-up on the Reminders page shows its reason in two lines', async ({ page }, testInfo) => {
  const why = 'The run did not finish: ' + 'the model kept writing the same file and the loop stopped it; '.repeat(5).trim()
  const followUps = { items: [{ id: 'fu-9', workspace: 'workspace-1', task: 'Check that the nightly report arrived', due_at: new Date(NOW.getTime() - 3_600_000).toISOString(), finished_at: new Date(NOW.getTime() - 3_500_000).toISOString(), status: 'failed', note: why }] }
  await page.clock.setFixedTime(NOW)
  await mockAdminApi(page, { answers: { '/reminders': { open: [], recent: [] }, '/followups': followUps } })
  await page.goto('reminders')
  const row = page.locator('[data-test="followup-row"]')
  await expect(row.getByText('Check that the nightly report arrived')).toBeVisible()
  const note = row.locator('[data-test="followup-note"]')
  await expect(note).toHaveAttribute('title', why)
  expect((await note.boundingBox())!.height).toBeLessThan(60)
  await expectNoSidewaysScroll(page)
  await lookAt(row, testInfo, 'reminders-followup-failed')
})
