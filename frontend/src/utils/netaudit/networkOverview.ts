import {
  NETWORK_BLIND_HEADLINE,
  NETWORK_NEXT_DEVICES,
  NETWORK_NEXT_FINDINGS,
  NETWORK_NEXT_SET_UP_AUDIT,
  NETWORK_NEXT_STOPPED,
  NETWORK_NEXT_TURN_ON_CHECK,
  NETWORK_POSTURE_HEADLINES,
} from '../../constants/netaudit'
import { toDevice, toFinding, toNetwork, toNetworkCard } from '../../router/routes'
import { severityRank } from './friendly'
import { formatRelativeTime } from '../format/time'
import type { NetworkChange, NetworkDay, NetworkDevice, NetworkNextAction, NetworkOverview, NetworkReason, ScanFinding } from '../../types/netaudit'

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

/** The part without the explanation the server puts in brackets; the Modules tab has that. */
const partName = (words: string): string => words.split(' (')[0]!

/** The most new devices that are each named; more are one line that opens the list, where the new ones are first. */
const NEW_NAMED = 3

/** One line for each new device, or one for all when there are many or the list was read before the count changed. */
function newDeviceReasons(count: number, devices: readonly NetworkDevice[]): NetworkReason[] {
  const fresh = devices.filter((d) => d.new)
  if (fresh.length !== count || count > NEW_NAMED) return [{ text: `${plural(count, 'new device', 'new devices')} to approve`, to: toNetworkCard('network-devices') }]
  return fresh.map((d) => ({ text: `New device: ${d.name || d.ip || d.mac}`, to: toDevice(d.ip || d.mac) }))
}

/** The devices and open problems a page has read; with them a reason names its device and opens it, without them it opens the list. */
interface KnownNetwork {
  devices: readonly NetworkDevice[]
  problems: readonly ScanFinding[] | null
}

/** Why the page says "needs a look", one short line per reason with the place it is about, most serious first. */
export function attentionReasons(o: NetworkOverview, known: KnownNetwork = { devices: [], problems: null }): NetworkReason[] {
  const serious = (known.problems ?? []).filter((f) => severityRank(f.severity) >= severityRank('high'))
  const devices = toNetworkCard('network-devices')
  const out: NetworkReason[] = []
  if (o.gateway_changed) out.push({ text: "The router's hardware address changed", to: devices })
  if (o.findings.serious > 0) out.push({ text: plural(o.findings.serious, 'serious problem', 'serious problems'), to: serious.length === 1 ? toFinding(serious[0]!.key) : toNetworkCard('network-findings') })
  if (o.devices.new > 0) out.push(...newDeviceReasons(o.devices.new, known.devices))
  if (o.shared?.length) out.push(...o.shared.map((s) => ({ text: `${s.ips.join(' and ')} answer as one device`, to: toDevice(s.mac) })))
  else if (o.shared_address) out.push({ text: 'Two addresses answer as one device', to: devices })
  for (const m of o.stopped ?? []) out.push({ text: `Stopped ${formatRelativeTime(m.since)}: ${partName(m.words)}`, to: toNetwork('modules') })
  return out
}

/** True when nothing was seen but a part that is switched on has stopped, so the quiet proves less than it seems to. */
export const blindOnly = (o: NetworkOverview): boolean => o.posture === 'quiet' && !!o.stopped?.length

/**
 * The one step the verdict card offers, or none when there is nothing to do. What can hurt comes first (a changed router, a
 * device nobody approved), then serious findings; a page that has not looked at anything yet points at the way to start.
 */
export function nextAction(o: NetworkOverview, hasAudit: boolean): NetworkNextAction | null {
  if (o.gateway_changed || o.devices.new > 0) return { label: NETWORK_NEXT_DEVICES, to: toNetworkCard('network-devices') }
  if (o.findings.serious > 0) return { label: NETWORK_NEXT_FINDINGS, to: toNetworkCard('network-findings') }
  if (o.posture === 'attention') return { label: NETWORK_NEXT_DEVICES, to: toNetworkCard('network-devices') }
  if (blindOnly(o)) return { label: NETWORK_NEXT_STOPPED, to: toNetwork('modules') }
  if (o.posture !== 'unknown') return null
  return hasAudit ? { label: NETWORK_NEXT_TURN_ON_CHECK, to: toNetwork('settings') } : { label: NETWORK_NEXT_SET_UP_AUDIT, to: toNetworkCard('network-audits') }
}

export const postureHeadline = (o: NetworkOverview): string => (blindOnly(o) ? NETWORK_BLIND_HEADLINE : NETWORK_POSTURE_HEADLINES[o.posture])

/** One value per day for a trend, oldest first; a day without the figure repeats the one before so a gap is not a drop. */
export function seriesOf(days: NetworkDay[], pick: (d: NetworkDay) => number | null): number[] {
  const out: number[] = []
  let last = 0
  for (const d of days) {
    const v = pick(d)
    last = v ?? last
    out.push(last)
  }
  return out
}

/** What happened to the device of a recent change; the device itself is named and linked before it. */
export const changeWords = (c: NetworkChange): string => (c.kind === 'new_device' ? 'joined' : 'is held by a different device now')

/** True once the router's log has been counted on some day, which is when the overview shows its figure. */
export function hasRouterCounts(days: NetworkDay[]): boolean {
  return days.some((d) => (d.blocked ?? 0) > 0)
}

const pad = (n: number): string => String(n).padStart(2, '0')

/** How many attempts the router refused today (the browser's day); zero when today has no count yet. */
export function refusedToday(days: NetworkDay[], nowMs: number = Date.now()): number {
  const d = new Date(nowMs)
  const today = `${d.getFullYear()}-${pad(d.getMonth() + 1)}-${pad(d.getDate())}`
  return days.find((x) => x.date === today)?.blocked ?? 0
}
