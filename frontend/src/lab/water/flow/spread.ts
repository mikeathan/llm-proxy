import type { LabFlowingWater } from '../../../types/lab'

// What a flood does beyond the square it is worked out in (ADR-0223). Nothing flows there: the sheet takes its height from the edge. Carried straight outward, every heap and hollow along
// the edge went on as a ridge to the horizon, and the water lay in folds like a cloth. Water levels out as it runs on, so the farther out, the longer the stretch of the edge a place goes by.
// The waves of a sea do go on, and are left as they are.

/** How much of the edge a place goes by, to each side, as a share of how far out it lies. As much as it lies out itself, and the first line beyond the edge already stood off a steep front at it. */
const OPENS = 0.5

/** The cells of each side of the square, in the order of `beyond`: where its line starts and how far its cells are apart. */
const sidesOf = (n: number) => [[0, n], [n - 1, n], [0, 1], [n * (n - 1), 1]] as const

export function spreadOf(n: number) {
  const sides = sidesOf(n)
  /** Sums along each side, from its start up to a cell: how much of it is flood, how high that stands, and how much is water at all. */
  const sums = sides.map(() => ({ flood: new Float64Array(n + 1), high: new Float64Array(n + 1), wet: new Float64Array(n + 1) }))
  /** A sum up to a place between two cells. */
  const upTo = (sum: Float64Array, at: number) => {
    const held = Math.max(0, Math.min(n, at))
    const k = Math.min(n - 1, Math.floor(held))
    return sum[k]! + (sum[k + 1]! - sum[k]!) * (held - k)
  }
  /** The height at cell `k` of a side as it is seen `far` cells out from it. */
  function along(side: number, k: number, far: number, own: number): number {
    const { flood, high, wet } = sums[side]!
    const [from, to] = [k + 0.5 - far * OPENS, k + 0.5 + far * OPENS]
    const runs = upTo(flood, to) - upTo(flood, from)
    if (!(runs > 0)) return own
    const mean = (upTo(high, to) - upTo(high, from)) / runs
    return own + (mean - own) * Math.min(1, runs / (upTo(wet, to) - upTo(wet, from)))
  }
  return {
    /** Takes the height of the water over the still sea along the edge, as `edgesOf` gives it. */
    take({ rest, depth, drowned }: Pick<LabFlowingWater, 'rest' | 'depth' | 'drowned'>, edges: Float32Array, dry: number) {
      sides.forEach(([from, by], s) => {
        const { flood, high, wet } = sums[s]!
        for (let k = 0; k < n; k++) {
          const c = from + k * by
          const stands = depth[c]! > dry ? 1 : 0
          const floods = stands && (rest[c]! > 0 ? drowned(c) : 1)
          wet[k + 1] = wet[k]! + stands
          flood[k + 1] = flood[k]! + floods
          high[k + 1] = high[k]! + floods * edges[c]!
        }
      })
    },
    /** The height at a place beyond edge cell `c`, `outX` and `outZ` cells out along x and z (below nought: left and back). Off a corner it goes by both sides, each for as much as it lies out from it. */
    at(c: number, outX: number, outZ: number, own: number): number {
      const [farX, farZ] = [Math.abs(outX), Math.abs(outZ)]
      if (!(farX + farZ > 0)) return own
      const x = c % n
      const byX = farX > 0 ? along(outX < 0 ? 0 : 1, (c - x) / n, farX, own) * farX : 0
      const byZ = farZ > 0 ? along(outZ < 0 ? 2 : 3, x, farZ, own) * farZ : 0
      return (byX + byZ) / (farX + farZ)
    },
  }
}
