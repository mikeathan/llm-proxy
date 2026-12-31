import type { LabFlatColors, LabRange } from '../../types/lab/flat'

// Scales of the flat stage: round numbers for an axis, and the colours of a field measured by what is in it.

const ROUND = [1, 2, 2.5, 5, 10]
/** Round numbers within a range, about so many. */
export function ticksOf([from, to]: LabRange, about: number): number[] {
  const rough = (to - from) / Math.max(1, about)
  if (!(rough > 0) || !Number.isFinite(rough)) return []
  const power = 10 ** Math.floor(Math.log10(rough))
  const step = ROUND.find((r) => r * power >= rough * 0.999)! * power
  const ticks: number[] = []
  for (let k = Math.ceil(from / step - 1e-9); k * step <= to + step * 1e-9; k++) ticks.push(Number((k * step).toPrecision(12)))
  return ticks
}
const LARGE = 1e5
const SMALL = 1e-3
/** A number as an axis says it: no longer than it has to be. */
export function numberOf(v: number, step = 0): string {
  if (!v) return '0'
  const a = Math.abs(v)
  if (a >= LARGE || a < SMALL) return v.toExponential(2).replace(/\.?0+e/, 'e').replace('e+', 'e')
  let places = step > 0 ? 0 : 3
  while (step > 0 && places < 6 && Math.abs(step * 10 ** places - Math.round(step * 10 ** places)) > 1e-6) places++
  return String(Number(v.toFixed(places)))
}

/** The strongest in a field are drawn full from this share of its values on: one source of a wave would else darken all the rest. */
const MOST_UNDER = 0.92
const LOOKS = 2000
const ABOVE = 1.15
export function levelOf(values: ArrayLike<number>, signed: boolean): [number, number] {
  const step = Math.max(1, Math.floor(values.length / LOOKS))
  const some: number[] = []
  for (let i = 0; i < values.length; i += step) if (Number.isFinite(values[i])) some.push(signed ? Math.abs(values[i]!) : values[i]!)
  if (!some.length) return signed ? [-1, 1] : [0, 1]
  some.sort((a, b) => a - b)
  const top = some[Math.floor((some.length - 1) * MOST_UNDER)]!
  const most = some[some.length - 1]!
  // Where hardly anything is there yet, what there is counts.
  const high = top > most * 0.002 ? top * (signed ? ABOVE : 1) : most * 0.5
  if (signed) return [-(high || 1), high || 1]
  const low = some[Math.floor(some.length * 0.02)]!
  return high > low ? [low, high] : [low, low + (Math.abs(low) || 1)]
}

const DARK = '#0b1020'
const STOPS: Record<LabFlatColors, readonly string[]> = {
  heat: [DARK, '#3b1a5c', '#8f2a63', '#dc5039', '#f79c2e', '#fdf0a6'],
  waves: ['#8fe3ff', '#2d8fe0', '#173f80', DARK, '#8a3512', '#f0762b', '#ffe08a'],
  cool: [DARK, '#133a63', '#1a6d96', '#33a8b0', '#8fdcc0', '#f2fbe0'],
  green: [DARK, '#123c36', '#1d6b45', '#4b9d49', '#a5cc58', '#f8f3a8'],
}
export const HEAT_NAMES = Object.keys(STOPS) as LabFlatColors[]
const STEPS = 256
const tables = new Map<string, Uint8ClampedArray>()
/** 256 colours in a row, red, green, blue and full. */
export function tableOf(name: unknown): Uint8ClampedArray {
  const key = HEAT_NAMES.find((one) => one === name) ?? 'heat'
  const known = tables.get(key)
  if (known) return known
  const stops = STOPS[key].map((hex) => [1, 3, 5].map((i) => parseInt(hex.slice(i, i + 2), 16)))
  const table = new Uint8ClampedArray(STEPS * 4)
  for (let i = 0; i < STEPS; i++) {
    const at = (i / (STEPS - 1)) * (stops.length - 1)
    const [a, b] = [stops[Math.floor(at)]!, stops[Math.ceil(at)]!]
    for (let c = 0; c < 3; c++) table[i * 4 + c] = a[c]! + (b[c]! - a[c]!) * (at % 1)
    table[i * 4 + 3] = 255
  }
  tables.set(key, table)
  return table
}
