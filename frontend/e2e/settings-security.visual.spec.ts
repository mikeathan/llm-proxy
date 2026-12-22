import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, mockAdminApi } from './support/adminApi'

// Settings · Security · Saved keys: readable, and the one state where the owner has to act.
const KEYS = {
  state: 'ok', key_source: 'file', set_aside: [],
  stored: [
    { name: 'connector:mail', provider: false, count: 1 }, { name: 'groq', provider: true, count: 1 },
    { name: 'modelhub:huggingface', provider: false, count: 1 }, { name: 'openai', provider: true, count: 2 }, { name: 'search:brave', provider: false, count: 1 },
  ],
}
for (const [name, status] of Object.entries({ readable: KEYS, unreadable: { ...KEYS, state: 'unreadable', stored: [], set_aside: ['secrets.json.unreadable-20261222-101500.000'] } })) {
  test(`Saved keys, ${name}`, async ({ page }) => {
    await mockAdminApi(page, { answers: { '/secrets/status': status } })
    await page.goto('settings/security')
    const card = page.locator('[data-test="saved-keys"]')
    await expect(card).toBeVisible()
    await expectNoSidewaysScroll(page)
    await expect(card).toHaveScreenshot(`saved-keys-${name}.png`)
  })
}
