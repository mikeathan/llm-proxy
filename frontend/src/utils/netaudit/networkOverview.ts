import {
  NETWORK_BLIND_HEADLINE,
  NETWORK_NEXT_DEVICES,
  NETWORK_NEXT_FINDINGS,
  NETWORK_NEXT_SET_UP_AUDIT,
  NETWORK_NEXT_STOPPED,
  NETWORK_NEXT_TURN_ON_CHECK,
  NETWORK_POSTURE_HEADLINES,
} from '../../constants/netaudit'
import { toNetwork, toNetworkCard } from '../../router/routes'
import { formatRelativeTime } from '../format/time'
import type { NetworkChange, NetworkDay, NetworkNextAction, NetworkOverview } from '../../types/netaudit'

const plural = (n: number, one: string, many: string): string => `${n} ${n === 1 ? one : many}`

/** The part without the explanation the server puts in brackets; the Modules tab has that. */
const partName = (words: string): string => words.split(' (')[0]!

/** Why the page says "needs a look", one plain sentence per reason, most serious first. */
export function attentionReasons(o: NetworkOverview): string[] {
  const out: string[] = []
  if (o.gateway_changed) out.push("The router's hardware address changed")
  if (o.findings.serious > 0) out.push(`${plural(o.findings.serious, 'serious finding', 'serious findings')} in the last audit`)
  if (o.devices.new > 0) out.push(`${plural(o.devices.new, 'new device', 'new devices')} nobody has approved`)
  if (o.shared_address) out.push('Two addresses answer as one device')
  for (const m of o.stopped ?? []) out.push(`Stopped ${formatRelativeTime(m.since)}: ${partName(m.words)}`)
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

/** The sentence for one recent change. A device is named by what the operator called it, else by its address. */
export function changeText(c: NetworkChange): string {
  const who = c.name || c.ip || c.mac || 'A device'
  return c.kind === 'new_device' ? `${who} appeared on the network` : `${c.ip ?? 'An address'} moved to a different device`
}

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
