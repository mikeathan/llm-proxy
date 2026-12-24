import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, mockAdminApi } from './support/adminApi'

// Settings · Appearance: one large sample beside the themes by kind, what a theme does to the page, and the editor that takes its place.
async function open(page: Page, theme: string, scheme: 'dark' | 'light') {
  await mockAdminApi(page)
  await page.addInitScript(
    ([id, colours]) => {
      const envelope = (data: unknown) => JSON.stringify({ version: 1, data })
      localStorage.setItem('admin-ui:theme-selection', envelope({ kind: 'preset', id }))
      localStorage.setItem('admin-ui:theme-applied', envelope({ themeId: id, presetId: id, scheme: colours, overrides: {} }))
    },
    [theme, scheme] as const,
  )
  await page.goto('settings/appearance')
  await expect(page.locator('[data-test="theme-sample"]')).toBeVisible()
  await page.evaluate(() => document.fonts.ready)
}

for (const [theme, scheme] of [['retro-dark-soft', 'dark'], ['aurora', 'dark'], ['dawn', 'light'], ['blueprint', 'dark'], ['riso', 'light']] as const) {
  test(`the appearance page in ${theme}`, async ({ page }) => {
    await open(page, theme, scheme)
    await expect(page).toHaveScreenshot(`settings-appearance-${theme}.png`, { fullPage: true })
  })
}

test('a theme is picked from the row, the page stays where it is, and nothing is wider than the screen', async ({ page }, testInfo) => {
  await open(page, 'fig', 'dark')
  // The theme in use is in sight at once, though it is the last of its row on a phone, and the page was not scrolled to show it.
  const chosen = page.locator('label:has(input[name="theme"]:checked)')
  const [row, tile] = [await page.locator('[data-test="themes"]').boundingBox(), await chosen.boundingBox()]
  expect(tile!.x).toBeGreaterThanOrEqual(row!.x - 1)
  expect(tile!.x + tile!.width).toBeLessThanOrEqual(row!.x + row!.width + 1)
  expect(await page.evaluate(() => window.scrollY)).toBe(0)
  await page.getByRole('radio', { name: 'Light', exact: true }).click()
  await page.locator('label', { hasText: 'Pool' }).click()
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'pool')
  await expect(page.locator('[data-test="theme-name"]')).toHaveText('Pool')
  await expectNoSidewaysScroll(page)
  if (testInfo.project.name === 'mobile') {
    await page.locator('label[title="Sky"]').evaluate((el) => el.scrollIntoView({ block: 'center' })) // clear of the bottom tabs
    await expectTapArea(page.locator('label[title="Sky"]'))
    await page.locator('[data-test="themes"]').evaluate((el) => el.scrollIntoView({ block: 'center' }))
    await expectTapArea(page.locator('label', { hasText: 'Pool' }))
  }
})

test('the editor keeps its sample in sight while the fields move, and shows an edit at once', async ({ page }) => {
  await open(page, 'neon', 'dark')
  await page.getByRole('button', { name: 'Copy this theme' }).click()
  const sample = page.locator('[data-test="theme-preview"]')
  await page.getByLabel('Page', { exact: true }).fill('#003300')
  await expect(sample).toHaveCSS('background-color', 'rgb(0, 51, 0)')
  await page.getByRole('radio', { name: 'All', exact: true }).click()
  await expectNoSidewaysScroll(page)
  await page.getByLabel('Slow movement').scrollIntoViewIfNeeded()
  await expect(sample).toBeInViewport({ ratio: 0.95 })
})
