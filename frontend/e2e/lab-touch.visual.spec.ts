import { expect, type Page, test } from '@playwright/test'
import { frameOf, openLab, openStill } from './support/lab'
import { inFrame } from './support/widgetFrame'
import { LAB_BROWSER } from './support/labBrowser'

test.use({ launchOptions: LAB_BROWSER })
// A tap on a scene of the Lab: what is there already answers (lab/touch/touch.ts).

// A house of parts in the middle of the picture, and a sky over a stage that asked for no light of its own.
const HOUSE = `<div id="box"></div><script>
const stage = stage3d(document.getElementById('box'), { height: 360, light: 'none' }); globalThis.stage = stage
fx.sky(stage)
const ground = new THREE.Mesh(new THREE.PlaneGeometry(80, 80), new THREE.MeshStandardMaterial({ color: '#5a7a48' })); ground.rotation.x = -Math.PI / 2; stage.scene.add(ground)
const house = new THREE.Group(); globalThis.house = house
for (let i = 0; i < 4; i++) { const wall = new THREE.Mesh(new THREE.BoxGeometry(4, 1, 4), new THREE.MeshStandardMaterial({ color: '#c0442e' })); wall.position.y = 0.5 + i; house.add(wall) }
stage.scene.add(house)
stage.camera.position.set(0, 9, 16); stage.controls.target.set(0, 2, 0); stage.onFrame(() => {})
</script>`

// A page that says how it starts again is not loaded anew, so the library has to put back what was broken; one that does not is loaded anew.
for (const [kind, code] of [['a page', HOUSE], ['a page that restarts itself', HOUSE.replace('stage.onFrame(() => {})', 'stage.onFrame(() => {}); onRestart(() => {})')]] as const) test(`a tap with Break takes a house of ${kind} apart, sets time going, and Start again stands it up`, async ({ page }) => {
  await openLab(page, code)
  await openStill(page)
  const frame = inFrame(page)
  // A frame that is being loaded anew says nothing for a moment.
  const standing = async () => frameOf(page)?.evaluate('globalThis.house?.visible').catch(() => undefined)
  await frame.getByRole('button', { name: 'View tools' }).click()
  await frame.getByRole('button', { name: 'Touch' }).click()
  const canvas = frame.locator('canvas')
  const size = (await canvas.boundingBox())!
  const middle = { x: size.width / 2, y: size.height / 2 }
  // Without a tool a press is nothing but a press.
  await canvas.click({ position: middle })
  expect(await standing()).toBe(true)
  await frame.getByRole('button', { name: 'Break' }).click()
  await canvas.click({ position: middle })
  await expect.poll(standing).toBe(false)
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Pause')
  await expect(frame.getByRole('status').filter({ hasText: 'Broken' })).toBeVisible()
  await page.locator('[data-test="lab-again"]').click()
  await expect.poll(standing).toBe(true)
})

test.describe.configure({ timeout: 120_000 })

// What a browser showed and a test of the parts did not: a city's picture is framed by a box that is not drawn, and most of what is in view of it is not
// among the houses the page is told of.
const CITY = `<div id="box"></div><script>const stage = stage3d(document.getElementById('box'), { height: 360 }); fx.sky(stage); fx.city(stage, { size: 500 }).view(); onRestart(() => {})</script>`
// Fixed ground and a crate of wood in a world of physics.
const WORLD = `<div id="box"></div><script>const stage = stage3d(document.getElementById('box'), { height: 360 }); const world = fx.world(stage)
const add = (w, h, color, y, how) => { const m = new THREE.Mesh(new THREE.BoxGeometry(w, h, w), new THREE.MeshStandardMaterial({ color })); m.position.y = y; world.add(m, how) }
add(30, 1, '#556b45', -0.5, { fixed: true }); add(2, 2, '#a8743c', 1, { material: 'wood' })
stage.camera.position.set(0, 8, 14); stage.controls.target.set(0, 1, 0); stage.onFrame(() => {})</script>`

async function touching(page: Page, code: string) {
  await openLab(page, code)
  await openStill(page)
  const frame = inFrame(page)
  await frame.getByRole('button', { name: 'View tools' }).click()
  await frame.getByRole('button', { name: 'Touch' }).click()
  const canvas = frame.locator('canvas').first()
  const size = (await canvas.boundingBox())!
  /** Presses with a tool at a share of the picture, and says what the tool said. */
  return async (tool: string, x: number, y: number) => {
    const button = frame.getByRole('button', { name: tool, exact: true })
    if ((await button.getAttribute('aria-pressed')) !== 'true') await button.click()
    await canvas.click({ position: { x: size.width * x, y: size.height * y } })
    return frame.getByRole('status').first().textContent()
  }
}

test('a tap in a city brings a house down', async ({ page }) => {
  const tap = await touching(page, CITY)
  // The city's picture is made after the frame is. A house that is down answers no second time, so each try is at another place.
  let tries = 0
  await expect.poll(() => { const k = tries++ % 25; return tap('Break', 0.35 + 0.075 * (k % 5), 0.4 + 0.05 * Math.floor(k / 5)) }, { timeout: 60_000 }).toBe('Broken')
})

test('a tap on the things of a world does what their material allows', async ({ page }) => {
  const tap = await touching(page, WORLD)
  // The engine of the physics is loaded as the page runs.
  await expect.poll(() => tap('Burn', 0.5, 0.45), { timeout: 30_000 }).toBe('Set alight')
  expect(await tap('Break', 0.15, 0.8)).toBe('That does not break')
  expect(await tap('Push', 0.5, 0.45)).toBe('Pushed')
})

test('a crate is dragged up, thrown and lands, the view stays, and a press tells the page what is there', async ({ page }) => {
  await openLab(page, WORLD.replace('height: 360 }', 'height: 360, grab: true }').replace('stage.onFrame(() => {})', `globalThis.crate = world.things[1]; globalThis.eye = stage.camera.position
stage.onPress(({ on, thing, at }) => { globalThis.pressed = [on, thing === crate, at.y > 0] }); stage.onFrame(() => {})`))
  await openStill(page)
  const canvas = inFrame(page).locator('canvas').first()
  const there = () => frameOf(page).evaluate('[crate.position.x, crate.position.y, eye.x, eye.y]') as Promise<number[]>
  // The engine of the physics is loaded as the page runs.
  await expect.poll(async () => {
    const { width, height } = (await canvas.boundingBox())!
    await canvas.click({ position: { x: width / 2, y: height / 2 } })
    return frameOf(page).evaluate('globalThis.pressed')
  }, { timeout: 30_000 }).toEqual(['thing', true, true])
  const before = await there()
  const box = (await canvas.boundingBox())!
  const [x, y] = [box.x + box.width / 2, box.y + box.height / 2]
  await page.mouse.move(x, y)
  await page.mouse.down()
  await page.mouse.move(x + box.width * 0.03, y - box.height * 0.25, { steps: 8 })
  await expect.poll(async () => (await there())[1]!).toBeGreaterThan(before[1]! + 1.5)
  await page.mouse.move(x + box.width * 0.2, y - box.height * 0.25, { steps: 4 })
  await page.mouse.up()
  await expect.poll(async () => (await there())[1]!, { timeout: 10_000 }).toBeLessThan(before[1]! + 1)
  const after = await there()
  expect(after[0]! - before[0]!).toBeGreaterThan(1)
  expect(after.slice(2)).toEqual(before.slice(2))
})
