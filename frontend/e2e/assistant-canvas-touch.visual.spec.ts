import { expect, test, type Locator, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi } from './support/adminApi'

// A scene on a phone, with a real touch device emulated (coarse pointer, no hover, a device pixel ratio of 3): the inline view offers only Reset and Expand,
// the expanded view has every control at 44 px, and a two-finger pinch reaches the live view both inline (touch-action: pan-y) and expanded (none).
// Chromium emulates touch through CDP; a real iPhone's pinch is a device check (docs/PLANS/assistant-ui/canvas-scene-controls-handoff-2026-12-09.md).
test.use({ viewport: { width: 390, height: 844 }, hasTouch: true, isMobile: true, deviceScaleFactor: 3 })

const WORKSPACE = 'workspace-1'
const CONV = 'conv_touch'
const SCENE = '{"objects":[{"shape":"box","size":[2,1,1],"color":"orange"},{"shape":"cone","position":[-3,0,0],"color":"crimson"},{"shape":"sphere","position":[3,0,0],"color":"seagreen"}]}'
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-09T09:00:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'Draw a scene.', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: 'Here.\n\n```scene\n' + SCENE + '\n```' },
  ],
}

/** Two fingers move apart (or together) on the target, through the browser's own touch input. */
async function pinch(page: Page, target: Locator, from: number, to: number) {
  const box = await target.boundingBox()
  if (!box) throw new Error('nothing to pinch')
  const cx = box.x + box.width / 2
  const cy = box.y + box.height / 2
  const cdp = await page.context().newCDPSession(page)
  const points = (gap: number) => [{ x: cx - gap / 2, y: cy, id: 1 }, { x: cx + gap / 2, y: cy, id: 2 }]
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchStart', touchPoints: points(from) })
  for (let i = 1; i <= 10; i++) await cdp.send('Input.dispatchTouchEvent', { type: 'touchMove', touchPoints: points(from + ((to - from) * i) / 10) })
  await cdp.send('Input.dispatchTouchEvent', { type: 'touchEnd', touchPoints: [] })
  await cdp.detach()
}
/** The drawn frame, twice: equal when nothing moves. */
const look = (target: Locator) => target.screenshot()

test('on a phone the scene is small and quiet inline, fully controlled when expanded, and pinches both ways', async ({ page }, info) => {
  test.skip(info.project.name !== 'mobile', 'one phone profile is enough')
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'scene', updated_at: '2026-12-09T09:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  // The emulation must be real, or the rest checks nothing.
  expect(await page.evaluate(() => matchMedia('(pointer: coarse)').matches && matchMedia('(hover: none)').matches)).toBe(true)

  const stage = page.locator('[data-kind="scene"] [data-test="canvas-stage"]')
  const frame = stage.locator('[data-test="canvas-frame"]')
  await frame.scrollIntoViewIfNeeded()
  await expect(frame.locator('canvas')).toHaveCount(1, { timeout: 30_000 })
  await expectNoSidewaysScroll(page)
  // Inline: Reset and Expand only; turn and zoom are for the pinch and the drag.
  await expect(stage.getByRole('button', { name: 'Expand' })).toBeVisible()
  await expect(stage.getByRole('button', { name: 'Reset view' })).toBeVisible()
  for (const name of ['Zoom in', 'Zoom out', 'Turn left', 'Turn right']) await expect(stage.getByRole('button', { name })).toBeHidden()
  await expectTapArea(stage.getByRole('button', { name: 'Expand' }))
  await lookAt(stage, info, 'phone-inline')

  // A pinch inline (touch-action: pan-y) reaches the view: the picture changes, and the page did not zoom or scroll sideways.
  const before = await look(frame)
  await pinch(page, frame, 40, 200)
  await page.waitForTimeout(150)
  const after = await look(frame)
  expect(before.equals(after), 'an inline pinch changed the view').toBe(false)
  expect(await page.evaluate(() => window.visualViewport?.scale ?? 1)).toBe(1)
  await expectNoSidewaysScroll(page)

  // Expanded: every control, each a 44 px target, Close alone at the top.
  await stage.getByRole('button', { name: 'Expand' }).tap()
  const open = page.getByRole('dialog', { name: '3D scene, expanded' })
  await expect(open).toBeVisible()
  for (const name of ['Turn left', 'Turn right', 'Zoom in', 'Zoom out', 'Reset view', 'Close']) {
    await expect(open.getByRole('button', { name })).toBeVisible()
    await expectTapArea(open.getByRole('button', { name }))
  }
  const close = await open.getByRole('button', { name: 'Close' }).boundingBox()
  expect(close?.y ?? 99).toBeLessThan(20)
  await lookAt(page, info, 'phone-expanded')
  const openFrame = open.locator('[data-test="canvas-frame"]')
  const start = await look(openFrame)
  await pinch(page, openFrame, 220, 40)
  await page.waitForTimeout(150)
  expect(start.equals(await look(openFrame)), 'an expanded pinch changed the view').toBe(false)
  // The zoom stops at its limit: past it, another press changes nothing.
  for (let i = 0; i < 20; i++) await open.getByRole('button', { name: 'Zoom in' }).tap()
  await page.waitForTimeout(150)
  const nearest = await look(openFrame)
  await open.getByRole('button', { name: 'Zoom in' }).tap()
  await page.waitForTimeout(150)
  expect(nearest.equals(await look(openFrame)), 'the closest zoom holds').toBe(true)
  await lookAt(page, info, 'phone-expanded-zoomed')
  await open.getByRole('button', { name: 'Close' }).tap()
  await expect(open).toHaveCount(0)
  expect(errors).toEqual([])
})
