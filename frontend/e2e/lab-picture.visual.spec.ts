import { expect, test, type Locator, type Page } from '@playwright/test'
import { AT, brief, CUBE, openLab, openStill } from './support/lab'
import { LAB_BROWSER } from './support/labBrowser'

test.use({ launchOptions: LAB_BROWSER })
// The picture of an experiment leaves its closed frame only when the page asks (ADR-0206): for the list, as a file, and to the model with the change it was asked for.

const FLAT = `<div id="v"></div><script>
const flat = stage2d(document.getElementById('v'), { x: [0, 10], y: [0, 6], height: 300 })
flat.draw((g) => { g.rect(0, 0, 10, 6, { fill: '#00ff00' }) })
</script>`

/** The colour in the middle of a picture. */
const middle = (page: Page, base64: string, type: string) => page.evaluate(async ({ base64, type }) => {
  const img = new Image()
  img.src = `data:${type};base64,${base64}`
  await img.decode()
  const canvas = document.createElement('canvas')
  canvas.width = img.naturalWidth
  canvas.height = img.naturalHeight
  const ctx = canvas.getContext('2d')!
  ctx.drawImage(img, 0, 0)
  return { width: canvas.width, height: canvas.height, color: [...ctx.getImageData(canvas.width >> 1, canvas.height >> 1, 1, 1).data.slice(0, 3)] }
}, { base64, type })

/** A press in the moment the page scrolls to the frame goes past what was aimed at, which no hand is quick enough for (openCube does the same). */
async function press(page: Page, button: Locator) {
  await button.scrollIntoViewIfNeeded()
  await page.waitForTimeout(300)
  await button.click()
}

async function kept(page: Page): Promise<() => string | null> {
  let sent: string | null = null
  await page.route('**/admin/api/lab/experiments/e1/versions/1/picture', async (route) => {
    if (route.request().method() === 'POST') sent = route.request().postDataBuffer()!.toString('base64')
    await route.fulfill(route.request().method() === 'POST' ? { json: { saved: true } } : { status: 404 })
  })
  return () => sent
}

for (const [name, code, is] of [
  ['a scene in depth', CUBE, ([r, g, b]: number[]) => r! > 60 && r! > g! * 2 && r! > b! * 2],
  ['a flat picture', FLAT, ([r, g, b]: number[]) => g! > 200 && r! < 60 && b! < 60],
] as const) {
  test(`the first picture of ${name} is kept for the list, small`, async ({ page }) => {
    await openLab(page, code)
    const sent = await kept(page)
    await openStill(page)
    await expect.poll(sent, { timeout: 15_000 }).not.toBeNull()
    const seen = await middle(page, sent()!, 'image/jpeg')
    expect(Math.max(seen.width, seen.height)).toBeLessThanOrEqual(320)
    expect(is(seen.color), String(seen.color)).toBe(true)
  })
}

test('the picture is saved as a file, and goes to the model only with the change it was asked for', async ({ page }) => {
  const changes: { request: string; picture?: string }[] = []
  await openLab(page, CUBE)
  await kept(page)
  await page.route('**/admin/api/lab/experiments/e1/change', async (route) => {
    changes.push(route.request().postDataJSON())
    await route.fulfill({ status: 409, json: { error: 'another build is running: try again when it is done' } })
  })
  await openStill(page)
  const download = page.waitForEvent('download')
  await press(page, page.getByRole('button', { name: 'Save picture' }))
  expect((await download).suggestedFilename()).toBe('a-red-cube-v1.png')
  await page.locator('[data-test="lab-change-words"]').fill('Make it blue')
  await page.locator('[data-test="lab-change"]').click()
  await expect.poll(() => changes.length).toBe(1)
  await page.locator('[data-test="lab-send-picture"]').getByText('Show the model the picture', { exact: true }).click()
  await page.locator('[data-test="lab-change"]').click()
  await expect.poll(() => changes.length, { timeout: 10_000 }).toBe(2)
  expect(changes[0]!.picture).toBeUndefined()
  const seen = await middle(page, changes[1]!.picture!, 'image/jpeg')
  expect(seen.color[0]).toBeGreaterThan(60)
  expect(Math.max(seen.width, seen.height)).toBeLessThanOrEqual(1024)
})

test('an experiment that draws on no canvas says that it has no picture', async ({ page }) => {
  await openLab(page, '<p>Only words</p><script>document.title = "x"</script>')
  await openStill(page)
  await page.getByRole('button', { name: 'Save picture' }).click()
  await expect(page.locator('[data-test="lab-no-picture"]')).toBeVisible()
})

test('two versions stand beside each other, and the first does not start again', async ({ page }, info) => {
  await openLab(page, CUBE)
  await kept(page)
  await page.route('**/admin/api/lab/experiments/e1', (route) => route.fulfill({ json: { ...brief('e1', 'A red cube'), created_at: AT, versions: [1, 2].map((n) => ({ n, request: `Cube ${n}`, state: 'ready', at: AT, picture: true })) } }))
  await page.route('**/admin/api/lab/experiments/e1/versions/2', (route) => route.fulfill({ json: { code: CUBE.replace('#ff0000', '#0000ff') } }))
  await openStill(page)
  const first = await page.locator('[data-test="widget-frame"] iframe').first().elementHandle()
  await press(page, page.getByRole('button', { name: 'Compare with version 1' }))
  const frames = page.locator('[data-test="widget-frame"] iframe:not(.invisible)')
  await expect(frames).toHaveCount(2, { timeout: 25_000 })
  expect(await first!.evaluate((f) => f.isConnected)).toBe(true)
  const [a, b] = [(await frames.nth(0).boundingBox())!, (await frames.nth(1).boundingBox())!]
  if (info.project.name === 'desktop') expect(Math.abs(a.y - b.y)).toBeLessThan(40)
  else expect(b.y).toBeGreaterThan(a.y + a.height)
  // Each picture fills its own half.
  for (const f of page.frames().filter((f) => f.url().includes('/widgets/frame'))) {
    await expect.poll(() => f.evaluate(() => document.querySelector('canvas')!.clientWidth / document.documentElement.clientWidth)).toBeGreaterThan(0.9)
  }
  if (process.env.SCREENSHOTS) await page.screenshot({ path: `${process.env.SCREENSHOTS}/compare-${info.project.name}.png` })
  await page.locator('[data-test="lab-compare-end"]').click()
  await expect(frames).toHaveCount(1)
})

test('a stage beside a code pad is shown at once, though no clock of the page says that its first picture is there', async ({ page }) => {
  await openLab(page, `<div id="box"></div><div id="pad"></div><script>
const stage = stage3d(document.getElementById('box'), {})
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial()))
stage.fit()
codepad(document.getElementById('pad'), { code: 'print(1)' })
</script>`)
  await openStill(page)
  // One that is waited for is hidden for eight seconds.
  await expect(page.locator('[data-test="widget-frame"]').first()).not.toHaveClass(/opacity-0/, { timeout: 4000 })
})
