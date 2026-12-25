import { expect, test, type Locator } from '@playwright/test'
import { expectNoSidewaysScroll, lookAt, mockAdminApi, setNetauditView } from './support/adminApi'

// Text on a phone is read across the screen, not down a sliver of it (owner, 2026-12-25: "text is squished ... unreadable in mobile"). The mocked
// pages elsewhere hold short words, so these are as long as what the service sends; the names and places are invented. A browser is needed: happy-dom has no layout.
const PORTS_REASON = "a shell with its network on cannot connect to TCP port 4001, this service's own, on any computer; it can go round the egress proxy"
const blocked = (mechanism: string) => ({ mechanism })
const SANDBOX = {
  sandboxing: { enabled: true },
  effective: {
    filesystem: blocked('landlock'), network: blocked('seccomp'), unix_sockets: blocked('seccomp'), signals: blocked('landlock'), environments: blocked('landlock'),
    shell_ports: { mechanism: 'landlock', reason: PORTS_REASON },
  },
}

/** How many lines an element's text takes. */
const lines = (el: Locator) => el.evaluate((e) => {
  const range = document.createRange()
  range.selectNodeContents(e)
  return new Set([...range.getClientRects()].filter((r) => r.width > 0).map((r) => Math.round(r.top / 6))).size
})

test('Sandboxing: what is enforced is read across the screen, a label over its value on a phone and beside it on a desktop', async ({ page }, info) => {
  await mockAdminApi(page, { answers: { '/admin/api/host': SANDBOX } })
  await page.goto('settings/security')
  const value = page.locator('dd', { hasText: 'Limited (landlock)' })
  const label = page.locator('dt', { hasText: 'Where commands can connect' })
  await expect(value).toBeVisible()
  const [v, l] = [(await value.boundingBox())!, (await label.boundingBox())!]
  if (info.project.name === 'mobile') {
    expect(await lines(value)).toBeLessThanOrEqual(5)
    expect(v.y).toBeGreaterThanOrEqual(l.y + l.height)
  } else {
    expect(v.x).toBeGreaterThan(l.x + l.width)
  }
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'sandboxing-facts', true)
})

const FUEL = {
  id: 'fuel', title: 'Fuel', every: 86400, fetched_at: '2026-12-25T06:00:00Z',
  pieces: [{
    kind: 'table', title: 'Cheapest fuel', columns: ['Station', 'Postcode', 'Distance (m)', 'E10 petrol (p/L)', 'E5 (p/L)', 'B7 diesel (p/L)'],
    rows: [['EXAMPLETON RIVERSIDE SUPERSTORE - PETROL FILLING STATION', 'ZZ7 2ZZ', '1046', '144', '154', '151'], ['SAMPLE HILLTOP', 'ZZ8 0ZZ', '327', '145', '164', '153']],
    keys: [[null, null, 1046, 144, 154, 151], [null, null, 327, 145, 164, 153]],
  }],
}
test('a panel table keeps a long name and its headings readable, and scrolls inside its card', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [{ id: 'panel-fuel', cols: 12, rows: 1 }] }] },
    '/panels': { enabled: true, panels: [{ id: 'fuel', title: 'Fuel', every: 86400, pieces: [{ kind: 'table', title: 'Cheapest fuel', tool: 'source__fuel' }] }], tools: [] }, '/panels/data': FUEL,
  } })
  await page.goto('')
  const name = page.locator('td', { hasText: 'EXAMPLETON RIVERSIDE' })
  await expect(name).toBeVisible()
  expect(await lines(name)).toBeLessThanOrEqual(4)
  for (const heading of await page.locator('[data-test="table-sort"]').all()) expect(await lines(heading)).toBeLessThanOrEqual(2)
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'panel-table', true)
})

const finding = (over: Record<string, unknown>) => ({
  key: 'k', device: '192.168.50.63', port: 8002, proto: 'tcp', service: 'teradataordbms', version: '', check: 'open_port', severity: 'info', new: true, changed: false, accepted: false, ...over,
})
const PROSE = 'The change is in something the audit does not list by name (a folder, or a file whose name is not a plain path)'
const REPORT = {
  scanned: true, scanned_at: '2026-12-25T02:06:00Z', engine: 'nmap', devices_up: 2, unscanned: [], resolved: [],
  findings: [
    finding({ key: 'p1' }),
    finding({ key: 's1', device: 'this computer', port: 0, new: false, service: '', check: 'startup_changed', check_title: 'SSH server settings changed on this computer', severity: 'medium', evidence: 'A setting changed', fix: 'Look at it.', details: [{ label: 'Which file', value: PROSE }] }),
  ],
}
test('Findings: a port to look at has the width of the card on a phone, and prose is not cut inside a word', async ({ page }, info) => {
  await setNetauditView(page, 'simple')
  await mockAdminApi(page, { answers: {
    '/netaudit/findings': REPORT, '/netaudit/expectations': [], '/netaudit/deep': [], '/workspaces': [{ id: 'ws' }],
    '/automations': [{ id: 'ws/network-audit', workspace: 'ws', name: 'network-audit', task_file: 'network-audit.md', strategy: 'persistent', trigger: 'cron', trigger_value: '0 2 * * *', profile: 'security-auditor', history: [{ id: 'r1', timestamp: '2026-12-25T02:00:00Z', error: '', output: '', duration_ms: 1000, model: '' }] }],
    '/dashboard': { boards: [{ id: 'home', name: 'Home', cards: [] }, { id: 'network', name: 'Network', cards: [{ id: 'network-findings', cols: 12, rows: 1 }] }] },
  } })
  await page.goto('dashboard?board=network')
  const ports = page.locator('[data-test="ports-to-look"]')
  await expect(ports).toBeVisible()
  if ((await ports.locator('button[aria-expanded]').getAttribute('aria-expanded')) === 'false') await ports.locator('button[aria-expanded]').click()
  expect(await lines(ports.locator('li span.text-primary').first())).toBeLessThanOrEqual(2)
  const detail = page.locator('[data-test="finding-detail-value"]', { hasText: 'The change is in' })
  if (!(await detail.isVisible())) await page.locator('[data-test="card-toggle"]').first().evaluate((el) => (el as HTMLElement).click())
  await expect(detail).toBeVisible()
  // Every word sits on one line: a word cut in two has more than one box.
  const cut = await detail.evaluate((el) => {
    const text = el.firstChild as Text
    return [...text.data.matchAll(/\S+/g)].filter((m) => {
      const r = document.createRange()
      r.setStart(text, m.index)
      r.setEnd(text, m.index + m[0].length)
      return r.getClientRects().length > 1
    }).map((m) => m[0])
  })
  expect(cut).toEqual([])
  await expectNoSidewaysScroll(page)
  await lookAt(page, info, 'findings-text', true)
})

const LOOK = {
  at: new Date(Date.now() - 90_000).toISOString(), interface: 'wlp2s0', stopped_by: 'window', elapsed_ms: 60_000, frames: 100, unreadable: 0, kernel_seen: 100, kernel_dropped: 0, sample: 1,
  bytes_in: 160_000, bytes_out: 1_600_000, bytes_through: 0, self_bytes: 0, internet_bytes: 0, local_network_bytes: 1_760_000, lookups: 0, kinds: [{ kind: 'icmp', bytes: 2700 }], per_second: [], owners_used: false,
  owners: [], countries: [], destinations: [{ address: '192.168.50.125', bytes: 2700, internet: false }],
  flows: [{ address: '192.168.50.125', port: 514, served: true, proto: 'udp', kind: 'udp', internet: false, bytes_out: 1800, bytes_in: 924 }], other_flows: 0, other_bytes: 0,
}
test('Traffic: what one address sent and received is on the screen without scrolling the table', async ({ page }, info) => {
  await mockAdminApi(page, { answers: {
    '/admin/api/helper': { supported: true, installed: true, ready: true, declared_ranges: [], install_command: '', help_path: '', actions: [{ id: 'capture_host', on: true, installed: true }] },
    '/netaudit/host-traffic': { summary: LOOK }, '/netaudit/route-trace': { supported: true, traces: [] },
  } })
  await page.goto('dashboard?board=network-traffic')
  await page.locator('[data-test="talk-name"]', { hasText: '192.168.50.125' }).click()
  const table = page.locator('[data-test="place-flows"]')
  await expect(table).toBeVisible()
  expect(await table.evaluate((t) => t.scrollWidth - t.parentElement!.clientWidth)).toBeLessThanOrEqual(0)
  await lookAt(page, info, 'traffic-place', true)
})
