import { NEW_DEVICES_APPEARED, PORT_NAMES, ROUTER_PORTS_SHOWN } from '../../constants/netaudit'
import { toAgents, toDevice, toDeviceFindings, toNetwork, toNetworkCard, toRadio, toSettings } from '../../router/routes'
import { HOST_DEVICE } from './friendly'
import type { RouteLocationNamedRaw } from 'vue-router'
import type { ActivityFilter, ActivityGroupOfRows, ActivityItem, ActivityRow, DeviceRef, TextPart } from '../../types/netaudit'

const MS_PER_DAY = 86_400_000

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

/** A port by what it is when that is well known ("SSH (22)"), else by its number. */
export function portLabel(port: number): string {
  const name = PORT_NAMES[port]
  return name ? `${name} (${port})` : `port ${port}`
}

/** The busiest ports and how often each was tried, on one line: "SSH (22) 700 · MySQL (3306) 300". */
export function portsLine(ports: ActivityRow['ports']): string {
  return (ports ?? []).slice(0, ROUTER_PORTS_SHOWN).map((p) => `${portLabel(p.port)} ${p.count.toLocaleString('en-US')}`).join(' · ')
}

function listWords(items: string[]): string {
  return items.length < 2 ? (items[0] ?? '') : `${items.slice(0, -1).join(', ')} and ${items[items.length - 1]}`
}

function blocksText(count: number, ports: ActivityRow['ports']): string {
  const attempts = count === 1 ? 'connection attempt' : 'connection attempts'
  const base = `The router refused ${count.toLocaleString('en-US')} ${attempts} from the internet`
  const busiest = (ports ?? []).slice(0, ROUTER_PORTS_SHOWN).map((p) => portLabel(p.port))
  return busiest.length ? `${base}, mostly to ${listWords(busiest)}` : base
}

/** The check id of an open port; the server sends it raw because an open port has no title. */
const OPEN_PORT = 'open_port'

function findingLabel(row: ActivityRow): string {
  const where = row.name || row.device || 'A device'
  const what = row.check === OPEN_PORT ? 'Open port' : (row.check ?? 'A problem')
  return `${what} on ${where}${row.port ? `, ${portLabel(row.port)}` : ''}`
}

function who(row: ActivityRow): string {
  return row.name || row.ip || row.mac || 'A device'
}

function portsText(opened: number, closed: number): string {
  if (opened && closed) return `${plural(opened, 'port', 'ports')} opened and ${plural(closed, 'port', 'ports')} closed`
  return opened ? `${plural(opened, 'port', 'ports')} opened` : `${plural(closed, 'port', 'ports')} closed`
}

function auditText(opened: number, closed: number): string {
  const found = opened ? `The audit found ${plural(opened, 'new problem', 'new problems')}` : 'The audit found nothing new'
  return closed ? `${found}; ${closed} went away` : found
}

/**
 * The words for one row. They come from the kind and its typed fields, so a device's own text never becomes a sentence; an
 * alert is the exception and shows the alert's wording, which the program wrote.
 */
export function activityText(row: ActivityRow): string {
  switch (row.kind) {
    case 'new_device':
      return `${who(row)} appeared on the network`
    case 'address_changed':
      return `${row.ip ?? 'An address'} moved to a different device`
    case 'alert':
      return (row.count ?? 1) > 1 ? `${row.text ?? 'An alert'} (${row.count} times)` : (row.text ?? 'An alert')
    case 'ports_changed':
      return portsText(row.opened ?? 0, row.closed ?? 0)
    case 'audit':
      return auditText(row.opened ?? 0, row.closed ?? 0)
    case 'related':
      return `${who(row)} appeared within an hour before a decoy service was touched`
    case 'router_blocks':
      return blocksText(row.count ?? 0, row.ports)
    case 'finding_fixed':
      return row.group_size ? `${row.group_size} problems on ${row.name || row.device} are fixed` : `${findingLabel(row)} is fixed`
    case 'finding_returned':
      return row.group_size ? `${row.group_size} problems came back on ${row.name || row.device}` : `${findingLabel(row)} came back`
  }
}

export function filterRows(rows: ActivityRow[], filter: ActivityFilter): ActivityRow[] {
  return filter === 'all' ? rows : rows.filter((r) => r.group === filter)
}

const startOfDay = (ms: number): number => {
  const d = new Date(ms)
  return new Date(d.getFullYear(), d.getMonth(), d.getDate()).getTime()
}

/** Today, Yesterday, or the weekday and date, in the browser's time. */
export function dayHeading(iso: string, nowMs: number = Date.now(), locale?: string): string {
  const days = Math.round((startOfDay(nowMs) - startOfDay(new Date(iso).getTime())) / MS_PER_DAY)
  if (days <= 0) return 'Today'
  if (days === 1) return 'Yesterday'
  return new Intl.DateTimeFormat(locale, { weekday: 'short', day: 'numeric', month: 'short' }).format(new Date(iso))
}

/** The hour and minute of a row, in the browser's time; a row that stands for a whole day has none. */
export function clockTime(row: ActivityRow, locale?: string): string {
  return row.day ? '' : new Intl.DateTimeFormat(locale, { hour: '2-digit', minute: '2-digit' }).format(new Date(row.at))
}

/** The rows, newest first as given, under one heading per day. */
export function groupByDay(rows: ActivityRow[], nowMs: number = Date.now(), locale?: string): ActivityGroupOfRows[] {
  const groups: ActivityGroupOfRows[] = []
  for (const row of rows) {
    const heading = dayHeading(row.at, nowMs, locale)
    const last = groups[groups.length - 1]
    if (last?.heading === heading) last.rows.push(row)
    else groups.push({ heading, rows: [row] })
  }
  return groups
}

const MS_PER_MINUTE = 60_000
/** A presence alert that comes this soon after a new device is the same event told twice. */
const ECHO_WINDOW_MS = 60 * MS_PER_MINUTE
/** How many new devices on one day are shown as one line. */
const FOLD_FROM = 3

/** One short line for a day: what happened, counted, in a fixed order. Empty for a day with nothing in it. */
export function daySummary(rows: ActivityRow[]): string {
  const count = (kind: ActivityRow['kind']) => rows.filter((r) => r.kind === kind).length
  const sum = (field: 'opened' | 'closed') => rows.filter((r) => r.kind === 'ports_changed').reduce((n, r) => n + (r[field] ?? 0), 0)
  const alerts = rows.filter((r) => r.kind === 'alert').reduce((n, r) => n + (r.count ?? 1), 0)
  const refused = rows.filter((r) => r.kind === 'router_blocks').reduce((n, r) => n + (r.count ?? 0), 0)
  const parts = [
    count('new_device') ? plural(count('new_device'), 'new device', 'new devices') : '',
    count('address_changed') ? plural(count('address_changed'), 'moved address', 'moved addresses') : '',
    sum('opened') || sum('closed') ? portsText(sum('opened'), sum('closed')) : '',
    count('audit') ? 'audit result' : '',
    alerts ? plural(alerts, 'alert', 'alerts') : '',
    count('related') ? 'possibly related' : '',
    refused ? `${refused.toLocaleString('en-US')} refused at the router` : '',
  ]
  return parts.filter(Boolean).join(' · ')
}

/**
 * Three or more new devices of one day become one line, which the page follows with their names; everything else stays as it is, in order.
 * The fold sits where the newest of the folded rows was.
 */
export function foldRows(rows: ActivityRow[]): ActivityItem[] {
  const devices = rows.filter((r) => r.kind === 'new_device')
  if (devices.length < FOLD_FROM) return rows.map((row) => ({ kind: 'row', row }))
  const fold: ActivityItem = { kind: 'fold', rows: devices, text: NEW_DEVICES_APPEARED(devices.length) }
  const items: ActivityItem[] = []
  let placed = false
  for (const row of rows) {
    if (row.kind !== 'new_device') items.push({ kind: 'row', row })
    else if (!placed) {
      items.push(fold)
      placed = true
    }
  }
  return items
}

/**
 * An alert that only says again that a device is new: its arrival, or the scan that followed it when that found nothing. A scan that found
 * something is news and stays.
 */
const repeatsArrival = (r: ActivityRow): boolean => r.alert_kind === 'presence' || (r.alert_kind === 'follow_up' && /\b0 open ports\b/.test(r.text ?? ''))

/** Removes an alert that only repeats a new-device row from the hour before it; the alert is the same event. */
export function dropEchoedAlerts(rows: ActivityRow[]): ActivityRow[] {
  const devices = rows.filter((r) => r.kind === 'new_device').map((r) => new Date(r.at).getTime())
  return rows.filter((r) => {
    if (r.kind !== 'alert' || !repeatsArrival(r)) return true
    const at = new Date(r.at).getTime()
    return !devices.some((d) => at - d >= 0 && at - d < ECHO_WINDOW_MS)
  })
}

/** Where an alert that names no device leads: a stopped monitor to the modules, the weekly summary to the problems, the rest to the page they are about. */
function alertLink(row: ActivityRow): RouteLocationNamedRaw | null {
  switch (row.alert_kind) {
    case 'monitor':
      return toNetwork('modules')
    case 'summary':
      return toNetworkCard('network-findings')
    case 'sign_in':
      return toSettings('sign-in')
    case 'login':
      return toDeviceFindings(HOST_DEVICE)
    case 'agent':
      return toAgents()
    case 'radio':
      return toRadio()
    default:
      return null
  }
}

/**
 * The text of an alert with the addresses of known devices taken out, so each can be a link. The program writes the text and gives no typed
 * device; an address nobody knows stays as it is.
 */
export function alertParts(text: string, isKnown: (address: string) => boolean): TextPart[] {
  return text
    .split(/(?<![\d.])(\d{1,3}(?:\.\d{1,3}){3})(?![\d]|\.\d)/)
    .filter(Boolean)
    .map((part): TextPart => (/^\d+\.\d+\.\d+\.\d+$/.test(part) && isKnown(part) ? { device: part } : { text: part }))
}

/** Where a row leads: a problem to its device, whose row lists what is still open there, a device to its own row, and an audit or a change of ports to the Findings tab. */
export function rowLink(row: ActivityRow, refOf: (device: string) => DeviceRef): RouteLocationNamedRaw | null {
  switch (row.kind) {
    case 'finding_fixed':
    case 'finding_returned':
      return row.device ? refOf(row.device).to : null
    case 'new_device':
    case 'address_changed':
    case 'related':
      return row.ip || row.mac ? toDevice(row.ip || row.mac!) : null
    case 'audit':
    case 'ports_changed':
      return toNetworkCard('network-findings')
    case 'alert':
      return alertLink(row)
    default:
      return null
  }
}

/** The rows with the device of a problem named as the person calls it. */
export const nameRows = (rows: ActivityRow[], labelOf: (device: string) => string): ActivityRow[] =>
  rows.map((r) => (r.device ? { ...r, name: labelOf(r.device) } : r))

/** Problems that came back (or were fixed) on one device in one scan are one row: what they are does not fit a line, and the link shows them. */
export function foldFindings(rows: ActivityRow[]): ActivityRow[] {
  const sameEvent = (r: ActivityRow) => (r.kind === 'finding_returned' || r.kind === 'finding_fixed' ? `${r.kind}|${r.device}|${r.at}` : '')
  const total = new Map<string, number>()
  for (const r of rows) if (sameEvent(r)) total.set(sameEvent(r), (total.get(sameEvent(r)) ?? 0) + 1)
  const placed = new Set<string>()
  return rows.flatMap((r) => {
    const event = sameEvent(r)
    const n = total.get(event) ?? 0
    if (!event || n < 2) return [r]
    if (placed.has(event)) return []
    placed.add(event)
    return [{ ...r, check: undefined, port: undefined, group_size: n }]
  })
}
