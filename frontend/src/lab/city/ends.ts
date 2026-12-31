// Where a city's streets leave it: the roads of the land around lead there (ADR-0195), and do not stop in the open.

import type { CityRoad } from '../../types/lab/city'

/** A street of this width or more, in metres, is one a road leads to; in an old town, whose streets are all narrower, its widest are. */
const MAIN = 8

/** The farthest end of a main street each way from the middle, in the city's metres. */
export function streetEndsOf(roads: readonly CityRoad[]): [number, number][] {
  const ends: ([number, number] | null)[] = [null, null, null, null]
  const far = ([x, z]: [number, number]) => Math.hypot(x, z)
  const main = roads.reduce((most, r) => Math.max(most, Math.min(MAIN, r.width)), 0)
  for (const { width, line } of roads) {
    if (width < main || line.length < 4) continue
    for (const end of [[line[0]!, line[1]!], [line[line.length - 2]!, line[line.length - 1]!]] as [number, number][]) {
      const side = Math.abs(end[0]) > Math.abs(end[1]) ? (end[0] > 0 ? 0 : 1) : end[1] > 0 ? 2 : 3
      if (!ends[side] || far(end) > far(ends[side]!)) ends[side] = end
    }
  }
  return ends.filter((e): e is [number, number] => !!e)
}
