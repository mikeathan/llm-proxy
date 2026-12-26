import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi, setNetauditView } from './support/adminApi'

// The dashboard's Network board (it was the Network page's Overview): one verdict, what changed, what to do first, the figures with their trend, and what is watching. At both widths and in both views
// nothing may scroll sideways; the tabs and the actions are comfortable touch targets. The screenshots are for looking at.
const seen = new Date(Date.now() - 5 * 60_000).toISOString()
const day = (offset: number, up: number, devices: number, findings: number) => ({
  date: new Date(Date.now() - offset * 86_400_000).toISOString().slice(0, 10), devices_up: up, devices, unnamed: 3, findings, serious: findings ? 1 : 0, audited: true,
})
const series = [day(4, 7, 10, 6), day(3, 8, 11, 5), day(2, 8, 11, 5), day(1, 9, 12, 4), day(0, 9, 12, 4)]
const AUDIT = {
  id: 'ws/network-audit', workspace: 'ws', name: 'network-audit', task_file: 'network-audit.md', strategy: 'persistent', trigger: 'cron',
  trigger_value: '0 2 * * *', profile: 'security-auditor', network_grant: 'lan', scan: { depth: 'thorough', checks: true }, history: [], is_running: false,
}
const STATES = {
  quiet: {
    posture: 'quiet', devices: { known: 12, unnamed: 3, new: 0, active: 9 }, findings: { scanned: true, scanned_at: seen, open: 4, serious: 0, new: 0 },
    gateway_changed: false, shared_address: false, presence: { last_check: seen }, series,
    recent: [{ kind: 'new_device', at: seen, ip: '192.168.1.77' }],
  },
  attention: {
    posture: 'attention', devices: { known: 12, unnamed: 3, new: 2, active: 9 }, findings: { scanned: true, scanned_at: seen, open: 4, serious: 1, new: 1 },
    gateway_changed: true, shared_address: true, presence: { last_check: seen, problem: 'this computer cannot list the devices on its network (only Linux can)' }, series,
    recent: [{ kind: 'address_changed', at: seen, ip: '192.168.1.9' }, { kind: 'new_device', at: seen, ip: '192.168.1.77' }],
  },
  // Nothing serious and nothing new, but two monitors have stopped and many small problems are open: the first screen must say all three.
  blind: {
    posture: 'quiet', devices: { known: 24, unnamed: 5, new: 0, active: 17 }, findings: { scanned: true, scanned_at: seen, open: 27, serious: 0, ports: 41, new: 0 },
    gateway_changed: false, shared_address: false, presence: { last_check: seen }, series,
    recent: [{ kind: 'new_device', at: seen, ip: '192.0.2.77' }],
    stopped: [{ id: 'phone_home', words: 'the phone-home watch (no DNS names received for a day: check that the router logs DNS queries and sends them to this computer)', since: '2026-12-01T10:00:00Z' }, { id: 'dns', words: 'the DNS comparison', since: '2026-12-03T10:00:00Z' }],
    next: [
      { check: 'known_vulns', title: 'Software with known security flaws', fix: 'Update the software.', severity: 'medium', places: 6, exploited: true, key: '192.0.2.5|22|tcp|known_vulns' },
      { check: 'phone_home_known_bad', title: 'A device asked for a name on a malware list', fix: 'Scan the device for malware.', severity: 'medium', places: 3, key: '192.0.2.1|0||phone_home_known_bad' },
      { check: 'phone_home_encrypted_dns', title: 'A device may be sending its lookups around the router', fix: 'Turn off secure DNS on the device, or accept it.', severity: 'medium', places: 1, key: '192.0.2.9|0||phone_home_encrypted_dns' },
    ],
    next_more: 2,
    standing: { tracked: 27, oldest_days: 56, median_days: 29, over_month: 13, came_back: 2, week: { opened: 1, resolved: 3 }, previous: { opened: 2, resolved: 1 }, trend: 'better', history_since: '2026-10-20T00:00:00Z', enough: true },
  },
  empty: {
    posture: 'unknown', devices: { known: 0, unnamed: 0, new: 0, active: 0 }, findings: { scanned: false, open: 0, serious: 0, new: 0 },
    gateway_changed: false, shared_address: false, presence: {}, series: [], recent: [],
  },
} as const

for (const view of ['simple', 'advanced'] as const) {
  for (const name of Object.keys(STATES) as (keyof typeof STATES)[]) {
    test(`network board, ${name} (${view}), fits the screen`, async ({ page }, testInfo) => {
      await setNetauditView(page, view)
      await mockAdminApi(page, { answers: { '/netaudit/overview': STATES[name], ...(name === 'blind' ? { '/automations': [AUDIT], '/workspaces': [{ id: 'ws' }] } : {}) } })
      await page.goto('dashboard?board=network')
      await expect(page.getByRole('heading', { name: 'Dashboard', level: 1 })).toBeVisible()
      await expect(page.locator('[data-test="network-overview-verdict"]')).toBeVisible()
      await expectNoSidewaysScroll(page)
      // The page uses the whole width (not the narrow reading column) on a wide screen and fits a phone.
      const width = (await page.locator('[data-test="network-overview-verdict"]').boundingBox())?.width ?? 0
      if (testInfo.project.name === 'desktop') expect(width).toBeGreaterThan(600)
      // A value that is words is regular weight, never the bold figure style.
      expect(await page.locator('[data-test="network-overview-figures"] [data-test="stat-value"]').nth(2).evaluate((el) => getComputedStyle(el).fontWeight)).toBe('400')
      if (name === 'attention') await expect(page.getByText("The router's hardware address changed")).toBeVisible()
      if (name === 'blind') {
        await expect(page.locator('[data-test="network-overview-verdict"]')).toContainText('Partly blind')
        await expect(page.locator('[data-test="next-step"]')).toHaveCount(3)
        if (testInfo.project.name === 'mobile') expect((await page.locator('[data-test="next-step"] a').first().boundingBox())?.height).toBeGreaterThanOrEqual(44)
      }
      await lookAt(page, testInfo, `network-${name}-${view}`, true)
    })
  }
}

test('the findings tab without an audit says where to set one up', async ({ page }) => {
  await mockAdminApi(page)
  await page.goto('network/findings')
  await expect(page.getByText('No findings yet')).toBeVisible()
  await expectNoSidewaysScroll(page)
})
