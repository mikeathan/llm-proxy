import { expect, test, type Page } from '@playwright/test'
import { mockAdminApi } from './support/adminApi'

// Keys and version mirror src/composables/ui/useTheme.ts (contract-tested there).
const SELECTION_KEY = 'admin-ui:theme-selection'
const APPLIED_KEY = 'admin-ui:theme-applied'
const SCHEMES = {
  'retro-dark': 'dark',
  'retro-dark-soft': 'dark',
  'retro-midnight': 'dark',
  'retro-forest': 'dark',
  'retro-plum': 'dark',
  'retro-paper': 'light',
  'retro-paper-cool': 'light',
  'retro-sand': 'light',
  slate: 'dark',
  aurora: 'dark',
  dusk: 'dark',
  ember: 'dark',
  abyss: 'dark',
  porcelain: 'light',
  sage: 'light',
  dawn: 'light',
  lagoon: 'light',
  blueprint: 'dark',
  phosphor: 'dark',
  hothouse: 'dark',
  claret: 'dark',
  fig: 'dark',
  neon: 'dark',
  riso: 'light',
  butter: 'light',
  pool: 'light',
} as const

// The themes that came later are only checked here, not kept as pictures: a full page of each is a megabyte, and their colours are proven by the
// contrast gate. What a blended one does to a page is pictured in settings-appearance.
const PICTURED = Object.keys(SCHEMES).filter((id) => id.startsWith('retro-'))

async function storeTheme(page: Page, id: keyof typeof SCHEMES) {
  await page.addInitScript(
    ([selectionKey, appliedKey, themeId, scheme]) => {
      const envelope = (data: unknown) => JSON.stringify({ version: 1, data })
      localStorage.setItem(selectionKey, envelope({ kind: 'preset', id: themeId }))
      localStorage.setItem(appliedKey, envelope({ themeId, presetId: themeId, scheme, overrides: {} }))
    },
    [SELECTION_KEY, APPLIED_KEY, id, SCHEMES[id]] as const,
  )
}

for (const id of Object.keys(SCHEMES) as (keyof typeof SCHEMES)[]) {
  test(`/design in ${id}`, async ({ page }) => {
    // A backend running on this machine would answer the auth check with its sign-in page; the reference must not depend on one.
    await mockAdminApi(page)
    await storeTheme(page, id)
    await page.goto('design')
    await expect(page.locator('html')).toHaveAttribute('data-theme', id)
    await expect(page.getByRole('heading', { name: 'Tokens', exact: true })).toBeVisible()
    await page.evaluate(() => document.fonts.ready)
    await expect(page.getByText('all pass')).toBeVisible()
    if (PICTURED.includes(id)) await expect(page).toHaveScreenshot(`design-${id}.png`, { fullPage: true })
  })
}

test('the stored theme is on <html> before the app script runs (no flash)', async ({ page }) => {
  await storeTheme(page, 'retro-paper')
  await page.addInitScript(() => {
    document.addEventListener('DOMContentLoaded', () => {
      ;(window as unknown as { themeAtParse: string | undefined }).themeAtParse = document.documentElement.dataset.theme
    })
  })
  await page.goto('design')
  expect(await page.evaluate(() => (window as unknown as { themeAtParse?: string }).themeAtParse)).toBe('retro-paper')
})

test('with no stored choice the theme follows the OS scheme', async ({ page }) => {
  await page.emulateMedia({ colorScheme: 'light' })
  await page.goto('design')
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'retro-paper')
  await page.emulateMedia({ colorScheme: 'dark' })
  await expect(page.locator('html')).toHaveAttribute('data-theme', 'retro-dark-soft')
})
