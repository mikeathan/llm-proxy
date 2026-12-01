import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi, setNetauditView } from './support/adminApi'

// Network → Scanning → Scan types the assistant may use (Feature Builder A3): one switch per scan type, with what it is for (and in Advanced what it
// sends). Switching one off is at once; the switch is a comfortable touch target on a phone and nothing scrolls sideways.
const scope = { ranges: [{ cidr: '192.168.1.0/24', devices: 254 }], allow_unconfined: false, device_timeout_minutes: 0, suggestions: [] }
const profiles = (checks: boolean) => [
  { profile: 'discover', label: 'Find devices', purpose: 'Which addresses answer.', sends: 'One ping to each address in your ranges.', on: true },
  { profile: 'ports', label: 'Open ports', purpose: 'Which TCP ports answer.', sends: 'One connection attempt per port.', on: true },
  { profile: 'services', label: 'Services', purpose: 'What is listening on an open port.', sends: 'Service probes on open ports.', on: true },
  { profile: 'checks', label: 'Safe checks', purpose: 'Weak settings on services.', sends: 'The services profile, then 13 reviewed nmap scripts by name.', on: checks },
]

async function open(page: Page, view: 'simple' | 'advanced', checks: boolean) {
  await setNetauditView(page, view)
  await mockAdminApi(page, { answers: { '/netaudit/scope': scope, '/netaudit/profiles': profiles(checks) } })
  await page.goto('network/settings?group=scanning')
  await expect(page.getByRole('heading', { name: 'Scan types the assistant may use' })).toBeVisible()
}

for (const view of ['simple', 'advanced'] as const) {
  test(`scan types card (${view}) lists four switches and fits the screen`, async ({ page }, testInfo) => {
    await open(page, view, false)
    await expectNoSidewaysScroll(page)
    const card = page.locator('[data-test="scan-profiles"]')
    await expect(card.getByRole('switch')).toHaveCount(4)
    await expect(card.getByRole('switch', { name: 'Safe checks' })).not.toBeChecked()
    await expect(card.getByRole('switch', { name: 'Open ports' })).toBeChecked()
    if (view === 'advanced') await expect(card.getByText('13 reviewed nmap scripts by name')).toBeVisible()
    else await expect(card.getByText('13 reviewed nmap scripts by name')).toHaveCount(0)
    if (testInfo.project.name === 'mobile') {
      const row = (await card.locator('[data-test="profile-checks"] label').boundingBox())!
      expect(row.height).toBeGreaterThanOrEqual(44)
    }
    await lookAt(page.getByRole('region', { name: 'Scan types the assistant may use' }), testInfo, `scanprofiles-${view}`)
  })
}

test('switching a scan type off sends the change', async ({ page }) => {
  await open(page, 'simple', true)
  const put = page.waitForRequest((r) => r.url().endsWith('/netaudit/profiles') && r.method() === 'PUT')
  await page.locator('[data-test="profile-checks"] label').click()
  expect((await put).postDataJSON()).toEqual({ profile: 'checks', on: false })
})
