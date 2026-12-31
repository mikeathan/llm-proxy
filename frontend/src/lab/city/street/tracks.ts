import type { CityRoad } from '../../../types/lab/city'
import type { CityCrossing, CityTrack } from '../../../types/lab/cityStreet'
import { gridOf } from '../shapes'

// The ways the cars of a city drive (ADR-0217): along the right side of a street to its end, round there and back along the other, so that a track has no end
// at which a car would vanish. Streets that go on in one another are one. Where two streets meet is a crossing, which only the cars of one of them are in.

/** Streets whose ends are so near, in metres, whose widths differ by no more than this, and which go on about straight are one street. */
const [TOUCH, ALIKE, STRAIGHT] = [1.5, 4, 0.7]
/** A turn at the end of a street has so many corners. */
const ROUND = 10
/** A corner of an offset line goes out no more than so many times the offset. */
const MITRE = 1.8
/** How often along a track it is noted which crossing a place is in, in metres. */
export const NOTED = 2
/** A crossing reaches so far beyond the streets that meet, in metres. */
const BEYOND = 2
/** A square of the net by which legs are found, in metres. */
const NET = 60

type Leg = readonly [lane: number, ax: number, az: number, bx: number, bz: number, half: number]

/** Joins streets that go on in one another; each comes back with its narrowest width. */
export function joinedRoads(roads: readonly CityRoad[]): CityRoad[] {
  const left = roads.filter((r) => r.line.length >= 4).map((r) => ({ width: r.width, line: [...r.line] }))
  const closed = (l: number[]) => Math.hypot(l[0]! - l[l.length - 2]!, l[1]! - l[l.length - 1]!) < TOUCH
  const turned = (l: number[]) => Array.from({ length: l.length / 2 }, (_v, i) => [l[l.length - 2 - 2 * i]!, l[l.length - 1 - 2 * i]!]).flat()
  const way = (ax: number, az: number, bx: number, bz: number) => { const far = Math.hypot(bx - ax, bz - az) || 1; return [(bx - ax) / far, (bz - az) / far] as const }
  const done: CityRoad[] = []
  // By where they end, so that each street is not held against each other.
  const ends = new Map<string, typeof left>()
  const key = (x: number, z: number) => `${Math.round(x / TOUCH)}/${Math.round(z / TOUCH)}`
  for (const r of left) for (const at of new Set([key(r.line[0]!, r.line[1]!), key(r.line[r.line.length - 2]!, r.line[r.line.length - 1]!)])) ends.set(at, [...(ends.get(at) ?? []), r])
  const used = new Set<(typeof left)[number]>()
  for (const road of left) {
    if (used.has(road)) continue
    used.add(road)
    for (let side = 0; side < 2; side++) {
      for (;;) {
        const l = road.line
        if (closed(l)) break
        const n = l.length
        const out = way(l[n - 4]!, l[n - 3]!, l[n - 2]!, l[n - 1]!)
        let found: { r: (typeof left)[number]; line: number[]; along: number } | null = null
        for (const r of ends.get(key(l[n - 2]!, l[n - 1]!)) ?? []) {
          if (used.has(r) || Math.abs(r.width - road.width) > ALIKE || closed(r.line)) continue
          for (const line of [r.line, turned(r.line)]) {
            if (Math.hypot(line[0]! - l[n - 2]!, line[1]! - l[n - 1]!) > TOUCH) continue
            const on = way(line[0]!, line[1]!, line[2]!, line[3]!)
            const along = on[0] * out[0] + on[1] * out[1]
            if (along > (found?.along ?? STRAIGHT)) found = { r, line, along }
          }
        }
        if (!found) break
        used.add(found.r)
        road.line = [...l, ...found.line.slice(2)]
        road.width = Math.min(road.width, found.r.width)
      }
      road.line = turned(road.line)
    }
    done.push(road)
  }
  return done
}

/** A line beside another, `off` to its right; with `ring` its end joins its beginning. */
function beside(line: readonly number[], off: number, ring: boolean): number[] {
  const n = line.length / 2
  const at = (i: number) => [line[2 * i]!, line[2 * i + 1]!] as const
  const normal = (i: number, j: number) => { const [a, b] = [at(i), at(j)]; const far = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1; return [-(b[1] - a[1]) / far, (b[0] - a[0]) / far] as const }
  return Array.from({ length: n }, (_v, i) => {
    const before = i ? normal(i - 1, i) : ring ? normal(n - 2, n - 1) : normal(0, 1)
    const after = i < n - 1 ? normal(i, i + 1) : ring ? normal(0, 1) : before
    const [x, z] = [before[0] + after[0], before[1] + after[1]]
    const long = Math.hypot(x, z)
    if (long < 0.2) return [at(i)[0] + after[0] * off, at(i)[1] + after[1] * off]
    const out = Math.min(MITRE, 2 / long) * off
    return [at(i)[0] + (x / long) * out, at(i)[1] + (z / long) * out]
  }).flat()
}
const turned = (l: readonly number[]) => Array.from({ length: l.length / 2 }, (_v, i) => [l[l.length - 2 - 2 * i]!, l[l.length - 1 - 2 * i]!]).flat()
/** A line without so much of each of its ends, or null where less than `least` is left. */
function shorter(line: readonly number[], by: number, least: number): number[] | null {
  const cut = (l: number[]): number[] | null => {
    let left = by
    while (l.length >= 4) {
      const long = Math.hypot(l[2]! - l[0]!, l[3]! - l[1]!)
      if (long > left) return [l[0]! + ((l[2]! - l[0]!) * left) / long, l[1]! + ((l[3]! - l[1]!) * left) / long, ...l.slice(2)]
      left -= long
      l = l.slice(2)
    }
    return null
  }
  const once = cut([...line])
  const both = once && cut(turned(once))
  if (!both) return null
  let long = 0
  for (let i = 0; i + 3 < both.length; i += 2) long += Math.hypot(both[i + 2]! - both[i]!, both[i + 3]! - both[i + 1]!)
  return long >= least ? turned(both) : null
}

function trackOf(points: number[], lane: number): CityTrack {
  const line = Math.hypot(points[0]! - points[points.length - 2]!, points[1]! - points[points.length - 1]!) > 1e-3 ? [...points, points[0]!, points[1]!] : points
  const ends = [0]
  for (let i = 0; i + 3 < line.length; i += 2) ends.push(ends[ends.length - 1]! + Math.hypot(line[i + 2]! - line[i]!, line[i + 3]! - line[i + 1]!))
  const long = ends[ends.length - 1]!
  return {
    lane, long, crossing: new Int32Array(Math.ceil(long / NOTED) + 1).fill(-1),
    at(s, into) {
      const to = ((s % long) + long) % long
      let [low, high] = [0, ends.length - 2]
      while (low < high) { const middle = (low + high + 1) >> 1; if (ends[middle]! <= to) low = middle; else high = middle - 1 }
      const t = (to - ends[low]!) / (ends[low + 1]! - ends[low]! || 1)
      into.x = line[2 * low]! + (line[2 * low + 2]! - line[2 * low]!) * t
      into.z = line[2 * low + 1]! + (line[2 * low + 3]! - line[2 * low + 1]!) * t
      return into
    },
  }
}

/** Where two legs cross, or where the end of one lies on the other; null where they do not meet. */
function meets([, ax, az, bx, bz]: Leg, [, cx, cz, dx, dz, half]: Leg): { x: number; z: number; sharp: number } | null {
  const [ux, uz, vx, vz] = [bx - ax, bz - az, dx - cx, dz - cz]
  const [lu, lv] = [Math.hypot(ux, uz) || 1, Math.hypot(vx, vz) || 1]
  const cross = ux * vz - uz * vx
  const sharp = Math.max(0.5, Math.abs(cross) / (lu * lv))
  if (Math.abs(cross) > 1e-6 * lu * lv) {
    const t = ((cx - ax) * vz - (cz - az) * vx) / cross
    const w = ((cx - ax) * uz - (cz - az) * ux) / cross
    if (t >= 0 && t <= 1 && w >= 0 && w <= 1) return { x: ax + ux * t, z: az + uz * t, sharp }
  }
  for (const [x, z] of [[ax, az], [bx, bz]] as const) {
    const w = Math.max(0, Math.min(1, ((x - cx) * vx + (z - cz) * vz) / (lv * lv)))
    if (Math.hypot(x - cx - vx * w, z - cz - vz * w) < half + 1) return { x, z, sharp }
  }
  return null
}

/** The tracks of these streets, none shorter than `least` metres of street, and the crossings where they meet. */
export function tracksOf(roads: readonly CityRoad[], least: number): { tracks: CityTrack[]; crossings: CityCrossing[] } {
  const tracks: CityTrack[] = []
  const legs = gridOf<Leg>(NET)
  const all: Leg[] = []
  joinedRoads(roads).forEach(({ width, line }, lane) => {
    const off = width / 4
    if (Math.hypot(line[0]! - line[line.length - 2]!, line[1]! - line[line.length - 1]!) < TOUCH && line.length > 6) {
      for (const way of [line, turned(line)]) tracks.push(trackOf(beside(way, off, true), lane))
    } else {
      const middle = shorter(line, off, least)
      if (!middle) return
      const [there, back] = [beside(middle, off, false), beside(turned(middle), off, false)]
      /** From the end of one side round to where the other begins: to the left, as one turns who drives on the right. */
      const round = (from: number[], to: number[]) => {
        const [ax, az, bx, bz] = [from[from.length - 2]!, from[from.length - 1]!, to[0]!, to[1]!]
        const [cx, cz, turn] = [(ax + bx) / 2, (az + bz) / 2, Math.atan2(az - bz, ax - bx)]
        return Array.from({ length: ROUND - 1 }, (_v, i) => { const a = turn - ((i + 1) / ROUND) * Math.PI; return [cx + Math.cos(a) * off, cz + Math.sin(a) * off] }).flat()
      }
      tracks.push(trackOf([...there, ...round(there, back), ...back, ...round(back, there)], lane))
    }
    for (let i = 0; i + 3 < line.length; i += 2) {
      const leg: Leg = [lane, line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!, width / 2]
      all.push(leg)
      const m = width / 2 + 1
      legs.add(leg, [Math.min(leg[1], leg[3]) - m, Math.min(leg[2], leg[4]) - m, Math.max(leg[1], leg[3]) + m, Math.max(leg[2], leg[4]) + m])
    }
  })
  // Each place where two meet, and those that touch as one.
  const spots: { x: number; z: number; r: number }[] = []
  for (const a of all) {
    const near = new Set<Leg>()
    const long = Math.hypot(a[3] - a[1], a[4] - a[2])
    for (let k = 0; k <= Math.ceil(long / (NET / 4)); k++) { const t = Math.min(1, (k * (NET / 4)) / (long || 1)); legs.at(a[1] + (a[3] - a[1]) * t, a[2] + (a[4] - a[2]) * t).forEach((b) => near.add(b)) }
    for (const b of near) {
      if (b[0] === a[0]) continue
      const at = meets(a, b)
      if (at) spots.push({ x: at.x, z: at.z, r: (Math.max(a[5], b[5]) + BEYOND) / at.sharp })
    }
  }
  const crossings: CityCrossing[] = []
  const net = gridOf<number>(NET)
  const group = spots.map((_v, i) => i)
  const rootOf = (i: number): number => (group[i] === i ? i : (group[i] = rootOf(group[i]!)))
  const ring = ({ x, z, r }: { x: number; z: number; r: number }) => [x - r, z - r, x + r, z + r]
  spots.forEach((s, i) => net.add(i, ring(s)))
  spots.forEach((s, i) => { for (const [dx, dz] of [[0, 0], [1, 0], [-1, 0], [0, 1], [0, -1]] as const) for (const j of net.at(s.x + dx * s.r, s.z + dz * s.r)) { const o = spots[j]!; if (Math.hypot(o.x - s.x, o.z - s.z) < o.r + s.r) group[rootOf(i)] = rootOf(j) } })
  const number = new Map<number, number>()
  spots.forEach((_s, i) => { const root = rootOf(i); if (!number.has(root)) { number.set(root, crossings.length); crossings.push({ holder: -1, wants: -1, waiting: -1, inside: 0, since: 0 }) } })
  const spot = { x: 0, z: 0 }
  for (const track of tracks) for (let k = 0; k < track.crossing.length; k++) {
    track.at(k * NOTED, spot)
    for (const i of net.at(spot.x, spot.z)) { const o = spots[i]!; if (Math.hypot(o.x - spot.x, o.z - spot.z) < o.r) { track.crossing[k] = number.get(rootOf(i))!; break } }
  }
  return { tracks, crossings }
}
