import { describe, expect, it } from 'vitest'
import { attentionReasons, blindOnly, changeWords, hasRouterCounts, nextAction, postureHeadline, refusedToday, seriesOf } from '../../../utils/netaudit/networkOverview'
import { toDevice, toFinding, toNetwork, toNetworkCard } from '../../../router/routes'
import type { NetworkDay, NetworkDevice, NetworkOverview, ScanFinding } from '../../../types/netaudit'

const overview = (over: Partial<NetworkOverview> = {}): NetworkOverview => ({
  posture: 'quiet',
  devices: { known: 3, unnamed: 0, new: 0, active: 3 },
  findings: { scanned: true, open: 0, serious: 0, new: 0 },
  gateway_changed: false, shared_address: false, presence: {}, series: [], recent: [], ...over,
})

describe('attentionReasons', () => {
  it('says nothing for a quiet network', () => {
    expect(attentionReasons(overview())).toEqual([])
  })

  it('lists the reasons most serious first, in plain words with correct plurals', () => {
    const o = overview({ posture: 'attention', gateway_changed: true, shared_address: true, findings: { scanned: true, open: 3, serious: 1, new: 0 }, devices: { known: 5, unnamed: 0, new: 2, active: 5 } })
    const [devices, findings] = [toNetworkCard('network-devices'), toNetworkCard('network-findings')]
    expect(attentionReasons(o)).toEqual([
      { text: "The router's hardware address changed", to: devices },
      { text: '1 serious problem', to: findings },
      { text: '2 new devices to approve', to: devices },
      { text: 'Two addresses answer as one device', to: devices },
    ])
  })

  // "Reported, but I cannot get to the device" (owner, 2026-12-26): a reason names its device and opens it whenever the page knows which it is.
  it('names the devices a reason is about and opens each', () => {
    const o = overview({ posture: 'attention', shared_address: true, shared: [{ mac: 'aa:bb:cc:00:00:05', ips: ['192.0.2.5', '192.0.2.9'] }], findings: { scanned: true, open: 3, serious: 1, new: 0 }, devices: { known: 5, unnamed: 0, new: 2, active: 5 } })
    const device = (n: number, over = {}) => ({ mac: `aa:bb:cc:00:00:0${n}`, ip: `192.0.2.${n}`, new: true, ...over }) as NetworkDevice
    const finding = (key: string, severity: string) => ({ key, device: '192.0.2.7', severity }) as ScanFinding
    expect(attentionReasons(o, { devices: [device(3, { name: 'Tablet' }), device(4), device(6, { new: false })], problems: [finding('a', 'high'), finding('b', 'low')] })).toEqual([
      { text: '1 serious problem', to: toFinding('a') },
      { text: 'New device: Tablet', to: toDevice('192.0.2.3') },
      { text: 'New device: 192.0.2.4', to: toDevice('192.0.2.4') },
      { text: '192.0.2.5 and 192.0.2.9 answer as one device', to: toDevice('aa:bb:cc:00:00:05') },
    ])
  })

  it('leads to the list when there are too many new devices to name, or the list was read before the count changed', () => {
    const o = overview({ devices: { known: 9, unnamed: 0, new: 4, active: 5 } })
    const devices = [1, 2, 3, 4].map((n) => ({ mac: `m${n}`, ip: `192.0.2.${n}`, new: true }) as NetworkDevice)
    const list = [{ text: '4 new devices to approve', to: toNetworkCard('network-devices') }]
    expect(attentionReasons(o, { devices, problems: null })).toEqual(list)
    expect(attentionReasons(o, { devices: devices.slice(0, 1), problems: null })).toEqual(list)
  })
})

describe('a monitor that has stopped', () => {
  const stopped = [{ id: 'dns', words: 'the DNS comparison (nothing received for a day)', since: '2026-12-01T10:00:00Z' }]

  it('is a reason to look, so a network nobody is watching is not called quiet', () => {
    expect(attentionReasons(overview({ stopped }))[0]!.text).toMatch(/^Stopped .+: the DNS comparison$/)
    expect(postureHeadline(overview({ stopped }))).toBe('Part of the watch is not working')
    expect(blindOnly(overview({ stopped }))).toBe(true)
  })

  it('does not hide a stronger reason, and sends the reader to the modules only when it is the one reason', () => {
    const o = overview({ posture: 'attention', gateway_changed: true, stopped })
    expect(postureHeadline(o)).toBe('Something needs a look')
    expect(nextAction(o, true)?.to).toEqual(toNetworkCard('network-devices'))
    expect(nextAction(overview({ stopped }), true)).toEqual({ label: 'See what stopped', to: toNetwork('modules') })
    expect(blindOnly(overview())).toBe(false)
  })
})

describe('postureHeadline', () => {
  it('has one headline per posture', () => {
    expect(postureHeadline(overview({ posture: 'unknown' }))).toBe('Not looked at yet')
    expect(postureHeadline(overview({ posture: 'attention' }))).toBe('Something needs a look')
  })
})

describe('seriesOf', () => {
  const day = (date: string, devices: number): NetworkDay => ({ date, devices_up: 0, devices, unnamed: 0, findings: 0, serious: 0 })

  it('keeps the order and carries a missing figure forward so a gap is not drawn as a drop', () => {
    const days = [day('a', 4), day('b', 0), day('c', 6)]
    expect(seriesOf(days, (d) => (d.date === 'b' ? null : d.devices))).toEqual([4, 4, 6])
  })

  it('is empty for no days', () => {
    expect(seriesOf([], (d) => d.devices)).toEqual([])
  })
})

describe('changeWords', () => {
  it('says what happened to the device named before it', () => {
    expect(changeWords({ kind: 'new_device', at: 'x' })).toBe('joined')
    expect(changeWords({ kind: 'address_changed', at: 'x' })).toBe('is held by a different device now')
  })
})

describe('nextAction', () => {
  const base: NetworkOverview = {
    posture: 'quiet', devices: { known: 3, unnamed: 0, new: 0, active: 3 }, findings: { scanned: true, open: 0, serious: 0, new: 0 },
    gateway_changed: false, shared_address: false, presence: {}, series: [], recent: [],
  }
  const withOver = (over: Partial<NetworkOverview>): NetworkOverview => ({ ...base, ...over })

  it('offers nothing while the network is quiet', () => expect(nextAction(base, true)).toBeNull())
  it('sends a new device to the device list', () => expect(nextAction(withOver({ posture: 'attention', devices: { ...base.devices, new: 1 } }), true)).toEqual({ label: 'Review devices', to: toNetworkCard('network-devices') }))
  it('puts a changed router before serious findings', () => {
    expect(nextAction(withOver({ posture: 'attention', gateway_changed: true, findings: { ...base.findings, serious: 2 } }), true)?.to).toEqual(toNetworkCard('network-devices'))
  })
  it('sends serious findings to the findings', () => expect(nextAction(withOver({ posture: 'attention', findings: { ...base.findings, serious: 1 } }), true)).toEqual({ label: 'Review findings', to: toNetworkCard('network-findings') }))
  it('still points somewhere for any other reason to look', () => expect(nextAction(withOver({ posture: 'attention', shared_address: true }), true)?.to).toEqual(toNetworkCard('network-devices')))
  it('shows a network nobody has looked at how to start', () => {
    expect(nextAction(withOver({ posture: 'unknown' }), false)).toEqual({ label: 'Set up a network audit', to: toNetworkCard('network-audits') })
    expect(nextAction(withOver({ posture: 'unknown' }), true)).toEqual({ label: 'Turn on the new-device check', to: toNetwork('settings') })
  })
})

describe('the router count on the overview', () => {
  const day = (date: string, blocked?: number): NetworkDay => ({ date, devices_up: 1, devices: 1, unnamed: 0, findings: 0, serious: 0, blocked })

  it('is shown only once the router has been counted on some day', () => {
    expect(hasRouterCounts([day('2026-11-03'), day('2026-11-04')])).toBe(false)
    expect(hasRouterCounts([day('2026-11-03', 5), day('2026-11-04')])).toBe(true)
    expect(hasRouterCounts([])).toBe(false)
  })

  it('is today\'s count, and zero when today has none yet', () => {
    const now = new Date(2026, 10, 4, 15, 0).getTime()
    expect(refusedToday([day('2026-11-03', 9), day('2026-11-04', 40)], now)).toBe(40)
    expect(refusedToday([day('2026-11-03', 9)], now)).toBe(0)
  })
})
