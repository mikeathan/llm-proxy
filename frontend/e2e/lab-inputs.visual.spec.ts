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

test('the inputs of an experiment are in view with its picture, move it while it stands still, and go back', async ({ page }, info) => {
  await openLab(page, TURNED)
  await openStill(page)
  const panel = page.locator('[data-test="lab-inputs"]')
  // They are folded away until the player's button is pressed, so that nothing lies over the picture.
  await expect(panel).toBeHidden()
  await page.locator('[data-test="lab-inputs-toggle"]').click()
  await expect(panel.locator('output')).toHaveText('12 m/s')
  const [picture, at] = [(await page.locator('[data-test="widget-frame"] iframe').boundingBox())!, (await panel.boundingBox())!]
  if (info.project.name === 'desktop') {
    // They lie over the picture's corner, so that the picture has the whole width.
    expect(at.x).toBeGreaterThanOrEqual(picture.x)
    expect(at.x + at.width).toBeLessThan(picture.x + picture.width / 2)
    expect(at.y).toBeGreaterThanOrEqual(picture.y)
    expect(at.height).toBeLessThanOrEqual(picture.height)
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

/** A picture with a caption and a row of figures under it, as an experiment about a blast writes them. */
const TOLD = TURNED.replace('let n = 0', `document.body.insertAdjacentHTML('beforeend', '<p id="told">15 kilotons: a crater 90 m wide if it goes off on the ground, wooden houses flattened to 1.2 km. Rough figures.</p><div style="display:flex;gap:8px"><div><b>15 kt</b><br>Yield</div><div><b>79 m</b><br>Fireball radius</div><div><b>1.24 km</b><br>Houses fall within</div></div>')
let n = 0`)

test('on a wide screen the picture and its player fill the window, and the words stand under them', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a phone does not show the words')
  await page.setViewportSize({ width: 1440, height: 900 })
  // A title as long as a request makes it: on two lines it would push the player over the picture.
  await openLab(page, TOLD, false, 'A nuclear bomb goes off over a city, to show what its power means: the flash, the ball of fire, the front, the fires and the cloud')
  await openStill(page)
  const figures = page.locator('[data-test="lab-figures"]')
  await expect(figures).toContainText('Fireball radius')
  // All of the picture and the player under it are in the window, and the words come after.
  const box = async (s: string) => (await page.locator(s).boundingBox())!
  const fits = async () => {
    const [picture, player] = [await box('[data-test="widget-frame"] iframe'), await box('[data-test="lab-player"]')]
    return { tall: picture.height > 640, whole: picture.y >= 0 && player.y >= picture.y + picture.height - 1 && player.y + player.height <= 901 }
  }
  await expect.poll(fits).toEqual({ tall: true, whole: true })
  const [player, words] = [await box('[data-test="lab-player"]'), await box('[data-test="lab-figures"]')]
  expect(words.y).toBeGreaterThanOrEqual(player.y + player.height - 1)
  await lookAt(page, info, 'lab-wide')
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
  // They are folded away here too, until the player's button is pressed.
  const outputs = page.locator('[data-test="lab-inputs"] output')
  await expect(outputs).toHaveCount(0)
  await page.locator('[data-test="lab-inputs-toggle"]').click()
  await expect(outputs).toHaveCount(1)
  await page.locator('[data-test="lab-inputs-fold"]').click()
  await expect(outputs).toHaveCount(0)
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

test('Space plays and pauses, from the list and the picture too, and presses a button reached by the keyboard', async ({ page }, info) => {
  test.skip(info.project.name !== 'desktop', 'a keyboard')
  await openLab(page, TURNED)
  await openStill(page)
  const play = page.locator('[data-test="lab-play"]')
  const space = async (then: string) => {
    await page.keyboard.press('Space')
    await expect(play).toHaveAccessibleName(then)
  }
  await space('Pause')
  await space('Play')
  await inFrame(page).locator('canvas').click()
  await page.waitForTimeout(300)
  await expect(play).toHaveAccessibleName('Play')
  await space('Pause')
  await space('Play')
  // Tab into the picture and on to its tools: Space opens them.
  const tools = inFrame(page).getByRole('button', { name: 'View tools', exact: true })
  for (let i = 0; i < 8 && !(await tools.evaluate((e) => e === document.activeElement)); i++) await page.keyboard.press('Tab')
  await expect(tools).toBeFocused()
  await page.keyboard.press('Space')
  await expect(tools).toHaveAttribute('aria-expanded', 'true')
  await expect(play).toHaveAccessibleName('Play')
  // Back on the page, a button reached by the keyboard is pressed as always.
  const controls = page.locator('[data-test="lab-inputs-toggle"]')
  await controls.click()
  await controls.press('Shift+Tab')
  await page.keyboard.press('Tab')
  await expect(controls).toBeFocused()
  await page.keyboard.press('Space')
  await expect(controls).toHaveAttribute('aria-expanded', 'false')
  await expect(play).toHaveAccessibleName('Play')
})
