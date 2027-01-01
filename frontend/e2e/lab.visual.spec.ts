import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt } from './support/adminApi'
import { AT, CUBE, openLab, openStill, openCube, frameOf, letSceneMove } from './support/lab'
import { inFrame } from './support/widgetFrame'
import { tileOf } from '../src/__TESTS__/support/mapTile'
import { LAB_BROWSER } from './support/labBrowser'

// The Lab (ADR-0188): an experiment runs in the widgets' closed frame, with the library this page hands it. The frame and its headers are the server's own, and
// the library is the one that is built from src/lab/library.ts, so the 3D drawn here and what is tried against the frame are what ships.
test.use({ launchOptions: LAB_BROWSER })

test('a change is written in a log that is not there until it is opened, under one line above the picture', async ({ page }, info) => {
  await openLab(page, CUBE)
  const line = (i: number) => `const part${i} = new THREE.Mesh(new THREE.BoxGeometry(1, 1, ${i}), new THREE.MeshStandardMaterial({ color: '#b04a2f' }))\n`
  let lines = 0
  await page.route('**/admin/api/lab/experiments/e1', (route) => {
    const build = { id: 'b1', kind: 'experiment', state: 'building', stage: 'writing', tokens: lines * 30, request: 'Red', try: 1, elapsed_seconds: 65 }
    return route.fulfill({ json: { id: 'e1', title: 'A red cube', created_at: AT, updated_at: AT, versions: [{ n: 1, request: 'A red cube that turns', state: 'ready', at: AT }, { n: 2, from: 1, request: 'More parts', state: 'building', at: AT }], build } })
  })
  await page.route('**/admin/api/lab/experiments/e1/written?*', (route) => {
    const from = Number(new URL(route.request().url()).searchParams.get('from'))
    lines += 30
    const text = Array.from({ length: lines }, (_l, i) => line(i)).join('')
    return route.fulfill({ json: { reply: 1, from, next: text.length, text: text.slice(from) } })
  })
  await openStill(page)
  const text = page.locator('[data-test="lab-terminal-text"]'), log = page.locator('[data-test="lab-log-toggle"]')
  const fromEnd = () => text.evaluate((e) => e.scrollHeight - e.scrollTop - e.clientHeight)
  await expect(page.locator('[data-test="lab-written"]')).toContainText('tokens/s', { timeout: 15_000 })
  await expect(page.locator('[data-test="lab-terminal"]')).toHaveCount(0)
  // The picture comes first, with one line above it that says a build runs.
  const seen = (await page.locator('[data-test="widget-frame"] iframe').boundingBox())!, stop = (await page.locator('[data-test="lab-stop"]').boundingBox())!
  expect(stop.y).toBeLessThan(seen.y)
  expect(seen.y - (stop.y + stop.height)).toBeLessThan(30)
  for (const name of ['lab-stop', 'lab-log-toggle']) await expectTapArea(page.locator(`[data-test="${name}"]`), info.project.name === 'mobile' ? 44 : 26)
  await lookAt(page, info, 'lab-log-closed', true)
  const frame = frameOf(page)
  await frame.evaluate(() => { Object.assign(globalThis, { stillHere: true }) })
  await log.click()
  await expect(page.locator('[data-test="lab-terminal-code"]')).toContainText('part35')
  await expect.poll(fromEnd).toBeLessThan(2)
  // Reading further up is not disturbed by what comes, until Follow.
  await text.evaluate((e) => { e.scrollTop = 100 })
  await expect(page.locator('[data-test="lab-terminal-follow"]')).toBeVisible()
  await page.waitForTimeout(2500)
  expect(await text.evaluate((e) => e.scrollTop)).toBe(100)
  await lookAt(page, info, 'lab-log-open')
  await page.locator('[data-test="lab-terminal-follow"]').click()
  await expect.poll(fromEnd).toBeLessThan(2)
  await expectNoSidewaysScroll(page)
  await log.click()
  await expect(page.locator('[data-test="lab-terminal"]')).toHaveCount(0)
  // Opening and closing it never started the picture again.
  expect(await frame.evaluate(() => (globalThis as unknown as { stillHere?: boolean }).stillHere)).toBe(true)
})

test('the Lab starts with a box, examples and the list of experiments', async ({ page }, info) => {
  await openLab(page, CUBE)
  await expect(page.locator('[data-test="session-group"]')).toHaveCount(2)
  await expect(page.getByRole('button', { name: 'Kept on top', exact: true })).toBeVisible()
  const [list, box] = [await page.locator('[data-test="session-group"]').first().boundingBox(), await page.locator('[data-test="lab-request"]').boundingBox()]
  if (info.project.name === 'mobile') expect(list!.y).toBeLessThan(box!.y)
  await expect(page.locator('[data-test="lab-make"]')).toBeDisabled()
  await page.locator('[data-test="lab-example"]').first().click()
  await expect(page.locator('[data-test="lab-request"]')).toHaveValue(/solar system/)
  await expect(page.locator('[data-test="lab-make"]')).toBeEnabled()
  // The example brings its category, whose other examples are then listed.
  await expect(page.getByRole('radiogroup', { name: 'Category', exact: true }).getByRole('radio', { name: 'Scene' })).toBeChecked()
  await expect(page.locator('[data-test="lab-example"]').filter({ hasText: 'Explain' })).toHaveCount(0)
  const filter = page.getByRole('radiogroup', { name: 'Show a category' })
  await filter.evaluate((e) => e.scrollIntoView({ block: 'center' }))
  for (const choice of await filter.getByRole('radio').all()) await expectTapArea(choice, info.project.name === 'mobile' ? 44 : 26)
  await filter.getByRole('radio', { name: 'Explain' }).click()
  await expect(page.locator('.session-row')).toHaveCount(1)
  await expect(page.locator('[data-test="lab-models"]')).toContainText('143.6K')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-start', true)
})

test('a running build shows what the model writes and how fast', async ({ page }, info) => {
  await openLab(page, CUBE)
  let polls = 0
  await page.route('**/admin/api/lab/experiments/e1', (route) => {
    polls++
    const build = { id: 'b1', kind: 'experiment', state: 'building', request: 'A town', try: 1, elapsed_seconds: 2 * polls, ...(polls < 2 ? { stage: 'asking' } : { stage: 'thinking', tokens: polls * 200 + (polls % 3) * 50 }) }
    return route.fulfill({ json: { id: 'e1', title: 'A red cube', created_at: AT, updated_at: AT, versions: [{ n: 1, request: 'A town', state: 'building', at: AT }], build } })
  })
  await page.locator('[data-test="lab-board"]').getByRole('button', { name: 'A red cube', exact: true }).click()
  await expect(page.locator('[data-test="lab-written"]')).toContainText('tokens/s', { timeout: 15_000 })
  await page.locator('[data-test="lab-log-toggle"]').click()
  await expect(page.locator('[data-test="lab-step"]')).toHaveCount(2)
  await expect(page.locator('[data-test="lab-speed"]')).toBeVisible({ timeout: 25_000 })
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-building', true)
})

test('an experiment draws in 3D in the closed frame, in the colours it asked for', async ({ page }, info) => {
  await openLab(page, CUBE)
  await openCube(page)
  await expect.poll(async () => Number(await inFrame(page).locator('#n').textContent())).toBeGreaterThan(5)
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  // The middle of the picture is the cube's red, not the background: the canvas is read in the frame's own page, in the picture it has just drawn.
  const middle = await inFrame(page).locator('canvas').screenshot()
  const [r, g, b] = await page.evaluate(async (png) => {
    const bitmap = await createImageBitmap(await (await fetch(`data:image/png;base64,${png}`)).blob())
    const canvas = new OffscreenCanvas(bitmap.width, bitmap.height)
    const context = canvas.getContext('2d')!
    context.drawImage(bitmap, 0, 0)
    return [...context.getImageData(bitmap.width / 2, bitmap.height / 2, 1, 1).data]
  }, middle.toString('base64'))
  expect(r).toBeGreaterThan(60)
  expect(r).toBeGreaterThan(3 * Math.max(g!, b!))
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-open', true)
})

// A page as they were made before the player: with a Pause and a Start again of its own.
const OWN = `<div id="box"></div><div class="row"><button id="p">Pause</button><button id="r">Start again</button><button id="d">Drop</button><input id="s" type="range" value="10"></div><p id="n">0</p><script>
const stage = stage3d(document.getElementById('box'), { height: 300 }), cube = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), new THREE.MeshStandardMaterial({ color: '#ff0000' }))
stage.scene.add(cube)
let t = 0
stage.onFrame((dt) => { t += dt; cube.rotation.y = t; document.getElementById('n').textContent = t.toFixed(2) })
document.getElementById('p').onclick = () => { stage.paused = !stage.paused }
document.getElementById('r').onclick = () => { t = 0 }
</script>`

test('it opens on its first picture; the player plays, waits, hurries and goes to a place, and is the only one', async ({ page }, info) => {
  await openLab(page, OWN)
  await openStill(page)
  const at = async () => Number(await inFrame(page).locator('#n').textContent())
  const bar = (name: string) => page.locator(`[data-test="lab-${name}"]`)
  await expect(bar('player')).toBeVisible()
  for (const name of ['Pause', 'Start again']) await expect(inFrame(page).getByRole('button', { name, exact: true })).toBeHidden()
  await expect(inFrame(page).getByRole('button', { name: 'Drop' })).toBeVisible()
  await page.waitForTimeout(400)
  expect(await at()).toBeCloseTo(1 / 60, 1)
  await lookAt(page, info, 'lab-first-picture', true)
  // The whole player is a line and one row under it, also on a phone.
  expect((await bar('player').boundingBox())!.height).toBeLessThan(100)
  await bar('player').evaluate((e) => e.scrollIntoView({ block: 'center' }))
  for (const name of ['play', 'again', 'speed-choice']) await expectTapArea(bar(name), info.project.name === 'mobile' ? 44 : 26)

  await bar('play').click()
  await expect.poll(at).toBeGreaterThan(0.5)
  await bar('play').click()
  await page.waitForTimeout(200)
  const held = await at()
  await page.waitForTimeout(300)
  expect(await at()).toBe(held)

  // Later, then earlier: its own Start again is used, so what was set on the page stays.
  await inFrame(page).locator('#s').fill('80')
  await bar('timeline').fill('20')
  await expect.poll(at, { timeout: 15_000 }).toBeGreaterThan(19.5)
  await expect(bar('time')).toHaveText('0:20')
  await bar('timeline').fill('5')
  await expect.poll(at, { timeout: 15_000 }).toBeCloseTo(5, 0)
  await expect(bar('time')).toHaveText('0:05')
  await expect(inFrame(page).locator('#s')).toHaveValue('80')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-player', true)
})

// As the builder is told to write one: it reads its slider as it steps, and says how it starts again.
const INPUTS = `<div id="box"></div><label>Size <input id="s" type="range" min="1" max="5" value="1"></label><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 300 }), cube = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), new THREE.MeshStandardMaterial({ color: '#ff0000' }))
stage.scene.add(cube)
let way = 0
onRestart(() => { way = 0 })
stage.onFrame((dt, time) => { way += dt; cube.scale.setScalar(Number(document.getElementById('s').value)); document.getElementById('n').textContent = [cube.scale.x, way.toFixed(2), time.toFixed(2)].join(' ') })
</script>`

const pictureOf = (page: Page) => page.locator('[data-test="widget-frame"] iframe')
/** Puts a picture taller than the window at its top, so that the picture alone would fill it. */
async function fillWithPicture(page: Page) {
  await pictureOf(page).evaluate((e) => e.scrollIntoView({ block: 'start' }))
  await page.waitForTimeout(300)
}
const TALL_CUBE = CUBE.replace("{ background: '#000000' }", "{ background: '#000000', height: 900 }")

test('Play stays at hand while the picture fills the window, which on a phone it has nearly to itself', async ({ page }, info) => {
  const phone = info.project.name === 'mobile'
  // What the bars of a phone's browser leave of its window.
  if (phone) await page.setViewportSize({ width: 390, height: 660 })
  await openLab(page, TALL_CUBE)
  await openStill(page)
  const play = page.locator('[data-test="lab-play"]'), tabs = page.getByRole('navigation', { name: 'Primary' })
  await fillWithPicture(page)
  const height = page.viewportSize()!.height
  const player = (await page.locator('[data-test="lab-player"]').boundingBox())!, seen = (await pictureOf(page).boundingBox())!
  // Cut to fit: all of the picture is above the player, and it is most of the window.
  expect(seen.y + seen.height).toBeLessThanOrEqual(player.y + 1)
  expect(player.y + player.height).toBeLessThanOrEqual(height + 1)
  expect(seen.height).toBeGreaterThan(height * 0.65)
  if (phone) {
    // From one edge to the other.
    expect(seen.width).toBe(await page.locator('#content').evaluate((e) => e.clientWidth))
    for (const name of ['play', 'again', 'speed-choice', 'timeline']) await expectTapArea(page.locator(`[data-test="lab-${name}"]`), 44)
    await expectNoSidewaysScroll(page)
  }
  await play.click()
  await expect(play).toHaveAccessibleName('Pause')
  await lookAt(page, info, 'lab-player-at-hand')
  if (!phone) return
  // The way back gives the menu back.
  await page.locator('#content').evaluate((e) => e.scrollTo(0, 0))
  await page.waitForTimeout(300)
  await lookAt(page, info, 'lab-phone-opened')
  await page.locator('[data-test="lab-back"]').click()
  await expect(page.locator('[data-test="lab-start"]')).toBeVisible()
  await expect(tabs).toBeVisible()
})

test.describe('with fingers', () => {
  test.use({ hasTouch: true, isMobile: true, viewport: { width: 390, height: 660 } })
  test.beforeEach(({ page: _page }, info) => test.skip(info.project.name !== 'mobile', 'a phone only'))

  test('the page still scrolls by the player when the picture takes every touch', async ({ page }) => {
    await openLab(page, TALL_CUBE)
    await openStill(page)
    await expect(page.locator('[data-test="lab-play"]')).toBeVisible()
    await fillWithPicture(page)
    const at = () => pictureOf(page).evaluate((e) => e.getBoundingClientRect().top)
    const before = await at(), time = (await page.locator('[data-test="lab-time"]').boundingBox())!
    const cdp = await page.context().newCDPSession(page)
const touch = (type: 'touchStart' | 'touchMove' | 'touchEnd', y = 0) => cdp.send('Input.dispatchTouchEvent', { type, touchPoints: type === 'touchEnd' ? [] : [{ x: time.x + time.width / 2, y }] })
    const from = time.y + time.height / 2
    await touch('touchStart', from)
    for (let gone = 20; gone <= 240; gone += 20) await touch('touchMove', from - gone)
    await touch('touchEnd')
    await expect.poll(at).toBeLessThan(before - 100)
  })

  test('Play is in the part of the page that is seen when the page is zoomed in', async ({ page }) => {
    await openLab(page, TALL_CUBE)
    await openStill(page)
    await expect(page.locator('[data-test="lab-play"]')).toBeVisible()
    await fillWithPicture(page)
    const cdp = await page.context().newCDPSession(page)
    const place = () => page.evaluate(() => {
      const v = window.visualViewport!, r = document.querySelector('[data-test="lab-play"]')!.getBoundingClientRect()
      const [x, y] = [r.x + r.width / 2, r.y + r.height / 2]
      const inside = r.left >= v.offsetLeft - 1 && r.right <= v.offsetLeft + v.width + 1 && r.top >= v.offsetTop && r.bottom <= v.offsetTop + v.height + 1
      return { x, y, inside, onScreen: Math.round(r.height * v.scale), hit: !!document.elementFromPoint(x, y)?.closest('[data-test="lab-play"]') }
    })
    const usual = await place()
    await cdp.send('Emulation.setPageScaleFactor', { pageScaleFactor: 2.5 })
    await expect.poll(async () => (await place()).inside).toBe(true)
    const zoomed = await place()
    expect(zoomed.hit).toBe(true)
    // As large to a finger as before.
    expect(Math.abs(zoomed.onScreen - usual.onScreen)).toBeLessThan(3)
    await page.touchscreen.tap(zoomed.x, zoomed.y)
    await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Pause')
    await cdp.send('Emulation.setPageScaleFactor', { pageScaleFactor: 1 })
    await expect.poll(async () => Math.round((await place()).y)).toBe(Math.round(usual.y))
  })
})

test('a slider is seen while the picture stands still, and keeps its value when it starts again or goes back', async ({ page }) => {
  await openLab(page, INPUTS)
  await openStill(page)
  const bar = (name: string) => page.locator(`[data-test="lab-${name}"]`)
  const said = async () => (await inFrame(page).locator('#n').textContent())!.split(' ').map(Number)
  await expect.poll(said).toEqual([1, 0.02, 0.02])
  await inFrame(page).locator('#s').fill('3')
  await expect.poll(said).toEqual([3, 0.02, 0.02])
  const frame = frameOf(page)
  await frame.evaluate(() => { Object.assign(globalThis, { stillHere: true }) })
  await bar('timeline').fill('12')
  await expect.poll(async () => (await said())[1], { timeout: 15_000 }).toBeGreaterThan(11.9)
  await bar('timeline').fill('4')
  await expect.poll(async () => (await said())[1], { timeout: 15_000 }).toBeCloseTo(4, 1)
  await expect(bar('time')).toHaveText('0:04')
  await bar('again').click()
  // Its first picture, with the size that was set, and the time of the stage from the start.
  await expect.poll(said).toEqual([3, 0.02, 0.02])
  await expect(bar('time')).toHaveText('0:00')
  await expect(inFrame(page).locator('#s')).toHaveValue('3')
  expect(await frame.evaluate(() => (globalThis as unknown as { stillHere?: boolean }).stillHere)).toBe(true)
})

test('a page that says on the stage how it starts again is heard as well', async ({ page }) => {
  await openLab(page, INPUTS.replace('onRestart(', 'stage.onRestart('))
  await openStill(page)
  const said = async () => (await inFrame(page).locator('#n').textContent())!.split(' ').map(Number)
  await expect.poll(said).toEqual([1, 0.02, 0.02])
  await inFrame(page).locator('#s').fill('3')
  await page.locator('[data-test="lab-again"]').click()
  await expect.poll(said).toEqual([3, 0.02, 0.02])
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
})

test('a page with several parts is shown whole, up to its own limit', async ({ page }) => {
  await openLab(page, '<div style="height: 1400px">Parts</div>')
  await openStill(page)
  await expect.poll(async () => (await page.locator('[data-test="widget-frame"] iframe').boundingBox())!.height).toBeGreaterThan(1390)
})

test('a flat page with a loop of its own is played, slowed and started again too', async ({ page }) => {
  await openLab(page, `<p id="n">0</p><script>
let n = 0
const turn = () => { document.getElementById('n').textContent = String(++n); requestAnimationFrame(turn) }
requestAnimationFrame(turn)
</script>`)
  await openStill(page)
  const n = async () => Number(await inFrame(page).locator('#n').textContent())
  await expect(page.locator('[data-test="lab-player"]')).toBeVisible()
  expect(await n()).toBe(1)
  await page.locator('[data-test="lab-timeline"]').fill('10')
  await expect.poll(n, { timeout: 15_000 }).toBeGreaterThan(590)
  await page.locator('[data-test="lab-again"]').click()
  await expect.poll(n, { timeout: 10_000 }).toBe(1)
  await expect(page.locator('[data-test="lab-time"]')).toHaveText('0:00')
})

test('a page that only answers to presses has no player, and answers at once', async ({ page }) => {
  await openLab(page, `<button id="b">Go</button><p id="n"></p><script>document.getElementById('b').onclick = () => setTimeout(() => { document.getElementById('n').textContent = 'done' }, 50)</script>`)
  await openStill(page)
  await inFrame(page).getByRole('button', { name: 'Go' }).click()
  await expect(inFrame(page).locator('#n')).toHaveText('done')
  await expect(page.locator('[data-test="lab-player"]')).toHaveCount(0)
  await expect(page.locator('[data-test="lab-restart"]')).toBeVisible()
})

/** A cube whose page counts in `drawn` how often it is drawn; `body` is what moves it. */
const counted = (body: string) => `<div id="box"></div><input id="s" type="range"><script>
const stage = stage3d(document.getElementById('box'))
const cube = new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#ff0000' }))
stage.scene.add(cube)
const gl = document.querySelector('canvas').getContext('webgl2'), draw = gl.drawElements.bind(gl)
globalThis.drawn = 0
gl.drawElements = (...a) => { drawn++; draw(...a) }
${body}
</script>`
const draws = async (page: Page, ms = 1500) => {
  const frame = frameOf(page)
  const read = () => frame.evaluate(() => (globalThis as unknown as { drawn: number }).drawn)
  await page.waitForTimeout(1500)
  const before = await read()
  await page.waitForTimeout(ms)
  return (await read()) - before
}

test('the tools on the picture zoom, shift and turn the view, and stay folded away until asked for', async ({ page }, info) => {
  await openLab(page, CUBE.replace('stage.fit()', 'globalThis.stage = stage; stage.camera.position.set(3, 4, 9)'))
  await openStill(page)
  const frame = frameOf(page)
  type Point = { x: number; y: number; z: number; distanceTo(p: unknown): number }
  type Held = { stage: { camera: { position: Point }; controls: { target: Point } } }
  const read = () => frame.evaluate(() => {
    const { camera, controls } = (globalThis as unknown as Held).stage
    const { x, y, z } = controls.target
    return { at: [camera.position.x, camera.position.y, camera.position.z].map(Math.round), off: camera.position.distanceTo(controls.target), shifted: Math.hypot(x, y, z) }
  })
  await page.waitForTimeout(300)
  // The script's own camera stays where it was put.
  const opened = await read()
  expect(opened).toMatchObject({ at: [3, 4, 9], shifted: 0 })
  const press = (name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()
  // Closed there is one button and nothing else, at every width.
  const folded = async () => {
    await expect(inFrame(page).getByRole('group', { name: 'View tools' }).locator('button:visible')).toHaveCount(1)
  }
  await folded()
  await press('View tools')
  // The three kinds at the top, and how to move under them; each large enough for a finger.
  const picture = (await inFrame(page).locator('canvas').boundingBox())!, bar = (await inFrame(page).getByRole('group', { name: 'View tools' }).boundingBox())!
  expect(bar.y - picture.y).toBeLessThan(20)
  for (const name of ['Move', 'Views', 'Inspect', 'Zoom in', 'Zoom out', 'Pan', 'Reset view', 'Free camera']) expect((await inFrame(page).getByRole('button', { name, exact: true }).boundingBox())!.width).toBeGreaterThanOrEqual(38)
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-tools')

  // How far off the cube, in the middle of all, is: a zoom goes to its face, and turns the view round that from then on.
  const away = async () => frame.evaluate(() => { const { x, y, z } = (globalThis as unknown as Held).stage.camera.position; return Math.hypot(x, y, z) })
  const first = await away()
  await press('Zoom in')
  await expect.poll(away).toBeLessThan(first * 0.9)
  await press('Zoom out')
  await press('Zoom out')
  await expect.poll(away).toBeGreaterThan(first * 1.1)

  const drag = async () => {
    await page.waitForTimeout(300)
    const at = (await inFrame(page).locator('canvas').boundingBox())!
    await page.mouse.move(at.x + 60, at.y + 160)
    await page.mouse.down()
    await page.mouse.move(at.x + 130, at.y + 200, { steps: 5 })
    await page.mouse.up()
    await page.waitForTimeout(300)
  }
  await inFrame(page).locator('canvas').scrollIntoViewIfNeeded()
  // A drag turns the view round the place it looks at, and shifts that only with Pan.
  const turned = (await read()).shifted
  await drag()
  expect(Math.abs((await read()).shifted - turned)).toBeLessThan(0.001)
  await press('Pan')
  await drag()
  expect(Math.abs((await read()).shifted - turned)).toBeGreaterThan(0.1)
  await press('Reset view')
  // For good: what was left of the drag does not carry it off again.
  await expect.poll(async () => (await read()).shifted).toBeLessThan(0.001)
  await page.waitForTimeout(400)
  expect((await read()).shifted).toBeLessThan(0.001)
  expect((await read()).at).toEqual([3, 4, 9])
  await press('Pan')
  await drag()
  expect((await read()).shifted).toBeLessThan(0.001)

  // One kind at a time.
  await press('Inspect')
  await expect(inFrame(page).getByRole('button', { name: 'Zoom in' })).toBeHidden()
  await press('Move')
  await expect(inFrame(page).getByRole('button', { name: 'Wireframe' })).toBeHidden()
  await press('View tools')
  await folded()
  // None of it is a press on the experiment itself, which would have started it.
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Play')
})

const HUT = `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 520 })
const put = (g, m, x, y, z) => { const o = new THREE.Mesh(g, m); o.position.set(x, y, z); stage.scene.add(o); return o }
globalThis.wall = put(fx.box(4, 2, 3, 0.03, 1), fx.surface('brick'), 0, 1, 0)
put(fx.box(4.6, 0.15, 3.6), fx.surface('wood'), 0, 2.08, 0)
put(fx.box(0.8, 1.5, 0.1), fx.surface('metal', { color: '#6f8296' }), 0, 0.75, 1.52)
const kinds = ['concrete', 'stone', 'rust', 'tiles', 'panels', 'asphalt', 'grass', 'earth', 'fabric']
kinds.forEach((k, i) => put(new THREE.SphereGeometry(0.45, 32, 24), fx.surface(k, { repeat: 2 }), -4 + i, 0.45, 3))
</script>`
test('ready surfaces draw, and the tools look from above, cut, measure, show the wires and see through', async ({ page }, info) => {
  // Every kind of tool in turn: longer than one limit allows when the suite runs many at once.
  test.slow()
  await openLab(page, HUT)
  await openStill(page)
  const frame = frameOf(page)
  const press = (name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()
  await page.waitForTimeout(500)
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-surfaces')
  await press('View tools')
  await press('Views')
  await press('Top')
  await press('Inspect')
  await press('Wireframe')
  type Held = { stage: { camera: { position: { x: number; y: number; z: number }; }; controls: { target: { x: number; z: number } }; renderer: { clippingPlanes: unknown[] } }; wall: { material: { opacity: number; wireframe: boolean } } }
  const read = () => frame.evaluate(() => {
    const { stage: { camera, controls, renderer }, wall } = globalThis as unknown as Held
    return { above: Math.hypot(camera.position.x - controls.target.x, camera.position.z - controls.target.z) < 0.1 && camera.position.y > 3, wires: wall.material.wireframe, cuts: renderer.clippingPlanes.length, solid: wall.material.opacity }
  })
  // The camera flies there: how long that takes is the browser's.
  await expect.poll(read).toEqual({ above: true, wires: true, cuts: 0, solid: 1 })
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-wires')
  for (const name of ['Views', '3D', 'Inspect', 'Wireframe', 'Section', 'X-ray']) await press(name)
  expect(await read()).toMatchObject({ above: false, wires: false, cuts: 1 })
  expect((await read()).solid).toBeLessThan(0.5)
  // What is cut can be seen while it is cut, and no tool is out of the picture.
  const picture = (await inFrame(page).locator('canvas').boundingBox())!, tools = (await inFrame(page).getByRole('group', { name: 'View tools' }).boundingBox())!
  expect(tools.y + tools.height).toBeLessThan(picture.y + picture.height * 0.4)
  for (const name of ['Wireframe', 'X-ray', 'Section', 'Measure']) {
    const b = (await inFrame(page).getByRole('button', { name, exact: true }).boundingBox())!
    expect(b.x).toBeGreaterThanOrEqual(tools.x)
    expect(b.x + b.width).toBeLessThanOrEqual(tools.x + tools.width)
  }
  await press('X-ray')
  await page.waitForTimeout(400)
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-section')
  for (const name of ['Section', 'Views', 'Front', 'Inspect', 'Measure', 'View tools']) await press(name)
  await expect(inFrame(page).getByRole('status')).toContainText('wide ×')
  const at = (await inFrame(page).locator('canvas').boundingBox())!
  for (const x of [0.46, 0.54]) await inFrame(page).locator('canvas').click({ position: { x: at.width * x, y: at.height * 0.5 } })
  await expect(inFrame(page).getByRole('status')).toContainText('apart')
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  // Measure is still on: the closed button says so.
  await expect(inFrame(page).locator('[data-lab-mark]')).toBeVisible()
})

test('a scene of kilometres is not cut off', async ({ page }) => {
  await openLab(page, `<div id="box"></div><script>
globalThis.stage = stage3d(document.getElementById('box'), { height: 200 })
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(9000, 9000, 9000), new THREE.MeshStandardMaterial()))
</script>`)
  await openStill(page)
  const frame = frameOf(page)
  await page.waitForTimeout(300)
  const { far, off } = await frame.evaluate(() => {
    const { camera, controls } = (globalThis as unknown as { stage: { camera: { far: number; position: { distanceTo(p: unknown): number } }; controls: { target: unknown } } }).stage
    return { far: camera.far, off: camera.position.distanceTo(controls.target) }
  })
  expect(far).toBeGreaterThan(off + 9000)
})

test('water, sky, smoke and glow draw in the closed frame', async ({ page }, info) => {
  await openLab(page, `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360, glow: true })
fx.sky(stage, { clouds: 0.6 })
const land = (x, z) => 3 - Math.hypot(x, z) * 0.5
const sea = fx.water(stage, { size: 30, cells: 48, ground: land })
sea.wave('left', 1, 3)
const smoke = fx.particles(stage, { max: 200 })
stage.onFrame(() => { smoke.emit({ position: [0, 3, 0], velocity: [0, 2, 0] }); document.getElementById('n').textContent = sea.heightAt(-10, 0) > 0.05 ? 'moved' : '' })
</script>`)
  await openCube(page)
  await expect(inFrame(page).locator('#n')).toHaveText('moved', { timeout: 20_000 })
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  await lookAt(page, info, 'lab-effects')
})

test('lava runs down a hill, burns it, hardens, and starts again from the same picture', async ({ page }, info) => {
  test.setTimeout(75_000)
  await openLab(page, `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360, glow: true })
const land = fx.land(stage, { size: 40, height: (x, z) => 9 * Math.exp(-(x * x + z * z) / 90), trees: 0.3 })
const lava = fx.liquid(stage, { kind: 'lava', size: 40, cells: 96 })
lava.source(1, 1, { rate: 1.5 })
const say = () => { document.getElementById('n').textContent = [lava.depthAt(1, 1) > 0, lava.heatAt(1, 1) > 0.8, lava.depthAt(6, 6) > 0].join(' ') }
const begin = () => { lava.run(2); say() }
begin()
onRestart(() => { land.reset(); lava.reset(); begin() })
stage.onFrame(say)
</script>`)
  await openStill(page)
  const said = inFrame(page).locator('#n')
  await expect(said).toHaveText('true true false', { timeout: 20_000 })
  await goTo(page, 15)
  await expect(said).toHaveText('true true true', { timeout: 30_000 })
  await lookAt(page, info, 'lab-liquid')
  await page.getByRole('button', { name: 'Start again' }).first().click()
  await expect(said).toHaveText('true true false')
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
})

test('a burst throws its pieces up, leaves them on the ground, and starts again empty', async ({ page }, info) => {
  test.setTimeout(75_000)
  const errors: string[] = []
  page.on('console', (m) => { if (m.type() === 'error' && /shader|WebGL|THREE/i.test(m.text())) errors.push(m.text()) })
  await openLab(page, `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360, glow: true })
fx.sky(stage)
fx.land(stage, { size: 40, height: (x, z) => 9 * Math.exp(-(x * x + z * z) / 90), climate: 'volcanic' })
const vent = fx.burst(stage, { kind: 'lava', at: [0, 9, 0], height: 14 })
stage.camera.position.set(0, 16, 42)
stage.controls.target.set(0, 12, 0)
vent.go()
const say = () => { document.getElementById('n').textContent = [vent.going, vent.mesh.count > 100].join(' ') }
stage.onFrame(say)
// Without it the player opens the page anew, and the burst would not have to put itself back.
onRestart(say)
</script>`)
  await openStill(page)
  const said = inFrame(page).locator('#n')
  await expect(said).toHaveText('true false', { timeout: 20_000 })
  await goTo(page, 1)
  await expect(said).toHaveText('true true', { timeout: 30_000 })
  await lookAt(page, info, 'lab-burst')
  await goTo(page, 6)
  await expect(said).toHaveText('false true', { timeout: 30_000 })
  const frame = frameOf(page)
  await frame.evaluate(() => { Object.assign(globalThis, { stillHere: true }) })
  await page.getByRole('button', { name: 'Start again' }).first().click()
  await expect(said).toHaveText('true false', { timeout: 20_000 })
  expect(await frameOf(page).evaluate(() => 'stillHere' in globalThis)).toBe(true)
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  expect(errors).toEqual([])
})

test('mud is poured from a height, carries what lies in its way, and all of it starts again', async ({ page }, info) => {
  test.setTimeout(75_000)
  await openLab(page, `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360 })
const land = fx.land(stage, { size: 40, height: (x, z) => 6 - x * 0.25 + z * z * 0.02, trees: 0.4 })
const world = fx.world(stage, { metre: 0.5 })
const crate = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), new THREE.MeshStandardMaterial({ color: '#d9822b' }))
crate.position.set(-3, 7.5, 0); stage.scene.add(crate)
const wood = world.add(crate, { material: 'wood' })
const mud = fx.liquid(stage, { kind: 'mud', size: 40, cells: 96, speed: 3 })
mud.source(-8, 0, { from: 14, radius: 1, rate: 6 })
const say = () => { document.getElementById('n').textContent = [mud.depthAt(-8, 0) > 0, crate.position.x > -1, wood.burning].join(' ') }
say()
onRestart(() => { land.reset(); world.reset(); mud.reset(); say() })
stage.onFrame(say)
</script>`)
  await openStill(page)
  const said = inFrame(page).locator('#n')
  await expect(said).toHaveText('false false false', { timeout: 20_000 })
  await goTo(page, 12)
  await expect(said).toHaveText('true true false', { timeout: 30_000 })
  await lookAt(page, info, 'lab-liquid-poured')
  await page.getByRole('button', { name: 'Start again' }).first().click()
  await expect(said).toHaveText('false false false')
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
})

test('a wheel zooms right up to the thing it points at, also one at the side, and not through it', async ({ page }) => {
  const small = "const small = new THREE.Mesh(new THREE.BoxGeometry(1, 1, 1), new THREE.MeshStandardMaterial({ color: '#00ff00' })); small.position.set(1.5, 0, 0); stage.scene.add(small); globalThis.stage = stage; stage.camera.position.set(0, 0, 12)"
  await openLab(page, CUBE.replace("'#ff0000' })))", "'#ff0000' }))).children.at(-1).position.set(-3, 0, 0)").replace('stage.fit()', small))
  await openStill(page)
  await page.waitForTimeout(300)
  const canvas = inFrame(page).locator('canvas')
  await canvas.scrollIntoViewIfNeeded()
  const at = (await canvas.boundingBox())!
  // The middle of the small cube's face, 11.5 off: half the height of the picture is tan(22.5°) of that.
  await page.mouse.move(at.x + at.width / 2 + ((1.5 / 11.5) / Math.tan(Math.PI / 8)) * (at.height / 2), at.y + at.height / 2)
  for (let i = 0; i < 60; i++) await page.mouse.wheel(0, -200)
  await page.waitForTimeout(300)
  const [x, y, z] = await frameOf(page).evaluate(() => { const { position: p } = (globalThis as unknown as { stage: { camera: { position: { x: number; y: number; z: number } } } }).stage.camera; return [p.x, p.y, p.z] })
  expect(Math.abs(x! - 1.5)).toBeLessThan(0.1)
  expect(Math.abs(y!)).toBeLessThan(0.1)
  expect(z!).toBeGreaterThan(0.5)
  expect(z!).toBeLessThan(0.8)
})

const CITY = `<div id="box"></div><p id="n"></p><button id="b">Hit</button><script>
const stage = stage3d(document.getElementById('box'), { height: 360 })
fx.sky(stage)
const city = fx.city(stage, { place: 'Testville', size: 150 })
const tell = () => { document.getElementById('n').textContent = [city.real, city.buildings.length, city.buildings.filter((b) => b.stands < b.height).length].join(' ') }
tell()
document.getElementById('b').onclick = () => { city.hit(0, 0, 200, 1, 10000); tell() }
stage.onFrame(tell)
onRestart(() => { city.reset(); tell() })
</script>`
type TileFeature = Parameters<typeof tileOf>[0][string][number]
/** Answers for the map of Around me: one tile with a hundred houses round the place that is found. */
async function serveMap(page: Page, off = false) {
  const asked: string[] = []
  const house = (i: number): TileFeature => { const [x, y] = [1650 + (i % 10) * 80, 1650 + Math.floor(i / 10) * 80]; return { type: 3, rings: [[[x, y], [x + 45, y], [x + 45, y + 45], [x, y + 45]]], tags: { render_height: 12 + (i % 7) * 6 } } }
  const street: TileFeature = { type: 2, rings: [[[1500, 1638], [2600, 1638]]], tags: { class: 'primary' } }
  const body = Buffer.from(tileOf({ building: Array.from({ length: 100 }, (_v, i) => house(i)), transportation: [street] }))
  await page.route('**/admin/api/places/names', (route) => {
    asked.push(route.request().postData() ?? '')
    if (off) return route.fulfill({ status: 503, json: { error: 'Around me is switched off: switch it on under Stacks, Places' } })
    return route.fulfill({ json: { places: [{ name: 'Testville', where: 'Nowhere', lat: -0.010986, lon: 0.010986 }] } })
  })
  await page.route('**/admin/api/places/tiles/streets/**', (route) => { asked.push(new URL(route.request().url()).pathname); return route.fulfill({ body, contentType: 'application/x-protobuf' }) })
  return asked
}

test('a city that is named is built from the map, with its credit under it, and Start again keeps it', async ({ page }, info) => {
  // A whole city drawn without a graphics card, beside the other tests.
  test.setTimeout(75_000)
  await openLab(page, CITY)
  const asked = await serveMap(page)
  // Played before anything is pressed: a press in the scene may start its time too, late, and a press on Play after it would stop it again.
  await openCube(page)
  const said = inFrame(page).locator('#n')
  await expect(said).toHaveText(/^true \d+ 0$/)
  const line = page.locator('[data-test="lab-city"]')
  await expect(line).toContainText('The city is Testville, Nowhere, from the map.')
  await expect(line.getByRole('link', { name: 'Data from OpenStreetMap' })).toBeVisible()
  // Its name alone is looked up: no position goes with it.
  expect(asked[0]).toBe('{"text":"Testville"}')
  await inFrame(page).locator('#b').click()
  await expect(said).not.toHaveText(/ 0$/, { timeout: 15_000 })
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-city')
  const before = asked.length
  await page.getByRole('button', { name: 'Start again' }).first().click()
  await expect(said).toHaveText(/^true \d+ 0$/)
  expect(asked).toHaveLength(before)
})

test('a city whose map cannot be read is an invented one, and the page says why', async ({ page }) => {
  test.setTimeout(75_000)
  await openLab(page, CITY)
  await serveMap(page, true)
  await openStill(page)
  await expect(inFrame(page).locator('#n')).toHaveText(/^false \d{3,} 0$/, { timeout: 60_000 })
  await expect(page.locator('[data-test="lab-city"]')).toContainText('switch it on under Stacks, Places')
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
})

const ball = (poly: string) => `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 360${poly} })
stage.scene.add(new THREE.Mesh(new THREE.SphereGeometry(2, 64, 48), fx.surface('brick')))
// What was drawn of the scene. The renderer's own count holds the last pass only, which with a graphics chip is one of the effects.
const gl = stage.renderer, render = gl.render.bind(gl)
gl.render = (scene, camera) => { render(scene, camera); if (scene === stage.scene) globalThis.drawn = gl.info.render.triangles }
</script>`
const drawnIn = (page: Page) => frameOf(page).evaluate(() => (globalThis as unknown as { drawn?: number }).drawn ?? 0)

test('the cars of a city float in a flood, and no car drives under water', async ({ page }, info) => {
  test.setTimeout(75_000)
  await openLab(page, `<div id="view"></div><script>
const stage = stage3d(document.getElementById('view'), { height: 240 })
const land = (x, z) => (z < -40 ? -3 : z < -34 ? -3 + (z + 40) / 2 : 0)
const sea = fx.water(stage, { size: 150, level: -0.1, cells: 64, ground: land })
const city = fx.city(stage, { style: 'low', size: 60, ground: false, traffic: 1 })
stage.camera.position.set(0, 14, -34)
stage.controls.target.set(0, 0, -8)
sea.wave('back', 1, 90)
stage.onFrame(() => {})
Object.assign(globalThis, { stage, sea, city })
</script>`)
  await openCube(page)
  const look = () => frameOf(page).evaluate(() => {
    const { sea, city } = globalThis as unknown as { sea: { depthAt: (x: number, z: number) => number }; city: { metre: number; group: { children: { isInstancedMesh?: boolean; count: number; instanceMatrix: { array: number[] } }[] } } }
    const cars = city.group.children.find((c) => c.isInstancedMesh)!, at = cars.instanceMatrix.array
    let [deep, low] = [0, 0]
    for (let i = 0; i < cars.count; i++) {
      if (sea.depthAt(at[16 * i + 12]! * city.metre, at[16 * i + 14]! * city.metre) < 3 * city.metre) continue
      deep++
      if (at[16 * i + 13]! < 0.25) low++
    }
    return { deep, low }
  })
  // To when the wave is in the town, without a picture on the way: drawn with software, those of a whole city would take a minute.
  await frameOf(page).evaluate(() => {
    const { stage: { renderer }, labClock } = globalThis as unknown as { stage: { renderer: { render: () => void } }; labClock: { goTo: (s: number) => void } }
    const draw = renderer.render
    renderer.render = () => {}
    Object.assign(globalThis, { drawAgain: () => { renderer.render = draw } })
    labClock.goTo(18)
  })
  await expect.poll(async () => (await look()).deep, { timeout: 40_000 }).toBeGreaterThan(20)
  await page.locator('[data-test="lab-play"]').click()
  const { deep, low } = await look()
  // One that the water has only just reached is still on its way up.
  expect(low).toBeLessThan(deep * 0.2)
  await frameOf(page).evaluate(() => (globalThis as unknown as { drawAgain: () => void }).drawAgain())
  await lookAt(page, info, 'lab-city-flood')
})

test('a scene is switched to low poly and back', async ({ page }, info) => {
  const drawn = () => drawnIn(page)
  await openLab(page, ball(''))
  await openStill(page)
  const press = (name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()
  await press('View tools')
  await press('Views')
  const area = (await inFrame(page).getByRole('button', { name: 'Low poly', exact: true }).boundingBox())!
  expect(Math.min(area.width, area.height)).toBeGreaterThanOrEqual(44)
  // Not before the ball has been drawn.
  await expect.poll(drawn).toBeGreaterThan(3)
  const full = await drawn()
  await press('Low poly')
  await expect.poll(drawn).toBeLessThan(full / 3)
  await expect(inFrame(page).getByRole('button', { name: 'Low poly', exact: true })).toHaveAttribute('aria-pressed', 'true')
  await lookAt(page, info, 'lab-low-poly')
  await press('Low poly')
  await expect.poll(drawn).toBe(full)
})

test('a page that was asked for in low poly is drawn so, and has no switch for it', async ({ page }) => {
  const press = (name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()
  await openLab(page, ball(", poly: 'low'"))
  await openStill(page)
  await press('View tools')
  await press('Views')
  await expect(inFrame(page).getByRole('button', { name: 'Top', exact: true })).toBeVisible()
  await expect(inFrame(page).getByRole('button', { name: 'Low poly', exact: true })).toHaveCount(0)
  // A ball of 64 by 48 has some 6000.
  expect(await drawnIn(page)).toBeLessThan(2000)
})

test('code runs in its editor when Start is pressed, and Start again ends a loop that never waits', async ({ page }, info) => {
  await openLab(page, `<div id="box"></div><script>codepad(document.getElementById('box'), { code: 'print("sum", 1 + 2)\\nif (await ask("Go on?") === "y") for (;;) {}' })</script>`)
  await openStill(page)
  const log = inFrame(page).getByRole('log')
  await expect(log).toHaveText('')
  await inFrame(page).getByRole('button', { name: 'Start' }).click()
  await expect(log).toContainText('sum 3')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-code')
  await inFrame(page).getByLabel('Go on?').fill('y')
  await inFrame(page).getByLabel('Go on?').press('Enter', { noWaitAfter: true })
  await page.waitForTimeout(500)
  await page.locator('[data-test="lab-restart"]').click()
  await expect(inFrame(page).getByRole('log')).toHaveText('')
  await expect(inFrame(page).getByRole('button', { name: 'Start' })).toBeEnabled()
})

test('a scene that is paused or still is hardly drawn', async ({ page }) => {
  await openLab(page, counted('stage.onFrame(() => { cube.rotation.y += 0.01 }); stage.paused = true'))
  await openCube(page)
  // Once a second, and each picture is two draws: the shadow and what is seen. A narrow screen may wake it once more after it opened, so it is given time to settle.
  await expect.poll(() => draws(page), { timeout: 15_000 }).toBeLessThanOrEqual(4)
  // A control that changes the scene is seen at once, though it is paused.
  const frame = frameOf(page)
  const before = await frame.evaluate(() => (globalThis as unknown as { drawn: number }).drawn)
  await inFrame(page).locator('#s').fill('80')
  await page.waitForTimeout(150)
  expect(await frame.evaluate(() => (globalThis as unknown as { drawn: number }).drawn)).toBeGreaterThan(before)
})

for (const [how, body] of [['the stage', 'stage.onFrame(() => { cube.rotation.y += 0.01 })'], ['a loop of its own', 'const turn = () => { cube.rotation.y += 0.01; requestAnimationFrame(turn) }; turn()'], ['a timer of its own', 'setInterval(() => { cube.rotation.y += 0.01 }, 30)']] as const) {
  test(`a scene that is moved by ${how} is drawn all the time`, async ({ page }) => {
    await openLab(page, counted(body))
    await openCube(page)
    expect(await draws(page)).toBeGreaterThan(12)
  })
}

test('an experiment that fails says so in its own words, and can be sent back', async ({ page }) => {
  await openLab(page, '<p>hi</p><script>nothing.here()</script>')
  await openStill(page)
  await expect(page.locator('[data-test="widget-problem"]')).toContainText('The experiment reported a problem')
  await expect(page.locator('[data-test="lab-fix"]')).toBeEnabled()
})

test('a slider leaves the word beside it whole', async ({ page }) => {
  await openLab(page, `<div class="row"><label id="l" style="display:inline-flex;align-items:center;gap:8px"><span id="w">Speed</span><input type="range"><span id="v">1.0×</span></label><button>Pause</button></div>`)
  await openStill(page)
  for (const id of ['#w', '#v']) expect((await inFrame(page).locator(id).boundingBox())!.height).toBeLessThan(30)
})

test.describe('the library opens no way out', () => {
  let http: Server
  let base = ''
  const hits: string[] = []
  test.beforeAll(async () => {
    http = createServer((req, res) => { hits.push(`${req.method} ${req.url}`); res.setHeader('Access-Control-Allow-Origin', '*'); res.end('ok') })
    http.on('connection', () => hits.push('tcp'))
    await new Promise<void>((done) => http.listen(0, '127.0.0.1', done))
    base = `http://127.0.0.1:${(http.address() as AddressInfo).port}`
  })
  test.beforeEach(() => { hits.length = 0 })
  test.afterAll(() => { http.closeAllConnections(); http.close() })

  const loaders = () => `<p id="done">done</p><script>
for (const make of [() => new THREE.TextureLoader().load('${base}/texture'), () => new THREE.FileLoader().load('${base}/file'), () => new THREE.ImageBitmapLoader().load('${base}/bitmap'),
  () => new THREE.AudioLoader().load('${base}/audio'), () => fetch('${base}/plain').catch(() => {})]) { try { make() } catch {} }
</script>`
  test('nothing the three.js loaders ask for leaves the frame', async ({ page }) => {
    await openLab(page, loaders())
    await openStill(page)
    await expect(inFrame(page).locator('#done')).toBeVisible()
    await page.waitForTimeout(1500)
    expect(hits).toEqual([])
  })
  test('the listener hears the loaders when nothing stops them', async ({ page }) => {
    await openLab(page, loaders(), true)
    await openStill(page)
    await expect.poll(() => hits.filter((h) => h.startsWith('GET')).length).toBeGreaterThan(1)
  })
})

const TABLE = `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360 })
const put = (g, m, x, y, z) => { const o = new THREE.Mesh(g, m); o.position.set(x, y, z); stage.scene.add(o); return o }
const world = fx.world(stage)
world.add(put(fx.box(6, 0.2, 2.4), fx.surface('wood'), 0, 1, 0), { fixed: true })
world.floor(0)
const row = Array.from({ length: 6 }, (_v, i) => world.add(put(new THREE.BoxGeometry(0.12, 0.9, 0.45), new THREE.MeshStandardMaterial({ color: '#c0392b' }), -1.8 + i * 0.5, 1.55, 0), { material: 'wood' }))
world.add(put(new THREE.SphereGeometry(0.18, 24, 16), new THREE.MeshStandardMaterial(), -2.8, 1.8, 0), { material: 'metal', speed: [3, 0, 0] })
const vase = world.add(put(new THREE.CylinderGeometry(0.2, 0.15, 0.6, 20), new THREE.MeshStandardMaterial({ color: '#7fb4c8' }), 2.4, 4, 0.6), { material: 'glass' })
let hits = 0
world.onHit(() => { hits++ })
stage.camera.position.set(3, 4, 7); stage.controls.target.set(0, 1.2, 0)
const tell = () => { document.getElementById('n').textContent = [world.ready, row.filter((t) => t.position.y < 1.5).length, vase.broken, hits > 5, row.map((t) => t.position.x.toFixed(5)).join()].join(' ') }
stage.onFrame(tell)
onRestart(() => { hits = 0 })
</script>`
/** Lets the page's time go to a place, by its own timeline. */
const goTo = (page: Page, seconds: number) => page.locator('[data-test="lab-timeline"]').fill(String(seconds))

test('dominoes on a table fall by the physics of the frame, a vase breaks, and Start again stands them up for the same fall', async ({ page }, info) => {
  await openLab(page, TABLE)
  await openStill(page)
  const said = inFrame(page).locator('#n')
  await expect(said).toHaveText(/^true 0 false false -1\.(8|79)/, { timeout: 20_000 })
  await goTo(page, 5)
  await expect(said).toHaveText(/^true 6 true true /, { timeout: 20_000 })
  await expect(page.locator('[data-test="lab-time"]')).toHaveText('0:05')
  const end = await said.textContent()
  await lookAt(page, info, 'lab-world')
  await page.getByRole('button', { name: 'Start again' }).first().click()
  await expect(said).toHaveText(/^true 0 false false -1\.(8|79)/)
  await goTo(page, 8)
  await expect(said).toHaveText(/^true 6 true true /, { timeout: 20_000 })
  await expect(page.locator('[data-test="lab-time"]')).toHaveText('0:08')
  expect(await said.textContent()).toBe(end)
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
})

test('moons go round a planet where there is no ground, and snow lies on what has no roof over it', async ({ page }, info) => {
  await openLab(page, `<div id="box"></div><p id="n"></p><script>
const stage = stage3d(document.getElementById('box'), { height: 360, light: 'space' })
const ball = (r, c, x) => { const o = new THREE.Mesh(new THREE.SphereGeometry(r, 32, 20), new THREE.MeshStandardMaterial({ color: c })); o.position.x = x; stage.scene.add(o); return o }
const world = fx.world(stage, { place: 'space' })
world.pull(world.add(ball(2, '#3f6fbf', 0), { fixed: true }), 90)
const moons = [4, 6, 9].map((r) => world.add(ball(0.35, '#cccccc', r), { material: 'stone', speed: [0, 0, Math.sqrt(90 / r)] }))
const air = fx.weather(stage, { snow: 1 })
stage.camera.position.set(0, 12, 16)
stage.onFrame(() => { document.getElementById('n').textContent = [...moons.map((m) => m.position.length().toFixed(1)), air.lies.toFixed(1)].join(' ') })
</script>`)
  await openStill(page)
  await expect(inFrame(page).locator('#n')).toHaveText('4.0 6.0 9.0 0.4', { timeout: 20_000 })
  await goTo(page, 13)
  await expect(inFrame(page).locator('#n')).toHaveText('4.0 6.0 9.0 1.0', { timeout: 25_000 })
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  await lookAt(page, info, 'lab-moons')
})

const COUNTRY = `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 520 })
const land = globalThis.land = fx.land(stage, { size: 60, height: (x, z) => 2 + 2 * Math.sin(x / 14) * Math.cos(z / 16), climate: 'meadow', around: 'hills', trees: 0.5, villages: 0.6, seed: 3 })
const barn = new THREE.Mesh(new THREE.BoxGeometry(6, 4, 8), fx.surface('wood'))
barn.position.set(0, land.heightAt(0, 0) + 2, 0)
stage.scene.add(barn)
const herds = globalThis.herds = [fx.life(stage, { kind: 'sheep', count: 14, at: [12, 8], spread: 9, seed: 2 }), fx.life(stage, { kind: 'person', count: 4, at: [-8, 8], spread: 5, seed: 4 })]
let struck = false
stage.onFrame((dt, time) => {
  if (time < 1.5 || struck) return
  struck = true
  land.crater(16, 0, 5, 2)
  herds[0].remove(12, 8, 40)
})
onRestart(() => { struck = false; land.reset() })
</script>`
test('a scene in the open goes on to the horizon, sheep and people live on it, and Start again puts them back', async ({ page }, info) => {
  test.setTimeout(75_000)
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('console', (m) => { if (m.type() === 'error' && /shader|WebGL|THREE/i.test(m.text())) errors.push(m.text()) })
  await openLab(page, COUNTRY)
  await openCube(page)
  type Held = { labClock: { time: number }; land: { heightAt(x: number, z: number): number }; herds: { members: { x: number; y: number; z: number; gone?: boolean }[] }[] }
  const read = () => frameOf(page).evaluate(() => {
    const { labClock, land, herds } = globalThis as unknown as Held
    const off = herds[1]!.members.map((m) => Math.abs(m.y - land.heightAt(m.x, m.z)))
    return { time: labClock.time, deep: land.heightAt(16, 0), sheep: herds[0]!.members.filter((m) => !m.gone).length, people: herds[1]!.members.length, off: Math.max(...off) }
  })
  const first = await read()
  expect(first).toMatchObject({ sheep: 14, people: 4 })
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-country')
  await page.locator('[data-test="lab-speed-choice"]').selectOption('4')
  await expect.poll(async () => (await read()).time, { timeout: 45_000 }).toBeGreaterThan(2)
  const after = await read()
  expect(after.deep).toBeLessThan(first.deep - 1)
  expect(after).toMatchObject({ sheep: 0, people: 4 })
  expect(after.off).toBeLessThan(0.5)
  await page.locator('[data-test="lab-play"]').click()
  await page.locator('[data-test="lab-again"]').click()
  await expect.poll(async () => (await read()).time, { timeout: 15_000 }).toBeLessThan(1)
  expect(await read()).toMatchObject({ sheep: 14, people: 4 })
  expect((await read()).deep).toBeCloseTo(first.deep, 1)
  expect(errors).toEqual([])
})

const STRUCK = `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 520, glow: true })
fx.sky(stage)
const city = globalThis.city = fx.city(stage, { style: 'old', size: 150, traffic: 0.2, seed: 5 })
const rock = globalThis.rock = new THREE.Group()
rock.add(new THREE.Mesh(new THREE.IcosahedronGeometry(3, 2), fx.surface('stone')), new THREE.PointLight('#ff7a2a', 400))
stage.scene.add(rock)
stage.follow(rock, [30, 40, 60])
let struck = false
stage.onFrame((dt, time) => {
  rock.position.set(0, Math.max(0, 60 - 60 * time), 0)
  if (time < 1 || struck) return
  struck = true
  rock.visible = false
  city.crater(0, 0, 12)
  city.burn(city.hit(0, 0, 60, 1.6), 60)
  stage.fly([60, 80, 90], [0, 0, 0], 1.5)
})
onRestart(() => { struck = false; rock.visible = true; city.reset() })
</script>`
test('what strikes a city leaves a crater, fires and ruins, and Start again puts all of it back', async ({ page }, info) => {
  test.setTimeout(75_000)
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  page.on('console', (m) => { if (m.type() === 'error' && /shader|WebGL|THREE/i.test(m.text())) errors.push(m.text()) })
  await openLab(page, STRUCK)
  await openCube(page)
  // The story begins anew once the scene may take the camera along.
  await letSceneMove(page)
  await page.locator('[data-test="lab-again"]').click()
  await page.locator('[data-test="lab-speed-choice"]').selectOption('4')
  type Held = { labClock: { time: number }; city: { heightAt(x: number, z: number): number; buildings: { stands: number; height: number }[] }; rock: { visible: boolean }; stage: { camera: { position: { x: number; y: number; z: number } } } }
  const read = () => frameOf(page).evaluate(() => {
    const { labClock, city, rock, stage } = globalThis as unknown as Held
    const { x, y, z } = stage.camera.position
    return { time: labClock.time, deep: city.heightAt(0, 0), down: city.buildings.filter((b) => b.stands < b.height).length, rock: rock.visible, at: [x, y, z].map(Math.round) }
  })
  await expect.poll(async () => (await read()).time, { timeout: 45_000 }).toBeGreaterThan(3)
  const after = await read()
  expect(after).toMatchObject({ rock: false, at: [60, 80, 90] })
  expect(after.deep).toBeLessThan(-2)
  expect(after.down).toBeGreaterThan(50)
  await lookAt(page.locator('[data-test="widget-frame"]'), info, 'lab-crater')
  await page.locator('[data-test="lab-play"]').click()
  await page.locator('[data-test="lab-again"]').click()
  await expect.poll(async () => (await read()).time, { timeout: 15_000 }).toBeLessThan(1)
  const again = await read()
  expect(again).toMatchObject({ down: 0, rock: true })
  expect(again.deep).toBeGreaterThanOrEqual(0)
  expect(again.at[1]).toBeGreaterThan(90)
  expect(errors).toEqual([])
})

const FOLLOWED = `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 520 })
const ball = globalThis.ball = new THREE.Mesh(new THREE.SphereGeometry(1, 24, 16), fx.surface('metal'))
stage.scene.add(ball, new THREE.Mesh(new THREE.BoxGeometry(60, 0.2, 10), fx.surface('concrete')))
stage.follow(ball, [0, 4, 14])
stage.onFrame((dt, time) => { ball.position.set(Math.min(20, time * 2) - 10, 1.1, 0) })
</script>`
test('a view that follows something can be zoomed, and goes on following from there', async ({ page }) => {
  await openLab(page, FOLLOWED)
  await openCube(page)
  await letSceneMove(page)
  type Held = { stage: { camera: { position: { x: number; y: number; z: number } } }; ball: { position: { x: number } } }
  const read = () => frameOf(page).evaluate(() => {
    const { stage, ball } = globalThis as unknown as Held
    const { x, y, z } = stage.camera.position
    return { ball: ball.position.x, beside: x - ball.position.x, y, z }
  })
  await expect.poll(async () => (await read()).ball, { timeout: 15_000 }).toBeGreaterThan(-9)
  await expect.poll(async () => Math.abs((await read()).beside)).toBeLessThan(0.05)
  const before = await read()
  // The 0 turns a -0 into 0, which toEqual tells apart.
  expect([before.beside, before.y, before.z].map((v) => Number(v.toFixed(1)) + 0)).toEqual([0, 5.1, 14])
  await inFrame(page).getByRole('button', { name: 'View tools' }).click()
  await inFrame(page).getByRole('button', { name: 'Zoom in' }).click()
  await expect.poll(async () => (await read()).z).toBeLessThan(12.5)
  const zoomed = await read()
  await expect.poll(async () => (await read()).ball, { timeout: 15_000 }).toBeGreaterThan(zoomed.ball + 2)
  const later = await read()
  expect(Math.abs(later.beside)).toBeLessThan(1)
  expect(Math.abs(later.z - zoomed.z)).toBeLessThan(0.8)
})

const travelling = (move: string) => `<div id="box"></div><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 520 })
const ball = new THREE.Mesh(new THREE.SphereGeometry(2, 24, 16), fx.surface('metal'))
stage.scene.add(ball)
${move}
onRestart(() => {})
</script>`
for (const [name, move, end] of [['following', 'stage.follow(ball, [0, 6, 18], 2)', [0, 6, 18]]] as const) {
  test(`${name} that a page asks for as it is built begins with the whole scene in view, arrives, and is made again at Start again`, async ({ page }) => {
    test.setTimeout(60_000)
    await openLab(page, travelling(move))
    await openStill(page)
    const read = () => frameOf(page).evaluate(() => (globalThis as unknown as { stage: { camera: { position: { toArray(): number[] } } } }).stage.camera.position.toArray())
    const opened = await read()
    expect(Math.hypot(...opened)).toBeGreaterThan(4)
    await page.locator('[data-test="lab-play"]').click()
    // To follow something is the scene moving the camera, which the owner lets it.
    await letSceneMove(page)
    const arrives = () => expect.poll(async () => (await read()).map((v) => Number(v.toFixed(1))), { timeout: 20_000 }).toEqual(end)
    await arrives()
    await page.locator('[data-test="lab-play"]').click()
    await page.locator('[data-test="lab-again"]').click()
    // The view stays where it is unless the scene may move it.
    await expect.poll(async () => Math.hypot(...(await read()).map((v, i) => v - opened[i]!)), { timeout: 20_000 }).toBeLessThan(0.5)
    await page.locator('[data-test="lab-play"]').click()
    await arrives()
  })
}

test('a page that flies the camera as it is built or for a button opens at the end of its flight and stays there until the owner lets the scene move the view', async ({ page }) => {
  test.setTimeout(60_000)
  await openLab(page, travelling("stage.fly([20, 8, 0], [0, 0, 0], 2); stage.onFrame(() => {}); inputs.button('Send the wave', () => { globalThis.sent = true; stage.fly([0, 30, 5], [0, 0, 0], 0.3) })"))
  await openStill(page)
  const read = () => frameOf(page).evaluate(() => (globalThis as unknown as { stage: { camera: { position: { toArray(): number[] } } } }).stage.camera.position.toArray().map((v) => Number(v.toFixed(1)) + 0))
  await expect.poll(read).toEqual([20, 8, 0])
  const wave = page.getByRole('button', { name: 'Send the wave', exact: true })
  const press = async () => {
    if (!await wave.isVisible()) await page.locator('[data-test="lab-inputs-toggle"]').click()
    // The banner of this test's page leaves the button under a phone's player row, and a press in the moment of a scroll lands on the picture.
    await wave.evaluate((button) => button.scrollIntoView({ block: 'center' }))
    await page.waitForTimeout(700)
    await wave.click()
  }
  await press()
  await expect.poll(() => frameOf(page).evaluate(() => (globalThis as unknown as { sent?: boolean }).sent)).toBe(true)
  await page.waitForTimeout(1000)
  expect(await read()).toEqual([20, 8, 0])
  await letSceneMove(page)
  await expect.poll(read, { timeout: 15_000 }).toEqual([0, 30, 5])
})

const FRACTAL = `<div id="code"></div><script>
codepad(document.getElementById('code'), { height: 300, code: [
  'const zoom = slider("Zoom", 1, { min: 1, max: 60, step: 0.5 })',
  'const steps = slider("Steps", 120, { min: 20, max: 400 })',
  '',
  '// How many steps a point takes to escape; steps when it never does.',
  'function escapes(cx, cy) {',
  '  let x = 0, y = 0, n = 0',
  '  while (x * x + y * y < 4 && n < steps) { [x, y] = [x * x - y * y + cx, 2 * x * y + cy]; n++ }',
  '  return n',
  '}',
  'const g = picture(640, 400)',
  'const image = g.createImageData(640, 400)',
  'for (let py = 0; py < 400; py++) for (let px = 0; px < 640; px++) {',
  '  const n = escapes(-0.7436 + (px - 320) / (200 * zoom), 0.1318 + (py - 200) / (200 * zoom))',
  '  const t = n === steps ? 0 : Math.sqrt(n / steps)',
  '  image.data.set([255 * t, 180 * t * t, 90 + 120 * t, 255], (py * 640 + px) * 4)',
  '}',
  'g.putImageData(image, 0, 0)',
  'print("zoom", zoom)',
].join('\\n') })
</script>`

test('code draws a picture in the closed frame, and a slider of the program draws it again', async ({ page }, info) => {
  await openLab(page, FRACTAL)
  await openStill(page)
  const frame = inFrame(page), canvas = frame.locator('canvas')
  await expect(canvas).toHaveCount(0)
  await frame.getByRole('button', { name: 'Start' }).click()
  await expect(frame.getByRole('log')).toHaveText('zoom 1')
  const sum = () => canvas.evaluate((c: HTMLCanvasElement) => c.getContext('2d')!.getImageData(0, 0, c.width, c.height).data.reduce((n, v) => n + v, 0))
  const first = await sum()
  const zoom = frame.getByRole('slider', { name: 'Zoom' })
  await zoom.focus()
  for (let i = 0; i < 6; i++) await zoom.press('PageUp')
  await expect(frame.getByRole('log')).not.toHaveText('zoom 1')
  await expect.poll(sum).not.toBe(first)
  await expect(zoom).toBeFocused()
  // It fits the page, whose frame has grown with it.
  const [seen, all] = [(await canvas.boundingBox())!, (await page.locator('[data-test="widget-frame"] iframe').boundingBox())!]
  expect(seen.x + seen.width).toBeLessThanOrEqual(all.x + all.width)
  expect(seen.y + seen.height).toBeLessThanOrEqual(all.y + all.height)
  await expectNoSidewaysScroll(page)
  await canvas.scrollIntoViewIfNeeded()
  await lookAt(page, info, 'lab-fractal')
})

const SHIP = `<div id="box"></div><p class="muted">A hull with a blue stripe whose side lies in the side of the hull, the way a model writes a ship without ever seeing it.</p><script>
const stage = globalThis.stage = stage3d(document.getElementById('box'), { height: 420, light: 'none' })
const ship = new THREE.Group()
const shape = new THREE.Shape()
;[[-23, -3.6], [-22, -4.3], [-6, -4.35], [10, -4.35], [18.5, -3.7], [23, 0], [18.5, 3.7], [10, 4.35], [-6, 4.35], [-22, 4.3], [-23, 3.6]].forEach(([x, y], i) => (i ? shape.lineTo(x, y) : shape.moveTo(x, y)))
const geometry = new THREE.ExtrudeGeometry(shape, { depth: 5, bevelThickness: 0.07, bevelSize: 0.07, bevelSegments: 2 }).rotateX(-Math.PI / 2).translate(0, -1.8, 0)
globalThis.hull = new THREE.Mesh(geometry, new THREE.MeshBasicMaterial({ color: '#ffffff' }))
const stripe = new THREE.Mesh(new THREE.BoxGeometry(29.5, 0.62, 0.1), new THREE.MeshBasicMaterial({ color: '#0000ff' }))
stripe.position.set(-6.2, 2.3, 4.37)
// A red mark a hand's breadth behind the side: what lies apart stays hidden.
const behind = new THREE.Mesh(new THREE.BoxGeometry(8, 0.6, 0.1), new THREE.MeshBasicMaterial({ color: '#ff0000' }))
behind.position.set(0, 0.6, 4.27)
ship.add(hull, stripe, behind)
ship.rotation.set(0.03, -0.25, 0.02)
stage.scene.add(ship)
stage.camera.position.set(6, 9, 38)
stage.controls.target.set(-2, 1, 0)
</script>`
test('two faces on one plane do not flicker, and the words of the experiment stand under its controls', async ({ page }, info) => {
  await openLab(page, SHIP)
  await openStill(page)
  await page.waitForTimeout(600)
  // The points of the stripe with the hull there, against those it has when it stands alone.
  const seen = await frameOf(page).evaluate(() => {
    const { hull, labPictures } = globalThis as unknown as { hull: { visible: boolean }; labPictures: { draw: () => boolean }[] }
    const canvas = document.querySelector('canvas')!
    const count = () => {
      const pen = Object.assign(document.createElement('canvas'), { width: canvas.width, height: canvas.height }).getContext('2d')!
      labPictures[0]!.draw()
      pen.drawImage(canvas, 0, 0)
      const data = pen.getImageData(0, 0, canvas.width, canvas.height).data
      let [blue, red] = [0, 0]
      for (let i = 0; i < data.length; i += 4) {
        if (data[i + 2]! > 180 && data[i]! < 90 && data[i + 1]! < 90) blue++
        if (data[i]! > 180 && data[i + 1]! < 90 && data[i + 2]! < 90) red++
      }
      return { blue, red }
    }
    const together = count()
    hull.visible = false
    const alone = count()
    hull.visible = true
    return { together, alone }
  })
  expect(seen.alone.blue).toBeGreaterThan(200)
  expect(seen.together.blue / seen.alone.blue).toBeGreaterThan(0.95)
  expect(seen.alone.red).toBeGreaterThan(50)
  expect(seen.together.red).toBe(0)
  await expect(page.locator('[data-test="widget-problem"]')).toHaveCount(0)
  const note = page.locator('[data-test="lab-note"]')
  await expect(note).toContainText('A hull with a blue stripe')
  await expect(inFrame(page).locator('p.muted')).toBeHidden()
  // A phone shows the picture and no words under it.
  if (info.project.name === 'mobile') await expect(note).toBeHidden()
  else expect((await note.boundingBox())!.y).toBeGreaterThan((await page.locator('[data-test="widget-frame"]').boundingBox())!.y)
})

const SLIDERS = `<div id="box"></div><script>
const stage = stage3d(document.getElementById('box'), { height: 560 })
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#c33' })))
stage.fit()
stage.onFrame(() => {})
inputs.slider('Weather', { min: 0, max: 100, value: 0 }, () => {})
inputs.slider('Time of day', { min: 5, max: 24, value: 9 }, () => {})
</script>`
test('on a phone the picture leaves both sliders and the player in view with it', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'a phone only')
  // What the bars of a phone's browser leave of its window.
  await page.setViewportSize({ width: 390, height: 660 })
  await openLab(page, SLIDERS)
  await openStill(page)
  const picture = page.locator('[data-test="widget-frame"] iframe'), last = page.getByRole('slider', { name: 'Time of day' }), player = page.locator('[data-test="lab-player"]')
  // Folded, the picture has their room; the button in the player's row opens them.
  await expect.poll(async () => (await picture.boundingBox())!.height).toBeGreaterThan(420)
  await expect(last).toBeHidden()
  const folded = (await picture.boundingBox())!.height
  await page.locator('[data-test="lab-inputs-toggle"]').click()
  // The two sliders stand side by side and take one row of it.
  await expect.poll(async () => (await picture.boundingBox())!.height).toBeLessThan(folded - 50)
  await picture.evaluate((e) => e.scrollIntoView({ block: 'start' }))
  await page.waitForTimeout(400)
  const [shown, slider, bar] = [(await picture.boundingBox())!, (await last.boundingBox())!, (await player.boundingBox())!]
  expect(shown.y).toBeGreaterThanOrEqual(0)
  expect(slider.y + slider.height).toBeLessThanOrEqual(bar.y + 1)
  expect(bar.y + bar.height).toBeLessThanOrEqual(661)
  await lookAt(page, info, 'lab-phone-controls')
})

// Each step takes 60 ms of the real clock: a picture that cannot keep up.
const HEAVY = `<div id="box"></div><script>
const stage = stage3d(document.getElementById('box'), { height: 320 })
const cube = new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#c33' }))
stage.scene.add(cube)
stage.fit()
stage.onFrame((dt) => { cube.rotation.y += dt; const from = labClock.now(); while (labClock.now() - from < 60); })
</script>`
test('a picture that cannot keep up has fewer points while it moves, and all of them when it stops', async ({ page }) => {
  test.slow()
  await openLab(page, HEAVY)
  await openStill(page)
  const points = () => inFrame(page).locator('canvas').evaluate((c: HTMLCanvasElement) => c.width / (c.clientWidth * Math.min(2, devicePixelRatio)))
  await expect.poll(points).toBeCloseTo(1, 1)
  await page.getByRole('button', { name: 'Play', exact: true }).click()
  await expect.poll(points, { timeout: 30_000 }).toBeLessThan(0.9)
  await page.getByRole('button', { name: 'Pause', exact: true }).click()
  await expect.poll(points).toBeCloseTo(1, 1)
})
