import { readFileSync } from 'node:fs'
import { fileURLToPath } from 'node:url'
import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Canvases in an answer, in a real browser: an SVG, two Mermaid diagrams and a 3D scene are each drawn as an image that really loads
// (naturalWidth > 0), a broken SVG says why and keeps its source, and the page does not scroll sideways. This is the check the
// component tests cannot make: Mermaid and three.js need a real layout engine and a WebGL context.
const WORKSPACE = 'workspace-1'
const CONV = 'conv_canvas'
const ANSWER = "Here are the pictures.\n\n```svg\n<svg viewBox=\"0 0 200 120\" xmlns=\"http://www.w3.org/2000/svg\"><rect x=\"10\" y=\"10\" width=\"180\" height=\"100\" fill=\"none\" stroke=\"black\" stroke-width=\"3\"/><circle cx=\"100\" cy=\"60\" r=\"30\" fill=\"tomato\" stroke=\"black\"/><text x=\"100\" y=\"64\" text-anchor=\"middle\" font-size=\"14\">Plan</text></svg>\n```\n\n```mermaid\nflowchart TD\n  A[Start] --> B{Check}\n  B -->|yes| C[Build]\n  B -->|no| D[Fix]\n  C --> E[Test]\n  D --> B\n  E --> F[Ship]\n  F --> G[Monitor]\n  G --> H{Healthy?}\n  H -->|yes| I[Done]\n  H -->|no| D\n```\n\n```mermaid\nsequenceDiagram\n  participant U as User\n  participant A as Agent\n  U->>A: Draw a diagram\n  A-->>U: Here it is\n```\n\n```scene\n{\"background\":\"#223344\",\"camera\":[3,2,5],\"objects\":[{\"shape\":\"box\",\"size\":[2,1,1],\"position\":[0,0.5,0],\"color\":\"orange\"},{\"type\":\"ball\",\"size\":1,\"position\":[3,0.5,0],\"color\":\"#33aa66\"},{\"shape\":\"cone\",\"size\":[1,1.5,1],\"position\":[-3,0.75,0],\"color\":\"crimson\"}]}\n```\n\n```svg\n<svg><oops\n```\n\nThat is all."
const HISTORY = {
  id: CONV, workspace_id: WORKSPACE, timezone: 'Europe/London', updated_at: '2026-12-08T09:00:00Z',
  history: [
    { role: 'system', content: 'You are a helpful assistant.' },
    { role: 'user', content: 'Draw me some pictures.', run: { model: 'Qwen3.6 35B A3B', duration_ms: 2800 } },
    { role: 'assistant', content: ANSWER },
  ],
}

test('an answer draws its svg, diagrams and 3D scene as images, and says why a broken one is not', async ({ page }, info) => {
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'pictures', updated_at: '2026-12-08T09:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const views = page.locator('[data-test="canvas-view"]')
  await expect(views).toHaveCount(5)
  await expect(page.locator('[data-test="canvas-problem"]')).toHaveCount(1)
  const images = page.locator('[data-test="canvas-view"] img')
  await expect(images).toHaveCount(4, { timeout: 30_000 })
  for (let i = 0; i < 4; i++) {
    await expect.poll(() => images.nth(i).evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0), { timeout: 30_000 }).toBe(true)
  }
  await expectNoSidewaysScroll(page)
  for (let i = 0; i < 4; i++) await lookAt(images.nth(i), info, `canvas-${i}`)
})

// A real answer (vertex, 2026-12-09): the solar system as a bare list of 24 solids, a ring and far stars. It was refused once for lacking
// "objects"; it must now draw, and a person can see by eye (the screenshot) whether the planets and Saturn's ring still read.
test('a solar system written as a bare list draws as an image', async ({ page }, info) => {
  const solar = readFileSync(fileURLToPath(new URL('./fixtures/solar-system.scene.json', import.meta.url)), 'utf8')
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'solar', updated_at: '2026-12-09T06:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: { ...HISTORY, history: [HISTORY.history[0], HISTORY.history[1], { role: 'assistant', content: 'Here it is.\n\n```scene\n' + solar + '\n```' }] },
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const image = page.locator('[data-test="canvas-view"] img')
  await expect(image).toHaveCount(1, { timeout: 30_000 })
  await expect.poll(() => image.evaluate((el: HTMLImageElement) => el.complete && el.naturalWidth > 0), { timeout: 30_000 }).toBe(true)
  await expect(page.locator('[data-test="canvas-problem"]')).toHaveCount(0)
  await lookAt(image, info, 'solar-system')
})

// A scene on screen is live (ADR-0127): a real WebGL canvas, dragged and turned in a real browser without an error (reduced motion keeps it still for the screenshots).
test('a scene on screen is live, can be dragged and turned, and raises no error', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'pictures', updated_at: '2026-12-08T09:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: HISTORY,
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'reduce' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const frame = page.locator('[data-kind="scene"] [data-test="canvas-frame"]')
  await frame.scrollIntoViewIfNeeded()
  await expect(frame.locator('canvas')).toHaveCount(1, { timeout: 30_000 })
  const box = await frame.boundingBox()
  if (!box) throw new Error('the scene has no box')
  await page.mouse.move(box.x + box.width / 2, box.y + box.height / 2)
  await page.mouse.down()
  await page.mouse.move(box.x + box.width / 2 + 120, box.y + box.height / 2 + 30, { steps: 8 })
  await page.mouse.up()
  await page.getByRole('button', { name: 'Turn right' }).first().click()
  await expect(frame.locator('canvas')).toHaveCount(1)
  expect(errors).toEqual([])
})

// A scene with motion of its own moves in a real browser (no reduced motion): the planet orbits, so two looks half a second apart differ, and nothing raises an error.
test('a scene with an orbiting solid moves on its own and raises no error', async ({ page }) => {
  const errors: string[] = []
  page.on('pageerror', (e) => errors.push(e.message))
  const orbit = '{"objects":[{"shape":"sphere","size":2,"color":"gold","spin":[0,40,0]},{"shape":"sphere","size":0.8,"position":[4,0,0],"color":"skyblue","orbit":90}]}'
  await mockAdminApi(page, {
    answers: {
      '/dispatcher/workspaces': [{ id: WORKSPACE }],
      [`/conversation/sessions/${WORKSPACE}`]: [{ id: CONV, snippet: 'orbit', updated_at: '2026-12-09T09:00:00Z', source: 'manual' }],
      [`/conversation/sessions/${WORKSPACE}/${CONV}`]: { ...HISTORY, history: [HISTORY.history[0], HISTORY.history[1], { role: 'assistant', content: 'Here it is.\n\n```scene\n' + orbit + '\n```' }] },
      '/active-runs': { holders: [], queued: [], lanes: [] },
    },
  })
  await page.emulateMedia({ colorScheme: 'dark', reducedMotion: 'no-preference' })
  await page.goto(`workspaces/${WORKSPACE}/assistant/${CONV}`)
  const frame = page.locator('[data-kind="scene"] [data-test="canvas-frame"]')
  await frame.scrollIntoViewIfNeeded()
  await expect(frame.locator('canvas')).toHaveCount(1, { timeout: 30_000 })
  const first = await frame.screenshot()
  await page.waitForTimeout(500)
  const second = await frame.screenshot()
  expect(first.equals(second)).toBe(false)
  expect(errors).toEqual([])
})
