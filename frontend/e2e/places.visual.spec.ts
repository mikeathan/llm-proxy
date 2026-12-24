import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// Around me (ADR-0178, ADR-0180): the map and the list say the same thing, at both widths and in both themes. All places are invented, and the streets are left out:
// a tile this test does not have answers 204, as the service does for an empty one.
const CENTRE = { lat: 48.8584, lon: 2.2945 }
const places = Array.from({ length: 24 }, (_, i) => ({
  id: `n${i + 1}`, name: i === 2 ? 'The Museum of a Very Long Name That Does Not Fit On One Line' : `Place ${i + 1}`, type: i % 2 ? 'park' : 'museum',
  meters: 90 + i * 55, direction: 'north-east', lat: CENTRE.lat + 0.0006 * (i + 1) * Math.cos(i), lon: CENTRE.lon + 0.0009 * (i + 1) * Math.sin(i),
}))
const RESULT = { id: 'abcdef12', what: 'Interesting', kind: 'interesting', center: CENTRE, around: 'Station', meters: 1500, places, total: 31 }
const STATE = {
  enabled: true, start: { id: 0, name: 'Station', ...CENTRE }, pins: [{ id: 1, name: 'Bench', lat: 48.8601, lon: 2.291 }], max_meters: 5000, max_zoom: 14,
  kinds: [['interesting', 'Interesting', 'See and do'], ['outdoors', 'Parks and outdoors', 'See and do'], ['food', 'Food', 'Food and drink'], ['cafes', 'Cafés and bakeries', 'Food and drink'],
    ['parking', 'Parking', 'Car'], ['tyres', 'Tyres', 'Car'], ['postbox', 'Post boxes', 'Post and parcels'], ['lockers', 'Parcel lockers', 'Post and parcels']].map(([id, label, group]) => ({ id, label, group })),
  quick: [{ what: 'interesting', label: 'Interesting' }, { what: 'food', label: 'Food' }, { what: 'cafes', label: 'Cafés and bakeries' }, { what: 'outdoors', label: 'Parks and outdoors' }, { what: 'parking', label: 'Parking' }],
  needs: ['Open now', 'Wheelchair access', 'Vegan', 'Outdoor seating'].map((label) => ({ id: label.toLowerCase(), label })),
}
const DETAILS = {
  id: 'n16', name: 'Place 16', type: 'park', ...CENTRE, address: '1 Long Street, Paris', phone: '+33 1 00 00 00 00', website: 'https://example.com/', hours: 'Mo-Fr 09:00-17:00', now: { open: true, until: '17:00' },
  facts: [{ label: 'Wheelchair access', value: 'Yes' }], about: { text: 'A park by the river. '.repeat(12), page: 'https://en.wikipedia.org/wiki/Park' }, checked: '2025-05-01',
}
const STORAGE = {
  cache_bytes: 13e6, limit_mb: 500, area_bytes: 26e6, area_limit: 2048 * 1024 * 1024,
  areas: [{ id: 1, name: 'Station', ...CENTRE, meters: 5000, layers: ['streets'], state: 'kept', tiles: 86, bytes: 26e6 }, { id: 2, name: 'Coast', ...CENTRE, meters: 10000, layers: ['streets', 'terrain'], state: 'loading', tiles: 10, bytes: 2e6, done: 10, total: 90 }],
}
// A made-up way from the start point to Place 16, with a turn at every step.
const GOAL = places[15]!
const LINE = Array.from({ length: 25 }, (_, i) => [CENTRE.lon + ((GOAL.lon - CENTRE.lon) * i) / 24 + (i % 24 ? 0.0006 * Math.sin(i / 2) : 0), CENTRE.lat + ((GOAL.lat - CENTRE.lat) * i) / 24])
const WAY = {
  by: 'walk', meters: 1240, seconds: 1080, line: LINE, notes: ['The route ends about 140 m from the destination, at the nearest way.'],
  steps: LINE.slice(0, 14).map(([lon, lat], i) => ({ text: i % 5 === 3 ? 'At the roundabout take the 2nd exit onto Rue du Général Camou et des Longues Avenues' : `Turn ${i % 2 ? 'left' : 'right'} onto Street ${i + 1}`, meters: 90, at: { lat, lon } })),
}

async function open(page: Page, state: object = STATE, path = 'dashboard?board=places') {
  await mockAdminApi(page, { answers: {
    '/stacks': { stacks: [{ id: 'places', title: 'Places', purpose: '', on: 1, total: 1, stopped: 0, blocked: 0 }] },
    '/places': state, '/places/find': RESULT, '/places/details': DETAILS, '/places/storage': STORAGE, '/places/storage/guess': { tiles: 86, bytes: 27e6 }, '/places/names': { places: [{ name: 'Paris', where: 'France', lat: 48.85, lon: 2.35 }] },
    '/places/directions': WAY,
  } })
  await page.route('**/admin/api/places/tiles/**', (route) => route.fulfill({ status: 204 }))
  await page.goto(path)
}

/** On a phone the list waits behind the line that says how much was found. */
async function openList(page: Page) {
  await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
  const line = page.locator('[data-test="places-results"]')
  if (await line.isVisible()) await line.click()
  await expect(page.locator('[data-test="places-list"]')).toBeVisible()
}

/** A place or a route opens low on a phone; this gives it more of the screen. */
async function grow(page: Page) {
  const more = page.locator('[data-test="places-tall"]')
  if (await more.isVisible()) await more.click()
}

/** The bar of map views; on a phone one button opens it. */
async function chooseView(page: Page, choose: () => Promise<void>) {
  const opener = page.locator('[data-test="map-views-open"]')
  if (await opener.isVisible()) await opener.click()
  await choose()
}

/** Once the page has come to rest, only the page itself was scrolled: the app's header and its bottom bar are where they belong. */
async function expectShellInPlace(page: Page) {
  let last = -1
  await expect(async () => {
    const now = await page.evaluate(() => [...document.querySelectorAll('*')].reduce((sum, el) => sum + el.scrollTop, 0))
    const still = now === last
    last = now
    expect(still).toBe(true)
  }).toPass({ intervals: [250] })
  const moved = await page.locator('[data-test="places-side"]').evaluate((el) => {
    const out: string[] = []
    for (let at: HTMLElement | null = el.parentElement; at; at = at.parentElement) if (at.scrollTop && getComputedStyle(at).overflowY === 'hidden') out.push(`${at.tagName}.${at.className} ${at.scrollTop}`)
    return out
  })
  expect(moved).toEqual([])
  if (page.viewportSize()!.width < 640) {
    // The board has the whole screen under the strip: it ends where the screen does, and the page has nothing to scroll.
    const foot = (await page.locator('[data-test="places-foot"]').boundingBox())!
    expect(Math.round(foot.y + foot.height)).toBe(page.viewportSize()!.height)
    expect((await page.locator('header').first().boundingBox())!.y).toBe(0)
  }
}

for (const scheme of ['light', 'dark'] as const) {
  test(`the map and the list show the same places (${scheme})`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme: scheme })
    await open(page)
    await expect(page.locator('[data-test="places-map"]')).toHaveAttribute('data-status', 'ready')
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    await expect(page.locator('[data-test="places-list"] li')).toHaveCount(places.length)
    await expect(page.locator('[data-test="places-found"]')).toContainText('31 found, the first 24 shown')
    await expect(page.locator('[data-test="map-credit"] a')).toHaveCount(3)
    // MapLibre sets its own element's position; it once left the map no height at all.
    expect((await page.locator('[data-test="places-map"] canvas').boundingBox())!.height).toBeGreaterThan(200)
    await expectNoSidewaysScroll(page)
    await lookAt(page, info, `places-${scheme}`)
  })
}

for (const scheme of ['light', 'dark'] as const) {
  test(`a place chosen in the list is marked on the map and opens its panel (${scheme})`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme: scheme })
    await open(page)
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    await openList(page)
    await page.locator('[data-test="places-list"] li button').nth(15).click()
    const panel = page.locator('[data-test="place-details"]')
    await expect(panel.locator('[data-test="place-now"]')).toContainText('17:00')
    await expect(panel).toContainText('1 Long Street, Paris')
    await expect(page.locator('.places-mark[data-on]')).toHaveAttribute('aria-label', 'Place 16')
    await expect(page.locator('.places-mark[data-on]')).toBeInViewport()
    await expectNoSidewaysScroll(page)
    await expectShellInPlace(page)
    await lookAt(page, info, `places-details-${scheme}`)
    await page.locator('[data-test="place-back"]').click()
    await expect(page.locator('[data-key="n16#15"]')).toBeInViewport()
  })

  test(`every category is one press away and fits the page (${scheme})`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme: scheme })
    await open(page)
    await page.locator('[data-test="kinds-more"]').click()
    const panel = page.locator('#places-kinds')
    await expect(panel).toBeInViewport()
    await expect(panel).toContainText('Post and parcels')
    await expectNoSidewaysScroll(page)
    await lookAt(page, info, `places-more-${scheme}`)
    const asked = page.waitForRequest((r) => r.url().endsWith('/places/find') && (r.postData() ?? '').includes('amazon locker'))
    await panel.getByRole('searchbox').fill('amazon locker')
    await page.keyboard.press('Enter')
    await asked
    await expect(panel).toBeHidden()
  })
}

for (const scheme of ['light', 'dark'] as const) {
  test(`the way to a place opens over its details and goes away without a trace (${scheme})`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme: scheme })
    await open(page)
    const map = page.locator('[data-test="places-map"]')
    await expect(map).toHaveAttribute('data-status', 'ready')
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    await expect(page.locator('[data-test="places-directions"]')).toHaveCount(1) // the button alone
    await expect(page.locator('[data-test="route-panel"]')).toHaveCount(0)
    await openList(page)
    await page.locator('[data-test="places-list"] li button').nth(15).click()
    await page.locator('[data-test="place-directions"]').click()
    const panel = page.locator('[data-test="route-panel"]')
    await expect(panel.locator('[data-test="route-found"]')).toContainText('18 min')
    await expect(panel.locator('[data-test="route-found"]')).toBeInViewport()
    // The way back is in sight and not under the map, which keeps its place on a phone.
    await expect(async () => {
      const back = (await panel.locator('[data-test="route-close"]').boundingBox())!
      expect(await page.evaluate(([x, y]) => document.elementFromPoint(x!, y!)?.closest('[data-test="route-close"]') !== null, [back.x + 10, back.y + back.height / 2])).toBe(true)
    }).toPass()
    await expect(page.locator('[data-test="place-details"]')).toHaveCount(0)
    await expect(page.locator('.places-mark--found')).toHaveCount(0)
    await expect(page.locator('.places-mark--focus')).toHaveAttribute('aria-label', 'Place 16')
    await expect(page.locator('.places-mark--focus')).toBeInViewport()
    await expect(page.locator('[data-test="map-credit"]')).toContainText('Route: FOSSGIS')
    await expect(panel.locator('[data-test="route-steps"]')).toHaveCount(0)
    await expectNoSidewaysScroll(page)
    await page.waitForTimeout(700) // the map's own movement
    await expectShellInPlace(page)
    await lookAt(page, info, `route-${scheme}`)
    await grow(page)
    await panel.locator('[data-test="route-steps-toggle"]').click()
    await expect(panel.locator('[data-test="route-steps"] li')).toHaveCount(14)
    await expectNoSidewaysScroll(page)
    const width = page.viewportSize()!.width
    for (const b of await panel.locator('button').all()) {
      const box = (await b.boundingBox())!
      expect(box.x + box.width).toBeLessThanOrEqual(width)
    }
    await panel.locator('[data-test="route-steps"] li').nth(3).scrollIntoViewIfNeeded()
    // The map stays in sight above the steps on a phone.
    await expect(map).toBeInViewport({ ratio: 0.6 })
    expect((await map.boundingBox())!.height).toBeGreaterThan(200)
    await lookAt(page, info, `route-steps-${scheme}`)
    await panel.locator('[data-test="route-from"] button').click()
    await expect(panel.locator('[data-test="route-locate"]')).toBeVisible()
    await expectNoSidewaysScroll(page)
    await lookAt(page, info, `route-start-${scheme}`)
    await panel.locator('[data-test="route-close"]').click()
    await expect(page.locator('[data-test="place-details"]')).toContainText('Place 16')
    await page.locator('[data-test="place-back"]').click()
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    await expect(page.locator('.places-mark--focus')).toHaveCount(0)
    await expect(page.locator('[data-test="map-credit"] a')).toHaveCount(3)
    await expect(page.locator('[data-test="places-found"]')).toContainText('31 found')
    await page.waitForTimeout(700)
    await lookAt(page, info, `route-closed-${scheme}`)
  })
}

test('a saved place chosen while a route is open takes the map there', async ({ page }) => {
  await open(page)
  await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
  const scale = page.locator('.maplibregl-ctrl-scale')
  await openList(page)
  await page.locator('[data-test="places-list"] li button').nth(15).click()
  await page.locator('[data-test="place-directions"]').click()
  await expect(page.locator('[data-test="route-found"]')).toBeVisible()
  // On a phone the route has the tools' place: back at the map they are there again.
  if (page.viewportSize()!.width < 640) {
    await page.locator('[data-test="route-close"]').click()
    await page.locator('[data-test="place-back"]').click()
  }
  await page.locator('[data-test="places-saved"]').click()
  await page.locator('[data-test="saved-list"]').getByText('Bench').click()
  await expect(page.locator('[data-test="route-panel"]')).toHaveCount(0)
  await expect(page.locator('[data-test="place-details"]')).toContainText('Bench')
  await page.waitForTimeout(2500) // both movements of the map would be over
  await expect(scale).toHaveText(/^\d{2}\sm$/)
})

test('the views and 3D change the map and nothing else', async ({ page }) => {
  const layers = new Set<string>()
  page.on('request', (r) => { const layer = /places\/tiles\/(\w+)\//.exec(r.url())?.[1]; if (layer) layers.add(layer) })
  await open(page)
  const map = page.locator('[data-test="places-map"]')
  await expect(map).toHaveAttribute('data-status', 'ready')
  await expect.poll(() => [...layers]).toEqual(['streets'])
  await chooseView(page, () => page.getByRole('radio', { name: 'Satellite' }).click())
  await expect.poll(() => layers.has('satellite')).toBe(true)
  await expect(page.locator('[data-test="map-credit"] a')).toHaveCount(4)
  await chooseView(page, () => page.locator('[data-test="map-3d"]').click())
  await expect.poll(() => layers.has('terrain')).toBe(true)
  await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
})

test('Satellite says where the pictures end, and opens the spot in Google Maps', async ({ page }, info) => {
  await open(page)
  let none = true
  await page.route('**/admin/api/places/tiles/satellite/**', (route) => route.fulfill({ status: none && Number(/satellite\/(\d+)/.exec(route.request().url())![1]) > 13 ? 404 : 204 }))
  const note = page.locator('[data-test="map-picture"]')
  await expect(page.locator('[data-test="places-map"]')).toHaveAttribute('data-status', 'ready')
  await expect(note).toBeHidden()
  await chooseView(page, () => page.getByRole('radio', { name: 'Satellite' }).click())
  // A phone's smaller map starts further out.
  await expect(async () => {
    await page.locator('.maplibregl-ctrl-zoom-in').click()
    await expect(note).toContainText('No closer pictures here.', { timeout: 1000 })
  }).toPass()
  await expect(note.getByRole('link')).toHaveAttribute('href', /^https:\/\/www\.google\.com\/maps\/@\?api=1&map_action=map&center=.*&basemap=satellite$/)
  await expectNoSidewaysScroll(page)
  await lookAt(page.locator('[data-test="places-map"]'), info, 'places-satellite-coarse')
  none = false
  await page.locator('.maplibregl-ctrl-zoom-in').click()
  await expect(note).not.toContainText('No closer pictures here.')
  await expect(note.getByRole('link')).toBeVisible()
  await chooseView(page, () => page.getByRole('radio', { name: 'City' }).click())
  await expect(note).toBeHidden()
})

test('a map moved by hand offers to search there', async ({ page }) => {
  await open(page)
  await expect(page.locator('[data-test="places-map"]')).toHaveAttribute('data-status', 'ready')
  await expect(page.locator('[data-test="search-area"]')).toBeHidden()
  const box = (await page.locator('[data-test="places-map"]').boundingBox())!
  await page.mouse.move(box.x + box.width / 2 + 60, box.y + 200)
  await page.mouse.down()
  await page.mouse.move(box.x + 20, box.y + 240, { steps: 8 })
  await page.mouse.up()
  await page.locator('[data-test="search-area"]').click()
  await expect(page.locator('[data-test="places-centre"]')).not.toHaveText('Station')
})

test('the saved places and the filters open over the map and fit the page', async ({ page }, info) => {
  await open(page)
  await page.locator('[data-test="places-filters"]').click()
  await expect(page.getByLabel('Open now')).toBeInViewport()
  await expectNoSidewaysScroll(page)
  await page.keyboard.press('Escape')
  await page.locator('[data-test="places-saved"]').click()
  const saved = page.locator('[data-test="saved-list"]')
  await expect(saved).toContainText('Bench')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'places-saved')
  await saved.getByText('Bench').click()
  await expect(page.locator('[data-test="place-details"]')).toContainText('Bench')
})

for (const scheme of ['light', 'dark'] as const) {
  test(`what the map takes on this computer, and saving an area (${scheme})`, async ({ page }, info) => {
    await page.emulateMedia({ colorScheme: scheme })
    await open(page, STATE, 'places')
    await expect(page.locator('[data-area]')).toHaveCount(2)
    await page.locator('[data-test="area-add"]').click()
    await expect(page.locator('[data-test="area-form"]')).toContainText('At most about')
    await expect(page.locator('[data-test="area-save"]')).toBeEnabled()
    await expectNoSidewaysScroll(page)
    await lookAt(page, info, `places-storage-${scheme}`)
  })
}

test('a press on the map drops a pin, and its form fits the page', async ({ page }, info) => {
  await open(page)
  await expect(page.locator('[data-test="places-map"]')).toHaveAttribute('data-status', 'ready')
  const map = (await page.locator('[data-test="places-map"]').boundingBox())!
  await page.mouse.click(map.x + 24, map.y + 230) // below what floats over a phone's map
  const panel = page.locator('[data-test="pin-panel"]')
  await expect(panel).toBeInViewport()
  await expect(page.locator('.places-mark--pin')).toHaveCount(1)
  const form = (await panel.boundingBox())!
  expect(form.x + form.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  for (const b of await panel.locator('button').all()) {
    const box = (await b.boundingBox())!
    expect(box.x + box.width).toBeLessThanOrEqual(page.viewportSize()!.width)
  }
  await lookAt(page, info, 'places-pin')
  await panel.locator('[data-test="pin-directions"]').click()
  await expect(page.locator('[data-test="route-found"]')).toBeInViewport()
  await expect(async () => {
    const back = (await page.locator('[data-test="route-close"]').boundingBox())!
    expect(await page.evaluate(([x, y]) => document.elementFromPoint(x!, y!)?.closest('[data-test="route-close"]') !== null, [back.x + 10, back.y + back.height / 2])).toBe(true)
  }).toPass()
  await lookAt(page, info, 'places-pin-route')
  await page.locator('[data-test="route-close"]').click()
  await expect(panel).toBeInViewport()
})

test('a way between two addresses opens from the board and fits the page', async ({ page }, info) => {
  await open(page)
  const button = page.locator('[data-test="places-directions"]')
  await button.click()
  const panel = page.locator('[data-test="route-panel"]')
  await expect(panel.locator('[data-test="route-to"] input')).toBeInViewport()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'places-any-route')
  await panel.locator('[data-test="route-to"]').getByText('Bench').click()
  await expect(panel.locator('[data-test="route-found"]')).toBeInViewport()
  await panel.locator('[data-test="route-close"]').click()
  await expect(page.locator('[data-test="places-found"]')).toBeVisible()
  await expect(button).toHaveAttribute('aria-expanded', 'false')
})

/** How much of the screen is map that a finger can move: points on a grid whose uppermost element is the map's canvas or one of its marks. */
const mapShare = (page: Page) => page.evaluate(() => {
  const map = document.querySelector('[data-test="places-map"]')!
  let hit = 0
  let all = 0
  for (let y = 2; y < innerHeight; y += 4) for (let x = 5; x < innerWidth; x += 10) {
    const el = document.elementFromPoint(x, y)
    all++
    if (el && map.contains(el) && (el.tagName === 'CANVAS' || el.closest('.places-mark'))) hit++
  }
  return hit / all
})

// The least of the screen that is map: before the map had the screen it was 44 % and 27 % at rest, 30 % and 22 % beside a place, 28 % and 19 % beside a route.
for (const [size, least] of [[{ width: 390, height: 844 }, { rest: 0.68, place: 0.48, route: 0.52, list: 0.28 }], [{ width: 360, height: 640 }, { rest: 0.58, place: 0.42, route: 0.44, list: 0.2 }]] as const) {
  test(`a phone's screen is mostly map, whatever is open (${size.width})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'mobile', 'the phone layout')
    await page.setViewportSize(size)
    await open(page)
    await page.addStyleTag({ content: '#content > [role="status"] { display: none }' }) // the test's own "no model" banner
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    const scale = await page.locator('.maplibregl-ctrl-scale').innerText()
    const middle = (await page.locator('.places-mark--centre').boundingBox())!
    expect(await mapShare(page)).toBeGreaterThan(least.rest)
    await page.locator('.places-mark--found').nth(15).evaluate((el) => (el as HTMLElement).click())
    await expect(page.locator('[data-test="place-now"]')).toBeInViewport()
    await expect(page.locator('[data-test="place-save"]')).toBeInViewport({ ratio: 1 })
    await expect.poll(() => mapShare(page)).toBeGreaterThan(least.place)
    await page.locator('[data-test="place-directions"]').evaluate((el) => (el as HTMLElement).click())
    await expect(page.locator('[data-test="route-found"] p').first()).toBeInViewport({ ratio: 1 })
    await expect.poll(() => mapShare(page)).toBeGreaterThan(least.route)
    // Closed one right after the other, the map still finds its way back to where it stood.
    await page.locator('[data-test="route-close"]').click()
    await page.locator('[data-test="place-back"]').click()
    await expect.poll(async () => {
      const now = (await page.locator('.places-mark--centre').boundingBox())!
      return Math.hypot(now.x - middle.x, now.y - middle.y)
    }).toBeLessThan(2)
    await expect(page.locator('.maplibregl-ctrl-scale')).toHaveText(scale)
    await page.locator('[data-test="places-results"]').click()
    await expect(page.locator('[data-test="places-list"] li').first()).toBeInViewport()
    await expect.poll(() => mapShare(page)).toBeGreaterThan(least.list)
  })
}

test('every page and every board is still one or two presses away from the map', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the phone layout')
  await open(page)
  await expect(page.locator('[data-test="places-foot"]')).toBeVisible()
  const menu = page.getByRole('button', { name: /^Menu/ })
  await expectTapArea(menu)
  for (const id of ['places-directions', 'places-filters', 'places-saved', 'use-location', 'kinds-more', 'map-views-open', 'arrange']) await expectTapArea(page.locator(`[data-test="${id}"]`))
  await menu.click()
  const sheet = page.getByRole('dialog', { name: 'Menu' })
  await expect(sheet).toBeInViewport({ ratio: 1 })
  await lookAt(page, info, 'phone-menu')
  await sheet.getByRole('link', { name: 'Automations' }).click()
  // Anywhere else the tabs are back.
  await expect(page.locator('nav').filter({ hasText: 'Workspace' }).last()).toBeVisible()
  await page.goBack()
  await expect(menu).toBeVisible()
  await page.locator('[data-test="board-choice"]').selectOption({ label: 'Home' })
  await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeInViewport()
  await expect(page.locator('nav').filter({ hasText: 'Workspace' }).last()).toBeVisible()
})

test('editing the board brings the page around the map back until it is done', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the phone layout')
  await open(page)
  await page.locator('[data-test="arrange"]').click()
  await expect(page.locator('[data-test="dashboard-toolbar"]')).toBeVisible()
  await expect(page.locator('[data-test="board-tab"]').first()).toBeVisible()
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'phone-edit')
  await page.locator('[data-test="arrange"]').click()
  await expect(page.locator('[data-test="board-tab"]')).toHaveCount(0)
})

for (const size of [{ width: 390, height: 844 }, { width: 320, height: 640 }]) {
  test(`a phone gives the space to the map until something is chosen (${size.width})`, async ({ page }, info) => {
    test.skip(info.project.name !== 'mobile', 'the phone layout')
    await page.setViewportSize(size)
    await open(page)
    const map = page.locator('[data-test="places-map"]')
    const side = page.locator('[data-test="places-side"]')
    const line = page.locator('[data-test="places-results"]')
    const tall = async () => (await map.boundingBox())!.height
    await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
    await expect(side).toBeHidden()
    await expectShellInPlace(page)
    await lookAt(page, info, `phone-rest-${size.width}`)
    const whole = await tall()
    const middle = await page.locator('.places-mark--centre').boundingBox()
    expect(whole).toBeGreaterThan(size.height * (size.height > 700 ? 0.55 : 0.4))
    await expect(page.locator('[data-test="map-credit"]')).toBeInViewport({ ratio: 1 })
    await lookAt(page, info, `phone-map-${size.width}`)

    // A place near the lower edge of the whole map is still on the smaller one.
    const at = await page.locator('.places-mark--found').evaluateAll((els) => {
      const ys = els.map((el) => el.getBoundingClientRect().y)
      return ys.indexOf(Math.max(...ys))
    })
    await page.locator('.places-mark--found').nth(at).click()
    await expect(page.locator('[data-test="place-details"]')).toBeInViewport()
    await expect.poll(tall).toBeLessThan(whole)
    await expect(async () => {
      const box = (await map.boundingBox())!
      const dot = (await page.locator('.places-mark[data-on]').boundingBox())!
      expect(dot.y).toBeGreaterThanOrEqual(box.y)
      expect(dot.y + dot.height).toBeLessThanOrEqual(box.y + box.height)
    }).toPass()
    await page.waitForTimeout(500) // the map's own movement
    await expect(page.locator('[data-test="map-credit"]')).toBeInViewport({ ratio: 1 })
    await expectNoSidewaysScroll(page)
    await expectShellInPlace(page)
    await lookAt(page, info, `phone-place-${size.width}`)

    // The first press on the empty map only clears; the map has its space back.
    const pressEmpty = async () => {
      const spot = await map.evaluate((el) => {
        const box = el.getBoundingClientRect()
        for (let y = box.top + 170; y < box.bottom - 50; y += 12) for (let x = box.left + 12; x < box.right - 70; x += 12) if (document.elementFromPoint(x, y)?.tagName === 'CANVAS') return { x, y }
        return null
      })
      await page.mouse.click(spot!.x, spot!.y)
    }
    await pressEmpty()
    await expect(side).toBeHidden()
    await expect(page.locator('.places-mark--pin')).toHaveCount(0)
    await expect.poll(tall).toBe(whole)
    // It stands where it stood, so nothing offers to search somewhere else.
    await expect.poll(async () => Math.abs((await page.locator('.places-mark--centre').boundingBox())!.y - middle!.y)).toBeLessThan(2)
    await expect(page.locator('[data-test="search-area"]')).toHaveCount(0)

    await line.click()
    await expect(page.locator('[data-test="places-list"] li').first()).toBeInViewport()
    await expectShellInPlace(page)
    await lookAt(page, info, `phone-list-${size.width}`)
    await line.click()
    await expect(side).toBeHidden()
  })
}

test('a sheet opened from the tools covers the bottom of the screen', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the phone layout')
  await open(page)
  await page.locator('[data-test="places-filters"]').click()
  const sheet = page.locator('#places-filters')
  await expect(sheet).toBeInViewport()
  expect(await sheet.evaluate((el) => {
    const box = el.getBoundingClientRect()
    return el.contains(document.elementFromPoint(box.x + box.width / 2, box.bottom - 8))
  })).toBe(true)
})

test('the buttons under the map stay on the narrowest phone', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'the phone layout')
  await page.setViewportSize({ width: 320, height: 640 })
  await open(page)
  for (const id of ['places-directions', 'places-filters', 'places-saved']) {
    const box = (await page.locator(`[data-test="${id}"]`).boundingBox())!
    expect(box.x + box.width, id).toBeLessThanOrEqual(320)
  }
  await expectNoSidewaysScroll(page)
})

test('the browser location is sent in a body once it is asked for, and never before', async ({ page, context }) => {
  await context.grantPermissions(['geolocation'])
  await context.setGeolocation({ latitude: 51.5007, longitude: -0.1246 })
  const sent: { url: string; body: string | null }[] = []
  page.on('request', (r) => { if (r.url().includes('/places') && r.method() !== 'GET') sent.push({ url: r.url(), body: r.postData() }) })
  await open(page)
  await expect(page.locator('[data-test="places-centre"]')).toHaveText('Station')
  expect(sent.some((r) => r.url.endsWith('/here'))).toBe(false)
  await page.locator('[data-test="use-location"]').click()
  await expect(page.locator('[data-test="places-centre"]')).toHaveText('Your location')
  expect(sent.find((r) => r.url.endsWith('/here'))?.body).toBe('{"lat":51.5007,"lon":-0.1246}')
  expect(sent.every((r) => !r.url.includes('51.5'))).toBe(true)
})

test('with the location refused the page says so and the search still works', async ({ page }, info) => {
  await open(page, { ...STATE, start: undefined })
  await page.evaluate(() => { navigator.geolocation.getCurrentPosition = (_ok, no) => no?.({ code: 1 } as GeolocationPositionError) })
  await page.locator('[data-test="use-location"]').click()
  await expect(page.locator('[data-test="position-problem"]')).toContainText('blocked the location')
  await lookAt(page, info, 'places-refused')
  await page.getByLabel('Look around a town or landmark').fill('Paris')
  await page.keyboard.press('Enter')
  await page.locator('[data-test="place-names"] button').click()
  await expect(page.locator('[data-test="places-centre"]')).toHaveText('Paris')
})
