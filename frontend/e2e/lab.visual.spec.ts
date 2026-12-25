import { createServer, type Server } from 'node:http'
import type { AddressInfo } from 'node:net'
import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'
import { inFrame, serveFrame } from './support/widgetFrame'

// The Lab (ADR-0188): an experiment runs in the widgets' closed frame, with the library this page hands it. The frame and its headers are the server's own, and
// the library is the one that is built from src/lab/library.ts, so the 3D drawn here and what is tried against the frame are what ships.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })

const AT = '2026-12-20T09:00:00Z'
const brief = (id: string, title: string, more: object = {}) => ({ id, title, pinned: false, state: 'ready', updated_at: AT, ...more })
const CUBE = `<div id="box"></div><p id="n">0</p><script>
const stage = stage3d(document.getElementById('box'), { background: '#000000' })
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#ff0000' })))
stage.fit()
let n = 0
stage.onFrame(() => { document.getElementById('n').textContent = String(++n) })
</script>`

async function openLab(page: Page, code: string, open = false) {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [] },
    '/lab/experiments': { experiments: [brief('e1', 'A red cube'), brief('e2', 'Kept on top', { pinned: true }), brief('e3', 'Not finished', { state: 'failed' })] },
    '/lab/experiments/e1': { id: 'e1', title: 'A red cube', created_at: AT, updated_at: AT, versions: [{ n: 1, request: 'A red cube that turns', state: 'ready', at: AT }] },
    '/lab/experiments/e1/versions/1': { code },
  } })
  await serveFrame(page, open)
  await page.goto('dashboard?board=lab-view')
  await expect(page.locator('[data-test="lab-start"]')).toBeVisible()
}
/** Opens the experiment and waits until its frame runs: the dev server builds the library when the first one is opened, which takes some seconds. */
async function openCube(page: Page) {
  await page.locator('[data-test="lab-board"]').getByRole('button', { name: 'A red cube', exact: true }).click()
  await expect(page.locator('[data-test="lab-play"]')).toBeVisible()
  await expect(page.locator('[data-test="widget-frame"]')).toHaveCount(0)
  await page.locator('[data-test="lab-play"]').click()
  await expect(page.locator('[data-test="widget-frame"] iframe:not(.invisible)')).toBeVisible({ timeout: 25_000 })
}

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
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-start', true)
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
  const frame = page.frames().find((f) => f.url().includes('/widgets/frame'))!
  const read = () => frame.evaluate(() => (globalThis as unknown as { drawn: number }).drawn)
  await page.waitForTimeout(1500)
  const before = await read()
  await page.waitForTimeout(ms)
  return (await read()) - before
}

test('the switches on the picture turn the view, the axes and the shadows on and off', async ({ page }, info) => {
  await openLab(page, CUBE.replace('stage.fit()', 'globalThis.stage = stage; stage.camera.position.set(3, 4, 9)'))
  await openCube(page)
  const frame = page.frames().find((f) => f.url().includes('/widgets/frame'))!
  type Held = { stage: { camera: { position: { x: number; y: number; z: number } }; controls: { enabled: boolean }; sun: { castShadow: boolean }; scene: { children: { type: string; visible: boolean }[] } } }
  const read = () => frame.evaluate(() => {
    const { camera, controls, sun, scene } = (globalThis as unknown as Held).stage
    return { at: [camera.position.x, camera.position.y, camera.position.z].map(Math.round), moves: controls.enabled, shadows: sun.castShadow, axes: scene.children.some((c) => c.type === 'AxesHelper' && c.visible) }
  })
  await page.waitForTimeout(300)
  // The script's own camera stays where it was put.
  expect(await read()).toEqual({ at: [3, 4, 9], moves: true, shadows: true, axes: false })
  const press = (name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()
  await expect(inFrame(page).getByRole('button', { name: 'Axes' })).toBeHidden()
  await press('View')
  await lookAt(page, info, 'lab-switches')
  for (const name of ['Move', 'Axes', 'Shadows']) await press(name)
  expect(await read()).toMatchObject({ moves: false, shadows: false, axes: true })
  for (const name of ['Move', 'Axes', 'Shadows']) await press(name)
  expect(await read()).toMatchObject({ moves: true, shadows: true, axes: false })
  const far = () => frame.evaluate(() => {
    const { camera } = (globalThis as unknown as { stage: { camera: { position: { length(): number } } } }).stage
    return camera.position.length()
  })
  // A turned view goes back to how the picture opened, which here is where the script put it.
  const was = await far()
  await frame.locator('canvas').dispatchEvent('wheel', { deltaY: 600 })
  await expect.poll(far).toBeGreaterThan(was + 0.2)
  await press('Reset view')
  await expect.poll(far).toBeCloseTo(was, 1)
  expect((await read()).at).toEqual([3, 4, 9])
})

test('a scene of kilometres is not cut off', async ({ page }) => {
  await openLab(page, `<div id="box"></div><script>
globalThis.stage = stage3d(document.getElementById('box'), { height: 200 })
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(9000, 9000, 9000), new THREE.MeshStandardMaterial()))
</script>`)
  await openCube(page)
  const frame = page.frames().find((f) => f.url().includes('/widgets/frame'))!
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

test('code runs in its editor when Start is pressed, and Stop ends the frame of a loop that never waits', async ({ page }, info) => {
  await openLab(page, `<div id="box"></div><script>codepad(document.getElementById('box'), { code: 'print("sum", 1 + 2)\\nif (await ask("Go on?") === "y") for (;;) {}' })</script>`)
  await openCube(page)
  const log = inFrame(page).getByRole('log')
  await expect(log).toHaveText('')
  await inFrame(page).getByRole('button', { name: 'Start' }).click()
  await expect(log).toContainText('sum 3')
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-code')
  await inFrame(page).getByLabel('Go on?').fill('y')
  await inFrame(page).getByLabel('Go on?').press('Enter', { noWaitAfter: true })
  await page.waitForTimeout(500)
  await page.locator('[data-test="lab-halt"]').click()
  await expect(page.locator('[data-test="lab-play"]')).toBeVisible()
})

test('a scene that is paused or still is hardly drawn', async ({ page }) => {
  await openLab(page, counted('stage.onFrame(() => { cube.rotation.y += 0.01 }); stage.paused = true'))
  await openCube(page)
  expect(await draws(page)).toBeLessThanOrEqual(3)
  // A control that changes the scene is seen at once, though it is paused.
  const frame = page.frames().find((f) => f.url().includes('/widgets/frame'))!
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
  await openCube(page)
  await expect(page.locator('[data-test="widget-problem"]')).toContainText('The experiment reported a problem')
  await expect(page.locator('[data-test="lab-fix"]')).toBeEnabled()
})

test('a slider leaves the word beside it whole', async ({ page }) => {
  await openLab(page, `<div class="row"><label id="l" style="display:inline-flex;align-items:center;gap:8px"><span id="w">Speed</span><input type="range"><span id="v">1.0×</span></label><button>Pause</button></div>`)
  await openCube(page)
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
    await openCube(page)
    await expect(inFrame(page).locator('#done')).toBeVisible()
    await page.waitForTimeout(1500)
    expect(hits).toEqual([])
  })
  test('the listener hears the loaders when nothing stops them', async ({ page }) => {
    await openLab(page, loaders(), true)
    await openCube(page)
    await expect.poll(() => hits.filter((h) => h.startsWith('GET')).length).toBeGreaterThan(1)
  })
})
