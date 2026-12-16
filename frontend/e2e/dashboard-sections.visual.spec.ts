import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'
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

async function open(page: import('@playwright/test').Page, layout: DashboardLayout = LAYOUT) {
  await mockAdminApi(page, { answers: { '/dashboard': layout, '/panels': PANELS } })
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
// The spacing comes from the server with the board, and every later edit keeps it.
test('a board read with roomy spacing shows it, and an unrelated edit saves it again', async ({ page }) => {
  const saves = await open(page, { boards: [{ ...LAYOUT.boards[0]!, spacing: 'roomy' }] })
  await expect(page.locator('[data-test="dashboard-grid"]')).toHaveAttribute('data-spacing', 'roomy')
  const [a, b] = await Promise.all(['garden', 'weather'].map(async (id) => (await page.locator(`[data-test="card-panel-${id}"]`).boundingBox())!))
  if (page.viewportSize()!.width >= 768) expect(b!.x - (a!.x + a!.width)).toBeGreaterThan(24) // 1.75 rem, not the normal 1 rem
  await page.locator('[data-test="arrange"]').click()
  await page.locator('[data-section="outside"] [data-test="section-name"]').fill('Garden')
  await page.locator('[data-section="outside"] [data-test="section-name"]').press('Tab')
  await expect.poll(() => saves.length).toBe(1)
  expect(saves[0]!.boards[0]!.spacing).toBe('roomy')
})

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

// A mouse drag in steps (the drag starts after a few pixels and follows the pointer).
async function dragTo(page: Page, from: Locator, to: Locator, where: (box: { x: number; y: number; width: number; height: number }) => [number, number], hold?: () => Promise<void>) {
  // The grip goes to the middle of the window: at an edge the drag scrolls the page by itself, and the target box would be stale. A smooth scroll
  // may still be running, so it is measured once it has stopped moving.
  await from.evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
  let box = (await from.boundingBox())!
  for (let i = 0; i < 20; i++) {
    await page.waitForTimeout(50)
    const now = (await from.boundingBox())!
    if (now.y === box.y) break
    box = now
  }
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 + 12, box.y + box.height / 2 + 12, { steps: 3 })
  const [x, y] = where((await to.boundingBox())!)
  await page.mouse.move(x, y, { steps: 14 })
  if (hold) await hold()
  await page.mouse.up()
}

test('dragging a card by its grip shows one line where it will land, and a drop saves the place', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'the phone has its own touch test below')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  // Nothing is drawn at rest: no drop boxes, no line, no tint, no chip.
  await expect(page.locator('.dash-column--target, .dash-cell--line-before, .dash-cell--line-after, [data-test="drag-chip"], .dash-drop')).toHaveCount(0)
  // Fuel goes under Garden: the pointer below Garden's middle, in Garden's column.
  await dragTo(page, page.locator('[data-test="card-panel-fuel"] [data-drag-grip]'), page.locator('[data-test="card-panel-garden"]'), (b) => [b.x + b.width / 2, b.y + b.height - 10], async () => {
    await expect(page.locator('[data-test="drag-chip"]')).toContainText('Cheapest fuel')
    await expect(page.locator('.dash-column--target')).toHaveCount(1)
    await expect(page.locator('.dash-cell--line-after')).toHaveCount(1)
    await expect(page.locator('.dash-cell--line-after')).toHaveAttribute('data-card-id', 'panel-garden')
  })
  await expect.poll(() => saves.length).toBe(1)
  expect(place(saves, 'panel-fuel')).toEqual(['outside', 0])
  expect(saves[0]!.boards[0]!.cards.filter((c) => c.section === 'outside' && c.column === 0).map((c) => c.id)).toEqual(['panel-garden', 'panel-fuel'])
  await expect(page.locator('[data-test="move-announcement"]')).toContainText('Cheapest fuel moved to Outside, column 1, position 2')
  const garden = (await page.locator('[data-test="card-panel-garden"]').boundingBox())!
  const fuel = (await page.locator('[data-test="card-panel-fuel"]').boundingBox())!
  expect(fuel.x).toBe(garden.x)
  expect(fuel.y).toBeGreaterThan(garden.y + garden.height - 1)
  // The pointer in the upper half of a card goes before it, even in another section.
  await dragTo(page, page.locator('[data-test="card-panel-today"] [data-drag-grip]'), page.locator('[data-test="card-panel-garden"]'), (b) => [b.x + b.width / 2, b.y + 10], async () => {
    await expect(page.locator('.dash-cell--line-before')).toHaveAttribute('data-card-id', 'panel-garden')
  })
  await expect.poll(() => saves.length).toBe(2)
  expect(saves[1]!.boards[0]!.cards.filter((c) => c.section === 'outside' && c.column === 0).map((c) => c.id)).toEqual(['panel-today', 'panel-garden', 'panel-fuel'])
  await lookAt(page, info, 'dashboard-sections-dragged', true)
})

test('Escape in the middle of a drag drops nothing', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a mouse drag')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await dragTo(page, page.locator('[data-test="card-panel-fuel"] [data-drag-grip]'), page.locator('[data-test="card-panel-garden"]'), (b) => [b.x + 40, b.y + 10], async () => {
    await expect(page.locator('[data-test="drag-chip"]')).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.locator('[data-test="drag-chip"]')).toHaveCount(0)
  })
  await page.waitForTimeout(300)
  expect(saves).toHaveLength(0)
})

// A finger: Chromium turns these touch events into pointer events on the grip. The page is one long column on a phone, so the drag scrolls it near the edges.
test('on a phone a finger drags a card by its grip, scrolls the page near the edge, and drops it; the page still scrolls from anywhere else', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'a phone')
  const client = await page.context().newCDPSession(page)
  await client.send('Emulation.setTouchEmulationEnabled', { enabled: true })
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  const swipe = async (x: number, y0: number, y1: number) => {
    await client.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y: y0 }] })
    for (let i = 1; i <= 8; i++) await client.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: y0 + ((y1 - y0) * i) / 8 }] })
    await client.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  }
  // Away from a grip a swipe scrolls the page.
  const before = await page.evaluate(() => window.scrollY)
  await swipe(200, 600, 300)
  await expect.poll(() => page.evaluate(() => window.scrollY)).toBeGreaterThan(before + 100)
  // Fuel's grip, near the bottom: bring it on screen, take hold, drag to the top edge and wait for the page to scroll up.
  const grip = page.locator('[data-test="card-panel-fuel"] [data-drag-grip]')
  await grip.scrollIntoViewIfNeeded()
  const g = (await grip.boundingBox())!
  const x = g.x + g.width / 2
  await client.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: [{ x, y: g.y + g.height / 2 }] })
  for (let i = 1; i <= 6; i++) await client.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: g.y + g.height / 2 - (i * (g.y - 20)) / 6 }] })
  await expect(page.locator('[data-test="drag-chip"]')).toBeVisible()
  const dragged = await page.evaluate(() => window.scrollY)
  await expect.poll(() => page.evaluate(() => window.scrollY), { timeout: 8000 }).toBeLessThan(dragged - 200)
  await expect.poll(() => page.evaluate(() => window.scrollY), { timeout: 15000 }).toBe(0)
  const garden = (await page.locator('[data-test="card-panel-garden"]').boundingBox())!
  await client.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: garden.y + 10 }] })
  await expect(page.locator('.dash-cell--line-before')).toHaveAttribute('data-card-id', 'panel-garden')
  await client.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await expect.poll(() => saves.length).toBe(1)
  expect(saves[0]!.boards[0]!.cards.filter((c) => c.section === 'outside' && c.column === 0).map((c) => c.id)).toEqual(['panel-fuel', 'panel-garden'])
  await expectNoSidewaysScroll(page)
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
  await expect(page.locator('[data-test="divider-readout"]')).toHaveText('5 | 7')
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
  // The arrow keys on a card's grip put it in the new section (the keyboard way): right moves it to the column after, across sections.
  const grip = page.locator('[data-test="card-panel-today"] [data-test="card-grip"]')
  for (let i = 0; i < 6 && place(saves, 'panel-today')?.[0] !== added.id; i++) {
    const before = saves.length
    await grip.press('ArrowRight')
    await expect.poll(() => saves.length).toBe(before + 1)
  }
  expect(place(saves, 'panel-today')).toEqual([added.id, 0])
  // Removing a section hands its cards to the section before it.
  await page.locator('[data-section="' + added.id + '"] [data-test="section-menu"]').click()
  await page.locator('[data-test="section-remove"]').click()
  const removedAt = saves.length - 1
  await expect.poll(() => saves[saves.length - 1]!.boards[0]!.sections!.length).toBe(2)
  expect(saves[saves.length - 1]!.boards[0]!.sections!.map((s) => s.id)).toEqual(['outside', 'day'])
  expect(removedAt).toBeGreaterThan(1)
  expect(place(saves, 'panel-today')).toEqual(['day', 1])
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'dashboard-sections-edit', true)
})

// The − and + buttons in a card's header step it through four heights (Compact caps its body, Extra tall raises the minimum), on a phone as much as on a wide screen (the tall rule once sat in a
// desktop-only media query). The card is edited on its own from its pencil, without editing the board, and Done gives focus back to the pencil.
test('the pencil edits one card: + and − step it through Compact, Normal, Tall and Extra tall on every screen width, and Done ends it', async ({ page }, info) => {
  const saves = await open(page)
  const garden = page.locator('[data-test="card-panel-garden"]')
  const height = async () => (await garden.boundingBox())!.height
  await expect(garden.locator('[data-test="card-open"]')).toHaveAttribute('href', /panels/)
  // The title is the only way to the card's page: on a phone it is a full touch target, as the arrow it replaced was.
  if (info.project.name !== 'desktop') {
    await expectTapArea(garden.locator('[data-test="card-open"]'))
    await expectTapArea(garden.locator('[data-test="card-edit"]'))
  }
  await garden.locator('[data-test="card-edit"]').click()
  await expect(garden.locator('[data-test="card-controls"]')).toBeVisible()
  // Measured once the card is edited: its header holds more buttons, which may wrap on a phone.
  const normal = await height()
  await expect(page.locator('[data-test="card-controls"]')).toHaveCount(1) // only this card
  await expect(page.locator('[data-test="dashboard-toolbar"]')).toHaveCount(0)
  await lookAt(page, info, 'dashboard-card-edit', true)
  await garden.locator('[data-test="card-taller"]').click()
  await expect.poll(height).toBeGreaterThan(normal + 40)
  expect(saves[saves.length - 1]!.boards[0]!.cards.find((c) => c.id === 'panel-garden')!.rows).toBe(2)
  // A step further is Extra tall, taller again; then back down past Normal to Compact, whose body is capped (it scrolls) while its header controls stay in view.
  const tall = await height()
  await garden.locator('[data-test="card-taller"]').click()
  await expect.poll(height).toBeGreaterThan(tall + 40)
  await expect(garden.locator('[data-test="card-taller"]')).toBeDisabled()
  expect(saves[saves.length - 1]!.boards[0]!.cards.find((c) => c.id === 'panel-garden')!.rows).toBe(3)
  await garden.locator('[data-test="card-shorter"]').click()
  await garden.locator('[data-test="card-shorter"]').click()
  await expect.poll(height).toBeLessThanOrEqual(normal)
  await garden.locator('[data-test="card-shorter"]').click()
  await expect(garden.locator('[data-test="card-height"]')).toHaveText('Compact')
  await expect(garden.locator('[data-test="card-shorter"]')).toBeDisabled()
  expect(saves[saves.length - 1]!.boards[0]!.cards.find((c) => c.id === 'panel-garden')!.rows).toBe(-1)
  expect((await garden.locator('[data-test="card-body"]').boundingBox())!.height).toBeLessThanOrEqual(12 * 16 + 1)
  await expect(garden.locator('[data-test="card-done"]')).toBeInViewport()
  await expect(garden.locator('[data-test="card-grip"]')).toBeInViewport()
  await garden.locator('[data-test="card-taller"]').click()
  await expect(garden.locator('[data-test="card-height"]')).toHaveText('Normal')
  await expectNoSidewaysScroll(page)
  await garden.locator('[data-test="card-done"]').click()
  await expect(garden.locator('[data-test="card-controls"]')).toHaveCount(0)
  await expect(garden.locator('[data-test="card-edit"]')).toBeFocused()
})

// A card moved with the keys is kept in view, below the sticky page header.
test('moving a card with the grip keys keeps it in view below the header', async ({ page }) => {
  await open(page)
  await page.locator('[data-test="arrange"]').click()
  const today = page.locator('[data-test="card-panel-today"]')
  await today.locator('[data-test="card-grip"]').press('ArrowLeft')
  await today.locator('[data-test="card-grip"]').press('ArrowUp')
  await expect(today.locator('[data-test="card-grip"]')).toBeFocused()
  const headerEl = page.locator('header').first()
  await expect(headerEl).toHaveCSS('position', 'sticky')
  const header = (await headerEl.boundingBox())!
  expect(header.height).toBeGreaterThan(40)
  expect(header.height).toBeLessThan(60)
  await expect.poll(async () => (await today.boundingBox())!.y).toBeGreaterThanOrEqual(header.y + header.height - 1)
  await expect.poll(async () => (await today.boundingBox())!.y).toBeLessThan(page.viewportSize()!.height)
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
