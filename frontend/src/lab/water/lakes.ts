import { heapOf } from '../sky/hollows'
import type { Lake } from '../../types/lab'

// A page names a lake by a rectangle and a level, but a lake lies level in all of its hollow: left as named, the water stood with edges in the air, poured off
// them as the scene began and ran to where nothing was asked to be wet (ADR-0209). The hollow is found a picture later, when the walls that hold it stand.

/** A hollow more than this many times as large as what was named is still the same lake; larger, nothing holds it, and it is left as named to run off. */
const WIDER = 2

interface Basin { n: number; land: Float32Array; floor: Float32Array; sea: Float32Array; start: Float32Array; depth: Float32Array; solid: Uint16Array; tops: Float32Array }

/** A lake held by walls stands at least this share of its depth under the lowest of them. */
const FREEBOARD = 0.12
/** A page draws its lake up to what holds it, or a little short: walls so many cells from it are its walls. */
const NEAR = 3
/** Where walls of that height do not close the hollow, the water would run off round their ends: the lake is lowered by such a share of its depth at a time until
 * they do, and left as asked where so little of it would remain. */
const [LOWERED, LEAST] = [0.05, 0.3]

const beside = (n: number, i: number) => [i % n > 0 ? i - 1 : -1, i % n < n - 1 ? i + 1 : -1, i - n, i + n].filter((j) => j >= 0 && j < n * n)

/** How high the lake can stand before it runs over the walls that hold it: the lowest way over them to low ground beyond. A rock or a pier in the lake leads to
 * none, and holds nothing back. Infinity where there is no such way. */
function rimOf({ n, land, floor, solid }: Basin, lake: Lake): number {
  const wet = new Set(lake.cells.filter((i) => !solid[i] && land[i]! < lake.level))
  const open = [...wet]
  const over = heapOf()
  const seen = new Uint8Array(n * n)
  const climb = (i: number, level: number) => {
    if (seen[i]) return
    seen[i] = 1
    over.push(Math.max(level, floor[i]!), i)
  }
  for (let i = open.pop(); i !== undefined; i = open.pop()) for (const j of beside(n, i)) {
    if (solid[j]) climb(j, -Infinity)
    else if (!wet.has(j) && land[j]! < lake.level) { wet.add(j); open.push(j) }
  }
  while (over.size) {
    const level = over.least
    for (const j of beside(n, over.pop())) {
      if (solid[j]) climb(j, level)
      else if (!wet.has(j) && land[j]! < lake.level) return level
    }
  }
  return Infinity
}

/** How high the highest wall within reach of a cell is. */
function wallNear(n: number, i: number, solid: Uint16Array, tops: Float32Array): number {
  const [x, z] = [i % n, Math.floor(i / n)]
  let top = -Infinity
  for (let k = Math.max(0, z - NEAR); k <= Math.min(n - 1, z + NEAR); k++) for (let j = Math.max(0, x - NEAR); j <= Math.min(n - 1, x + NEAR); j++) if (solid[k * n + j]) top = Math.max(top, tops[k * n + j]!)
  return top
}

/** A lake can't stand higher than what holds it: one asked for above the walls round it would pour over them, and round their ends, as the scene began. */
function lower(basin: Basin, lake: Lake): void {
  const { n, land, sea, start, depth, solid, tops } = basin
  // Where it runs off anyway, round the ends of its walls, they all count.
  const held = hollowOf(basin, lake) !== null
  let lid = held ? rimOf(basin, lake) : -Infinity
  let lowest = Infinity
  for (const i of lake.cells) {
    if (solid[i] || land[i]! >= lake.level) continue
    lowest = Math.min(lowest, land[i]!)
    if (!held) lid = Math.max(lid, wallNear(n, i, solid, tops))
  }
  if (!(lid > lowest)) return
  let most = Math.min(lake.level, lid - FREEBOARD * (lid - lowest))
  if (!held) for (let part = 1; part >= LEAST; part -= LOWERED) {
    const level = lowest + part * (most - lowest)
    if (hollowOf(basin, { ...lake, level }) === null) continue
    // The highest wall may be a tower on a dam: what holds the water is the lowest way over.
    const rim = rimOf(basin, { ...lake, level })
    most = Math.min(level, rim - FREEBOARD * (rim - lowest))
    break
  }
  if (!(most < lake.level)) return
  lake.level = most
  for (const i of lake.cells) {
    start[i] = Math.max(sea[i]!, most - land[i]!)
    if (!solid[i]) depth[i] = start[i]!
  }
}

/** The cells under a lake's level that are joined to the wet ones of it, or null when that is more land than the lake can be. */
function hollowOf({ n, land, solid }: Basin, { level, cells }: Lake): number[] | null {
  const seen = new Set(cells.filter((i) => !solid[i] && land[i]! < level))
  const most = seen.size * WIDER
  const open = [...seen]
  const added: number[] = []
  for (let i = open.pop(); i !== undefined; i = open.pop()) {
    for (const j of beside(n, i)) {
      if (seen.has(j) || solid[j] || land[j]! >= level) continue
      seen.add(j)
      open.push(j)
      added.push(j)
      if (seen.size > most) return null
    }
  }
  return added
}

/** Holds a lake under its walls and wets the whole of its hollow; `added` remembers what was not wet before, so that it can be given back. */
export function settle(basin: Basin, lake: Lake): void {
  const { land, start, depth } = basin
  lower(basin, lake)
  for (const i of hollowOf(basin, lake) ?? []) {
    if (start[i]! >= lake.level - land[i]!) continue
    lake.added.push(i)
    start[i] = depth[i] = lake.level - land[i]!
  }
}

/** Takes back what a lake spread to, as if it had never been looked for. */
export function give({ start, depth }: Basin, lake: Lake, was: Float32Array): void {
  for (const i of lake.added) start[i] = depth[i] = was[i]!
  lake.added = []
}
