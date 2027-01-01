// Where a city's streets leave it: the roads of the land around lead there (ADR-0195), and do not stop in the open.

import type { CityRoad } from '../../types/lab/city'

/** A street of this width or more, in metres, is one a road leads to; in an old town, whose streets are all narrower, its widest are. */
const MAIN = 8
/** Of the ends on one side of the city those count that lie at least this share as far out as the farthest: the others end within it. */
const OUTER = 0.5

/** The ends of the main streets, the farthest from the middle first, each with the way its street runs there, outward; in the city's metres. Where the farthest leads to a cliff or
 * into the sea, a road may still leave by the next. */
export function streetEndsOf(roads: readonly CityRoad[]): [number, number, number, number][] {
  const ends: { side: number; far: number; end: [number, number, number, number] }[] = []
  const main = roads.reduce((most, r) => Math.max(most, Math.min(MAIN, r.width)), 0)
  for (const { width, line } of roads) {
    if (width < main || line.length < 4) continue
    const n = line.length
    for (const [x, z, beforeX, beforeZ] of [[line[0]!, line[1]!, line[2]!, line[3]!], [line[n - 2]!, line[n - 1]!, line[n - 4]!, line[n - 3]!]] as const) {
      const long = Math.hypot(x - beforeX, z - beforeZ) || 1
      const side = Math.abs(x) > Math.abs(z) ? (x > 0 ? 0 : 1) : z > 0 ? 2 : 3
      ends.push({ side, far: Math.hypot(x, z), end: [x, z, (x - beforeX) / long, (z - beforeZ) / long] })
    }
  }
  const farthest = [0, 1, 2, 3].map((side) => Math.max(0, ...ends.filter((e) => e.side === side).map((e) => e.far)))
  return ends.filter((e) => e.far >= OUTER * farthest[e.side]!).sort((a, b) => b.far - a.far).map((e) => e.end)
}
