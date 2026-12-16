import { describe, expect, it } from 'vitest'
import { addressOfBase, foundServices, formOfFound, sourceNameFrom, webPortsOf } from '../../domain/foundServices'
import type { NearbyDevice, NetworkDevice } from '../../types/netaudit'
import type { HttpSource } from '../../types/panels'

const device = (over: Partial<NetworkDevice>): NetworkDevice => ({
  mac: 'aa:bb:cc:00:00:01', ip: '192.168.50.20', first_seen: '2026-12-01T00:00:00Z', last_seen: '2026-12-16T10:00:00Z',
  approved: true, randomized: false, new: false, ...over,
}) as NetworkDevice
const heard = (over: Partial<NearbyDevice>): NearbyDevice => ({
  ip: '192.168.50.30', first_heard: '2026-12-16T09:00:00Z', last_heard: '2026-12-16T10:00:00Z', known: true, new: false, ...over,
})
const saved = (url: string, name = 'x'): HttpSource => ({ name, url, host: new URL(url).host, enabled: true, auth_kind: 'none', reads: [] }) as unknown as HttpSource

describe('the web services found on the network', () => {
  it('lists each web port the scan saw open, with the scheme its port speaks', () => {
    const list = foundServices([device({ name: 'Air filter', open_ports: [22, 80, 8443] })], [], [])
    expect(list.map((s) => s.base)).toEqual(['http://192.168.50.20', 'https://192.168.50.20:8443'])
    expect(list[0]).toMatchObject({ device: 'Air filter', port: 80, tls: false, heard: 'scan' })
  })

  it('recognises a service by its usual port or by what it advertises, and puts the recognised ones first', () => {
    const list = foundServices(
      [device({ name: 'nas', open_ports: [80] }), device({ mac: 'aa:bb:cc:00:00:02', ip: '192.168.50.21', name: 'hass', open_ports: [8123] })],
      [heard({ ip: '192.168.50.30', services: ['_wled._tcp', '_http._tcp'], ports: [80], name: 'Desk light' })],
      [],
    )
    expect(list.map((s) => [s.device, s.kind ?? ''])).toEqual([['Desk light', 'WLED light'], ['hass', 'Home Assistant'], ['nas', '']])
    expect(list.find((s) => s.kind === 'WLED light')).toMatchObject({ heard: 'nearby', category: 'home' })
    expect(list.find((s) => s.kind === 'Home Assistant')).toMatchObject({ category: 'home', base: 'http://192.168.50.21:8123' })
  })

  it('merges what the scan and Nearby both saw into one row', () => {
    const list = foundServices([device({ ip: '192.168.50.30', open_ports: [80] })], [heard({ services: ['_http._tcp'], ports: [80] })], [])
    expect(list).toHaveLength(1)
    expect(list[0]!.heard).toBe('both')
  })

  it('takes a port Nearby advertises for a web service even when it is not a usual web port', () => {
    const list = foundServices([], [heard({ services: ['_http._tcp'], ports: [8899, 22, 6053] })], [])
    expect(list.map((s) => s.port)).toEqual([8899])
  })

  it('never names a device by what it said of itself: only the owner\'s name, then a maker, then the address', () => {
    const list = foundServices([device({ name: '', vendor: 'Espressif', open_ports: [80] })], [heard({ names: ['<img src=x>'], ports: [8080], services: ['_http._tcp'], name: undefined })], [])
    expect(list.map((s) => s.device).sort()).toEqual(['192.168.50.30', 'Espressif device'])
  })

  it('marks a service already saved as a source at that address, by host and port', () => {
    const list = foundServices([device({ open_ports: [80, 8096] })], [], [saved('http://192.168.50.20:8096', 'jellyfin'), saved('http://192.168.50.20/api', 'plug')])
    expect(list.map((s) => s.added)).toEqual(['jellyfin', 'plug'])
  })

  it('leaves out a device with no IPv4 address and ports nobody serves the web on', () => {
    expect(foundServices([device({ ip: undefined, open_ports: [80] }), device({ open_ports: [22, 53] })], [], [])).toEqual([])
  })
})

describe('a found service as a new source', () => {
  it('fills the address, a name the form accepts, the category and what it is', () => {
    const [s] = foundServices([device({ name: 'Living room Air Filter', open_ports: [80] })], [], [])
    const form = formOfFound(s!)
    expect(form).toMatchObject({ url: 'http://192.168.50.20', name: 'living-room-air-filter', category: 'other', auth_kind: 'none', reads: [] })
    expect(form.about).toBe('Living room Air Filter on the home network')
  })

  it('makes a saveable name from anything', () => {
    expect(sourceNameFrom('Home Assistant')).toBe('home-assistant')
    expect(sourceNameFrom('3D printer!')).toBe('d-3d-printer')
    expect(sourceNameFrom('192.168.50.20')).toBe('d-192-168-50-20')
    expect(sourceNameFrom('a'.repeat(40))).toHaveLength(24)
    expect(sourceNameFrom('')).toBe('device')
  })
})

describe('a device\'s web ports', () => {
  it('are the open ports that serve the web, as addresses to start a source from', () => {
    expect(webPortsOf(device({ open_ports: [22, 443, 8123] }))).toEqual([
      { port: 443, base: 'https://192.168.50.20', kind: undefined },
      { port: 8123, base: 'http://192.168.50.20:8123', kind: 'Home Assistant' },
    ])
    expect(webPortsOf(device({ ip: undefined, open_ports: [80] }))).toEqual([])
  })
})

describe('an address handed to the sources page', () => {
  it('is taken only as a plain http or https base on a host', () => {
    expect(addressOfBase('http://192.168.50.20:8080')).toBe('http://192.168.50.20:8080')
    expect(addressOfBase('https://nas.local/')).toBe('https://nas.local')
    for (const bad of ['javascript:alert(1)', 'http://u:p@x', 'http://x/a?b=1', 'ftp://x', '', 'not a url', 42]) expect(addressOfBase(bad)).toBe('')
  })
})
