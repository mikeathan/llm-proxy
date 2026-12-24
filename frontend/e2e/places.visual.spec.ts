import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Around me (ADR-0178): the map and the list say the same thing, at both widths and in both themes. All places are invented, and the streets are left out:
// a tile this test does not have answers 204, as the service does for an empty one.
const CENTRE = { lat: 48.8584, lon: 2.2945 }
const places = Array.from({ length: 24 }, (_, i) => ({
  id: `n${i + 1}`, name: i === 2 ? 'The Museum of a Very Long Name That Does Not Fit On One Line' : `Place ${i + 1}`, type: i % 2 ? 'park' : 'museum',
  meters: 90 + i * 55, direction: 'north-east', lat: CENTRE.lat + 0.0006 * (i + 1) * Math.cos(i), lon: CENTRE.lon + 0.0009 * (i + 1) * Math.sin(i),
}))
const RESULT = { id: 'abcdef12', what: 'Interesting', kind: 'interesting', center: CENTRE, around: 'Station', meters: 1500, places, total: 31 }
const STATE = {
  enabled: true, start: { id: 0, name: 'Station', ...CENTRE }, pins: [{ id: 1, name: 'Bench', lat: 48.8601, lon: 2.291 }], max_meters: 5000, max_zoom: 14,
  kinds: ['Interesting', 'Parks and outdoors', 'Museums and culture', 'Food', 'Groceries', 'Handy'].map((label, i) => ({ id: i ? `k${i}` : 'interesting', label })),
}

async function open(page: Page, state: object = STATE) {
  await mockAdminApi(page, { answers: {
    '/stacks': { stacks: [{ id: 'places', title: 'Places', purpose: '', on: 1, total: 1, stopped: 0, blocked: 0 }] },
    '/places': state, '/places/find': RESULT, '/places/names': { places: [{ name: 'Paris', where: 'France', lat: 48.85, lon: 2.35 }] },
  } })
  await page.route('**/admin/api/places/tiles/**', (route) => route.fulfill({ status: 204 }))
  await page.goto('dashboard?board=places')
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

test('a place chosen in the list is marked on the map, which stays in sight', async ({ page }, info) => {
  await open(page)
  await expect(page.locator('.places-mark--found')).toHaveCount(places.length)
  await page.locator('[data-test="places-list"] li button').nth(15).click()
  await expect(page.locator('.places-mark[data-on]')).toHaveAttribute('aria-label', 'Place 16')
  await expect(page.locator('.places-mark[data-on]')).toBeInViewport()
  await expect(page.locator('[data-key="n16#15"]')).toBeInViewport()
  await lookAt(page, info, 'places-chosen')
})

test('a press on the map drops a pin, and its form fits the page', async ({ page }, info) => {
  await open(page)
  await expect(page.locator('[data-test="places-map"]')).toHaveAttribute('data-status', 'ready')
  const map = (await page.locator('[data-test="places-map"]').boundingBox())!
  await page.mouse.click(map.x + 24, map.y + 90)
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
