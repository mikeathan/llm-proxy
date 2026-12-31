// Where the roads of a land go (ADR-0195): planned, and not ruled from one village to the next. Each takes the way that climbs least, goes round a hill, round
// water too wide to bridge and round what the page built, and along a road that is there already where that serves, so that together they are a network.

import { heapOf } from '../../sky/hollows'
import type { LabRouteSpec } from '../../../types/lab/land'

/** Squares along each side of the picture of the land that the ways are sought on. */
const GRID = 192
/** A road that climbs so steeply costs twice as much as a level one, and one that climbs steeper than the second is taken only where there is no other way. */
const [EASY, STEEPEST, NO_OTHER] = [0.07, 0.32, 40]
/** The widest water a road is taken over, in metres, and what going over it costs against land. */
const [BRIDGED, WET_COST] = [100, 12]
/** What a road that is there already costs against open land, and the ground right beside one: a way joins a road or keeps clear of it, or the two would run
 * side by side and cross each other. */
const [ROAD_COST, BESIDE_COST] = [0.4, 2.2]
/** Water less deep than this under the land is taken for water, in metres. */
const SHORE = 0.3
/** A settlement has streets of its own out to every part of it: one end for each so many metres square, so many at the least and the most, so far out against
 * its size. And how far beyond the outermost place the picture reaches, against that place. */
const [BLOCK, FEWEST, MOST_LANES, LANE_FAR, MARGIN] = [130, 3, 28, 0.85, 1.15]
const GOLDEN = 2.39996
const EVENED = 4
/** A town's roads leave the picture both ways: so many times as far out as its streets end, the lowest ground of so many ways round, and so far apart. */
const [EXIT_FAR, EXIT_WAYS, APART_WAYS] = [3, 24, 7]
/** A street's end is taken out from the middle by so much at a time, in times its own distance, and by no more than so many times. */
const [OUT_STEP, OUT_MOST] = [0.05, 2.5]
const AROUND = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]] as const

interface Grid { n: number; cell: number; half: number; height: Float32Array; wet: Uint8Array; passable: Uint8Array; road: Uint8Array; beside: Uint8Array }
type Place = readonly [number, number]

function gridOf(spec: LabRouteSpec, half: number): Grid {
  const { metre, level, heightAt, blocked } = spec
  const n = GRID
  const cell = (2 * half) / (n - 1)
  const height = new Float32Array(n * n)
  const wet = new Uint8Array(n * n)
  const passable = new Uint8Array(n * n)
  for (let i = 0; i < n * n; i++) {
    const [x, z] = [(i % n) * cell - half, Math.floor(i / n) * cell - half]
    height[i] = heightAt(x, z)
    wet[i] = level !== null && height[i]! < level + SHORE * metre ? 1 : 0
    // Between the places too, or a wall thinner than a square is stepped over.
    passable[i] = [[0, 0], [0.5, 0], [0, 0.5], [0.5, 0.5]].some(([dx, dz]) => blocked(x + dx! * cell, z + dz! * cell)) ? 0 : 1
  }
  narrow(n, wet, passable, Math.floor((BRIDGED * metre) / 2 / cell))
  return { n, cell, half, height, wet, passable, road: new Uint8Array(n * n), beside: new Uint8Array(n * n) }
}

/** Water is passable only so many squares from land: wider than twice that, no bridge spans it. */
function narrow(n: number, wet: Uint8Array, passable: Uint8Array, reach: number) {
  const near = Uint8Array.from(wet, (w) => (w ? 0 : 1))
  let edge = Array.from({ length: n * n }, (_v, i) => i).filter((i) => !wet[i])
  for (let step = 0; step < reach && edge.length; step++) {
    const next: number[] = []
    for (const i of edge) for (const j of [i % n > 0 ? i - 1 : -1, i % n < n - 1 ? i + 1 : -1, i - n, i + n]) {
      if (j < 0 || j >= near.length || near[j]) continue
      near[j] = 1
      next.push(j)
    }
    edge = next
  }
  for (let i = 0; i < near.length; i++) if (!near[i]) passable[i] = 0
}

const squareAt = ({ n, cell, half }: Grid, [x, z]: Place) => {
  const at = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + half) / cell)))
  return at(z) * n + at(x)
}
/** What one step of a way costs. */
function cost(grid: Grid, from: number, to: number, far: number): number {
  const long = far * grid.cell
  const grade = Math.abs(grid.height[to]! - grid.height[from]!) / long
  // A bridge goes from bank to bank, whatever the bed under it does.
  const wet = grid.wet[from] || grid.wet[to]
  const climb = wet ? WET_COST : (1 + (grade / EASY) ** 2) * (grade > STEEPEST ? NO_OTHER : 1)
  return long * climb * (grid.road[to] ? ROAD_COST : grid.beside[to] ? BESIDE_COST : 1)
}

/** The cheapest way from one square to another (A*), or null where there is none. */
function way(grid: Grid, from: number, to: number): number[] | null {
  const { n } = grid
  const best = new Float64Array(n * n).fill(Infinity)
  const before = new Int32Array(n * n).fill(-1)
  const open = heapOf()
  const left = (i: number) => Math.hypot((i % n) - (to % n), Math.floor(i / n) - Math.floor(to / n)) * grid.cell * ROAD_COST
  best[from] = 0
  open.push(left(from), from)
  while (open.size) {
    const [, at] = open.pop()
    if (at === to) break
    const [x, z] = [at % n, Math.floor(at / n)]
    for (const [dx, dz] of AROUND) {
      const [a, b] = [x + dx, z + dz]
      const next = b * n + a
      if (a < 0 || b < 0 || a >= n || b >= n || (!grid.passable[next] && next !== to)) continue
      const step = cost(grid, at, next, dx && dz ? Math.SQRT2 : 1)
      if (best[at]! + step >= best[next]!) continue
      best[next] = best[at]! + step
      before[next] = at
      open.push(best[next]! + left(next), next)
    }
  }
  if (best[to] === Infinity) return null
  const out = [to]
  for (let i = to; i !== from; i = before[i]!) out.push(before[i]!)
  return out.reverse()
}

/** The stretches of a way that no road takes yet, each from the road it leaves to the road it meets. */
function fresh(grid: Grid, path: readonly number[]): number[][] {
  const { n, road, beside } = grid
  const out: number[][] = []
  for (let i = 0; i < path.length; i++) {
    if (road[path[i]!]) continue
    let end = i
    while (end < path.length && !road[path[end]!]) end++
    out.push(path.slice(Math.max(0, i - 1), end + 1))
    i = end
  }
  for (const at of path) {
    road[at] = 1
    for (const [dx, dz] of AROUND) {
      const next = at + dx + dz * n
      if (next >= 0 && next < n * n) beside[next] = 1
    }
  }
  return out.filter((run) => run.length > 1)
}

/** The corners of a way cut twice (Chaikin), its ends kept. */
function smoothed(places: Place[]): Place[] {
  let out = places
  // The squares make stairs of a slanting way: each place is first drawn towards the two beside it.
  for (let pass = 0; pass < EVENED; pass++) out = out.map((p, i): Place => {
    const [a, b] = [out[i - 1], out[i + 1]]
    return a && b ? [(a[0] + 2 * p[0] + b[0]) / 4, (a[1] + 2 * p[1] + b[1]) / 4] : p
  })
  for (let pass = 0; pass < 2 && out.length > 2; pass++) {
    const cut: Place[] = [out[0]!]
    for (let i = 0; i < out.length - 1; i++) {
      const [[ax, az], [bx, bz]] = [out[i]!, out[i + 1]!]
      cut.push([ax * 0.75 + bx * 0.25, az * 0.75 + bz * 0.25], [ax * 0.25 + bx * 0.75, az * 0.25 + bz * 0.75])
    }
    cut.push(out[out.length - 1]!)
    out = cut
  }
  return out
}

/** Which pairs of places a road joins: each place to the nearest that is joined already (Prim), the shortest first. */
function treeOf(places: readonly Place[]): [Place, Place][] {
  const out: [Place, Place][] = []
  const rest = places.slice(1)
  const done = places.slice(0, 1)
  while (rest.length) {
    let [best, a, b] = [Infinity, 0, 0]
    done.forEach((p, i) => rest.forEach((q, j) => {
      const far = Math.hypot(p[0] - q[0], p[1] - q[1])
      if (far < best) [best, a, b] = [far, i, j]
    }))
    out.push([done[a]!, rest[b]!])
    done.push(rest.splice(b, 1)[0]!)
  }
  return out
}

/** The streets of the villages: a tree from the middle of each out to places spread evenly over it (a sunflower). */
const lanesOf = ({ villages, metre }: LabRouteSpec) => villages.flatMap(({ x, z, r }, k) => {
  const ends = Math.max(FEWEST, Math.min(MOST_LANES, Math.round((r / metre / BLOCK) ** 2)))
  return treeOf([[x, z], ...Array.from({ length: ends }, (_v, i): Place => {
    const [turn, far] = [k + i * GOLDEN, r * LANE_FAR * Math.sqrt((i + 0.5) / ends)]
    return [x + Math.cos(turn) * far, z + Math.sin(turn) * far]
  })])
})

/** A street ends on the town's own ground, where no road is laid: its road starts from the first open ground further out that way. */
function outOf(blocked: LabRouteSpec['blocked'], [x, z]: Place): Place {
  let far = 1
  while (far < OUT_MOST && blocked(x * far, z * far)) far += OUT_STEP
  return [x * far, z * far]
}

/** Where a town's roads go out of the picture: the two lowest ways out, as a valley runs, that are not one and the same. */
function exitsOf({ ends, heightAt, blocked }: LabRouteSpec): Place[] {
  if (!ends.length) return []
  const far = EXIT_FAR * Math.max(...ends.map(([x, z]) => Math.hypot(x, z)))
  const ways = Array.from({ length: EXIT_WAYS }, (_v, i) => {
    const turn = (i / EXIT_WAYS) * Math.PI * 2
    const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
    return { i, at: [x, z] as const, high: blocked(x, z) ? Infinity : heightAt(x, z) }
  }).sort((a, b) => a.high - b.high)
  const first = ways[0]!
  const second = ways.find((w) => Math.min(Math.abs(w.i - first.i), EXIT_WAYS - Math.abs(w.i - first.i)) >= APART_WAYS)
  return [first, second].flatMap((w) => (w && w.high < Infinity ? [w.at] : []))
}

export function routesOf(spec: LabRouteSpec): number[][] {
  const starts = spec.ends.map((end) => outOf(spec.blocked, end))
  const places: Place[] = [...spec.villages.map((v): Place => [v.x, v.z]), ...starts, ...exitsOf(spec)]
  const pairs = [...treeOf(places), ...(spec.lanes ? lanesOf(spec) : [])]
  if (!pairs.length) return []
  const half = MARGIN * Math.max(...pairs.flat().map(([x, z]) => Math.max(Math.abs(x), Math.abs(z))), 1)
  const grid = gridOf(spec, half)
  // From each street's end out to where its road begins.
  const lines: number[][] = spec.ends.map(([x, z], i) => [x, z, ...starts[i]!])
  for (const [a, b] of pairs) {
    const path = way(grid, squareAt(grid, a), squareAt(grid, b))
    if (!path) continue
    for (const run of fresh(grid, path)) {
      const at = run.map((i): Place => [(i % grid.n) * grid.cell - grid.half, Math.floor(i / grid.n) * grid.cell - grid.half])
      lines.push(smoothed(at).flat())
    }
  }
  return lines
}
