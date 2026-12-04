// The units a service's number can be in, as the stack knows them (stacks/agents/units): a time is kept in seconds and a size in bytes (1000-based),
// and a card draws it as 1h 29m or 4.7 GB. A watch's line is compared in those base units, so the form takes the line in a unit a person types
// (hours, GB) and converts it here with the same factors.
import type { UnitChoice, UnitKind } from '../types/agentHousekeeping'

const DURATION: Record<string, number> = {
  tick: 1e-7, ticks: 1e-7, ns: 1e-9, us: 1e-6, ms: 1e-3, s: 1, sec: 1, secs: 1, seconds: 1, min: 60, mins: 60, minutes: 60, h: 3600, hr: 3600, hours: 3600, d: 86400, days: 86400,
}
const SIZE: Record<string, number> = { b: 1, bytes: 1, kb: 1e3, mb: 1e6, gb: 1e9, tb: 1e12 }

/** What a field's unit measures, or undefined for a plain number or any unit the stack only labels. */
export function unitKind(unit: string | undefined): UnitKind | undefined {
  const u = (unit ?? '').trim().toLowerCase()
  if (u in DURATION) return 'duration'
  if (u in SIZE) return 'size'
  return undefined
}

/** The units a line can be typed in for each kind, smallest first, with each one's size in the base unit (seconds or bytes). */
export const LINE_UNITS: Record<UnitKind, readonly UnitChoice[]> = {
  duration: [{ label: 'seconds', factor: 1 }, { label: 'minutes', factor: 60 }, { label: 'hours', factor: 3600 }, { label: 'days', factor: 86400 }],
  size: [{ label: 'MB', factor: 1e6 }, { label: 'GB', factor: 1e9 }, { label: 'TB', factor: 1e12 }],
}

/** The unit a line starts in: hours for a time, GB for a size. */
export const defaultLineUnit = (kind: UnitKind): UnitChoice => LINE_UNITS[kind][kind === 'duration' ? 2 : 1]!

const PARTS: readonly [string, number][] = [['d', 86400], ['h', 3600], ['m', 60], ['s', 1]]
const SIZES: readonly [string, number][] = [['TB', 1e12], ['GB', 1e9], ['MB', 1e6], ['KB', 1e3], ['B', 1]]

/** A base-unit number as a person reads it: a time as its two largest parts (1h 29m), a size with one decimal (4.7 GB), as the card draws it. */
export function formatBase(n: number, kind: UnitKind): string {
  if (!Number.isFinite(n)) return String(n)
  if (kind === 'size') {
    const [name, size] = SIZES.find(([, s]) => Math.abs(n) >= s) ?? SIZES[SIZES.length - 1]!
    return `${Number((n / size).toFixed(1))} ${name}`
  }
  let rest = Math.round(Math.abs(n))
  const parts: string[] = []
  for (const [name, size] of PARTS) {
    const count = Math.floor(rest / size)
    rest -= count * size
    if (count > 0 || parts.length) parts.push(`${count}${name}`)
    if (parts.length === 2) break
  }
  return (n < 0 ? '-' : '') + (parts.join(' ') || '0s')
}
