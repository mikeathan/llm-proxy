import { expect, type Page, test } from '@playwright/test'
import { frameOf, letSceneMove, openLab, openStill } from './support/lab'
import { inFrame } from './support/widgetFrame'
import { LAB_BROWSER } from './support/labBrowser'

// What the Lab's stage does while a picture stands still and while it moves (ADR-0207). The shade is drawn only by a real graphics card on a wide screen.
test.use({ launchOptions: LAB_BROWSER })

const page3d = (before: string, after: string) => `<div id="box"></div><script>${before}
const stage = stage3d(document.getElementById('box'), { height: 360 }); globalThis.stage = stage
const box = new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#c0442e' })); box.position.y = 1; stage.scene.add(box)
stage.camera.position.set(9, 6, 9)
${after}</script>`

type Held = { stage: { camera: { position: { x: number; z: number } }; renderer: { shadowMap: { autoUpdate: boolean; render(...of: unknown[]): void } }; scene: { onBeforeRender(...of: unknown[]): void } }; shades: number; cast: number; drawn: number }
const read = <T>(page: Page, what: (held: Held) => T) => frameOf(page).evaluate(`(${what})(globalThis)`) as Promise<T>
const play = (page: Page) => page.locator('[data-test="lab-play"]').click()

async function open(page: Page, before: string, after: string) {
  await openLab(page, page3d(before, after))
  await openStill(page)
  await page.waitForTimeout(1500)
}

test('a scene that turns by itself stands while its time stands', async ({ page }) => {
  await open(page, '', 'stage.controls.autoRotate = true; stage.onFrame(() => {})')
  const at = () => read(page, (g) => [g.stage.camera.position.x, g.stage.camera.position.z])
  const stands = await at()
  await page.waitForTimeout(1000)
  expect(await at()).toEqual(stands)
  await play(page)
  // Turning is the scene moving the view: not until the owner lets it.
  await page.waitForTimeout(1000)
  expect(await at()).toEqual(stands)
  await letSceneMove(page)
  await expect.poll(at).not.toEqual(stands)
})

// No part of the library that takes steps is on this page: the stage would see those. `fx.noise` only brings the effects, the shade among them.
// A loop of the page's own says nothing about what it moves: while time runs the stage takes it as moving, and lays no shade.
test('a page that moves its scene from a loop of its own rests only while time stands', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a phone gets no shade')
  const counted = `void fx.noise
const make = globalThis.labShade; globalThis.shades = 0
globalThis.labShade = (...of) => { const rig = make(...of); return rig && { resize: (w, h) => rig.resize(w, h), dispose: () => rig.dispose(), render: () => { globalThis.shades++; rig.render() } } }`
  await open(page, counted, 'const turn = () => { box.rotation.y = performance.now() / 500; requestAnimationFrame(turn) }; requestAnimationFrame(turn)')
  const shades = () => read(page, (g) => g.shades)
  test.skip(!(await shades()), 'drawn without a graphics card, which gets no shade')
  await play(page)
  await page.waitForTimeout(800)
  const shaded = await shades()
  await page.waitForTimeout(1500)
  expect(await shades()).toBe(shaded)
  await play(page)
  await expect.poll(shades).toBeGreaterThan(shaded)
})

test('the shadows are not drawn anew for every picture of a view that only goes round', async ({ page }) => {
  await open(page, '', '')
  await read(page, (g) => {
    const { shadowMap } = g.stage.renderer
    const [render, before] = [shadowMap.render, g.stage.scene.onBeforeRender]
    g.cast = g.drawn = 0
    shadowMap.render = (...of) => { if (shadowMap.autoUpdate) g.cast++; render.apply(shadowMap, of) }
    g.stage.scene.onBeforeRender = function (...of) { g.drawn++; before.apply(this, of) }
  })
  const canvas = (await inFrame(page).locator('canvas').boundingBox())!
  const [x, y] = [canvas.x + canvas.width / 2, canvas.y + canvas.height / 2]
  await page.mouse.move(x, y)
  await page.mouse.down()
  for (let i = 1; i <= 40; i++) { await page.mouse.move(x + i * 4, y); await page.waitForTimeout(25) }
  const during = await read(page, (g) => ({ cast: g.cast, drawn: g.drawn }))
  await page.mouse.up()
  expect(during.drawn).toBeGreaterThan(10)
  expect(during.cast).toBeLessThan(during.drawn / 3)
})
