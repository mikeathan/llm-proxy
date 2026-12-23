import { expect, test } from '@playwright/test'
import { expectNoSidewaysScroll, expectTapArea, lookAt, mockAdminApi, setNetauditView } from './support/adminApi'

// The Radio page's tabs: Listening, My devices (claim your devices, your networks and where they are), Sensors, Modules. The radar, the kinds of device and the channels are on the dashboard's Radio board. At both widths nothing scrolls
// sideways and on a phone every button is a 44 px target. The data is invented; the shape is the server's.
const WIN = (channel: number, frames: number, stop = 'window') => ({
  channel, frames, recorded: frames, own_frames: 0, unread: 0, stop, kernel_seen: frames, kernel_dropped: 0, elapsed_ms: 20000,
  on_channel: frames, off_channel: 0, channel_matched: true, at: '2026-11-14T15:00:00Z',
})
const CAPS = [
  { id: 'discovery', title: 'Found and described', use: 'used', known: true, note: 'Read from the system’s own records: bus, driver, mode.' },
  { id: 'monitor_capture', title: 'Listen to nearby Wi-Fi', use: 'used', known: true, note: 'Listening now, in short windows, frame headers only.' },
  { id: 'frame_injection', title: 'Send frames', use: 'unused_by_design', known: true, note: 'The adapter may be able to. The Radio stack never sends anything.' },
  { id: 'he_decode', title: 'Read Wi-Fi 6 traffic', use: 'unsupported', known: true, note: 'This adapter cannot decode Wi-Fi 6, so volumes on 5 GHz are undercounted. Joins, leaves and beacons are still complete.' },
]
const SENSORS = {
  enabled: true, unused: 2,
  sensors: [
    { id: 'wlxf0090da058a3', kind: 'wifi', bus: 'usb', driver: 'rtw88_8822bu', usb_id: '2357:012e', mode: 'monitor', eligible: true, role: 'listening',
      why: 'a USB adapter that is not carrying this computer’s connection',
      probe: { read_at: '2026-11-14', modes: ['monitor', 'managed'], bands: ['2.4 GHz', '5 GHz'], standards: ['Wi-Fi 4', 'Wi-Fi 5'], monitor: true }, capabilities: CAPS },
    { id: 'wlp2s0', kind: 'wifi', bus: 'pci', driver: 'mt7921e', mode: 'managed', eligible: false, role: 'wont_use',
      why: 'not a USB adapter: the built-in card is never used for capture', capabilities: [CAPS[0], { ...CAPS[1], use: 'unused_by_design', note: 'not a USB adapter: the built-in card is never used for capture.' }] },
    { id: 'hci0', kind: 'bluetooth', bus: 'usb', driver: 'btusb', usb_id: '0e8d:c616', eligible: false, role: 'no_driver',
      why: 'found, and nothing in the stack drives this kind of radio yet', capabilities: [{ id: 'ble_scan', title: 'Bluetooth LE scan', use: 'found_no_driver', known: false, note: 'Found. Nothing in the stack drives it yet.' }] },
  ],
}
const PLAN = { channels: [1, 6, 11, 36, 60, 149], window_seconds: 20, cycle_seconds: 300 }
const LISTENING = {
  listening: true, adapter: 'wlxf0090da058a3', until: '2026-11-14T16:26:10Z', cycles: 0, frames: 9571, plan: PLAN,
  windows: [WIN(1, 535), WIN(11, 1658), WIN(36, 652), WIN(60, 4000, 'frame_cap')],
}
const AIR = {
  rules: { version: 1, provisional: true, window_days: 7, min_cycles_listened: 12 }, listened_cycles: 5, total: 18,
  counts: { infrastructure: 3, personal: 2, neighbour: 9, transient: 1, unknown: 3 },
  changes: [{ day: '2026-11-14', from: '', to: 'neighbour', version: 1, reason: 'never_strong', n: 9 }],
}
const DEVICES = { devices: [{ id: 'ab', label: 'my phone', visits: 3, first_seen: '2026-11-12', last_seen: '2026-11-14', class: 'personal', class_by: 'owner' }] }
const NETWORKS = {
  names: ['netsink', 'netsink-2G'],
  access_points: [
    { id: 'a1', name: 'netsink', channel: 60, security: 'wpa2', confirmed: true, last_seen: '2026-11-14' },
    { id: 'a2', name: 'netsink-2G', channel: 6, security: 'wpa2', confirmed: false, last_seen: '2026-11-14' },
  ],
}
const AIR_DEVICES = {
  listened_cycles: 30, min_listened_cycles: 12, total: 2,
  devices: [
    { id: 'a1b2c3d4', class: 'neighbour', why: 'never_strong', signal: 'weak', first_seen: '2026-11-12', last_seen: '2026-11-14', cycles_heard: 20, need_heard: 3, retry_percent: 12, channels: [1, 11, 60], random_address: false, joined_own: false },
    { id: 'e5f6a7b8', class: 'neighbour', why: 'never_strong', signal: 'weak', first_seen: '2026-11-13', last_seen: '2026-11-14', cycles_heard: 9, need_heard: 3, retry_percent: 31, channels: [6], random_address: true, joined_own: false },
  ],
}
const AIRWAVES = {
  channels: [{ channel: 1, devices: 4 }, { channel: 6, devices: 12 }, { channel: 60, devices: 3 }],
  classes: [{ class: 'infrastructure', devices: 4, frames: 1000, retry_percent: 8 }, { class: 'neighbour', devices: 9, frames: 400, retry_percent: 31 }],
  routers: [{ name: 'netsink', channel: 60 }], near_unknown: 2, listened_cycles: 30,
}
const LIVE = {
  listening: true, cycles: 6, model: { ref_24_dbm: -40, ref_5_dbm: -47, calibrated: false, provisional: true },
  rings: { room: 2, house: 2, nearby: 2 }, cycle_seconds: 300, last_cycle_at: Math.floor(Date.now() / 1000) - 100, listened_cycles: 5, min_listened_cycles: 12,
  devices: [
    { id: 'ab', mine: true, label: 'my phone', class: 'personal', dbm: -48, near_m: 1.4, far_m: 3.2, ring: 'room', angle: 40, trend: 'steady', channel: 6, heard: true, tail_m: [2.4, 2.2, 2.3, 2.2] },
    { id: 'c0ffee11', mine: false, class: 'infrastructure', dbm: -55, near_m: 2.1, far_m: 6, ring: 'room', angle: 130, trend: 'steady', channel: 6, heard: true, network: 'netsink-2G', last_at: Math.floor(Date.now() / 1000) - 40, tail_m: [4, 4, 3.9, 4],
      detail: { id: 'c0ffee11', class: 'infrastructure', why: 'always_here_steady_signal', signal: 'strong', first_seen: '2026-11-06', last_seen: '2026-11-14', cycles_heard: 118, need_heard: 12, retry_percent: 0, channels: [6], random_address: false, joined_own: false, maker: 'TP-Link', wifi_generation: 5 } },
    { id: 'a1b2c3d4', mine: false, class: 'unknown', dbm: -62, near_m: 3, far_m: 11, ring: 'house', angle: 215, trend: 'closer', channel: 60, heard: true, unusual: true, usual_dbm: -78, shift_db: 16,
      tail_m: [14, 11, 8, 5, 3.5], detail: { id: 'a1b2c3d4', class: 'unknown', why: 'needs_more_listening', signal: 'weak', first_seen: '2026-11-12', last_seen: '2026-11-14', cycles_heard: 2, need_heard: 3, retry_percent: 12, channels: [1, 11, 60], random_address: false, joined_own: false } },
    { id: 'e5f6a7b8', mine: false, class: 'neighbour', dbm: -70, near_m: 5, far_m: 24, ring: 'house', angle: 300, trend: 'away', channel: 11, heard: false },
    { id: '99aa00bb', mine: false, class: 'neighbour', last_at: Math.floor(Date.now() / 1000) - 300, dbm: -78, near_m: 8, far_m: 48, ring: 'nearby', angle: 75, trend: 'unknown', channel: 1, heard: true, network: 'SKY9F2A1',
      ident: { kind: 'router', kind_confidence: 90, kind_source: 'sends_beacons', brand: 'SKY UK', model: 'SR203', confidence: 74, clients: 2, box: 'b0b0b0b0', box_size: 2 } },
    { id: '12ab34cd', mine: false, class: 'transient', dbm: -84, near_m: 14, far_m: 100, ring: 'nearby', angle: 255, trend: 'unknown', channel: 36, heard: true },
    { id: 'beefcafe', mine: true, label: 'my laptop', class: 'infrastructure', dbm: -52, near_m: 1.7, far_m: 4.5, ring: 'room', angle: 170, trend: 'unknown', channel: 36, heard: false, usual: true },
    { id: '0badf00d', mine: false, class: 'infrastructure', dbm: -66, near_m: 4, far_m: 16, ring: 'house', angle: 20, trend: 'unknown', channel: 6, heard: false, usual: true },
    { id: 'feedbeef', mine: false, class: 'neighbour', dbm: -81, near_m: 10, far_m: 60, ring: 'nearby', angle: 330, trend: 'unknown', channel: 1, heard: false, usual: true },
  ],
}
const SKY_ROW = LIVE.devices.find((d) => d.id === '99aa00bb')!
const DEVICE_PAGE = {
  device: SKY_ROW, chances: { neighbour: 74, infrastructure: 15, personal: 6, transient: 5 }, factors: [{ feature: 'signal_max', toward: 'neighbour' }, { feature: 'uses_your_wifi', toward: 'neighbour' }],
  radios: [{ id: '99aa00bc', mine: false, class: 'neighbour', heard: true, dbm: -80, network: 'SKY9F2A1-5G', ident: SKY_ROW.ident }],
  clients: [{ id: '5ca1ab1e', mine: false, class: 'neighbour', heard: true, dbm: -83, ident: { kind: 'tv', kind_confidence: 80, kind_source: 'model_name', brand: 'SKY UK', model: 'Sky Q', confidence: 70, net: '99aa00bb' } }],
  history: [{ day: '2026-11-13', from: 'unknown', to: 'neighbour', version: 3, reason: 'matches_what_was_learned', n: 1 }],
  model: LIVE.model,
}
const AROUND_NETWORKS = {
  total: 6,
  groups: [
    { id: 'aa11aa11', yours: true, names: ['netsink-2G'], strongest_dbm: -55, heard: true,
      radios: [{ id: 'c0ffee11', mine: false, class: 'infrastructure', heard: true, dbm: -55, network: 'netsink-2G', ident: { kind: 'router', kind_confidence: 90, kind_source: 'sends_beacons', brand: 'TP-Link', model: 'Archer AX55', confidence: 92, your_ap: true } }],
      clients: [{ id: 'ab', mine: true, label: 'my phone', class: 'personal', heard: true, dbm: -48 }, { id: 'a1b2c3d4', mine: false, class: 'unknown', heard: true, dbm: -62, ident: { kind: 'tv', kind_confidence: 60, kind_source: 'maker', brand: 'Roku', confidence: 40, on_your_wifi: true, own_cycles: 3 } }] },
    { id: 'b0b0b0b0', yours: false, names: ['SKY9F2A1', 'SKY9F2A1-5G'], strongest_dbm: -78, heard: true, radios: [{ id: '99aa00bb', mine: false, class: 'neighbour', heard: true, dbm: -78, ident: SKY_ROW.ident }, DEVICE_PAGE.radios[0]], clients: DEVICE_PAGE.clients },
  ],
  unconnected: [{ id: '12ab34cd', mine: false, class: 'transient', heard: true, dbm: -84, ident: { kind: 'phone', kind_confidence: 35, kind_source: 'private_address', confidence: 66 } }],
}
const ASK = { learned: { owner_labels: 1, agree: 1, checked: 1 }, devices: [AROUND_NETWORKS.groups[0]!.clients[1]!].map((m) => ({ ...m, reason: 'likely_yours' })) }
const TRACK = {
  id: 'a1b2c3d4', mine: false, trend: 'closer', stored: true, now: 1_800_000_000,
  points: Array.from({ length: 40 }, (_, i) => ({ at: 1_800_000_000 - (40 - i) * 600 - (i > 22 ? 5400 : 0), dbm: -80 + i, near_m: 12 - i * 0.2, far_m: 40 - i * 0.7, run: i > 22 ? 1 : 0 })),
}
const SCAN = {
  plan: { channels: [1, 6, 11, 36, 60, 149], window_seconds: 20, cycle_seconds: 300 }, default: { channels: [1, 6, 11, 36, 60, 149], window_seconds: 20, cycle_seconds: 300 },
  custom: false, windows_per_hour: 72, hours: 168, default_hours: 168,
  limits: { channels: [1, 2, 3, 4, 5, 6, 7, 8, 9, 10, 11, 12, 13, 36, 40, 44, 48, 52, 56, 60, 64, 100, 104, 108, 112, 116, 120, 124, 128, 132, 136, 140, 149, 153, 157, 161, 165], max_channels: 16, min_window_seconds: 1, max_window_seconds: 30, min_cycle_seconds: 60, max_windows_per_hour: 200, max_hours: 168 },
}
const HOURS = Array.from({ length: 48 }, (_, i) => ({ hour: new Date(Date.UTC(2026, 10, 13, 15 + i)).toISOString(), state: i < 20 ? 'not_listening' : i % 5 === 0 ? 'away' : 'here', signal: 'strong', ...(i >= 20 && i % 5 !== 0 ? { dbm: -48 - (i % 7) * 3, near_m: 1.4 + (i % 7) * 0.5, far_m: 3.2 + (i % 7) * 2 } : {}) }))
const PRESENCE = { devices: [{ id: 'ab', label: 'my phone', state: 'here', signal: 'strong', last_heard: '2026-11-14T15:00:00Z', joined_own: true, hours: HOURS }] }
const DIGEST = {
  listening: { cycles: 30, min_cycles: 12, window_days: 7, cycles_last_24h: 30, now: true, hours_left: 100 }, classifier: { version: 2, provisional: true }, own: { devices: 1, access_points: 2, confirmed_access_points: 1 }, others: [],
  findings: [{ id: 'radio_pmf_off', tier: 'seen', count: 1, claim: 'Confirmed WPA2 access points of yours that do not protect their management frames, so a device can be disconnected by a forged frame.', means: 'Common on home routers and low risk on its own: someone nearby could disconnect a device, not read what it sends.' }],
  could_not_see: [{ id: 'radio_hidden_ap_near', reason: 'A beacon’s signal strength is not kept per access point, so how close a hidden network is cannot be told.' }],
}
const ANSWERS = {
  '/radio/digest': DIGEST,
  '/radio/sensors': SENSORS, '/radio/listening': LISTENING, '/radio/air': AIR, '/radio/air/devices': AIR_DEVICES, '/radio/air/airwaves': AIRWAVES, '/radio/air/live': LIVE, '/radio/air/track/a1b2c3d4': TRACK, '/radio/listening/settings': SCAN,
  '/radio/devices/mine': DEVICES, '/radio/devices/mine/presence': PRESENCE, '/radio/networks': NETWORKS,
  '/radio/air/ask': ASK, '/radio/air/networks': AROUND_NETWORKS, '/radio/air/device/99aa00bb': DEVICE_PAGE, '/radio/air/track/99aa00bb': TRACK,
}

async function touchTargets(page: import('@playwright/test').Page, testInfo: import('@playwright/test').TestInfo) {
  if (testInfo.project.name !== 'mobile') return
  for (const b of await page.locator('main button, main [role="button"]').all()) {
    if (!(await b.isVisible())) continue
    // The Simple/Advanced control and the help mark are drawn small; the area around them answers for them (a 44 px target).
    if (await b.evaluate((el) => !!el.closest('[role="radiogroup"], [data-test="info-tip"]'))) { await b.evaluate((el) => el.scrollIntoView({ block: 'center' })); await expectTapArea(b); continue } // centred: at the screen's edge the fixed bottom bar can sit over the area under the control
    expect((await b.boundingBox())?.height).toBeGreaterThanOrEqual(44)
  }
}

test('Listening: where the run is, the cut window, and the way to the Radio board', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('radio')
  await expect(page.locator('[data-test="radio-listen-progress"]')).toContainText('Cycle 1 in progress: 5 of 6 channels heard.')
  await expect(page.locator('[data-test="radio-window-cut"]')).toContainText('4,000-frame limit')
  await expect(page.locator('[data-test="radio-window-band"]').first()).toHaveText('5 GHz')
  await lookAt(page, testInfo, 'listening', true)
  await expect(page.locator('[data-test="open-board"]')).toHaveAttribute('href', /dashboard\?board=radio/)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Listening: the scan plan opens to channel chips, and a plan that cannot run is refused before Save', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: { ...ANSWERS, '/radio/listening': { ...LISTENING, listening: false } } })
  await page.goto('radio')
  await expect(page.locator('[data-test="radio-scan-summary"]')).toContainText('6 channels, 20 seconds each, every 5 minutes')
  await page.locator('[data-test="radio-scan-toggle"]').click()
  await expect(page.locator('[data-test="radio-scan-channel"]')).toHaveCount(37)
  await page.locator('[data-test="radio-scan-channel"][data-channel="165"]').click()
  await expect(page.locator('[data-test="radio-scan-check"]')).toContainText('7 channels')
  await lookAt(page.locator('[data-test="radio-scan"]'), testInfo, 'scan-plan')
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Radio board: the radar card keeps all its content at 2x, with no scroll of its own', async ({ page }) => {
  await setNetauditView(page, 'advanced')
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('dashboard?board=radio')
  await expect(page.locator('[data-test="radio-radar-summary"]')).toBeVisible()
  const m = await page.locator('[data-test="card-radio-around"]').evaluate((el) => ({ scroll: el.scrollHeight, client: el.clientHeight, cell: el.parentElement!.clientHeight }))
  expect(m.scroll).toBeLessThanOrEqual(m.client + 1)
  expect(m.client).toBeGreaterThanOrEqual(448)
})

test('Radio board: the status line, the radar with one list, and a row that opens the device page', async ({ page }, testInfo) => {
  await setNetauditView(page, 'advanced')
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('dashboard?board=radio')
  await expect(page.locator('[data-test="radio-finding"]')).toContainText('management frames')
  await expect(page.locator('[data-test="radio-finding-means"]')).toContainText('low risk on its own')
  await expect(page.locator('[data-test="radio-status-next"]')).toContainText('Next reading in')
  await expect(page.locator('[data-test="radio-status-sorting"]')).toContainText('Sorting starts after 12 cycles (5 done)')
  await expect(page.locator('[data-test="radio-radar-summary"]')).toContainText('6 devices heard now, 1 of them yours')
  await expect(page.locator('[data-test="radio-dot"]')).toHaveCount(5) // the three usually here and the passer-by stay out until asked for
  await expect(page.locator('[data-test="radio-brief-hidden"]')).toContainText('1 passer-by hidden')
  await expect(page.locator('[data-test="radio-dot-label"]')).toHaveText('my phone · 1.4–3.2 m')
  await expect(page.locator('[data-test="radio-chip"]')).toHaveCount(7) // what a device is (router, phone…) is the kind drop-down, not a chip
  await expect(page.locator('[data-test="radio-kind-pick"] select')).toBeVisible()
  await page.locator('[data-test="radio-kind-pick"] select').selectOption('router')
  await expect(page.locator('[data-test="radio-radar-row"]')).toHaveCount(1) // the SKY router, the one device that says it is one
  await page.locator('[data-test="radio-kind-pick"] select').selectOption('any')
  await expect(page.locator('[data-test="radio-row-title"]', { hasText: 'SKY UK SR203' })).toBeVisible() // named by make and model, never by its short id
  await expect(page.locator('[data-test="radio-row-title"]').first()).toBeVisible()
  await page.locator('[data-filter="neighbour"]').click()
  await expect(page.locator('[data-test="radio-radar-row"]')).toHaveCount(2)
  await page.locator('[data-filter="all"]').click()
  await page.locator('[data-test="radio-usual-toggle"]').click()
  await expect(page.locator('[data-test="radio-radar-row"][data-usual="1"]')).toHaveCount(3)
  await expect(page.locator('[data-test="radio-dot"]')).toHaveCount(8)
  await page.locator('[data-test="radio-guide"] summary').click()
  await expect(page.locator('[data-test="radio-around-provisional"]')).toContainText('first draft')
  await lookAt(page, testInfo, 'around-you', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
  await page.locator('[data-test="radio-radar-row-button"]', { hasText: 'SKY UK SR203' }).click() // one tap: straight to the device's page
  await expect(page).toHaveURL(/radio\/device\/99aa00bb$/)
  await expect(page.locator('[data-test="radio-device-title"]')).toHaveText('SKY UK SR203')
})

// The owner's phone screenshot (2026-11-18): a one-word name beside a reading with a trend, "moving now" and a router box squeezed the name to one
// letter a line. On a phone the reading goes under the name, so the name keeps the row's width.
test('Radio board: on a phone a long one-word name keeps its width beside a full reading', async ({ page }, testInfo) => {
  const long = { id: '374a25da', mine: true, label: 'Gaoshengda', class: 'infrastructure', dbm: -21, near_m: 1, far_m: 1, ring: 'room', angle: 81, trend: 'closer', moving: true, channel: 60, heard: true,
    router: { box: 'ec58a5dd', box_name: 'ZenWiFi_XD4-28F0', band: '5G', dbm: -79, at: 1 }, last_at: Math.floor(Date.now() / 1000) - 240, tail_m: [1, 1, 1, 1],
    ident: { kind: 'computer', kind_confidence: 100, kind_source: 'this_computer', confidence: 100, this_computer: 'wlp2s0' } }
  await mockAdminApi(page, { answers: { ...ANSWERS, '/radio/air/live': { ...LIVE, devices: [long, ...LIVE.devices] } } })
  await page.goto('dashboard?board=radio')
  const title = page.locator('[data-test="radio-row-title"]', { hasText: 'Gaoshengda' })
  await expect(title).toBeVisible()
  const box = await title.boundingBox()
  expect(box?.width).toBeGreaterThan(60) // one letter a line was about 12 px wide
  expect(box?.height).toBeLessThan(40) // one line, not ten
  await lookAt(page.locator('[data-test="radio-row"]', { has: title }), testInfo, 'around-you-long-row')
  await expectNoSidewaysScroll(page)
})

test('Radio board: the switches and the other two views', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('dashboard?board=radio')
  await expect(page.locator('[data-test="radio-row-title"]', { hasText: 'netsink-2G' })).toBeVisible()
  await expect(page.locator('[data-test="radio-dot"]')).toHaveCount(5)
  await page.locator('[data-test="radio-toggle-range"]').click()
  await page.locator('[data-test="radio-toggle-spoke"]').click()
  await expect(page.locator('[data-test="radio-dot-spoke"]')).toHaveCount(5)
  await page.locator('[data-test="radio-view-select"]').selectOption('changes')
  await expect(page.locator('[data-test="radio-view-changes"]')).toBeVisible()
  await expect(page.locator('[data-test="radio-change"]').first()).toBeVisible()
  await lookAt(page, testInfo, 'around-you-changes', true)
  await page.locator('[data-test="radio-view-select"]').selectOption('channels')
  await expect(page.locator('[data-test="radio-channels-headline"]')).toContainText('netsink is on channel 60')
  await page.locator('[data-channel="6"]').click()
  await expect(page.locator('[data-test="radio-channel-note"]')).toContainText('channel 6')
  await lookAt(page, testInfo, 'around-you-channels', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Radio board: the networks view puts your router first, with the devices on each', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('dashboard?board=radio')
  await page.locator('[data-test="radio-view-select"]').selectOption('networks')
  await expect(page.locator('[data-test="radio-network-group"]')).toHaveCount(2)
  await expect(page.locator('[data-test="radio-network-group"]').first()).toHaveAttribute('data-yours', '1')
  await expect(page.locator('[data-test="radio-network-title"]').first()).toHaveText('TP-Link Archer AX55')
  await lookAt(page, testInfo, 'around-you-networks', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Device page: what it is, whose it is and why, alone on the radar, and its router', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('radio/device/99aa00bb')
  await expect(page.locator('[data-test="radio-device-title"]')).toHaveText('SKY UK SR203')
  await expect(page.locator('[data-test="radio-device-conclusion"]')).toHaveText('Probably: a neighbour’s router')
  await expect(page.locator('[data-test="radio-solo-band"]')).toBeVisible()
  await expect(page.locator('[data-test="radio-dot"]')).toHaveCount(1)
  await expect(page.locator('[data-test="radio-device-network"] [data-test="radio-member"]')).toHaveCount(2)
  await lookAt(page, testInfo, 'device-page', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Sensors: a role for each radio, the probe, and the details folded away', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('radio/sensors')
  await expect(page.locator('[data-test="radio-found"]')).toHaveText('3 radios found, 1 can listen.')
  await expect(page.locator('[data-sensor="wlxf0090da058a3"] [data-test="radio-role"]')).toContainText('Listening now')
  await expect(page.locator('[data-sensor="wlp2s0"] [data-test="radio-role"]')).toContainText('Will not be used')
  await expect(page.locator('[data-sensor="wlxf0090da058a3"] [data-test="radio-probe"]')).toContainText('2.4 GHz and 5 GHz · Wi-Fi 4, Wi-Fi 5')
  await expect(page.locator('[data-test="radio-capability"]:visible')).toHaveCount(0)
  await page.locator('[data-sensor="wlxf0090da058a3"]').getByRole('button', { name: /Details/ }).click()
  await expect(page.locator('[data-sensor="wlxf0090da058a3"] [data-test="radio-capability"]:visible')).toHaveCount(4)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('My devices (dashboard card): home first with the router box and the last day in words, a shared name to fix; the Radio board also holds claim, remove, add and the networks', async ({ page }, testInfo) => {
  const id = (short: string) => short.padEnd(64, '0')
  const devices = { devices: [
    ...DEVICES.devices,
    { id: id('beefcafe'), label: 'my laptop', visits: 5, first_seen: '2026-11-10', last_seen: '2026-11-14', class: 'infrastructure', class_by: 'rules' },
    { id: id('0733101c'), label: 'Phone or tablet', visits: 5, first_seen: '2026-11-10', last_seen: '2026-11-14', class: 'personal', class_by: 'rules' },
    { id: id('991ba3f9'), label: 'Phone or tablet', visits: 5, first_seen: '2026-11-10', last_seen: '2026-11-13', class: 'personal', class_by: 'rules' },
  ] }
  const away = HOURS.map((h, i) => ({ hour: h.hour, state: i < 20 ? 'not_listening' : i < 40 ? 'here' : 'away' }))
  const presence = { devices: [
    ...PRESENCE.devices,
    { id: id('beefcafe'), label: 'my laptop', state: 'here', signal: 'medium', last_heard: '2026-11-14T15:00:00Z', joined_own: true, hours: HOURS },
    { id: id('0733101c'), label: 'Phone or tablet', state: 'away', last_heard: '2026-11-14T07:00:00Z', joined_own: true, hours: away, network: 'online' },
  ] }
  const live = { ...LIVE, devices: LIVE.devices.map((d) => d.id === 'ab' ? { ...d, moving: true, router: { box: 'x1', box_name: 'ZenWiFi_XD4-28F0', band: '5G', dbm: -66, at: 1 } }
    : d.id === 'beefcafe' ? { ...d, router: { box: 'x2', box_name: 'Asus router', main: true, band: '5G', dbm: -58, at: 1 } } : d) }
  const networks = { ...NETWORKS, access_points: [...NETWORKS.access_points, { id: 'a3', name: 'netsink', channel: 60, security: 'wpa2', confirmed: true, last_seen: '2026-11-14' }] }
  await mockAdminApi(page, { answers: { ...ANSWERS, '/radio/devices/mine': devices, '/radio/devices/mine/presence': presence, '/radio/air/live': live, '/radio/networks': networks } })
  await page.goto('dashboard?board=radio')
  // The phone the air has not heard lately but the network sees now is home, in the same one tag (ADR-0061).
  await expect(page.locator('[data-test="radio-my-summary"]')).toHaveText('3 of 4 devices home now')
  await expect(page.locator('[data-test="radio-my-device"][data-id="0733101c"]')).toHaveAttribute('data-state', 'on_network')
  await expect(page.locator('[data-test="radio-my-device"][data-id="0733101c"]')).toContainText('Home · on the network')
  await expect(page.locator('[data-test="radio-my-dups"]')).toContainText('2 devices are called “Phone or tablet”')
  await expect(page.locator('[data-test="radio-my-device"][data-id="ab"]')).toContainText('Near this computer · Last heard')
  await expect(page.locator('[data-test="radio-my-device"][data-id="ab"]')).toContainText('moving now')
  await expect(page.locator('[data-test="radio-my-device"][data-id="beefcafe"]')).toContainText('Near Asus router')
  await expect(page.locator('[data-test="radio-my-device"]').last()).toHaveAttribute('data-state', 'not_listening')
  await expect(page.locator('[data-test="radio-presence-hour"]')).toHaveCount(0)
  await expect(page.locator('[data-test="card-radio-devices"] [data-test="radio-my-device-remove"]')).toHaveCount(0) // My devices only shows; removing is in the card below
  await lookAt(page, testInfo, 'my-devices', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
  // The same board holds the control side (remove, add by address) and the networks, as cards of their own.
  await expect(page.locator('[data-test="radio-manage-name"]')).toContainText(['my laptop'])
  await expect(page.locator('[data-test="radio-network-line"]').first()).toHaveText('5 GHz · channel 60 · 2 access points confirmed')
  await expect(page.locator('[data-test="radio-ap"][data-confirmed="false"]')).toContainText('netsink-2G')
  await lookAt(page, testInfo, 'my-devices-manage', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})

test('Claim your devices holds finding a device, and the Radio page links back to its board', async ({ page }, testInfo) => {
  await mockAdminApi(page, { answers: ANSWERS })
  await page.goto('dashboard?board=radio')
  await expect(page.locator('[data-test="radio-claim"]')).toBeVisible()
  await page.locator('[data-test="radio-find-open"]').click()
  await expect(page.locator('[data-test="radio-find-candidate"]')).toHaveCount(3)
  await page.goto('radio')
  await expect(page.locator('[data-test="open-board"]')).toHaveAttribute('href', /dashboard\?board=radio$/)
  await lookAt(page, testInfo, 'claim-your-devices', true)
  await expectNoSidewaysScroll(page)
  await touchTargets(page, testInfo)
})
