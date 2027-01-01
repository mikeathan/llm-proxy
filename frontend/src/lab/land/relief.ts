import { craterAt } from '../city/ground'
import { noise } from '../looks/noise'
import type { LabAround } from '../../types/lab/land'
import { formShape } from './forms'

// How high the land is: what the page says inside its square, and beyond it the same land going on, so that nothing ends at an edge. A coast goes on as a
// coast: where the edge is under the sea, so is what lies beyond.

const clamp = (v: number, low = 0, high = 1) => Math.max(low, Math.min(high, v))
export const smooth = (a: number, b: number, v: number) => { const t = clamp((v - a) / (b - a)); return t * t * (3 - 2 * t) }

/** How high the land rises beyond the square, in its sizes, and how it begins: far enough off for a camera to stand before it. */
const RISES: Record<LabAround, { rolls: number; peaks: number }> = { plain: { rolls: 0.03, peaks: 0 }, hills: { rolls: 0.3, peaks: 0 }, mountains: { rolls: 0.16, peaks: 1.25 }, sea: { rolls: 0, peaks: 0 } }
const FROM = 0.15
const FULL = 2.6
/** The sea floor goes down by this share of the way out. */
const SINKS = 0.09
/** How near the sea's level, in sizes, a floor still counts as drawn at it. */
const AT_LEVEL = 1e-3
/** Beyond such a floor the sea is at once this deep, in sizes: as deep as water.ts takes the floor itself to be. And how far in that is looked for on both sides. */
const SHELF = 0.03
const BESIDE = 0.01
/** The land of a page that gave no height: level to here, in sizes, and then so uneven. */
const LEVEL = 0.18
const UNEVEN = 0.018

/** The edge of the square is known by so many heights a side. What lies beyond it has the mean of a piece of it that grows by this share of the way out, up to half a
 * side to each hand, and wholly so from here on, in sizes. */
const [KNOWN, WIDENS, WHOLLY] = [128, 0.7, 0.06]
/** The heights along the edge, all round, each evened out over a piece of it: drawn out as they are, every bump of the edge became a bar that ran straight to the
 * horizon. What is land and what is sea are evened out each by itself, and which of them it is goes by how much of the piece is sea. `half` is how far to each hand,
 * in sides. Worked out when the first is asked for. */
function rimOf(inside: (x: number, z: number) => number, e: number, level: number) {
  const all = 4 * KNOWN
  let sums: { land: Float64Array; sea: Float64Array; wet: Float64Array } | null = null
  const heightAt = (s: number) => {
    const t = (s % 1) * 2 * e - e
    return inside(...([[e, t], [-t, e], [-e, -t], [t, -e]] as const)[Math.floor(s) % 4]!)
  }
  const known = () => {
    const made = { land: new Float64Array(all + 1), sea: new Float64Array(all + 1), wet: new Float64Array(all + 1) }
    for (let i = 0; i < all; i++) {
      const y = heightAt(i / KNOWN)
      made.land[i + 1] = made.land[i]! + Math.max(y, level)
      made.sea[i + 1] = made.sea[i]! + Math.min(y, level)
      made.wet[i + 1] = made.wet[i]! + (y < level ? 1 : 0)
    }
    return made
  }
  const upTo = (of: Float64Array, s: number) => {
    const [i, turns] = [((s % all) + all) % all, Math.floor(s / all)]
    const k = Math.floor(i)
    return turns * of[all]! + of[k]! + (of[k + 1]! - of[k]!) * (i - k)
  }
  return (x: number, z: number, half: number) => {
    sums ??= known()
    // Each height stands for the piece round it.
    const s = (x >= e ? (z + e) / (2 * e) : z >= e ? 1 + (e - x) / (2 * e) : x <= -e ? 2 + (e - z) / (2 * e) : 3 + (x + e) / (2 * e)) * KNOWN + 0.5
    const wide = Math.max(1, half * KNOWN)
    const mean = (of: Float64Array) => (upTo(of, s + wide) - upTo(of, s - wide)) / (2 * wide)
    const wet = smooth(0.35, 0.65, mean(sums.wet))
    return { y: wet === 1 ? mean(sums.sea) : wet === 0 && level === -Infinity ? mean(sums.land) : mean(sums.land) * (1 - wet) + mean(sums.sea) * wet, wet }
  }
}

interface ReliefOptions { size: number; height?: ((x: number, z: number) => number) | undefined; level: number | null; around: LabAround; seed: number; /** 0 to 1. */ pits?: number; /** How high the dunes stand, in sizes, where the page gave no height. */ dunes?: number | undefined; /** What stands beyond the square on top of the land that goes on. */ beyond?: ((x: number, z: number) => number) | undefined; /** The height is said everywhere, and goes on as it says. */ endless?: boolean | undefined }

const known = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)

/** Old craters, one or none in each square of a grid, large and small. */
const PIT_GRIDS = [2.3, 0.7]
const chance = (a: number, b: number, c: number) => { const v = Math.sin(a * 127.1 + b * 311.7 + c * 74.7) * 43758.5453; return v - Math.floor(v) }
function pitsAt(u: number, v: number, seed: number): number {
  let y = 0
  for (const cell of PIT_GRIDS) {
    const [i, k] = [Math.floor(u / cell), Math.floor(v / cell)]
    for (let a = i - 1; a <= i + 1; a++) for (let b = k - 1; b <= k + 1; b++) {
      const wide = cell * (0.1 + 0.36 * chance(a, b, seed) ** 2)
      y += craterAt(Math.hypot(u - (a + chance(a, b, seed + 1)) * cell, v - (b + chance(a, b, seed + 2)) * cell) / wide) * wide * 0.3
    }
  }
  return y
}

/** Dunes lie across the wind: a long slope up to the crest and a short steep one down in its lee, no crest straight and none as high as the next. */
const DUNE_APART = 0.3
const CREST = 0.76
/** How far out, in sizes, dunes begin and where they stand at their height. */
const DUNES_FROM = 0.5
const DUNES_FULL = 0.8
const WIND = [0.93, 0.37] as const
function dunesAt(u: number, v: number, seed: number): number {
  const along = (u * WIND[0] + v * WIND[1]) / DUNE_APART + 0.7 * noise(u * 2.4 + seed, 3.5, v * 2.4, 3)
  const t = along - Math.floor(along)
  const rise = t < CREST ? smooth(0, CREST, t) : 1 - smooth(CREST, 1, t)
  return rise * clamp(0.75 + noise(u * 1.9 - seed, 9.5, v * 1.9, 3))
}

function ownHeight({ size, around, level, seed }: ReliefOptions) {
  const uneven = (x: number, z: number) => noise((x / size) * 3.1 + seed, 0.5, (z / size) * 3.1, 4)
  if (around !== 'sea') return (x: number, z: number) => uneven(x, z) * UNEVEN * size * smooth(LEVEL, 0.5, Math.hypot(x, z) / size)
  // The sea round nothing that was said: an island of our own.
  return formShape('island', size, level ?? 0, seed).height
}

export function reliefOf(options: ReliefOptions): (x: number, z: number) => number {
  const { size, height, level, around, seed, pits = 0, dunes = 0, beyond, endless } = options
  const inside = height ? (x: number, z: number) => known(height(x, z)) : ownHeight(options)
  const e = size / 2
  const rim = rimOf(inside, e, level ?? -Infinity)
  const { rolls, peaks } = RISES[around]
  const atLevel = (h: number) => level !== null && Math.abs(h - level) < AT_LEVEL * size
  /** A floor drawn flat at the sea's level, and not a beach that passes it here. */
  const drawnFlat = (x: number, z: number, h: number) => {
    const step = BESIDE * size
    return atLevel(h) && atLevel(inside(x > 0 ? x - step : x + step, z)) && atLevel(inside(x, z > 0 ? z - step : z + step))
  }
  // Only from the edge of the square a page works in: what it stands there stays where it was.
  const drifts = dunes && !height && level === null
    ? (x: number, z: number) => dunesAt(x / size, z / size, seed) * dunes * size * smooth(DUNES_FROM, DUNES_FULL, Math.max(Math.abs(x), Math.abs(z)) / size)
    : () => 0
  const land = (x: number, z: number) => {
    const [ex, ez] = [clamp(x, -e, e), clamp(z, -e, e)]
    const edge = inside(ex, ez)
    if (endless) return inside(x, z)
    const off = Math.hypot(x - ex, z - ez) / size
    if (!off) return edge
    const evened = rim(ex, ez, Math.min(0.5, off * WIDENS))
    const far = smooth(0, WHOLLY, off)
    const goes = edge + (evened.y - edge) * far
    const dry = level === null ? 1 : smooth(level, level + 0.02 * size, goes)
    // A floor drawn at the very level of the sea is its floor (water.ts holds it for one as well): left there, it showed as a sandbar out to the horizon.
    const wet = around === 'sea' ? 1 : level === null ? 0 : atLevel(edge) ? 1 : (edge < level ? 1 : 0) * (1 - far) + evened.wet * far
    const sinks = wet * (off * SINKS + (drawnFlat(ex, ez, edge) ? SHELF : 0)) * size
    const [u, v] = [x / size, z / size]
    const roll = 0.5 + 0.5 * noise(u * 0.8 + seed * 1.7, 2.5, v * 0.8, 4)
    let up = rolls * roll * smooth(FROM, FULL, off)
    if (pits) up += pits * pitsAt(u, v, seed) * smooth(0, 0.35, off)
    if (peaks) {
      const ridge = 1 - Math.abs(noise(u * 0.42 + seed, 7.5, v * 0.42, 5))
      up += peaks * ridge ** 3 * (0.45 + 0.55 * roll) * smooth(0.7, 3.4, off)
    }
    return goes - sinks + dry * up * size + (beyond ? beyond(x, z) * smooth(0.2, 0.7, off) : 0)
  }
  return (x, z) => land(x, z) + drifts(x, z)
}
