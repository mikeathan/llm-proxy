import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'
import { frameOf, openLab, openStill } from './support/lab'

// The check of a build knows what each thing of the library has (backend/internal/core/widgetsource/library.json). Here the list is held to the things themselves,
// both ways: a name that is missing there would send good pages back, and one too many would let a mistake through.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })
test.skip(({ isMobile }) => isMobile, 'the names are the same on a phone')

const LIST = JSON.parse(readFileSync(fileURLToPath(new URL('../../backend/internal/core/widgetsource/library.json', import.meta.url)), 'utf8')) as Record<string, string[]>

const PAGE = `<div id="v"></div><div id="f"></div><div id="p"></div><script>
// The page is handed the parts its code names: fx.world, fx.city, fx.space, fx.ship
const stage = stage3d(document.getElementById('v'), { height: 200 })
const flat = stage2d(document.getElementById('f'), { height: 100 })
inputs.button('One', () => {})
const all = { fx, inputs, stage3d: stage, stage2d: flat, plot2d: plot2d(document.getElementById('p')) }
flat.draw((g) => { all.pen = g })
const make = { sky: {}, water: { size: 10, cells: 16 }, liquid: { size: 10 }, particles: { max: 10 }, burst: {}, strike: {}, weather: {}, beam: {}, space: { stars: 0, milkyWay: 0 }, world: {}, land: { size: 10 }, life: { kind: 'dog', count: 1 }, city: { size: 40, traffic: 0, people: 0 } }
for (const [name, options] of Object.entries(make)) all['fx.' + name] = fx[name](stage, options)
globalThis.all = all
</script>`

test('the builder\'s check knows every name of the library, and no other', async ({ page }) => {
  // Every effect at once, drawn without a graphics card here.
  test.setTimeout(75_000)
  await openLab(page, PAGE)
  await openStill(page)
  await expect.poll(() => frameOf(page).evaluate(() => 'pen' in ((globalThis as unknown as { all?: object }).all ?? {})), { timeout: 60_000 }).toBe(true)
  const found = await frameOf(page).evaluate(() => Object.fromEntries(Object.entries((globalThis as unknown as { all: Record<string, object> }).all).map(([k, o]) => [k, Object.keys(o).sort()])))
  if (process.env.WRITE_NAMES) console.log(JSON.stringify(found))
  expect(found).toEqual(LIST)
})
