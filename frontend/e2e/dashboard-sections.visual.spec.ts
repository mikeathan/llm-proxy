import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'
import type { DashboardLayout } from '../src/types/dashboard'

// A board is a grid of twelve whose sections are its tabs (ADR-0169). The board here was saved as sections of columns (ADR-0144), so every test also reads an old one. The data is invented in the shape of the owner's Garden, Weather, Fuel and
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
  await page.locator('[data-section="outside"] [data-test="tab-name"]').fill('Garden')
  await page.locator('[data-section="outside"] [data-test="tab-name"]').press('Tab')
  await expect.poll(() => saves.length).toBe(1)
  expect(saves[0]!.boards[0]!.spacing).toBe('roomy')
})

const last = (saves: DashboardLayout[]) => saves[saves.length - 1]!.boards[0]!
const cardIn = (saves: DashboardLayout[], id: string) => last(saves).cards.find((c) => c.id === id)!
const idsOf = (saves: DashboardLayout[], section: string) => last(saves).cards.filter((c) => c.section === section).map((c) => c.id)

test('an old board of sections reads as tabs: All shows each under its name with its cards where they were, and a tab shows its own', async ({ page }, info) => {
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
  const tab = page.locator('[data-test="card-tab"]', { hasText: 'My day' })
  if (info.project.name !== 'desktop') await expectTapArea(tab)
  await tab.click()
  await expect(page.locator('[data-card-id]')).toHaveCount(2)
  await expect(page.locator('[data-test="card-panel-garden"]')).toHaveCount(0)
  // The open tab is remembered in this browser.
  await page.reload()
  await expect(page.locator('[data-test="card-tab"][aria-current="page"]')).toContainText('My day')
  await expect(page.locator('[data-card-id]')).toHaveCount(2)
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

const LANDING = '[data-test="landing"]'
test('dragging a card shows where it will land while the others make room, and a drop saves the place once', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'the phone has its own touch test below')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await expect(page.locator(`${LANDING}, .dash-guides, .dash-cell--moving`)).toHaveCount(0) // nothing is drawn at rest
  const garden = page.locator('[data-card-id="panel-garden"]')
  // The grip goes to the top of Garden's column, so Fuel's own corner is above it: Fuel lands first and Garden moves down.
  await dragTo(page, page.locator('[data-test="card-panel-fuel"] [data-drag-grip]'), garden, (b) => [b.x + b.width - 140, b.y + 12], async () => {
    await expect(page.locator(`[data-section="outside"] ${LANDING}`)).toHaveCount(1)
    // Garden has made room: it sits below the place marked.
    await expect.poll(async () => { const spot = (await page.locator(LANDING).boundingBox())!; return (await garden.boundingBox())!.y - spot.y - spot.height }).toBeGreaterThan(0)
    expect(saves).toHaveLength(0)
    await lookAt(page, info, 'dashboard-drag', true)
  })
  await expect.poll(() => saves.length).toBe(1)
  expect(cardIn(saves, 'panel-fuel')).toMatchObject({ section: 'outside', x: 0 })
  await expect(page.locator('[data-test="move-announcement"]')).toContainText('Cheapest fuel moved to Outside, position 1')
  await expect.poll(async () => (await page.locator('[data-card-id="panel-fuel"]').boundingBox())!.y).toBeLessThan((await garden.boundingBox())!.y)
})

test('a card dropped on a tab moves to it, and Undo takes that back', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a mouse drag')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  const tab = page.locator('[data-test="card-tab"]', { hasText: 'My day' })
  await page.evaluate(() => window.scrollTo(0, 0))
  const g = (await page.locator('[data-test="card-panel-garden"] [data-drag-grip]').boundingBox())!
  const t = (await tab.boundingBox())!
  await page.mouse.move(g.x + 10, g.y + 10)
  await page.mouse.down()
  await page.mouse.move(t.x + t.width / 2, t.y + t.height / 2, { steps: 10 })
  await expect(tab).toHaveClass(/is-over/)
  await page.mouse.up()
  await expect.poll(() => saves.length).toBe(1)
  expect(idsOf(saves, 'day')).toContain('panel-garden')
  await page.locator('[data-test="undo"]').click()
  await expect.poll(() => saves.length).toBe(2)
  await expect(page.locator('[data-section="outside"] [data-card-id="panel-garden"]')).toBeVisible()
  await expect(page.locator('[data-test="undo"]')).toBeDisabled()
})

test('Escape in the middle of a drag drops nothing', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a mouse drag')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await dragTo(page, page.locator('[data-test="card-panel-fuel"] [data-drag-grip]'), page.locator('[data-test="card-panel-garden"]'), (b) => [b.x + 40, b.y + 10], async () => {
    await expect(page.locator(LANDING)).toBeVisible()
    await page.keyboard.press('Escape')
    await expect(page.locator(LANDING)).toHaveCount(0)
  })
  await page.waitForTimeout(300)
  expect(saves).toHaveLength(0)
})

test('a card is dragged by its corner to any width and height; its content scrolls when it is too small, and the menu fits it again', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'the corner is for the wide grid')
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  const garden = page.locator('[data-card-id="panel-garden"]')
  const before = (await garden.boundingBox())!
  const corner = (await garden.locator('[data-test="card-corner"]').boundingBox())!
  await page.mouse.move(corner.x + 14, corner.y + 14)
  await page.mouse.down()
  await page.mouse.move(corner.x - before.width / 3, corner.y - 110, { steps: 10 })
  await page.mouse.up()
  await expect.poll(() => saves.length).toBe(1)
  expect(cardIn(saves, 'panel-garden').cols).toBe(4)
  expect(cardIn(saves, 'panel-garden').h).toBeGreaterThanOrEqual(2)
  await expect.poll(async () => (await garden.boundingBox())!.height).toBeLessThan(before.height - 60)
  const body = garden.locator('[data-test="card-body"]').locator('xpath=..')
  expect(await body.evaluate((el) => el.scrollHeight > el.clientHeight)).toBe(true)
  await garden.locator('[data-test="card-more"]').click()
  await page.locator('[data-test="card-fit"]').click()
  await expect.poll(() => saves.length).toBe(2)
  expect(cardIn(saves, 'panel-garden').h).toBeUndefined()
  await expect.poll(() => body.evaluate((el) => el.scrollHeight <= el.clientHeight)).toBe(true)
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
  await expect(page.locator('.dash-cell--moving')).toHaveCount(1)
  const dragged = await page.evaluate(() => window.scrollY)
  await expect.poll(() => page.evaluate(() => window.scrollY), { timeout: 8000 }).toBeLessThan(dragged - 200)
  await expect.poll(() => page.evaluate(() => window.scrollY), { timeout: 15000 }).toBe(0)
  const garden = (await page.locator('[data-grid="outside"]').boundingBox())!
  await client.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: [{ x, y: garden.y + 10 }] })
  await expect(page.locator(`[data-section="outside"] ${LANDING}`)).toHaveCount(1)
  await client.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await expect.poll(() => saves.length).toBe(1)
  expect(idsOf(saves, 'outside')).toEqual(['panel-fuel', 'panel-garden', 'panel-weather'])
  await expectNoSidewaysScroll(page)
})

test('a tab is added, named, given a card and removed; its cards go to the tab before it', async ({ page }, info) => {
  const saves = await open(page)
  await page.locator('[data-test="arrange"]').click()
  await page.locator('[data-test="dashboard-toolbar"] [data-test="add-tab"]').click()
  await expect.poll(() => saves.length).toBe(1)
  const added = last(saves).sections![2]!.id
  await expect(page.locator('[data-test="empty-tab"]')).toBeVisible()
  await page.locator('[data-test="tab-name"]').fill('Later')
  await page.locator('[data-test="tab-name"]').press('Tab')
  await expect.poll(() => saves.length).toBe(2)
  expect(last(saves).sections![2]!.name).toBe('Later')
  await page.locator('[data-test="card-tab-all"]').click()
  // The menu closes when the page scrolls, so the card is brought on screen first.
  await page.locator('[data-test="card-panel-today"]').evaluate((el) => el.scrollIntoView({ block: 'center', behavior: 'instant' }))
  await page.waitForTimeout(300)
  await page.locator('[data-test="card-panel-today"] [data-test="card-more"]').click()
  await page.locator('[data-test="card-move-to"]', { hasText: 'Later' }).click()
  await expect.poll(() => saves.length).toBe(3)
  expect(idsOf(saves, added)).toEqual(['panel-today'])
  await lookAt(page, info, 'dashboard-sections-edit', true)
  await page.locator(`[data-section="${added}"] [data-test="tab-menu"]`).click()
  await page.locator('[data-test="tab-remove"]').click()
  await expect.poll(() => last(saves).sections!.length).toBe(2)
  expect(idsOf(saves, 'day')).toContain('panel-today')
  await expectNoSidewaysScroll(page)
})

// The card is edited on its own from its pencil, without editing the board, and Done gives focus back to the pencil. A wide screen scales it in steps; a
// phone or a tablet has half and full width.
test('the pencil edits one card: − and + scale it on a wide screen, half and full width on a phone, and Done ends it', async ({ page }, info) => {
  const saves = await open(page)
  const garden = page.locator('[data-test="card-panel-garden"]')
  const width = async () => (await garden.boundingBox())!.width
  await expect(garden.locator('[data-test="card-open"]')).toHaveAttribute('href', /panels/)
  // The title is the only way to the card's page: on a phone it is a full touch target, as the arrow it replaced was.
  if (info.project.name !== 'desktop') {
    await expectTapArea(garden.locator('[data-test="card-open"]'))
    await expectTapArea(garden.locator('[data-test="card-edit"]'))
  }
  await garden.locator('[data-test="card-edit"]').click()
  await expect(page.locator('[data-test="card-controls"]')).toHaveCount(1) // only this card
  await expect(page.locator('[data-test="dashboard-toolbar"]')).toHaveCount(0)
  await lookAt(page, info, 'dashboard-card-edit', true)
  const start = await width()
  if (info.project.name === 'desktop') {
    await expect(garden.locator('[data-test="card-width"]')).toHaveText('1/2')
    await garden.locator('[data-test="card-larger"]').click()
    await expect.poll(width).toBeGreaterThan(start * 1.25)
    for (const word of ['1/2', '1/3', '1/4', '1/6']) {
      await garden.locator('[data-test="card-smaller"]').click()
      await expect(garden.locator('[data-test="card-width"]')).toHaveText(word)
    }
    await expect(garden.locator('[data-test="card-smaller"]')).toBeDisabled()
    await expect.poll(width).toBeLessThan(start * 0.4)
    await expect(garden.locator('[data-test="card-grip"]')).toBeInViewport()
  } else {
    for (const id of ['card-grip', 'card-narrow', 'card-more', 'card-remove', 'card-done']) await expectTapArea(garden.locator(`[data-test="${id}"]`))
    await garden.locator('[data-test="card-narrow"]').click()
    await expect.poll(width).toBeLessThan(start * 0.55)
    await garden.locator('[data-test="card-narrow"]').click()
    await expect.poll(width).toBe(start)
  }
  expect(saves.length).toBeGreaterThan(1)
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
