import { blankSourceForm } from './sources'
import type { NearbyDevice, NetworkDevice } from '../types/netaudit'
import type { FoundService, HttpSource, SourceCategory, SourceForm } from '../types/panels'

// The web services found on the owner's network, offered as the start of an HTTP source. Built on the screen from two reads the Network page
// already makes: the device list (the ports each device had open at its last scan) and Nearby (what devices advertise over mDNS and SSDP).
// Nothing here sends anything, and none of it reaches a model. A device is named by the owner's name for it, then its maker, then its address,
// never by what it said of itself. What a service is comes only from the fixed tables below: a usual port, or a service type it advertises,
// so the screen says "usually" and the owner checks with Find reads and Test.

/** A port a web service usually listens on, and whether it speaks TLS there. */
const WEB_PORTS: ReadonlyMap<number, boolean> = new Map([
  [80, false], [443, true], [591, false], [1880, false], [3000, false], [5000, false], [5001, true], [8000, false], [8008, false], [8080, false],
  [8081, false], [8086, false], [8088, false], [8096, false], [8123, false], [8384, false], [8443, true], [8888, false], [8920, true],
  [9000, false], [9090, false], [9443, true], [19999, false], [32400, false], [61208, false],
])

/** Ports that are never a web service, however a device advertises itself (SSH, DNS, file sharing, MQTT, ESPHome's own API, ...). */
const NOT_WEB = new Set([21, 22, 23, 25, 53, 110, 139, 143, 445, 548, 554, 1883, 3389, 5353, 5900, 6053, 8883])

interface Kind { label: string; category: SourceCategory }

/** What a service usually is, by the port it answers on. */
const KIND_BY_PORT: ReadonlyMap<number, Kind> = new Map([
  [8123, { label: 'Home Assistant', category: 'home' }],
  [1880, { label: 'Node-RED', category: 'home' }],
  [8096, { label: 'Jellyfin', category: 'media' }],
  [8920, { label: 'Jellyfin', category: 'media' }],
  [32400, { label: 'Plex', category: 'media' }],
  [8384, { label: 'Syncthing', category: 'network' }],
  [19999, { label: 'Netdata', category: 'network' }],
  [61208, { label: 'Glances', category: 'network' }],
  [8086, { label: 'InfluxDB', category: 'network' }],
])

/** What a device says it is, by an mDNS service type it advertises (a claim, so it is worded "usually" on screen). */
const KIND_BY_SERVICE: ReadonlyMap<string, Kind> = new Map([
  ['_home-assistant._tcp', { label: 'Home Assistant', category: 'home' }],
  ['_wled._tcp', { label: 'WLED light', category: 'home' }],
  ['_shelly._tcp', { label: 'Shelly', category: 'home' }],
  ['_esphomelib._tcp', { label: 'ESPHome device', category: 'home' }],
  ['_airgradient._tcp', { label: 'AirGradient air monitor', category: 'home' }],
  ['_hue._tcp', { label: 'Philips Hue bridge', category: 'home' }],
  ['_elg._tcp', { label: 'Elgato light', category: 'home' }],
  ['_octoprint._tcp', { label: 'OctoPrint', category: 'home' }],
  ['_ipp._tcp', { label: 'Printer', category: 'other' }],
  ['_printer._tcp', { label: 'Printer', category: 'other' }],
])

/** Service types that say a device serves the web on the ports it advertises. */
const WEB_SERVICES = new Set(['_http._tcp', '_https._tcp', ...KIND_BY_SERVICE.keys()])

const isTLS = (port: number): boolean => WEB_PORTS.get(port) ?? port % 1000 === 443

const baseOf = (ip: string, port: number, tls: boolean): string => {
  const scheme = tls ? 'https' : 'http'
  return (tls && port === 443) || (!tls && port === 80) ? `${scheme}://${ip}` : `${scheme}://${ip}:${port}`
}

const deviceName = (name: string | undefined, vendor: string | undefined, ip: string): string =>
  name?.trim() || (vendor?.trim() ? `${vendor.trim()} device` : ip)

/** The host and port of a saved source's address, the scheme's own port filled in, so it can be matched to a found service. */
function hostPortOf(url: string): string {
  try {
    const u = new URL(url)
    return `${u.hostname}:${u.port || (u.protocol === 'https:' ? '443' : '80')}`
  } catch {
    return ''
  }
}

interface Row extends FoundService { order: number }

function serviceKind(services: readonly string[] | undefined): Kind | undefined {
  for (const s of services ?? []) {
    const k = KIND_BY_SERVICE.get(s.toLowerCase())
    if (k) return k
  }
  return undefined
}

/**
 * The web services found on the network, recognised ones first, then by device and port. `devices` is the device list, `nearby` what Nearby
 * heard, `sources` the saved sources (to mark one already added).
 */
export function foundServices(devices: readonly NetworkDevice[], nearby: readonly NearbyDevice[], sources: readonly HttpSource[]): FoundService[] {
  const rows = new Map<string, Row>()
  const add = (ip: string, port: number, device: string, by: 'scan' | 'nearby', advertised?: Kind, seen?: string) => {
    const key = `${ip}:${port}`
    const was = rows.get(key)
    if (was) {
      if (was.heard !== by) was.heard = 'both'
      if (!was.kind && advertised) Object.assign(was, { kind: advertised.label, category: advertised.category })
      return
    }
    const tls = isTLS(port)
    const kind = KIND_BY_PORT.get(port) ?? advertised
    rows.set(key, { key, ip, port, tls, base: baseOf(ip, port, tls), device, heard: by, category: kind?.category ?? 'other', order: rows.size, ...(kind ? { kind: kind.label } : {}), ...(seen ? { seen } : {}) })
  }
  for (const d of devices) {
    if (!d.ip) continue
    for (const port of d.open_ports ?? []) if (WEB_PORTS.has(port)) add(d.ip, port, deviceName(d.name, d.randomized ? undefined : d.vendor, d.ip), 'scan', undefined, d.last_seen)
  }
  for (const n of nearby) {
    const advertisesWeb = (n.services ?? []).some((s) => WEB_SERVICES.has(s.toLowerCase()))
    const kind = serviceKind(n.services)
    for (const port of n.ports ?? []) {
      if (NOT_WEB.has(port) || (!WEB_PORTS.has(port) && !advertisesWeb)) continue
      add(n.ip, port, deviceName(n.name, undefined, n.ip), 'nearby', kind, n.last_heard)
    }
  }
  const saved = new Map(sources.map((s) => [hostPortOf(s.url), s.name]))
  const out = [...rows.values()].map(({ order: _order, ...s }) => {
    const added = saved.get(s.key)
    return added ? { ...s, added } : s
  })
  return out.sort((a, b) => Number(!a.kind) - Number(!b.kind) || a.device.localeCompare(b.device, undefined, { sensitivity: 'base' }) || a.port - b.port)
}

/** A device's open web ports, as addresses a source can start from (the Network page's device row). */
export function webPortsOf(d: NetworkDevice): { port: number; base: string; kind?: string }[] {
  if (!d.ip) return []
  return (d.open_ports ?? []).filter((p) => WEB_PORTS.has(p)).map((port) => ({ port, base: baseOf(d.ip!, port, isTLS(port)), kind: KIND_BY_PORT.get(port)?.label }))
}

const MAX_NAME = 24

/** A source name the form accepts, from any text: lower-case letters, digits and hyphens, starting with a letter, at most 24 characters. */
export function sourceNameFrom(text: string): string {
  let name = text.toLowerCase().replace(/[^a-z0-9]+/g, '-').replace(/^-+|-+$/g, '')
  if (!name) return 'device'
  if (!/^[a-z]/.test(name)) name = `d-${name}`
  return name.slice(0, MAX_NAME).replace(/-+$/, '')
}

/** A found service as a new source's form: its address, a name, its category and a line on what it is. Reads come from Find reads. */
export function formOfFound(s: FoundService): SourceForm {
  const about = s.kind ? `${s.kind} (${s.device})` : `${s.device} on the home network`
  return { ...blankSourceForm(), url: s.base, name: sourceNameFrom(s.kind && s.device === s.ip ? s.kind : s.device), category: s.category, about: about.slice(0, 200) }
}

/** A new source's form on an address handed over from the Network page: the address, and a name from its host. */
export function formOfAddress(base: string): SourceForm {
  let host = base
  try { host = new URL(base).hostname } catch { /* kept as typed */ }
  return { ...blankSourceForm(), url: base, name: sourceNameFrom(host), about: `${host} on the home network` }
}

/** An address handed to the sources page (`?base=`): kept only when it is a plain http or https base on a host, else empty. */
export function addressOfBase(raw: unknown): string {
  if (typeof raw !== 'string' || !raw) return ''
  try {
    const u = new URL(raw)
    if ((u.protocol !== 'http:' && u.protocol !== 'https:') || !u.hostname || u.username || u.password || u.search || u.hash) return ''
    return `${u.origin}${u.pathname.replace(/\/+$/, '')}`
  } catch {
    return ''
  }
}
