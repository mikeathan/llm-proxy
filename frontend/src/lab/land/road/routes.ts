// Where the roads of a land go (ADR-0195): planned, and not ruled from one village to the next. Each takes the way that climbs least, goes round a hill, round
// water too wide to bridge and round what the page built, and along a road that is there already where that serves, so that together they are a network.

import type { LabRouteSpec } from '../../../types/lab/land'
import { SHORE, waysOf } from './ways'
import type { Place, Ways } from './ways'

/** A settlement has streets of its own out to every part of it: one end for each so many metres square, so many at the least and the most, so far out against
 * its size. And how far beyond the outermost place the picture reaches, against that place. */
const [BLOCK, FEWEST, MOST_LANES, LANE_FAR, MARGIN] = [130, 3, 28, 0.85, 1.15]
const GOLDEN = 2.39996
const EVENED = 4
/** A town's roads leave the picture both ways: so many times as far out as its streets end, the lowest ground of so many ways round, and so far apart. */
const [EXITS, EXIT_FAR, EXIT_WAYS, APART_WAYS] = [2, 3, 24, 7]
/** A street's end is taken out from the middle by so much at a time, in times its own distance, and by no more than so many times. */
const [OUT_STEP, OUT_MOST] = [0.05, 2.5]
/** Two places closer than this share of a square are one, and need no road between them. */
const SAME = 0.01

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

/** Where a town's roads may go out of the picture: the ways out by how low their ground is, as a valley runs. None is built on, and none lies under water. */
function exitsOf({ ends, metre, level, heightAt, blocked }: LabRouteSpec): { i: number; at: Place }[] {
  const far = EXIT_FAR * Math.max(...ends.map(([x, z]) => Math.hypot(x, z)))
  return Array.from({ length: EXIT_WAYS }, (_v, i) => {
    const turn = (i / EXIT_WAYS) * Math.PI * 2
    const at = [Math.cos(turn) * far, Math.sin(turn) * far] as const
    return { i, at, high: heightAt(...at) }
  }).filter(({ at, high }) => !(level !== null && high < level + SHORE * metre) && !blocked(...at)).sort((a, b) => a.high - b.high)
}

const near = ([ax, az]: Place, [bx, bz]: Place) => (ax - bx) ** 2 + (az - bz) ** 2

/** Lays roads on the picture of the land, one after another, each from where it leaves those before it. */
function networkOf(ways: Ways) {
  const { cell, road, squareAt, placeOf } = ways
  const lines: number[][] = []
  /** Where the road over a square runs through it: another leaves it there, not from the middle of the square. */
  const laid = new Map<number, Place>()
  const joined = new Set<string>()
  /** A place that is a road's end: the road runs up to it, or to the road that is in its square already. */
  function arrive(place: Place) {
    const key = place.join()
    if (joined.has(key)) return
    joined.add(key)
    const [square, runs] = [squareAt(place), laid.get(squareAt(place))]
    if (!runs) laid.set(square, place)
    else if (near(place, runs) > (SAME * cell) ** 2) lines.push([...place, ...runs])
  }
  /** One stretch of new road, both its ends on what is there already. */
  function lay(run: readonly number[]) {
    const line = smoothed(run.map((i) => laid.get(i) ?? placeOf(i)))
    lines.push(line.flat())
    let k = 0
    for (const square of run) {
      if (laid.has(square)) continue
      const middle = placeOf(square)
      // The line goes the way its squares do: the nearest place on it is never far behind that of the square before.
      let [best, at] = [Infinity, k]
      for (let j = k; j < line.length; j++) {
        const far = near(line[j]!, middle)
        if (far < best) [best, at] = [far, j]
        else if (far > best + (2 * cell) ** 2) break
      }
      k = at
      laid.set(square, line[at]!)
    }
  }
  /** Joins two places; false where no way leads from one to the other. */
  function join(a: Place, b: Place): boolean {
    const path = ways.way(squareAt(a), squareAt(b))
    if (!path) return false
    arrive(a)
    arrive(b)
    // The stretches that no road takes yet, each from the road it leaves to the road it meets.
    const taken = path.map((square, i) => i === 0 || i === path.length - 1 || !!road[square])
    let from = 0
    for (let i = 1; i < path.length; i++) {
      if (!taken[i]) continue
      if (i > from + 1 || !road[path[i]!] || !road[path[from]!]) lay(path.slice(from, i + 1))
      from = i
    }
    for (const square of path) ways.pave(square)
    return true
  }
  /** Joins all of these that can be joined: where one lies cut off, those that can be reached from one another are joined without it. */
  function joinAll(places: readonly Place[]) {
    for (const [a, b] of treeOf(places)) {
      if (join(a, b)) continue
      const [here, beyond]: [Place[], Place[]] = [[], []]
      for (const p of places) (p === a || (p !== b && ways.reached(squareAt(p))) ? here : beyond).push(p)
      joinAll(here)
      joinAll(beyond)
      return
    }
  }
  return { lines, join, joinAll }
}

/** Takes a town's roads out of the picture both ways, by the lowest ground that can be reached. */
function leave(exits: ReturnType<typeof exitsOf>, starts: readonly Place[], join: (a: Place, b: Place) => boolean) {
  const gone: number[] = []
  for (const { i, at } of exits) {
    if (gone.some((other) => Math.min(Math.abs(i - other), EXIT_WAYS - Math.abs(i - other)) < APART_WAYS)) continue
    const nearest = starts.reduce((a, b) => (near(b, at) < near(a, at) ? b : a))
    if (join(nearest, at) && gone.push(i) === EXITS) return
  }
}

export function routesOf(spec: LabRouteSpec): number[][] {
  const starts = spec.ends.map((end) => outOf(spec.blocked, end))
  const exits = starts.length ? exitsOf(spec) : []
  const places: Place[] = [...spec.villages.map((v): Place => [v.x, v.z]), ...starts]
  const lanes = spec.lanes ? lanesOf(spec) : []
  if (places.length + exits.length < 2 && !lanes.length) return []
  const half = MARGIN * Math.max(...[...places, ...lanes.flat(), ...exits.map((e) => e.at)].map(([x, z]) => Math.max(Math.abs(x), Math.abs(z))), 1)
  const { lines, join, joinAll } = networkOf(waysOf(spec, half))
  // From each street's end out to where its road begins.
  spec.ends.forEach(([x, z], i) => { if (near([x, z], starts[i]!) > 0) lines.push([x, z, ...starts[i]!]) })
  joinAll(places)
  if (exits.length) leave(exits, starts, join)
  for (const [a, b] of lanes) join(a, b)
  return lines
}
