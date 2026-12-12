import { expect, test } from '@playwright/test'
import { DEFAULT_CONFIG } from '../src/composables/models/useConfig'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Settings · Attention: with the policy on, the messages it holds for the digest are listed under the rules, read only. The data is invented.
const held = {
  enabled: true, digest_at: '08:00',
  items: [
    { source: 'agent', topic: 'backup', body: 'The nightly backup finished: 14 files changed, nothing failed.', reason: 'quiet hours', held_at: '2026-12-12T23:30:00Z', count: 3 },
    { source: 'automation', body: 'Weekly network audit found one new device (192.168.1.77) that has not been named yet. Open the network page to name or block it.', reason: 'daily limit', held_at: '2026-12-13T06:10:00Z', count: 1 },
  ],
}

test('Attention lists the held messages under the rules and has no actions on them', async ({ page }, testInfo) => {
  const config = structuredClone(DEFAULT_CONFIG)
  config.attention = { enabled: true }
  await mockAdminApi(page, { config, answers: { '/attention/held': held } })
  await page.goto('settings/memory')
  const list = page.locator('[data-test="attention-held"]')
  await expect(list.getByText('2 messages waiting. They arrive together at 08:00.')).toBeVisible()
  await expect(list.getByText('3 like this')).toBeVisible()
  await expect(list.locator('button')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'settings-attention-held', true)
})
