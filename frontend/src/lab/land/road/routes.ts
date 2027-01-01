// Where the roads of a land go (ADR-0195): planned, and not ruled from one village to the next. Each takes the way that climbs least, goes round a hill, round
// water too wide to bridge and round what the page built, and along a road that is there already where that serves, so that together they are a network.

import type { LabPlace as Place, LabStreetEnd, LabRoadWays as Ways, LabRouteSpec } from '../../../types/lab/land'
import { CLIFF, SHORE, waysOf } from './ways'

/** A settlement has streets of its own out to every part of it: one end for each so many metres square, so many at the least and the most, so far out against
 * its size. And how far beyond the outermost place the picture reaches, against that place. */
const [BLOCK, FEWEST, MOST_LANES, LANE_FAR, MARGIN] = [130, 3, 28, 0.85, 1.15]
const GOLDEN = 2.39996
const EVENED = 4
/** In so many steps is a way brought back out of what the page built. */
const BACK = 8
/** A town's roads leave the picture both ways: so many times as far out as its streets end, the lowest ground of so many ways round, and so far apart. */
const [EXITS, EXIT_FAR, EXIT_WAYS, APART_WAYS] = [2, 3, 24, 7]
/** A street's end is taken out from the town by no more than so many times its own distance. */
const OUT_MOST = 1.5
/** So near a house no road goes on its way out of the town, so often that is looked at, and so far ahead how steep it is, in metres. */
const [HOUSE_ROOM, LOOKS, AHEAD] = [5, 4, 20]
/** How steep a road may leave a town, in metres a metre; and where all its streets end at slopes, any that is no cliff will do. */
const LEAVES = 0.2
/** Two places closer than this share of a square are one, and need no road between them. */
const SAME = 0.01
/** No road turns on a smaller circle than this, in metres, or its inner side would fold over itself. It is drawn out in so many goes at most, by places so many to the
 * circle's radius. */
const [TURNS, GOES, FINE] = [9, 400, 4]

/** From a place to the way it was planned on, by steps, until nothing is built there. */
function backTo(places: readonly Place[], [x, z]: Place, blocked: (x: number, z: number) => boolean): Place {
  let [best, bx, bz] = [Infinity, x, z]
  for (let i = 1; i < places.length; i++) {
    const [[ax, az], [cx, cz]] = [places[i - 1]!, places[i]!]
    const [wx, wz] = [cx - ax, cz - az]
    const t = Math.max(0, Math.min(1, ((x - ax) * wx + (z - az) * wz) / (wx * wx + wz * wz || 1)))
    const far = near([x, z], [ax + wx * t, az + wz * t])
    if (far < best) [best, bx, bz] = [far, ax + wx * t, az + wz * t]
  }
  for (let t = 1 / BACK; t < 1; t += 1 / BACK) if (!blocked(x + (bx - x) * t, z + (bz - z) * t)) return [x + (bx - x) * t, z + (bz - z) * t]
  return [bx, bz]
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

/** The same way with its tightest bends drawn out until a road can take them. Its ends are kept, and what is held, as where another road leaves it.
 * Where evening it out took it into what the page built, it is brought back towards the way it was planned on. */
function opened(places: Place[], radius: number, blocked: (x: number, z: number) => boolean, held: (p: Place) => boolean, planned?: readonly Place[]): Place[] {
  const step = radius / FINE
  const out: Place[] = places.slice(0, 1)
  for (let i = 1; i < places.length; i++) {
    const [[ax, az], [bx, bz]] = [places[i - 1]!, places[i]!]
    const many = Math.ceil(Math.hypot(bx - ax, bz - az) / step)
    for (let k = 1; k <= many; k++) out.push([ax + ((bx - ax) * k) / many, az + ((bz - az) * k) / many])
  }
  /** Whether the way bends too much at a place: a circle's arc of two steps stands off its chord by their square over twice its radius. */
  const tight = (i: number) => {
    const [a, p, b] = [out[i - 1]!, out[i]!, out[i + 1]!]
    const long = Math.hypot(b[0] - a[0], b[1] - a[1]) / 2
    const off = Math.hypot((a[0] + b[0]) / 2 - p[0], (a[1] + b[1]) / 2 - p[1])
    return off * 2 * radius > Math.max(long, step / 2) ** 2
  }
  let changed = false
  if (planned) for (let i = 1; i < out.length - 1; i++) if (blocked(...out[i]!)) {
    out[i] = backTo(planned, out[i]!, blocked)
    changed = true
  }
  for (let go = 0; go < GOES; go++) {
    const move = new Set<number>()
    for (let i = 1; i < out.length - 1; i++) if (tight(i)) for (let k = -2; k <= 2; k++) if (i + k > 0 && i + k < out.length - 1 && !held(out[i + k]!)) move.add(i + k)
    if (!move.size) break
    changed = true
    const to = [...move].map((i): [number, Place] => [i, [(out[i - 1]![0] + 2 * out[i]![0] + out[i + 1]![0]) / 4, (out[i - 1]![1] + 2 * out[i]![1] + out[i + 1]![1]) / 4]])
    // Never into what the page built.
    for (const [i, p] of to) if (!blocked(...p) || blocked(...out[i]!)) out[i] = p
  }
  return changed ? out : places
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

/** A street ends on the town's own ground, where no road is laid: its road starts from the first open ground further out that way. Null where there is none, or a
 * slope no road would leave by, water or a house before it: that street is a blind end. */
function outAlong({ blocked, built, heightAt, level, metre }: LabRouteSpec, [x, z]: LabStreetEnd, wayX: number, wayZ: number, steepest: number): Place | null {
  const [most, step] = [OUT_MOST * Math.hypot(x, z), LOOKS * metre]
  const at = (by: number, aside = 0): Place => [x + wayX * by - wayZ * aside * metre, z + wayZ * by + wayX * aside * metre]
  /** How steep it is over the next stretch, along the way and across it. */
  const steep = (by: number) => Math.max(...[-AHEAD, 0, AHEAD].map((aside) => Math.abs(heightAt(...at(by + AHEAD * metre, aside)) - heightAt(...at(by))))) / (AHEAD * metre)
  for (let by = 0; by < most; by += step) {
    if (by && built && [-HOUSE_ROOM, 0, HOUSE_ROOM].some((aside) => built(...at(by, aside)))) return null
    if (steep(by) > steepest) return null
    if (!blocked(...at(by))) return level !== null && heightAt(...at(by)) < level + SHORE * metre ? null : at(by)
  }
  return null
}

/** The streets a road leaves the town by, each with where it begins: straight on, or where that leads nowhere, away from the middle. */
export function leadsOf(spec: LabRouteSpec): { end: Place; at: Place }[] {
  const by = (steepest: number) => {
    const sides = new Set<string>()
    return spec.ends.flatMap((end) => {
      const [x, z, wayX, wayZ] = end
      const away = Math.hypot(x, z)
      const known = wayX !== undefined && wayZ !== undefined
      const side = Math.abs(x) > Math.abs(z) ? `x${Math.sign(x)}` : `z${Math.sign(z)}`
      // The middle of a town that the land itself goes round: its roads lead right there.
      if (!away) return spec.blocked(x, z) ? [] : [{ end: [x, z] as const, at: [x, z] as const }]
      if (known && sides.has(side)) return []
      const at = (known && wayX * x + wayZ * z > 0 ? outAlong(spec, end, wayX, wayZ, steepest) : null) ?? outAlong(spec, end, x / away, z / away, steepest)
      if (!at) return []
      if (known) sides.add(side)
      return [{ end: [x, z] as const, at }]
    })
  }
  const gentle = by(LEAVES)
  return gentle.length ? gentle : by(CLIFF)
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
function networkOf(ways: Ways, { metre, blocked }: LabRouteSpec) {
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
    const planned = run.map((i) => laid.get(i) ?? placeOf(i))
    const line = opened(smoothed(planned), TURNS * metre, blocked, () => false, planned)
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

/** Two roads that only go on from one another are one, and it bends where they met as roads do and not at a corner. Where three meet they stay as they are. */
function rounded(lines: readonly number[][], radius: number, blocked: (x: number, z: number) => boolean): number[][] {
  const keyOf = (x: number, z: number) => `${(x / radius).toFixed(4)}/${(z / radius).toFixed(4)}`
  const roads: (Place[] | null)[] = lines.map((line) => Array.from({ length: line.length / 2 }, (_v, i) => [line[2 * i]!, line[2 * i + 1]!] as const))
  const met = new Map<string, number>()
  const ends = new Map<string, number[]>()
  roads.forEach((road, r) => road!.forEach((p, i) => {
    const key = keyOf(...p)
    met.set(key, (met.get(key) ?? 0) + 1)
    if (i === 0 || i === road!.length - 1) ends.set(key, [...(ends.get(key) ?? []), r])
  }))
  const whole = new Set<number>()
  for (const [key, both] of ends) {
    const [r, other] = both
    if (both.length !== 2 || met.get(key) !== 2 || r === other) continue
    const [a, b] = [roads[r!]!, roads[other!]!]
    const first = keyOf(...a[a.length - 1]!) === key ? a : a.slice().reverse()
    const then = keyOf(...b[0]!) === key ? b : b.slice().reverse()
    roads[r!] = [...first, ...then.slice(1)]
    roads[other!] = null
    whole.add(r!)
    whole.delete(other!)
    for (const both of ends.values()) both.forEach((road, i) => { if (road === other) both[i] = r! })
    met.set(key, 1)
  }
  return roads.flatMap((road, r) => (road ? [(whole.has(r) ? opened(road, radius, blocked, (p) => (met.get(keyOf(...p)) ?? 0) > 1) : road).flat()] : []))
}

export function routesOf(spec: LabRouteSpec): number[][] {
  const leads = leadsOf(spec)
  const starts = leads.map(({ at }) => at)
  const exits = starts.length ? exitsOf(spec) : []
  const places: Place[] = [...spec.villages.map((v): Place => [v.x, v.z]), ...starts]
  const lanes = spec.lanes ? lanesOf(spec) : []
  if (places.length + exits.length < 2 && !lanes.length) return []
  const half = MARGIN * Math.max(...[...places, ...lanes.flat(), ...exits.map((e) => e.at)].map(([x, z]) => Math.max(Math.abs(x), Math.abs(z))), 1)
  const { lines, join, joinAll } = networkOf(waysOf(spec, half), spec)
  // From each street's end out to where its road begins.
  for (const { end, at } of leads) if (near(end, at) > 0) lines.push([...end, ...at])
  joinAll(places)
  if (exits.length) leave(exits, starts, join)
  for (const [a, b] of lanes) join(a, b)
  return rounded(lines, TURNS * spec.metre, spec.blocked)
}
