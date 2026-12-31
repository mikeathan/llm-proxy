import { expect, type Page } from '@playwright/test'
import { mockAdminApi } from './adminApi'
import { serveFrame } from './widgetFrame'

// Opens an experiment of the Lab in a browser: the page's own library in the server's own frame.

export const AT = '2026-12-20T09:00:00Z'
export const brief = (id: string, title: string, more: object = {}) => ({ id, title, pinned: false, state: 'ready', updated_at: AT, ...more })
export const MODELS = [
  { model: 'hy4-flash', builds: 3, failed: 0, prompt_tokens: 33_817, completion_tokens: 143_606, estimated: false, uncounted: 0 },
  { model: 'deepseek-v4.1-flash', builds: 2, failed: 1, prompt_tokens: 21_400, completion_tokens: 30_900, estimated: true, uncounted: 0 },
]
export const CUBE = `<div id="box"></div><p id="n">0</p><script>
const stage = stage3d(document.getElementById('box'), { background: '#000000' })
stage.scene.add(new THREE.Mesh(new THREE.BoxGeometry(2, 2, 2), new THREE.MeshStandardMaterial({ color: '#ff0000' })))
stage.fit()
let n = 0
stage.onFrame(() => { document.getElementById('n').textContent = String(++n) })
</script>`

export async function openLab(page: Page, code: string, open = false, title = 'A red cube') {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [] },
    '/lab/experiments': { models: MODELS, experiments: [brief('e1', 'A red cube'), brief('e2', 'Kept on top', { pinned: true, purpose: 'explain' }), brief('e3', 'Not finished', { state: 'failed' })] },
    '/lab/experiments/e1': { id: 'e1', title, created_at: AT, updated_at: AT, versions: [{ n: 1, request: 'A red cube that turns', state: 'ready', at: AT }] },
    '/lab/experiments/e1/versions/1': { code },
  } })
  await serveFrame(page, open)
  await page.goto('dashboard?board=lab-view')
  await expect(page.locator('[data-test="lab-start"]')).toBeVisible()
}
/** Opens the experiment and waits until its frame is there: the dev server builds the library when the first one is opened, which takes some seconds. */
export async function openStill(page: Page) {
  await page.locator('[data-test="lab-board"]').getByRole('button', { name: 'A red cube', exact: true }).click()
  await expect(page.locator('[data-test="widget-frame"] iframe:not(.invisible)')).toBeVisible({ timeout: 25_000 })
  // A wide screen scrolls to the experiment a moment after it speaks (LabFrame.vue); what is measured or pressed before that moves from under the test.
  if (page.viewportSize()!.width >= 1024) await page.waitForTimeout(800)
}
/** The same for one that moves, and presses Play. */
export async function openCube(page: Page) {
  await openStill(page)
  const play = page.locator('[data-test="lab-play"]')
  // A press in the moment of a scroll goes to the frame that was there before, which no hand is quick enough for.
  await play.scrollIntoViewIfNeeded()
  await page.waitForTimeout(300)
  await play.click()
  await expect(play).toHaveAccessibleName('Pause')
}
export const frameOf = (page: Page) => page.frames().find((f) => f.url().includes('/widgets/frame'))!
/** Switches on the scene's own moving of the camera, which the page offers once the scene has tried; the inputs are put away again after. */
export async function letSceneMove(page: Page) {
  const follows = page.getByText('Let the scene move the camera')
  const toggle = page.locator('[data-test="lab-inputs-toggle"]')
  await expect(toggle).toBeVisible({ timeout: 15_000 })
  const open = await follows.isVisible()
  if (!open) await toggle.click()
  // The panel of a phone moves the picture as it opens: a press before it has settled lands on the picture, which takes the view in hand.
  await page.waitForTimeout(700)
  await follows.click()
  await expect(page.locator('[data-test="lab-camera-follows"] input')).toBeChecked()
  if (!open) await toggle.click()
}
