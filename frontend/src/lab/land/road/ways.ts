// The picture of a land that its roads are planned on (routes.ts), and the cheapest way over it from one place to another.

import { heapOf } from '../../sky/hollows'
import type { LabPlace as Place, LabRoadWays, LabRouteSpec } from '../../../types/lab/land'

/** Squares along each side of the picture of the land that the ways are sought on. */
const GRID = 192
/** A road that climbs so steeply costs twice as much as a level one, and one that climbs steeper than the second is taken only where there is no other way. */
const [EASY, STEEPEST, NO_OTHER] = [0.07, 0.32, 40]
/** Steeper than this, as height over way, is a cliff, and no road climbs it at all. */
export const CLIFF = 0.6
/** The widest water a road is taken over, in metres, and what going over it costs against land. */
const [BRIDGED, WET_COST] = [100, 12]
/** Where so few squares or fewer span the widest water, they are too coarse to tell its width by: it is measured at the shore, so many times over that width. */
const [COARSE, SOUNDINGS] = [4, 10]
/** What a road that is there already costs against open land, and the ground right beside one: a way joins a road or keeps clear of it, or the two would run
 * side by side and cross each other. */
const [ROAD_COST, BESIDE_COST] = [0.4, 2.2]
/** Water less deep than this under the land is taken for water, in metres. */
export const SHORE = 0.3
const AROUND = [[1, 0], [-1, 0], [0, 1], [0, -1], [1, 1], [1, -1], [-1, 1], [-1, -1]] as const

/** Which water is too wide for a bridge, by squares: what lies further than so many squares from land. */
function tooWide(n: number, wet: Uint8Array, reach: number): Uint8Array {
  const wide = Uint8Array.from(wet)
  let edge: number[] = []
  for (let i = 0; i < n * n; i++) if (!wet[i]) edge.push(i)
  for (let step = 0; step < reach && edge.length; step++) {
    const next: number[] = []
    for (const i of edge) for (const j of [i % n > 0 ? i - 1 : -1, i % n < n - 1 ? i + 1 : -1, i - n, i + n]) {
      if (j < 0 || j >= wide.length || !wide[j]) continue
      wide[j] = 0
      next.push(j)
    }
    edge = next
  }
  return wide
}

export function waysOf({ metre, level, heightAt, blocked }: LabRouteSpec, half: number): LabRoadWays {
  const n = GRID
  const cell = (2 * half) / (n - 1)
  const height = new Float32Array(n * n)
  const wet = new Uint8Array(n * n)
  const [road, beside] = [new Uint8Array(n * n), new Uint8Array(n * n)]
  const placeOf = (i: number): Place => [(i % n) * cell - half, Math.floor(i / n) * cell - half]
  const under = (y: number) => level !== null && y < level + SHORE * metre
  for (let i = 0; i < n * n; i++) {
    const [x, z] = placeOf(i)
    height[i] = heightAt(x, z)
    wet[i] = under(height[i]!) ? 1 : 0
  }

  const widest = BRIDGED * metre
  const coarse = cell * COARSE > widest
  /** Whether the water at a place is narrow in one direction or another. */
  function narrowAt(i: number): boolean {
    const [x, z] = placeOf(i)
    const step = widest / SOUNDINGS
    return [[1, 0], [0, 1], [Math.SQRT1_2, Math.SQRT1_2], [Math.SQRT1_2, -Math.SQRT1_2]].some(([dx, dz]) => {
      let wide = 0
      for (const side of [1, -1]) for (let far = step; wide <= SOUNDINGS && under(heightAt(x + dx! * far * side, z + dz! * far * side)); far += step) wide++
      return wide < SOUNDINGS
    })
  }
  const wide = level === null ? wet : tooWide(n, wet, Math.max(1, Math.floor(widest / 2 / cell)))
  /** Whether a road may go over each square: 0 where nobody has asked yet, 1 where it may, 2 where not. Few squares of a land are ever asked for. */
  const open = new Uint8Array(n * n)
  function passable(i: number): boolean {
    if (!open[i]) {
      const [x, z] = placeOf(i)
      const h = cell / 2
      // Between the places too, or a wall thinner than a square is stepped over.
      const shut = (level !== null && wide[i]) || blocked(x, z) || blocked(x + h, z) || blocked(x, z + h) || blocked(x + h, z + h) || (coarse && wet[i] && !narrowAt(i))
      open[i] = shut ? 2 : 1
    }
    return open[i] === 1
  }

  /** What one step of a way costs. */
  function cost(from: number, to: number, far: number): number {
    const long = far * cell
    const share = road[to] ? ROAD_COST : beside[to] ? BESIDE_COST : 1
    // A bridge goes from bank to bank, whatever the bed under it does.
    if (wet[from] || wet[to]) return long * WET_COST * share
    const grade = Math.abs(height[to]! - height[from]!) / long
    if (grade > CLIFF) return Infinity
    return long * (1 + (grade / EASY) ** 2) * (grade > STEEPEST ? NO_OTHER : 1) * share
  }

  // Kept from one search to the next: which search wrote a square says whether what it holds is this one's.
  const best = new Float64Array(n * n)
  const before = new Int32Array(n * n)
  const [seen, done] = [new Uint32Array(n * n), new Uint32Array(n * n)]
  const heap = heapOf()
  let search = 0
  /** Without a road nothing costs less than level ground, and the search goes straighter for it. */
  let cheapest = 1

  return {
    cell, road, placeOf,
    squareAt([x, z]: Place) {
      const at = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + half) / cell)))
      return at(z) * n + at(x)
    },
    pave(at: number) {
      road[at] = 1
      cheapest = ROAD_COST
      for (const [dx, dz] of AROUND) {
        const next = at + dx + dz * n
        if (next >= 0 && next < n * n) beside[next] = 1
      }
    },
    // A*.
    way(from: number, to: number): number[] | null {
      search++
      heap.clear()
      const [toX, toZ] = [to % n, Math.floor(to / n)]
      const left = (x: number, z: number) => Math.sqrt((x - toX) ** 2 + (z - toZ) ** 2) * cell * cheapest
      best[from] = 0
      seen[from] = search
      heap.push(left(from % n, Math.floor(from / n)), from)
      while (heap.size) {
        const at = heap.pop()
        if (at === to) break
        if (done[at] === search) continue
        done[at] = search
        const [x, z, here] = [at % n, Math.floor(at / n), best[at]!]
        for (let k = 0; k < AROUND.length; k++) {
          const [a, b] = [x + AROUND[k]![0], z + AROUND[k]![1]]
          if (a < 0 || b < 0 || a >= n || b >= n) continue
          const next = b * n + a
          if (done[next] === search || (next !== to && !passable(next))) continue
          // Aslant only where nothing stands on either side, or the way cuts the corner of what is built there.
          if (k > 3 && next !== to && at !== from && !(passable(z * n + a) && passable(b * n + x))) continue
          const sum = here + cost(at, next, k < 4 ? 1 : Math.SQRT2)
          if (sum === Infinity || (seen[next] === search && sum >= best[next]!)) continue
          best[next] = sum
          before[next] = at
          seen[next] = search
          heap.push(sum + left(a, b), next)
        }
      }
      if (seen[to] !== search) return null
      const out = [to]
      for (let i = to; i !== from; i = before[i]!) out.push(before[i]!)
      return out.reverse()
    },
    reached(square: number) {
      const [x, z] = [square % n, Math.floor(square / n)]
      return seen[square] === search || AROUND.some(([dx, dz]) => x + dx >= 0 && z + dz >= 0 && x + dx < n && z + dz < n && seen[square + dx + dz * n] === search)
    },
  }
}
