import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt } from './support/adminApi'
import { CUBE, frameOf, openLab, openStill } from './support/lab'
import { inFrame } from './support/widgetFrame'

// What the page round the frame does for an experiment (ADR-0200): it lays out its inputs, and gives its picture the whole of a full screen.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })

const TURNED = CUBE.replace('let n = 0', `const cube = stage.scene.children.at(-1)
globalThis.seen = {}
const wind = inputs.slider('Wind speed', { min: 0, max: 40, step: 1, value: 12, unit: 'm/s' }, (v) => { cube.rotation.y = v / 10; seen.wind = v })
inputs.choice('Weather', { options: ['calm', 'storm'], value: 'storm' }, (v) => { seen.weather = v })
inputs.switch('Lamp', { value: true }, (v) => { seen.lamp = v })
inputs.button('Strike', () => { seen.struck = (seen.struck || 0) + 1 })
let n = 0`)
const seen = (page: Parameters<typeof frameOf>[0]) => frameOf(page).evaluate(() => (globalThis as unknown as { seen: Record<string, unknown> }).seen)

test('the inputs of an experiment stand beside its picture, move it while it stands still, and go back', async ({ page }, info) => {
  await openLab(page, TURNED)
  await openStill(page)
  const panel = page.locator('[data-test="lab-inputs"]')
  // On a phone they are folded away until the player's button is pressed.
  if (info.project.name === 'mobile') {
    await expect(panel).toBeHidden()
    await page.locator('[data-test="lab-inputs-toggle"]').click()
  }
  await expect(panel.locator('output')).toHaveText('12 m/s')
  const [picture, at] = [(await page.locator('[data-test="widget-frame"] iframe').boundingBox())!, (await panel.boundingBox())!]
  if (info.project.name === 'desktop') {
    expect(at.x).toBeGreaterThan(picture.x + picture.width - 1)
    expect(Math.abs(at.y - picture.y)).toBeLessThan(4)
    expect(at.height).toBeLessThanOrEqual(picture.height + 1)
  } else for (const one of await panel.locator('button, select').all()) {
    await one.evaluate((e) => e.scrollIntoView({ block: 'center' }))
    await expectTapArea(one, 44)
  }
  // On a phone the picture makes room for the inputs as they appear. After that it holds still: a first change brings a Reset row, and nothing may move under the finger.
  const tall = async () => (await page.locator('[data-test="widget-frame"] iframe').boundingBox())!.height
  if (info.project.name === 'mobile') await expect.poll(tall).toBeLessThan(picture.height + 1)
  await page.waitForTimeout(600)
  const before = await tall()
  await panel.getByRole('slider', { name: 'Wind speed' }).fill('30')
  await expect(panel.locator('output')).toHaveText('30 m/s')
  await expect(panel.locator('[data-test="lab-inputs-reset"]')).toBeVisible()
  await page.waitForTimeout(600)
  expect(await tall()).toBe(before)
  // A phone's address bar coming or going changes the window's height, and nothing may move then either.
  if (info.project.name === 'mobile') {
    const size = page.viewportSize()!
    await page.setViewportSize({ width: size.width, height: size.height - 60 })
    await page.waitForTimeout(600)
    expect(await tall()).toBe(before)
    await page.setViewportSize(size)
  }
  await expect.poll(() => seen(page)).toMatchObject({ wind: 30 })
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Play')
  await panel.getByRole('combobox', { name: 'Weather' }).selectOption('calm')
  await panel.getByText('Lamp').click()
  await expect(panel.getByRole('switch', { name: 'Lamp' })).not.toBeChecked()
  await expect.poll(() => seen(page)).toMatchObject({ weather: 'calm', lamp: false })
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'lab-inputs', true)
  await panel.locator('[data-test="lab-inputs-reset"]').click()
  await expect.poll(() => seen(page)).toEqual({ wind: 12, weather: 'storm', lamp: true })
  await expect(panel.locator('[data-test="lab-inputs-reset"]')).toHaveCount(0)
  await panel.getByRole('button', { name: 'Strike' }).click()
  await expect.poll(() => seen(page)).toMatchObject({ struck: 1 })
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Pause')
  // On a phone an action folds them away, so that what it does is seen; wider screens keep them.
  if (info.project.name === 'mobile') await expect(panel).toBeHidden()
  else await expect(panel).toBeVisible()
})

test('the full screen is the picture\'s own, with the inputs over it, and it comes back as it was', async ({ page }, info) => {
  await openLab(page, TURNED)
  await openStill(page)
  const canvas = inFrame(page).locator('canvas')
  const size = () => canvas.evaluate((e) => ({ width: e.clientWidth, height: e.clientHeight, drawn: (e as HTMLCanvasElement).width / e.clientWidth }))
  const before = await size()
  await page.locator('[data-test="widget-full"]').click()
  await expect(page.locator('[data-test="widget-full-leave"]')).toBeVisible()
  const wide = page.viewportSize()!
  await expect.poll(async () => (await size()).width).toBeGreaterThan(wide.width - 40)
  await expect.poll(async () => (await size()).height).toBeGreaterThan(wide.height * 0.7)
  // Sharp: its own points and not a small picture drawn larger.
  expect((await size()).drawn).toBeGreaterThan(0.45)
  await lookAt(page, info, 'lab-full')
  // Where there is no room beside what is seen they start folded over it.
  const fold = page.locator('[data-test="lab-inputs-fold"]')
  if (info.project.name === 'mobile') {
    await expect(page.locator('[data-test="lab-inputs"] output')).toHaveCount(0)
    await fold.click()
    await expect(page.locator('[data-test="lab-inputs"] output')).toHaveCount(1)
  }
  await fold.click()
  await expect(page.locator('[data-test="lab-inputs"] output')).toHaveCount(0)
  await page.locator('[data-test="widget-full-leave"]').click()
  await expect.poll(size).toMatchObject({ width: before.width, height: before.height })
})

test('a page without a stage is not drawn smaller on the full screen', async ({ page }) => {
  await openLab(page, '<div style="height:1300px;background:#334" id="tall">tall</div>')
  await openStill(page)
  const frame = page.locator('[data-test="widget-frame"] iframe')
  const before = (await frame.boundingBox())!
  // As in openCube: a press in the moment of a scroll goes elsewhere.
  await page.locator('[data-test="widget-full"]').scrollIntoViewIfNeeded()
  await page.waitForTimeout(300)
  await page.locator('[data-test="widget-full"]').click()
  await expect(page.locator('[data-test="widget-full-leave"]')).toBeVisible()
  await expect.poll(async () => (await frame.boundingBox())!.height).toBeLessThan(before.height)
  expect((await frame.boundingBox())!.width).toBeGreaterThanOrEqual(before.width - 1)
})
