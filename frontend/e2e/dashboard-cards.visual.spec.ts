import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// The cards redesign (plan dashboard-cards-redesign): a panel card reads readings first, in even rows, tables stop at eight rows with Show all, and a
// missing cell is a dash. The data is invented in the shape of the owner's Weather and Fuel panels.
const hours = Array.from({ length: 8 }, (_, i) => [`15 Dec, ${17 + i}:00`, 'cloudy', String(13.4 - i * 0.28), String(5 + i), String(15.732 + i)])
const stations = Array.from({ length: 30 }, (_, i) => [`Station ${i + 1}`, `S${i} 0RS`, String(327 + i * 90), String(150 - (i % 4)), String(169 + i), i % 5 === 0 ? '' : String(185 - i)])
const WEATHER = {
  id: 'weather', title: 'Weather', every: 21600, fetched_at: '2026-12-15T17:00:00Z',
  pieces: [
    { kind: 'status', title: 'Conditions', value: 'cloudy', ok: true },
    { kind: 'number', title: 'Temperature now', number: 13.4, unit: '°C' },
    { kind: 'number', title: 'Rain chance now', number: 5, unit: '%' },
    { kind: 'number', title: 'Today high', number: 13.67, unit: '°C' },
    { kind: 'number', title: 'Today low', number: 8.21, unit: '°C' },
    { kind: 'chart', title: 'Next 8 hours - temperature', unit: '°C', points: hours.map((r, i) => ({ x: new Date(Date.UTC(2026, 11, 15, 17 + i)).toISOString(), y: Number(r[2]) })) },
    { kind: 'table', title: 'Hour by hour', columns: ['Time', 'Conditions', 'Temp (°C)', 'Rain (%)', 'Wind (km/h)'], rows: hours,
      keys: hours.map((r) => [null, null, Number(r[2]), Number(r[3]), Number(r[4])]) },
  ],
}
const FUEL = {
  id: 'fuel', title: 'Cheapest fuel', every: 86400, fetched_at: '2026-12-15T17:00:00Z',
  pieces: [
    { kind: 'table', title: 'Closest first', columns: ['Station', 'Postcode', 'Distance (m)', 'E10', 'E5', 'B7'], rows: stations,
      keys: stations.map((r) => [null, null, Number(r[2]), Number(r[3]), Number(r[4]), r[5] === '' ? null : Number(r[5])]) },
    { kind: 'status', title: 'Prices fresh?', value: 'fresh', ok: true },
    { kind: 'number', title: 'Stations listed', number: 100, unit: 'stations' },
  ],
}
const savedPiece = (kind: string, title: string) => ({ kind, title, tool: 'source__x', path: 'p' })
const FUEL_DEF = { id: 'fuel', title: 'Cheapest fuel', every: 86400, pieces: [savedPiece('table', 'Closest first'), savedPiece('status', 'Prices fresh?'), savedPiece('number', 'Stations listed')] }
const PANELS = { enabled: true, panels: [{ id: 'weather', title: 'Weather', pieces: [] }, FUEL_DEF], tools: [] }

test('a weather and a fuel card read tidily: readings first and in even rows, a long table stops at eight rows', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    // One full-width column, so each card has the room it needs to show eight table rows (two cards with no sections would be dealt into two half-width columns).
    '/dashboard': { boards: [{ id: 'home', name: 'Home', sections: [{ id: 'main', name: '', columns: [12] }], cards: [{ id: 'panel-weather', cols: 8, rows: 1, section: 'main', column: 0 }, { id: 'panel-fuel', cols: 8, rows: 1, section: 'main', column: 0 }] }] },
    '/panels': PANELS,
  } })
  await page.route('**/panels/data?id=*', (route) => route.fulfill({ json: route.request().url().includes('id=weather') ? WEATHER : FUEL }))
  await page.goto('')
  const weather = page.locator('[data-test="card-panel-weather"]')
  const fuel = page.locator('[data-test="card-panel-fuel"]')
  await expect(weather.locator('[data-test="panel-card"]')).toHaveAttribute('data-state', 'ready')
  await expect(fuel.locator('[data-test="panel-card"]')).toHaveAttribute('data-state', 'ready')
  // Five readings sit in at most two rows, none alone on its own line.
  const tops = await weather.locator('[data-kind="number"], [data-kind="status"]').evaluateAll((els) => els.map((e) => Math.round(e.getBoundingClientRect().top)))
  const rows = [...new Set(tops)].length
  expect(rows).toBeLessThanOrEqual(info.project.name === 'desktop' ? 2 : 3)
  if (info.project.name === 'desktop') expect(tops.filter((t) => t === Math.max(...tops))).not.toHaveLength(1)
  // The fuel readings come before its table, and the table stops at eight rows until Show all.
  const kinds = await fuel.locator('[data-test="panel-piece"]').evaluateAll((els) => els.map((e) => e.getAttribute('data-kind')))
  expect(kinds).toEqual(['status', 'number', 'table'])
  await expect(fuel.locator('tbody tr')).toHaveCount(8)
  await expect(fuel.locator('[data-test="table-more"]')).toHaveText('Show all 30')
  await expect(weather.locator('tbody td').nth(3)).toHaveText('5')
  await expect(weather.locator('tbody td').nth(4)).toHaveText('15.73')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-cards-p1', true)
  await fuel.locator('[data-test="table-more"]').click()
  await expect(fuel.locator('tbody tr')).toHaveCount(30)
})

test('picking from a panel\'s list reads it with that option and the browser remembers it', async ({ page }, info) => {
  const rooms = ['Bathroom', 'Kitchen', 'The bedroom at the back of the house']
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-air', cols: 4, rows: 1 }] }] },
    '/panels': { enabled: true, panels: [{ id: 'air', title: 'Air', pieces: [] }], tools: [] },
  } })
  await page.route('**/panels/data?id=*', (route) => {
    const [room = 0, period = 0] = (new URL(route.request().url()).searchParams.get('pick') ?? '').split(',').map(Number)
    return route.fulfill({ json: {
      id: 'air', title: 'Air', every: 60, fetched_at: new Date().toISOString(), pieces: [{ kind: 'number', title: 'Humidity', number: 40 + room * 10 + period, unit: '%' }],
      choices: [{ label: 'Room', options: rooms, at: room }, { label: 'Period', options: ['Today', 'This week'], at: period }],
    } })
  })
  await page.goto('')
  const card = page.locator('[data-test="card-panel-air"]')
  await expect(card).toContainText('40')
  await card.getByLabel('Room').selectOption('Kitchen')
  await expect(card).toContainText('50')
  await card.getByLabel('Period').selectOption('This week')
  await expect(card).toContainText('51')
  await page.reload()
  await expect(card).toContainText('51')
  await expect(card.getByLabel('Room')).toHaveValue('Kitchen')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-cards-choices', true)
})

test('Edit shows one small x on each part of a card; pressing it saves the panel without that part', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-fuel', cols: 8, rows: 1 }] }] },
    '/panels': PANELS,
  } })
  await page.route('**/panels/data?id=*', (route) => route.fulfill({ json: FUEL }))
  let saved: { pieces: { title: string }[] } | null = null
  await page.route('**/admin/api/panels', async (route) => {
    if (route.request().method() === 'PUT') { saved = route.request().postDataJSON(); await route.fulfill({ json: FUEL_DEF }) } else await route.fallback()
  })
  await page.goto('')
  const card = page.locator('[data-test="card-panel-fuel"]')
  await expect(card.locator('[data-test="panel-card"]')).toHaveAttribute('data-state', 'ready')
  // Outside Edit the card shows no control for it.
  await expect(card.locator('[data-test="piece-remove"]')).toHaveCount(0)
  await page.locator('[data-test="arrange"]').click()
  await expect(card.locator('[data-test="piece-remove"]')).toHaveCount(3)
  await card.locator('[data-test="panel-piece"][data-kind="status"]').hover()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-cards-p2', true)
  await card.getByRole('button', { name: 'Remove Prices fresh?' }).click()
  await expect.poll(() => saved?.pieces.map((p) => p.title)).toEqual(['Closest first', 'Stations listed'])
})

test('a chart has an axis with units, time labels, its end dot on the line, and reads a point on hover', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-weather', cols: 8, rows: 1 }] }] },
    '/panels': PANELS,
  } })
  await page.route('**/panels/data?id=*', (route) => route.fulfill({ json: WEATHER }))
  await page.goto('')
  const plot = page.locator('[data-test="chart-plot"]')
  await expect(plot).toBeVisible()
  await expect(page.locator('[data-test="chart-tick"]').first()).toContainText('°C')
  await expect(page.locator('[data-test="chart-x-label"]')).toHaveCount(3)
  await expect(page.locator('[data-test="chart-summary"]')).toHaveCount(0)
  // The end dot is inside the plot, on its right edge, and where the line ends: the last point of the line is the plot's right edge at the same height.
  const box = (await plot.boundingBox())!
  const dot = (await page.locator('[data-test="chart-last"]').boundingBox())!
  const cx = dot.x + dot.width / 2
  const cy = dot.y + dot.height / 2
  expect(Math.abs(cx - (box.x + box.width))).toBeLessThan(2)
  expect(cy).toBeGreaterThan(box.y)
  expect(cy).toBeLessThan(box.y + box.height)
  const end = await plot.locator('polyline').evaluate((el) => {
    const pts = (el.getAttribute('points') ?? '').trim().split(' ')
    return Number(pts[pts.length - 1]!.split(',')[1]) / 100
  })
  expect(Math.abs(cy - (box.y + end * box.height))).toBeLessThan(2)
  await plot.hover({ position: { x: box.width / 2, y: box.height / 2 } })
  await expect(page.locator('[data-test="chart-tip"]')).toContainText('°C')
  // Near the right edge the tooltip opens to the left of the crosshair and stays inside the card.
  await plot.hover({ position: { x: box.width * 0.95, y: box.height / 2 } })
  const tip = (await page.locator('[data-test="chart-tip"]').boundingBox())!
  const card = (await page.locator('[data-test="card-panel-weather"]').boundingBox())!
  expect(tip.x + tip.width).toBeLessThanOrEqual(card.x + card.width)
  expect(tip.x).toBeGreaterThanOrEqual(card.x)
  // The gridlines recede: they are not the line's own colour.
  const colours = await plot.locator('svg line').evaluateAll((els) => els.map((e) => getComputedStyle(e).stroke))
  const lineColour = await plot.locator('polyline').evaluate((e) => getComputedStyle(e).stroke)
  expect(colours.every((c) => c !== lineColour)).toBe(true)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-cards-p3', true)
})
