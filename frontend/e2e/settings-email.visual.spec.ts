import { expect, test } from '@playwright/test'
import { DEFAULT_CONFIG } from '../src/composables/models/useConfig'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Settings · Communication with an email connector: the form offers only encrypted connections, the password is a masked
// stored secret, and a notice appears when file confinement is off. The data is invented.
const config = () => {
  const c = structuredClone(DEFAULT_CONFIG)
  c.communication.connectors = {
    mail: {
      type: 'email', enabled: true,
      settings: { host: 'smtp.example.com', port: '465', security: 'tls', username: 'robot@example.com', from: 'robot@example.com', to: 'owner@example.com' },
    },
  }
  return c
}
const EXPOSURE = { listening: { address: '127.0.0.1:4001', network: false }, encrypted: false, inference_key_required: false, webhooks: { inbound: 0, with_secret: 0 }, sandbox: { enabled: true, filesystem: 'none' }, attention: [] }

test('an email connector lists where it sends, offers a test, and warns that files are not confined', async ({ page }, testInfo) => {
  await mockAdminApi(page, { config: config(), answers: { '/secrets/tools': { secret: '***' }, '/auth/exposure': EXPOSURE } })
  await page.goto('settings/communication')
  await expect(page.getByText('owner@example.com').filter({ visible: true })).toBeVisible()
  await expect(page.getByRole('button', { name: 'Send test email' })).toBeVisible()
  await expect(page.getByText("Agents are not confined from this computer's files")).toBeVisible()
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-email-list.png', { fullPage: true })
  await lookAt(page, testInfo, 'email-list', true)
})

test('the email form has no unencrypted option and keeps the stored password out of the field', async ({ page }, testInfo) => {
  await mockAdminApi(page, { config: config(), answers: { '/secrets/tools': { secret: '***' }, '/auth/exposure': { ...EXPOSURE, sandbox: { enabled: true, filesystem: 'landlock' } } } })
  await page.goto('settings/communication')
  await page.getByRole('button', { name: 'Edit mail', exact: true }).click()
  const security = page.getByLabel('Connection security')
  await expect(security.locator('option')).toHaveCount(2)
  const password = page.getByLabel('Password', { exact: true })
  await expect(password).toHaveValue('')
  await expect(password).toHaveAttribute('type', 'password')
  await expect(page.getByLabel('Chat ID')).toHaveCount(0)
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-email-form.png', { fullPage: true })
  await lookAt(page, testInfo, 'email-form', true)
})

test('the email setup help lists providers, fits the screen and fills only the connection', async ({ page }, testInfo) => {
  await mockAdminApi(page, { config: config(), answers: { '/secrets/tools': { secret: '***' }, '/auth/exposure': { ...EXPOSURE, sandbox: { enabled: true, filesystem: 'landlock' } } } })
  await page.goto('settings/communication')
  await page.getByRole('button', { name: 'Edit mail', exact: true }).click()
  await page.getByText('How to get your email settings').click()
  await expect(page.getByText('Outlook.com and Microsoft 365')).toBeVisible()
  await page.getByTestId('use-settings-icloud').click()
  await expect(page.getByLabel('SMTP server')).toHaveValue('smtp.mail.me.com')
  await expect(page.getByLabel('Username')).toHaveValue('robot@example.com')
  await expectNoSidewaysScroll(page)
  await expect(page).toHaveScreenshot('settings-email-help.png', { fullPage: true })
  await lookAt(page, testInfo, 'email-help', true)
})
