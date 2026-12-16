import { expect, test, type Page } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi, setNetauditView } from './support/adminApi'

// Network → Devices → Devices on your network, in the states that matter: a new device waiting for a decision, the
// router's hardware address changed, and a check that cannot look. The IPv6 switch is on the Settings tab (last test). At both widths and in Simple and Advanced nothing may
// scroll sideways and every action is a comfortable touch target. The screenshots are for looking at.
const scope = { ranges: [{ cidr: '192.168.1.0/24', devices: 254 }], allow_unconfined: false, device_timeout_minutes: 0, suggestions: [] }
const seen = new Date(Date.now() - 5 * 60_000).toISOString()
const device = (over: object) => ({ mac: 'aa:bb:cc:00:00:01', ip: '192.168.1.5', first_seen: seen, last_seen: seen, approved: true, randomized: false, new: false, ...over })
const presence = { enabled: true, interval_minutes: 10, allowed_intervals: [5, 10, 15, 30], last_check: seen }
const STATES = {
  'new-device': {
    devices: { devices: [device({ mac: 'aa:bb:cc:00:00:09', ip: '192.168.1.77', approved: false, new: true }), device({ name: 'Printer' }), device({ mac: 'da:a1:19:2c:00:09', ip: '192.168.1.30', randomized: true })], gateway: { ip: '192.168.1.1', mac: 'aa:bb:cc:00:00:02', changed: false }, baselined: true, updated_at: seen },
    presence,
  },
  'router-changed': {
    devices: { devices: [device({ name: 'Printer' })], gateway: { ip: '192.168.1.1', mac: 'aa:bb:cc:00:00:99', changed: true }, baselined: true, updated_at: seen },
    presence,
  },
  'cannot-look': {
    devices: { devices: [], gateway: { changed: false }, baselined: false, updated_at: '0001-01-01T00:00:00Z' },
    presence: { ...presence, last_check: undefined, problem: 'this computer cannot list the devices on its network (only Linux can)' },
  },
  // A name a device gave when asked: information on a new device, one tap on an approved one.
  suggested: {
    devices: { devices: [device({ mac: 'aa:bb:cc:00:00:09', ip: '192.168.1.77', approved: false, new: true, suggested_name: 'Samsung' }), device({ ip: '192.168.1.8', suggested_name: 'example-laptop-with-a-long-name' })], gateway: { ip: '192.168.1.1', mac: 'aa:bb:cc:00:00:02', changed: false }, baselined: true, updated_at: seen },
    presence,
  },
  // What Radio heard follows "First seen" in an opened row (ADR-0061): the longest Advanced phrase must still fit a phone.
  air: {
    devices: { devices: [device({ name: 'Phone', air: { heard: seen, ring: 'house', band: '5G', moving: true, on_your_wifi: true, kind: 'tv', page: '4ded1379' } }), device({ mac: 'aa:bb:cc:00:00:02', ip: '192.168.1.6', name: 'Laptop', air: { kind: 'computer' } })], gateway: { changed: false }, baselined: true, updated_at: seen, air: { state: 'listening', last_cycle: seen, bands: ['2G', '5G'] } },
    presence,
  },
  // Unnamed devices: the open ports from the last scan help tell them apart, and the prompt opens the naming list.
  unnamed: {
    devices: { devices: [device({ ip: '192.168.1.5', open_ports: [22, 80, 8080], ports_scanned_at: seen }), device({ mac: 'aa:bb:cc:00:00:02', ip: '192.168.1.6', open_ports: [], ports_scanned_at: seen }), device({ mac: 'aa:bb:cc:00:00:03', ip: '192.168.1.7', name: 'Printer' })], gateway: { changed: false }, baselined: true, updated_at: seen },
    presence,
  },
} as const

async function open(page: Page, view: 'simple' | 'advanced', state: (typeof STATES)[keyof typeof STATES]) {
  await setNetauditView(page, view)
  await mockAdminApi(page, { answers: { '/netaudit/scope': scope, '/netaudit/devices': state.devices, '/netaudit/presence': state.presence } })
  await page.goto('network/devices')
  await expect(page.getByRole('heading', { name: 'Devices on your network' })).toBeVisible()
}

for (const view of ['simple', 'advanced'] as const) {
  for (const name of Object.keys(STATES) as (keyof typeof STATES)[]) {
    test(`devices card, ${name} (${view}), fits the screen`, async ({ page }, testInfo) => {
      await open(page, view, STATES[name])
      await expectNoSidewaysScroll(page)
      const card = page.locator('[data-test="devices"]')
      if (testInfo.project.name === 'mobile') {
        // Every control on this screen is a touch target: the Simple/Advanced switch, the filter chips, the search box and a row.
        // The switch is drawn small in the header and answers for a 44 px area; the filter chips are 44 px themselves.
        await expectTapArea(page.getByRole('radiogroup', { name: 'How much detail' }).first().getByRole('radio').first())
        const chips = card.getByRole('radiogroup', { name: 'Show devices' })
        if (await chips.count()) expect((await chips.getByRole('radio').first().boundingBox())?.height).toBeGreaterThanOrEqual(44)
        const search = card.getByRole('searchbox', { name: 'Search devices' })
        if (await search.count()) expect((await search.boundingBox())?.height).toBeGreaterThanOrEqual(44)
        const toggle = card.locator('[data-test="device-toggle"]').first()
        if (await toggle.count()) expect((await toggle.boundingBox())?.height).toBeGreaterThanOrEqual(44)
      }
      if (name === 'new-device') {
        await expect(card.getByText('New', { exact: true })).toBeVisible()
        const claim = card.getByRole('button', { name: "It's mine" })
        await expect(claim).toBeVisible()
        if (testInfo.project.name === 'mobile') expect((await claim.boundingBox())?.height).toBeGreaterThanOrEqual(44)
        if (view === 'advanced') await expect(card.getByText('aa:bb:cc:00:00:09')).toBeVisible()
        else await expect(card.getByText('aa:bb:cc:00:00:09')).toHaveCount(0)
      }
      if (name === 'suggested') {
        await expect(card.getByText(/It calls itself “Samsung”/)).toBeVisible()
        // The approved device's row is folded; opening it shows the name it gave and the one tap to use it.
        await card.locator('[data-test="device-toggle"][aria-expanded="false"]').first().click()
        const use = card.getByRole('button', { name: 'Use this name' })
        await expect(use).toHaveCount(1)
        if (testInfo.project.name === 'mobile') expect((await use.boundingBox())?.height).toBeGreaterThanOrEqual(44)
        const reject = card.getByRole('button', { name: 'Not this' }).first()
        await expect(reject).toBeVisible()
        if (testInfo.project.name === 'mobile') expect((await reject.boundingBox())?.height).toBeGreaterThanOrEqual(44)
      }
      if (name === 'unnamed') {
        // The Unnamed chip narrows the list to the two devices with no name; their rows open to show what a scan found open.
        const chip = card.getByRole('radio', { name: /^Unnamed \(2\)/ })
        if (testInfo.project.name === 'mobile') expect((await chip.boundingBox())?.height).toBeGreaterThanOrEqual(44)
        await chip.click()
        const folded = card.locator('[data-test="device-toggle"][aria-expanded="false"]')
        while (await folded.count()) await folded.first().click()
        await expect(card.getByText(view === 'advanced' ? 'Open ports: 22, 80, 8080' : '3 open ports')).toBeVisible()
        await expect(card.getByText('No open ports')).toBeVisible()
        await expect(card.getByText('Printer')).toHaveCount(0)
        await expectNoSidewaysScroll(page)
      }
      if (name === 'air') {
        const folded = card.locator('[data-test="device-toggle"][aria-expanded="false"]')
        while (await folded.count()) await folded.first().click()
        const phone = card.locator('[data-test="device-aa:bb:cc:00:00:01"] [data-test="device-air"]')
        await expect(phone.locator('[data-test="device-air-link"]')).toHaveText("heard over the air in Radio's last listen")
        await expect(phone.locator('[data-test="device-air-link"]')).toHaveAttribute('href', /\/radio\/device\/4ded1379$/)
        await expect(phone).toContainText('in the house')
        await expect(card.locator('[data-test="device-aa:bb:cc:00:00:02"] [data-test="device-air"]')).toContainText('not heard over the air lately')
        if (view === 'advanced') await expect(phone).toContainText('Radio thinks: TV or streamer')
        else await expect(phone).not.toContainText('GHz')
        await expectNoSidewaysScroll(page)
      }
      if (name === 'router-changed') {
        const confirm = card.getByRole('button', { name: /confirm/i })
        await expect(confirm).toBeVisible()
        if (testInfo.project.name === 'mobile') expect((await confirm.boundingBox())?.height).toBeGreaterThanOrEqual(44)
      }
      if (name === 'cannot-look') await expect(card.getByText('Cannot look right now')).toBeVisible()
      await lookAt(page.getByRole('region', { name: 'Devices on your network' }), testInfo, `devices-${name}-${view}`)
    })
  }
}

test('the IPv6 refusal is on the Settings tab and fits a phone, and no switch is there', async ({ page }) => {
  await setNetauditView(page, 'simple')
  await mockAdminApi(page, { answers: { '/netaudit/scope': scope, '/netaudit/devices': { devices: [], gateway: { changed: false }, baselined: true, updated_at: seen }, '/netaudit/presence': presence, '/netaudit/ipv6-discovery': { enabled: true, problem: 'not_permitted' } } })
  await page.goto('network/settings?group=devices')
  const card = page.locator('[data-test="device-settings"]')
  await expect(card.locator('[data-test="ipv6-problem"]')).toBeVisible()
  await expect(card.getByText('sudo sysctl -w net.ipv4.ping_group_range')).toBeVisible()
  // Every switch is on the Modules tab: the details card only says whether each part is on.
  await expect(card.getByRole('switch')).toHaveCount(0)
  await expect(card.locator('[data-test="follow-up-scan"] [data-test="module-switch-state"]')).toContainText('Switched off')
  await expectNoSidewaysScroll(page)
})

// A device that serves the web offers each web port as the start of an HTTP source (plan http-sources-from-the-network), inside its opened row.
test('an opened device offers its web ports as the start of an HTTP source', async ({ page }, testInfo) => {
  await open(page, 'simple', STATES.unnamed)
  const row = page.locator('[data-test="devices"] li').filter({ hasText: '192.168.1.5' }).first()
  await row.locator('[data-test="device-toggle"]').click()
  const links = row.locator('[data-test="device-use-as-source"]')
  await expect(links).toHaveCount(2)
  await expect(links.first()).toHaveAttribute('href', /source=new&base=http:\/\/192\.168\.1\.5/)
  await expectNoSidewaysScroll(page)
  await lookAt(row, testInfo, 'device-web-ports')
})
