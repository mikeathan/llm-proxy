import { expect, test, type Page } from '@playwright/test'
import { lookAt } from './support/adminApi'
import { frameOf, openLab, openStill } from './support/lab'
import { inFrame } from './support/widgetFrame'

// The camera of the Lab's stage (ADR-0199): never under the ground or the water, whatever moves it, until the owner sets it free; and how the owner goes about.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })

const page3d = (scene: string) => `<div id="box"></div><script>
const stage = stage3d(document.getElementById('box'), { height: 360, background: '#88aacc' })
globalThis.stage = stage
${scene}
</script>`
const BOX = "const thing = new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#c0442e' })); thing.position.y = 1; stage.scene.add(thing); globalThis.thing = thing; stage.camera.position.set(9, 6, 9);"
const LAND = `globalThis.land = fx.land(stage, { size: 40, trees: 0, rocks: 0, grass: 0, height: (x, z) => 0.6 * Math.sin(x / 3) }); globalThis.surface = (x, z) => land.heightAt(x, z); ${BOX}`
const SEA = `fx.water(stage, { size: 40, level: 0 }); globalThis.surface = (x, z) => stage.scene.userData.sea(x, z).top; ${BOX}`
const SHEET = `stage.scene.add(new THREE.Mesh(new THREE.PlaneGeometry(20, 20).rotateX(-Math.PI / 2), new THREE.MeshStandardMaterial({ color: '#557744' }))); globalThis.surface = () => 0; ${BOX}`

interface Held { stage: { camera: { position: { x: number; y: number; z: number; set(x: number, y: number, z: number): void } }; controls: { target: { x: number; y: number; z: number } }; fly(to: number[], target: number[], s: number): void; follow(o: unknown, from: number[]): void }; surface(x: number, z: number): number; thing: unknown }
const over = (page: Page) => frameOf(page).evaluate(() => { const { stage, surface } = globalThis as unknown as Held; const p = stage.camera.position; return p.y - surface(p.x, p.z) })
const place = (page: Page) => frameOf(page).evaluate(() => { const { stage } = globalThis as unknown as Held; const { camera: { position: p }, controls: { target: t } } = stage; return { at: [p.x, p.y, p.z], target: [t.x, t.y, t.z], off: Math.hypot(p.x - t.x, p.y - t.y, p.z - t.z) } })
async function drag(page: Page, by: [number, number], button: 'left' | 'right' = 'left') {
  const canvas = inFrame(page).locator('canvas')
  await canvas.scrollIntoViewIfNeeded()
  const box = (await canvas.boundingBox())!
  const [x, y] = [box.x + box.width / 2, box.y + box.height / 2]
  await page.mouse.move(x, y)
  await page.mouse.down({ button })
  await page.mouse.move(x + by[0], y + by[1], { steps: 3 })
  await page.mouse.up({ button })
  await page.waitForTimeout(500)
}
const press = (page: Page, name: string) => inFrame(page).getByRole('button', { name, exact: true }).click()

for (const [name, scene] of [['the land', LAND], ['the sea', SEA], ['the ground a page made itself', SHEET]] as const) {
  test(`the camera stays over ${name}, whatever moves it`, async ({ page }, info) => {
    // A sky and a sea are drawn without a graphics card here.
    test.setTimeout(75_000)
    await openLab(page, page3d(scene))
    await openStill(page)
    await page.waitForTimeout(300)
    for (let i = 0; i < 3; i++) await drag(page, [10, -150])
    expect(await over(page), 'turned').toBeGreaterThan(0)
    if (info.project.name === 'desktop') await lookAt(page.locator('[data-test="widget-frame"]'), info, `lab-camera-${name.split(' ').pop()}`)
    await drag(page, [0, -200], 'right')
    expect(await over(page), 'shifted').toBeGreaterThan(0)
    for (let i = 0; i < 6; i++) await page.mouse.wheel(0, -480)
    await page.waitForTimeout(500)
    expect(await over(page), 'zoomed').toBeGreaterThan(0)
    await frameOf(page).evaluate(() => { (globalThis as unknown as Held).stage.camera.position.set(8, -6, 8) })
    await page.waitForTimeout(700)
    expect(await over(page), 'set by the page').toBeGreaterThan(0)
    await page.locator('[data-test="lab-play"]').click({ timeout: 2000 }).catch(() => { /* a scene that does not move has no player */ })
    await frameOf(page).evaluate(() => { (globalThis as unknown as Held).stage.fly([6, -5, 6], [0, 1, 0], 0) })
    await page.waitForTimeout(500)
    expect(await over(page), 'flown').toBeGreaterThan(0)
    await frameOf(page).evaluate(() => { const { stage, thing } = globalThis as unknown as Held; stage.follow(thing, [5, -7, 5]) })
    await page.waitForTimeout(500)
    expect(await over(page), 'following').toBeGreaterThan(0)
  })
}

test('set free, the camera goes through the ground, and is lifted out again when it is held', async ({ page }) => {
  await openLab(page, page3d(LAND))
  await openStill(page)
  await press(page, 'View tools')
  await press(page, 'Views')
  await press(page, 'Free')
  for (let i = 0; i < 3; i++) await drag(page, [10, -150])
  expect(await over(page)).toBeLessThan(0)
  await press(page, 'Free')
  await expect.poll(() => over(page)).toBeGreaterThan(0)
})

test('the small icon in the corner frees the camera too, and both say the same', async ({ page }) => {
  // A sea is drawn without a graphics card here.
  test.setTimeout(75_000)
  await openLab(page, page3d(SEA))
  await openStill(page)
  const icon = inFrame(page).getByRole('button', { name: 'Free camera', exact: true })
  await icon.click()
  await expect(icon).toHaveAttribute('aria-pressed', 'true')
  for (let i = 0; i < 3; i++) await drag(page, [10, -150])
  expect(await over(page)).toBeLessThan(0)
  await press(page, 'View tools')
  await expect(icon).toBeHidden()
  await press(page, 'Views')
  const named = inFrame(page).getByRole('button', { name: 'Free', exact: true })
  await expect(named).toHaveAttribute('aria-pressed', 'true')
  await named.click()
  await expect.poll(() => over(page)).toBeGreaterThan(0)
  await press(page, 'View tools')
  await expect(icon).toHaveAttribute('aria-pressed', 'false')
})

test('a thing without a ground can be seen from below', async ({ page }) => {
  await openLab(page, page3d(BOX))
  await openStill(page)
  for (let i = 0; i < 3; i++) await drag(page, [10, -150])
  expect((await place(page)).at[1]).toBeLessThan(0)
})

test('keys walk, a double press goes there, and both work in a picture that stands still', async ({ page }, info) => {
  test.skip(info.project.name === 'mobile', 'a mouse and keys')
  await openLab(page, page3d(`${LAND} stage.onFrame(() => {})`))
  await openStill(page)
  await page.waitForTimeout(300)
  const before = await place(page)
  await inFrame(page).locator('canvas').focus()
  await page.keyboard.down('w')
  await expect.poll(async () => (await place(page)).target[2]).toBeLessThan(before.target[2]! - 0.5)
  await page.keyboard.up('w')
  expect((await place(page)).target[0]!).toBeLessThan(before.target[0]! - 0.5)
  await page.keyboard.press('Home')
  await expect.poll(async () => (await place(page)).at[0]).toBeCloseTo(9)
  const canvas = (await inFrame(page).locator('canvas').boundingBox())!
  await inFrame(page).locator('canvas').dblclick({ position: { x: canvas.width / 2, y: canvas.height / 2 } })
  await expect.poll(async () => (await place(page)).off).toBeLessThan(before.off / 2)
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Play')
})

test('the keys are left to a page that listens for them itself', async ({ page }) => {
  await openLab(page, page3d(`${LAND} window.addEventListener('keydown', (e) => { globalThis.heard = e.key })`))
  await openStill(page)
  const before = await place(page)
  await inFrame(page).locator('canvas').focus()
  await page.keyboard.down('w')
  await page.waitForTimeout(300)
  await page.keyboard.up('w')
  expect((await place(page)).target).toEqual(before.target)
  expect(await frameOf(page).evaluate(() => (globalThis as unknown as { heard: string }).heard)).toBe('w')
})
