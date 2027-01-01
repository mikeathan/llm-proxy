import type { LabWaterWall } from '../../types/lab'

// What stands in flowing water and is smaller than the squares it is worked out in. Such a house cannot shut a square, or it would close the street beside it too; left
// out, a flood crossed a town as one sheet, in at one wall of each house and out at the other. So it shuts as much of the way between two squares as it stands
// across: a row of houses holds the water back, and the street between them lets it race.

/** The way between two squares is looked at in so many lanes, each at so many places. */
const [LANES, PLACES] = [8, 6]
const OPEN = (1 << LANES) - 1

interface Across { lanes: number; top: number }

export function narrowsOf(n: number, cell: number, size: number) {
  /** What stands across the way from a square to the next along x, and along z. */
  const ways = [new Map<number, Across[]>(), new Map<number, Across[]>()] as const
  /** The share of each that is open, and how high what shuts the rest reaches. */
  const open = [new Float32Array(n * n).fill(1), new Float32Array(n * n).fill(1)] as const
  const tops = [new Float32Array(n * n), new Float32Array(n * n)] as const
  function tell(way: 0 | 1, i: number) {
    const here = ways[way].get(i) ?? []
    let shut = here.reduce((lanes, one) => lanes | one.lanes, 0) & OPEN
    let count = 0
    for (; shut; shut &= shut - 1) count++
    open[way][i] = 1 - count / LANES
    tops[way][i] = here.reduce((most, one) => Math.max(most, one.top), -Infinity)
  }
  return {
    /** How deep the water goes from a square to the next, `way` 0 along x and 1 along z, as if it went over all of the side: `deep` of it whose surface lies at `high`. */
    passes(way: 0 | 1, i: number, deep: number, high: number): number {
      const share = open[way][i]!
      return share === 1 ? deep : share * deep + (1 - share) * Math.max(0, Math.min(deep, high - tops[way][i]!))
    },
    /** A house `width` along x and `deep` along z, turned round y as a mesh is, whose roof lies at `top`. */
    add(x: number, z: number, width: number, deep: number, turn: number, top: number): LabWaterWall {
      const [c, s] = [Math.cos(turn), Math.sin(turn)]
      const far = Math.hypot(width, deep) / 2 + cell
      const from = (v: number) => Math.max(0, Math.ceil((v - far + size / 2) / cell))
      const to = (v: number) => Math.min(n - 1, Math.floor((v + far + size / 2) / cell))
      const inside = (px: number, pz: number) => Math.abs((px - x) * c - (pz - z) * s) <= width / 2 && Math.abs((px - x) * s + (pz - z) * c) <= deep / 2
      const stood: [0 | 1, number, Across][] = []
      for (let k = from(z); k <= to(z); k++) for (let m = from(x); m <= to(x); m++) for (const way of [0, 1] as const) {
        if ((way ? k : m) >= n - 1) continue
        const [ox, oz] = [m * cell - size / 2, k * cell - size / 2]
        let lanes = 0
        for (let lane = 0; lane < LANES; lane++) for (let p = 0; p < PLACES; p++) {
          const [along, aside] = [((p + 0.5) / PLACES) * cell, ((lane + 0.5) / LANES - 0.5) * cell]
          if (way ? inside(ox + aside, oz + along) : inside(ox + along, oz + aside)) lanes |= 1 << lane
        }
        if (lanes) stood.push([way, k * n + m, { lanes, top }])
      }
      for (const [way, i, one] of stood) {
        ways[way].set(i, [...(ways[way].get(i) ?? []), one])
        tell(way, i)
      }
      return {
        remove() {
          for (const [way, i, one] of stood.splice(0)) {
            const others = ways[way].get(i)!.filter((o) => o !== one)
            if (others.length) ways[way].set(i, others)
            else ways[way].delete(i)
            tell(way, i)
          }
        },
      }
    },
  }
}
