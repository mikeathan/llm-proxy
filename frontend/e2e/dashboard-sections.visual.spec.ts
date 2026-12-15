import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'
import type { DashboardLayout } from '../src/types/dashboard'

// A board is sections of columns of cards (plan dashboard-cards-redesign P4, ADR-0144). The data is invented in the shape of the owner's Garden, Weather, Fuel and
// Today panels. Real layout and real drag events, so happy-dom cannot stand in.
const at = '2026-12-15T17:00:00Z'
const panel = (id: string, title: string, pieces: unknown[]) => ({ id, title, every: 3600, fetched_at: at, pieces })
const DATA: Record<string, unknown> = {
  garden: panel('garden', 'Garden', [{ kind: 'status', title: 'Frost tonight?', value: 'no', ok: true }, { kind: 'number', title: 'Soil moisture', number: 41, unit: '%' }, { kind: 'list', title: 'To water', items: [{ label: 'Tomatoes', value: 'today' }, { label: 'Beans', value: 'Friday' }] }]),
  weather: panel('weather', 'Weather', [{ kind: 'number', title: 'Temperature now', number: 13.4, unit: '°C' }, { kind: 'number', title: 'Rain chance now', number: 5, unit: '%' }, { kind: 'status', title: 'Conditions', value: 'cloudy', ok: true }]),
  fuel: panel('fuel', 'Cheapest fuel', [{ kind: 'status', title: 'Prices fresh?', value: 'fresh', ok: true }, { kind: 'number', title: 'Stations listed', number: 100, unit: 'stations' }]),
  today: panel('today', 'Today', [{ kind: 'list', title: 'On today', items: [{ label: 'Dentist', value: '09:30' }, { label: 'School run', value: '15:10' }] }]),
}
const defOf = (id: string, title: string) => ({ id, title, pieces: [{ kind: 'text', title: 'x', tool: 'source__x', path: 'p' }] })
const PANELS = { enabled: true, panels: [defOf('garden', 'Garden'), defOf('weather', 'Weather'), defOf('fuel', 'Cheapest fuel'), defOf('today', 'Today')], tools: [] }
const LAYOUT: DashboardLayout = {
  boards: [{
    id: 'home', name: 'Home',
    sections: [{ id: 'outside', name: 'Outside', columns: [6, 6] }, { id: 'day', name: 'My day', columns: [6, 6] }],
    cards: [
      { id: 'panel-garden', cols: 6, rows: 1, section: 'outside', column: 0 },
      { id: 'panel-weather', cols: 6, rows: 1, section: 'outside', column: 1 },
      { id: 'panel-fuel', cols: 6, rows: 1, section: 'day', column: 1 },
      { id: 'panel-today', cols: 6, rows: 1, section: 'day', column: 0 },
    ],
  }],
}

async function open(page: import('@playwright/test').Page) {
  await mockAdminApi(page, { answers: { '/dashboard': LAYOUT, '/panels': PANELS } })
  await page.route('**/panels/data?id=*', (route) => route.fulfill({ json: DATA[new URL(route.request().url()).searchParams.get('id') ?? ''] }))
  const saves: DashboardLayout[] = []
  await page.route('**/admin/api/dashboard', async (route) => {
    if (route.request().method() === 'PUT') {
      saves.push(route.request().postDataJSON())
      await route.fulfill({ json: route.request().postDataJSON() })
    } else await route.fallback()
  })
  await page.goto('')
  for (const id of ['garden', 'weather', 'fuel', 'today']) await expect(page.locator(`[data-test="card-panel-${id}"] [data-test="panel-card"]`)).toHaveAttribute('data-state', 'ready')
  return saves
}
const place = (saves: DashboardLayout[], id: string) => {
  const c = saves[saves.length - 1]!.boards[0]!.cards.find((x) => x.id === id)!
  return [c.section, c.column]
}

test('sections read as titled rows of columns, cards in their columns, and nothing scrolls sideways', async ({ page }, info) => {
  await open(page)
  await expect(page.locator('[data-test="section-title"]')).toHaveText(['Outside', 'My day'])
  const box = async (id: string) => (await page.locator(`[data-test="card-panel-${id}"]`).boundingBox())!
  const [garden, weather, today, fuel] = await Promise.all(['garden', 'weather', 'today', 'fuel'].map(box))
  if (info.project.name === 'desktop') {
    expect(garden.y).toBe(weather.y)
    expect(garden.x).toBeLessThan(weather.x)
    expect(today.y).toBe(fuel.y)
    expect(today.y).toBeGreaterThan(garden.y + garden.height - 1) // the second section is below the first
  } else {
    expect(garden.x).toBe(weather.x) // a phone reads one card after another
    expect(weather.y).toBeGreaterThan(garden.y)
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-sections-read', true)
})

test('dragging a card by its grip onto a column moves it there and saves the place', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'there is no grip on a phone; Move to does the same')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await expect(page.locator('[data-test="drop-zone"]')).toHaveCount(4)
  // Fuel goes under Garden: onto Garden's column.
  await page.locator('[data-test="card-panel-fuel"] [data-drag-grip]').dragTo(page.locator('[data-section-column="outside|0"] [data-test="drop-zone"]'))
  await expect.poll(() => saves.length).toBe(1)
  expect(place(saves, 'panel-fuel')).toEqual(['outside', 0])
  const order = saves[0]!.boards[0]!.cards.filter((c) => c.section === 'outside' && c.column === 0).map((c) => c.id)
  expect(order).toEqual(['panel-garden', 'panel-fuel'])
  const garden = (await page.locator('[data-test="card-panel-garden"]').boundingBox())!
  const fuel = (await page.locator('[data-test="card-panel-fuel"]').boundingBox())!
  expect(fuel.x).toBe(garden.x)
  expect(fuel.y).toBeGreaterThan(garden.y + garden.height - 1)
  // Onto a card goes before it, even in another section.
  await page.locator('[data-test="card-panel-today"] [data-drag-grip]').dragTo(page.locator('[data-test="card-panel-garden"]'))
  await expect.poll(() => saves.length).toBe(2)
  expect(saves[1]!.boards[0]!.cards.filter((c) => c.section === 'outside' && c.column === 0).map((c) => c.id)).toEqual(['panel-today', 'panel-garden', 'panel-fuel'])
  await lookAt(page, info, 'dashboard-sections-dragged', true)
})

test('a divider resizes the columns on the grid of twelve, with the mouse or the arrow keys', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'the columns stack on a phone')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  const divider = page.locator('[data-section="outside"] [role="separator"]')
  await expect(divider).toHaveAttribute('aria-valuenow', '6')
  await divider.focus()
  await page.keyboard.press('ArrowRight')
  await expect.poll(() => saves.length).toBe(1)
  expect(saves[0]!.boards[0]!.sections![0]!.columns).toEqual([7, 5])
  // A drag snaps to whole grid columns, and never leaves a column under three.
  const grip = (await divider.boundingBox())!
  const track = (await page.locator('[data-section="outside"] .dash-columns').boundingBox())!
  const unit = track.width / 12
  await page.mouse.move(grip.x + grip.width / 2, grip.y + 40)
  await page.mouse.down()
  await page.mouse.move(grip.x + grip.width / 2 - unit * 2.2, grip.y + 40, { steps: 6 })
  await page.mouse.up()
  await expect.poll(() => saves.length).toBe(2)
  expect(saves[1]!.boards[0]!.sections![0]!.columns).toEqual([5, 7])
  await page.mouse.move(grip.x, grip.y + 40)
})

test('a section is added, named, given columns, moved and removed from its header; its cards stay in the section next to it', async ({ page }, info) => {
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await page.locator('[data-test="add-section"]').click()
  await expect.poll(() => saves.length).toBe(1)
  const added = saves[0]!.boards[0]!.sections![2]!
  await page.locator('[data-section="' + added.id + '"] [data-test="section-name"]').fill('Later')
  await page.locator('[data-section="' + added.id + '"] [data-test="section-name"]').press('Tab')
  await expect.poll(() => saves.length).toBe(2)
  expect(saves[1]!.boards[0]!.sections![2]!.name).toBe('Later')
  // Move to puts a card in the new section (the keyboard and phone way).
  await page.locator('[data-test="card-panel-today"] [data-test="card-inspect"]').click()
  await page.locator('[data-test="card-inspector"] [data-test="card-move-to"]').selectOption(`${added.id}|0`)
  await expect.poll(() => saves.length).toBe(3)
  expect(place(saves, 'panel-today')).toEqual([added.id, 0])
  // Removing a section hands its cards to the section before it.
  await page.locator('[data-section="' + added.id + '"] [data-test="section-remove"]').click()
  await expect.poll(() => saves.length).toBe(4)
  expect(saves[3]!.boards[0]!.sections!.map((s) => s.id)).toEqual(['outside', 'day'])
  expect(place(saves, 'panel-today')).toEqual(['day', 1])
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-sections-edit', true)
})

// The Normal / Tall buttons: Tall makes a card taller and Normal puts it back, on a phone as much as on a wide screen (the tall rule once sat in a desktop-only media query).
test('Tall makes a card taller and Normal puts it back, on every screen width; the card stays in view above the inspector', async ({ page }, info) => {
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  const garden = page.locator('[data-test="card-panel-garden"]')
  const dock = page.locator('[data-test="card-inspector"]')
  const height = async () => (await garden.boundingBox())!.height
  const normal = await height()
  await garden.locator('[data-test="card-inspect"]').click()
  await expect(dock).toBeVisible()
  // The card keeps its width and place while it is edited: the dock is outside the board and sits below the card's top.
  const bar = (await dock.boundingBox())!
  const board = (await page.locator('[data-test="dashboard-grid"]').boundingBox())!
  if (info.project.name === 'desktop') expect(bar.x).toBeGreaterThanOrEqual(Math.round(board.x) - 1) // under the board, not the sidebar; a phone has no sidebar
  await expect.poll(async () => (await garden.boundingBox())!.y).toBeLessThan(bar.y - 60)
  await dock.locator('[aria-label="Height of Garden"] button', { hasText: 'Tall' }).click()
  await expect.poll(height).toBeGreaterThan(normal + 40)
  expect(saves[saves.length - 1]!.boards[0]!.cards.find((c) => c.id === 'panel-garden')!.rows).toBe(2)
  await dock.locator('[aria-label="Height of Garden"] button', { hasText: 'Normal' }).click()
  await expect.poll(height).toBeLessThanOrEqual(normal)
  await dock.locator('[data-test="inspector-done"]').click()
  await expect(dock).toBeHidden()
  await expect(garden.locator('[data-test="card-inspect"]')).toBeFocused()
})

// A phone's dock covers most of the screen: after a move the card must still be in the part that is left.
test('moving a card with the dock open keeps the card above the dock', async ({ page }) => {
  await open(page)
  await page.locator('[data-test="arrange"]').click()
  const today = page.locator('[data-test="card-panel-today"]')
  await today.locator('[data-test="card-inspect"]').click()
  const dock = page.locator('[data-test="card-inspector"]')
  const bar = (await dock.boundingBox())!
  await dock.locator('[data-test="card-move-to"]').selectOption('outside|0')
  await expect.poll(async () => (await today.boundingBox())!.y).toBeLessThan(bar.y - 60)
  await dock.locator('[data-move="earlier"]').click()
  await expect.poll(async () => (await today.boundingBox())!.y).toBeLessThan(bar.y - 60)
  // ...and it is not scrolled under the sticky page header either.
  const headerEl = page.locator('header').first()
  await expect(headerEl).toHaveCSS('position', 'sticky')
  const header = (await headerEl.boundingBox())!
  expect(header.height).toBeGreaterThan(40)
  expect(header.height).toBeLessThan(60)
  await expect.poll(async () => (await today.boundingBox())!.y).toBeGreaterThanOrEqual(header.y + header.height - 1)
})

// A part's remove cross is hidden at rest where there is a pointer, and shown when its part is hovered or the cross is focused.
test('a part\'s remove cross shows on hover, not at rest', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a phone has no pointer')
  await open(page)
  await page.locator('[data-test="arrange"]').click()
  const piece = page.locator('[data-test="card-panel-garden"] [data-test="panel-piece"]').first()
  const cross = piece.locator('[data-test="piece-remove"]')
  await expect(cross).toHaveCSS('opacity', '0')
  await piece.hover()
  await expect(cross).toHaveCSS('opacity', '1')
})

// A picture file pinned to Home draws as a picture that fits its card, on every width.
test('an image card draws the workspace picture and fits its card', async ({ page }) => {
  const PNG = Buffer.from('iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8Dwn4EIwDiqkL4KAEBeBBF+SmPbAAAAAElFTkSuQmCC', 'base64')
  await mockAdminApi(page, { answers: { '/dashboard': { boards: [{ id: 'home', name: 'Home', sections: [{ id: 'a', name: '', columns: [12] }], cards: [{ id: 'canvas-door1', cols: 6, rows: 1, section: 'a', column: 0, canvas: { kind: 'image', title: 'door.png', workspace: 'assistant', path: 'snaps/door.png' } }] }] } } })
  await page.route('**/files/snaps/door.png?raw=1*', (route) => route.fulfill({ body: PNG, contentType: 'image/png' }))
  await page.goto('')
  const img = page.locator('[data-test="card-canvas-door1"] [data-test="canvas-image"]')
  await expect(img).toBeVisible()
  await expect.poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  const card = (await page.locator('[data-test="card-canvas-door1"]').boundingBox())!
  expect((await img.boundingBox())!.width).toBeLessThanOrEqual(card.width)
  await expectNoSidewaysScroll(page)
})

// A panel part of kind image draws from its data address and fits the card.
test('a panel image part draws the picture the server sent as a data address', async ({ page }) => {
  const data = 'data:image/png;base64,iVBORw0KGgoAAAANSUhEUgAAAAoAAAAKCAYAAACNMs+9AAAAFUlEQVR42mP8z8Dwn4EIwDiqkL4KAEBeBBF+SmPbAAAAAElFTkSuQmCC'
  await mockAdminApi(page, { answers: { '/dashboard': { boards: [{ id: 'home', name: 'Home', sections: [{ id: 'a', name: '', columns: [12] }], cards: [{ id: 'panel-cam', cols: 6, rows: 1, section: 'a', column: 0 }] }] }, '/panels': { enabled: true, panels: [defOf('cam', 'Front door')], tools: [] } } })
  await page.route('**/panels/data?id=*', (route) => route.fulfill({ json: panel('cam', 'Front door', [{ kind: 'image', title: 'Snapshot', image: data }]) }))
  await page.goto('')
  const img = page.locator('[data-test="card-panel-cam"] [data-test="piece-image"]')
  await expect(img).toBeVisible()
  await expect.poll(() => img.evaluate((el) => (el as HTMLImageElement).naturalWidth)).toBeGreaterThan(0)
  await expectNoSidewaysScroll(page)
})
