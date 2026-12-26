import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi } from './support/adminApi'

// Network → Findings and Devices with advice that fits the device (ADR-0194): a router and a camera failing the same check get their
// own steps, the address of a page found is a link, and each SSH server says how it lets people sign in, with a way onward.
const base = { proto: 'tcp', new: false, changed: false, accepted: false }
const guide = (steps: string[]) => ({ steps, risk: 'A browser may warn once.', undo: 'Put the setting back.' })
const report = {
  scanned: true, scanned_at: '2026-12-26T02:00:00Z', engine: 'nmap', devices_up: 6, unscanned: [], resolved: [], first_scan: false,
  findings: [
    { ...base, key: '192.168.1.1|8443|tcp|tls_self_signed', device: '192.168.1.1', port: 8443, check: 'tls_self_signed', check_title: 'Self-signed certificate', severity: 'medium', evidence: 'The certificate is signed by itself', fix: 'The router makes this certificate itself. Use a free Let\'s Encrypt certificate (WAN, DDNS) or accept the finding.', guide: guide(['Open WAN, then DDNS.']), details: [{ label: 'Valid from', value: '2018-05-05' }, { label: 'Valid until', value: '2028-05-05' }, { label: 'Open it', value: 'https://192.168.1.1:8443/' }] },
    { ...base, key: '192.168.1.9|443|tcp|tls_self_signed', device: '192.168.1.9', port: 443, check: 'tls_self_signed', check_title: 'Self-signed certificate', severity: 'medium', evidence: 'The certificate is signed by itself', fix: 'Not fixable on the camera: update its firmware in the Tapo app, keep it off the internet, then accept this.', guide: guide(['The camera makes this certificate itself.']), details: [{ label: 'Open it', value: 'https://192.168.1.9:443/' }] },
    { ...base, key: '192.168.1.10|22|tcp|ssh_password_login', device: '192.168.1.10', port: 22, check: 'ssh_password_login', check_title: 'SSH accepts a password', severity: 'medium', evidence: 'The SSH server accepts password login (checked by the nightly audit on 2026-12-26)', fix: 'Turn password login off once your key works.' },
  ],
}
const audit = { id: 'ws/network-audit', workspace: 'ws', name: 'network-audit', task_file: 'network-audit.md', strategy: 'persistent', trigger: 'cron', trigger_value: '0 2 * * *', profile: 'security-auditor', history: [] }
const seen = new Date().toISOString()
const device = (n: number, over: object) => ({ mac: `aa:bb:cc:00:00:0${n}`, ip: `192.168.1.${n}`, first_seen: '2026-10-01T00:00:00Z', last_seen: seen, approved: true, randomized: false, new: false, ...over })
const devices = {
  devices: [
    device(1, { name: 'Router', kind: 'router', vendor: 'ASUSTek COMPUTER INC.' }),
    device(9, { name: 'Hall camera', kind: 'camera', vendor: 'TP-Link Systems Inc.' }),
    { ...device(2, { name: 'Build server', kind: 'computer', open_ports: [22, 2222], ssh_logins: [
      { device: '192.168.1.10', port: 22, state: 'passwords', checked_at: '2026-12-26T02:00:00Z' },
      { device: '192.168.1.10', port: 2222, state: 'keys_only', checked_at: '2026-12-26T02:00:00Z' },
    ] }), mac: 'aa:bb:cc:00:00:10', ip: '192.168.1.10' },
    device(3, { name: 'Old NAS', kind: 'computer', open_ports: [22] }),
  ],
  gateway: { changed: false }, baselined: true, updated_at: seen,
}
const answers = { '/netaudit/findings': report, '/netaudit/expectations': [], '/netaudit/deep': [], '/netaudit/devices': devices, '/automations': [audit], '/workspaces': [{ id: 'ws' }] }

test('a router and a camera get their own steps and a link to open the page', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers })
  await page.goto('network/findings')
  await page.locator('[data-test="layout-switch"]').getByRole('radio', { name: 'By kind' }).click()
  const titles = page.locator('[data-test="problem-title"]')
  await expect(titles.filter({ hasText: 'Self-signed certificate' })).toHaveCount(2)
  for (const toggle of await page.locator('[data-test="needs-you"] [data-test="card-toggle"]').all()) {
    if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click()
  }
  await expect(page.locator('[data-test="finding-open"]').first()).toHaveAttribute('href', 'https://192.168.1.1:8443/')
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'finding-advice.png', true)
})

test('the default layout, one card per device, names every device and fits', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers })
  await page.goto('network/findings')
  await expect(page.locator('[data-test="device-card"]')).toHaveCount(3)
  for (const toggle of await page.locator('[data-test="device-card"] [data-test="card-toggle"]').all()) {
    if ((await toggle.getAttribute('aria-expanded')) === 'false') await toggle.click()
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'finding-by-device.png', true)
})

test('a device row says how its SSH servers let people sign in, and leads on', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers })
  await page.goto('network/devices')
  const row = page.locator('[data-test="device-aa:bb:cc:00:00:10"]')
  await row.locator('[data-test="device-toggle"]').click()
  await expect(row.locator('[data-test="device-ssh-line"]')).toHaveCount(2)
  await expectNoSidewaysScroll(page)
  await lookAt(page, testInfo, 'finding-ssh-row.png', true)
  await row.locator('[data-test="ssh-finding-link"]').click()
  await expect(page.locator('[data-key="192.168.1.10|22|tcp|ssh_password_login"]')).toBeVisible()
})
