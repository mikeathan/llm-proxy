import type { Lake } from '../../types/lab'

// A page names a lake by a rectangle and a level, but a lake lies level in all of its hollow: left as named, the water stood with edges in the air, poured off
// them as the scene began and ran to where nothing was asked to be wet (ADR-0209). The hollow is found a picture later, when the walls that hold it stand.

/** A hollow more than this many times as large as what was named is still the same lake; larger, nothing holds it, and it is left as named to run off. */
const WIDER = 2

interface Basin { n: number; land: Float32Array; sea: Float32Array; start: Float32Array; depth: Float32Array; solid: Uint16Array; tops: Float32Array }

/** A lake held by walls stands at least this share of its depth under the highest of them. */
const FREEBOARD = 0.12
/** A page draws its lake up to what holds it, or a little short: walls so many cells from it are its walls. */
const NEAR = 3

const beside = (n: number, i: number) => [i % n > 0 ? i - 1 : -1, i % n < n - 1 ? i + 1 : -1, i - n, i + n].filter((j) => j >= 0 && j < n * n)

/** The walls that hold this lake back: joined cells with low ground beyond them that the water does not reach. A rock or a pier in the lake holds nothing back.
 * Where the lake runs off anyway, round the ends of its walls, they all count. */
function holding(basin: Basin, lake: Lake): Uint16Array {
  const { n, land, solid } = basin
  if (!hollowOf(basin, lake)) return solid
  const wet = new Set(lake.cells.filter((i) => !solid[i] && land[i]! < lake.level))
  const open = [...wet]
  for (let i = open.pop(); i !== undefined; i = open.pop()) for (const j of beside(n, i)) if (!wet.has(j) && !solid[j] && land[j]! < lake.level) { wet.add(j); open.push(j) }
  const out = new Uint16Array(n * n)
  const seen = new Set<number>()
  for (let first = 0; first < n * n; first++) {
    if (!solid[first] || seen.has(first)) continue
    const wall = [first]
    seen.add(first)
    let holds = false
    for (let k = 0; k < wall.length; k++) for (const j of beside(n, wall[k]!)) {
      if (!solid[j]) holds ||= !wet.has(j) && land[j]! < lake.level
      else if (!seen.has(j)) { seen.add(j); wall.push(j) }
    }
    if (holds) for (const i of wall) out[i] = 1
  }
  return out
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
  const walls = holding(basin, lake)
  let lid = -Infinity
  let lowest = Infinity
  for (const i of lake.cells) {
    if (solid[i] || land[i]! >= lake.level) continue
    lowest = Math.min(lowest, land[i]!)
    lid = Math.max(lid, wallNear(n, i, walls, tops))
  }
  const most = lid - FREEBOARD * (lid - lowest)
  if (!(lid > lowest) || lake.level <= most) return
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
