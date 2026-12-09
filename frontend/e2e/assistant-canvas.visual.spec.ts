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
  await page.emulateMedia({ colorScheme: 'dark' })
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
