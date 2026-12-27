import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt } from './support/adminApi'
import { frameOf, openLab, openStill } from './support/lab'
import { inFrame } from './support/widgetFrame'

// The flat stage (ADR-0203) in the closed frame itself: sharp, zoomed by its buttons, with things to drag by a pointer and by the keyboard.
test.use({ launchOptions: { args: ['--disable-features=LocalNetworkAccessChecks,LocalNetworkAccessChecksWebRTC,BlockInsecurePrivateNetworkRequests,PrivateNetworkAccessSendPreflights'] } })

const PAGE = `<div id="v"></div><div id="p"></div><script>
const s = stage2d(document.getElementById('v'), { height: 320, x: [0, 16], y: [0, 9], axes: { x: 'x (m)', y: 'y (m)' }, title: 'A field' })
globalThis.s = s
globalThis.grip = s.drag({ x: 4, y: 4, name: 'Source' })
const plot = plot2d(document.getElementById('p'), { height: 160, x: 'time (s)', y: 'strength', series: ['Near', 'Far'] })
s.onFrame((dt, t) => plot.add(t, { Near: Math.sin(t), Far: Math.sin(t) / 2 }))
s.draw((g) => { g.heat((x, y) => Math.sin(Math.hypot(x - grip.x, y - grip.y) * 3), { colors: 'waves', name: 'Strength' }); g.label('Source', grip.x, grip.y); g.arrow(8, 2, 12, 4, { color: 'yellow', name: 'Wind' }) })
</script>`
const at = (page: Parameters<typeof frameOf>[0]) => frameOf(page).evaluate(() => {
  const { s, grip } = globalThis as unknown as { s: { view: { x: number[]; zoomed: boolean } }; grip: { x: number; y: number } }
  return { x: grip.x, y: grip.y, wide: s.view.x[1]! - s.view.x[0]!, zoomed: s.view.zoomed }
})

test('a flat picture is drawn in units, dragged and zoomed', async ({ page }, info) => {
  await openLab(page, PAGE)
  await openStill(page)
  const frame = inFrame(page)
  const canvas = frame.locator('canvas').first()
  const sharp = await canvas.evaluate((e) => (e as HTMLCanvasElement).width / e.clientWidth / Math.min(2.5, devicePixelRatio))
  expect(sharp).toBeCloseTo(1, 1)
  await lookAt(page, info, 'lab-flat', true)
  const grip = frame.getByRole('button', { name: /^Source/ })
  await grip.focus()
  await page.keyboard.press('ArrowRight')
  expect((await at(page)).x).toBeGreaterThan(4)
  const before = await at(page)
  await grip.scrollIntoViewIfNeeded()
  const box = (await grip.boundingBox())!
  await page.mouse.move(box.x + 22, box.y + 22)
  await page.mouse.down()
  await page.mouse.move(box.x + 72, box.y + 2, { steps: 4 })
  await page.mouse.up()
  const after = await at(page)
  expect(after.x).toBeGreaterThan(before.x + 0.5)
  expect(after.y).toBeGreaterThan(before.y + 0.2)
  await canvas.focus()
  await page.keyboard.press('+')
  expect(await at(page)).toMatchObject({ zoomed: true })
  expect((await at(page)).wide).toBeLessThan(before.wide * 0.9)
  await frame.getByRole('button', { name: 'Reset view' }).click()
  expect(await at(page)).toMatchObject({ zoomed: false, wide: before.wide })
  await expect(page.locator('[data-test="lab-play"]')).toHaveAccessibleName('Play')
  await expectNoSidewaysScroll(page)
})
