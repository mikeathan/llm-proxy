import { craterAt } from '../city/ground'
import { noise } from '../noise'
import type { LabAround } from '../../types/labLand'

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
/** The land of a page that gave no height: level to here, in sizes, and then so uneven. */
const LEVEL = 0.18
const UNEVEN = 0.018
/** An island of our own: where its coast is, and how high it stands. */
const COAST = 0.37
const ISLAND = 0.035

export interface ReliefOptions { size: number; height?: ((x: number, z: number) => number) | undefined; level: number | null; around: LabAround; seed: number; /** 0 to 1. */ pits?: number }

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

function ownHeight({ size, around, level, seed }: ReliefOptions) {
  const uneven = (x: number, z: number) => noise((x / size) * 3.1 + seed, 0.5, (z / size) * 3.1, 4)
  if (around !== 'sea') return (x: number, z: number) => uneven(x, z) * UNEVEN * size * smooth(LEVEL, 0.5, Math.hypot(x, z) / size)
  return (x: number, z: number) => {
    const off = Math.hypot(x, z) / size + uneven(x, z) * 0.09
    return (level ?? 0) + size * (off < COAST ? ISLAND * smooth(COAST, COAST - 0.16, off) : -0.22 * smooth(COAST, COAST + 0.3, off))
  }
}

export function reliefOf(options: ReliefOptions): (x: number, z: number) => number {
  const { size, height, level, around, seed, pits = 0 } = options
  const inside = height ? (x: number, z: number) => known(height(x, z)) : ownHeight(options)
  const e = size / 2
  const { rolls, peaks } = RISES[around]
  return (x, z) => {
    const [ex, ez] = [clamp(x, -e, e), clamp(z, -e, e)]
    const edge = inside(ex, ez)
    const off = Math.hypot(x - ex, z - ez) / size
    if (!off) return edge
    const dry = level === null ? 1 : smooth(level, level + 0.02 * size, edge)
    const sinks = around === 'sea' || (level !== null && edge < level) ? off * SINKS * size : 0
    const [u, v] = [x / size, z / size]
    const roll = 0.5 + 0.5 * noise(u * 0.8 + seed * 1.7, 2.5, v * 0.8, 4)
    let up = rolls * roll * smooth(FROM, FULL, off)
    if (pits) up += pits * pitsAt(u, v, seed) * smooth(0, 0.35, off)
    if (peaks) {
      const ridge = 1 - Math.abs(noise(u * 0.42 + seed, 7.5, v * 0.42, 5))
      up += peaks * ridge ** 3 * (0.45 + 0.55 * roll) * smooth(0.7, 3.4, off)
    }
    return edge - sinks + dry * up * size
  }
}
