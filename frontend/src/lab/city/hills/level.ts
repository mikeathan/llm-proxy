import type { CityLand, CityPlan } from '../../../types/lab/city'
import { riseAt } from '../../land/use'
import { areasOf } from '../shapes'

// How high the ground of a real city lies (ADR-0229): the heights that came with its map, with its water made level. A river lies lower than both of its banks,
// and the heights of the map, 25 m apart, know nothing of where the banks are: drawn as they came, a river ran up and down the sides of its valley.

/** How far out the water is made level, in halves of the city: to past its last house. */
const REACH = 2
/** The lowest ground within so many steps is the water's own; and it is evened out over so many steps, so many times over. */
const [LOWEST, EVEN, TIMES] = [2, 3, 3]

/** `step`: how far apart the points of the drawn ground are, in metres. All corners of each square that the water touches are level with it. */
export function groundUnder(land: CityLand, half: number, water: CityPlan['water'], step: number): (x: number, z: number) => number {
  const plain = (x: number, z: number) => riseAt(land, x, z)
  if (!land.rise || !water.length) return plain
  const far = Math.ceil((half * REACH) / step)
  const n = 2 * far + 1
  const wet = new Uint8Array(n * n)
  const mark = (x: number, z: number) => {
    const [i, k] = [Math.floor(x / step) + far, Math.floor(z / step) + far]
    if (i < 0 || k < 0 || i >= n - 1 || k >= n - 1) return
    wet[k * n + i] = wet[k * n + i + 1] = wet[(k + 1) * n + i] = wet[(k + 1) * n + i + 1] = 1
  }
  for (const rings of water) for (const ring of rings) for (let i = 0; i < ring.length; i += 2) {
    const [ax, az, bx, bz] = [ring[i]!, ring[i + 1]!, ring[(i + 2) % ring.length]!, ring[(i + 3) % ring.length]!]
    const parts = Math.max(1, Math.ceil(Math.hypot(bx - ax, bz - az) / (step / 3)))
    for (let p = 0; p < parts; p++) mark(ax + ((bx - ax) * p) / parts, az + ((bz - az) * p) / parts)
  }
  const inside = areasOf(water)
  const own: number[] = []
  for (let k = 0; k < n; k++) for (let i = 0; i < n; i++) {
    const v = k * n + i
    if (!wet[v] && inside((i - far) * step, (k - far) * step)) wet[v] = 1
    if (wet[v]) own.push(v)
  }
  const grid = Float32Array.from({ length: n * n }, (_v, v) => plain(((v % n) - far) * step, (Math.floor(v / n) - far) * step))
  /** Goes over the water round one of its points. */
  const round = (v: number, by: number, each: (o: number) => void) => {
    const [i, k] = [v % n, Math.floor(v / n)]
    for (let b = Math.max(0, k - by); b <= Math.min(n - 1, k + by); b++) for (let a = Math.max(0, i - by); a <= Math.min(n - 1, i + by); a++) if (wet[b * n + a]) each(b * n + a)
  }
  const even = (by: number, of: (all: number[]) => number) => {
    const next = own.map((v) => { const all: number[] = []; round(v, by, (o) => all.push(grid[o]!)); return of(all) })
    own.forEach((v, j) => { grid[v] = next[j]! })
  }
  even(LOWEST, (all) => Math.min(...all))
  for (let t = 0; t < TIMES; t++) even(EVEN, (all) => all.reduce((sum, y) => sum + y, 0) / all.length)
  return (x, z) => {
    const [a, b] = [x / step + far, z / step + far]
    if (!(a >= 0 && b >= 0 && a < n - 1 && b < n - 1)) return plain(x, z)
    // A point that the sums put a hair beside a line of the net is on it.
    const [i, k] = [Math.floor(a + 1e-6), Math.floor(b + 1e-6)]
    const [u, w, v] = [Math.max(0, a - i), Math.max(0, b - k), k * n + i]
    return (grid[v]! * (1 - u) + grid[v + 1]! * u) * (1 - w) + (grid[v + n]! * (1 - u) + grid[v + n + 1]! * u) * w
  }
}
