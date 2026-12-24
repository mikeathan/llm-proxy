import { expect, test, type Page } from '@playwright/test'
import { mockAdminApi } from './support/adminApi'

// Settings · Appearance: the theme picker by group, and what a blended theme does to the page.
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
  await expect(page.getByRole('radio', { name: 'Aurora' })).toBeAttached()
  await page.evaluate(() => document.fonts.ready)
}

for (const [theme, scheme] of [['retro-dark-soft', 'dark'], ['aurora', 'dark'], ['dawn', 'light']] as const) {
  test(`the appearance page in ${theme}`, async ({ page }) => {
    await open(page, theme, scheme)
    await expect(page).toHaveScreenshot(`settings-appearance-${theme}.png`, { fullPage: true })
  })
}
