import type { CityRoad } from '../../types/lab/city'

// The ways through the parks of an invented city. Every park had the same two straight ones from corner to corner, and a town seen from above was strewn with
// crosses (the owner, 2027-01-02). People walk round a park, or through it from one street to the next by a bend, and only some are laid out round a middle. Which
// one a park has goes by where it lies, so that a city is the same each time and nothing else in it moves.

type Point = readonly [number, number]
/** In metres: how wide a way is, how far from the edge the one round a park runs, and how far apart the places are that it is drawn through. */
const [WIDE, INSET, STEP] = [2.4, 7, 5]
/** A park whose shorter side is under the first of these has no way at all, and under the second only one through it. */
const [SMALL, NARROW] = [22, 42]
/** How far a way through swings to each side, as a share of its length, and how wide the round place in the middle is, as a share of the shorter side. */
const [SWINGS, ROUND] = [0.14, 0.17]

const mix = (a: Point, b: Point, t: number): Point => [a[0] + (b[0] - a[0]) * t, a[1] + (b[1] - a[1]) * t]
const long = (a: Point, b: Point) => Math.hypot(b[0] - a[0], b[1] - a[1])
/** 0 to 1, the same each time for a place. */
const chance = (x: number, z: number, k: number) => { const v = Math.sin(x * 12.9898 + z * 78.233 + k * 37.719) * 43758.5453; return v - Math.floor(v) }
const wayOf = (points: readonly Point[]): CityRoad => ({ width: WIDE, line: points.flat() })

/** A bent way from one place to another, which leaves and arrives straight. */
function bent(from: Point, to: Point, swing: number): CityRoad {
  const far = long(from, to)
  const [nx, nz] = [-(to[1] - from[1]) / (far || 1), (to[0] - from[0]) / (far || 1)]
  const steps = Math.max(2, Math.ceil(far / STEP))
  return wayOf(Array.from({ length: steps + 1 }, (_v, i) => {
    const t = i / steps
    const off = swing * far * Math.sin(t * Math.PI * 2) * Math.sin(t * Math.PI)
    const [x, z] = mix(from, to, t)
    return [x + nx * off, z + nz * off] as const
  }))
}

/** A closed way by the edge, its corners cut round. */
function roundEdge(corners: readonly Point[], middle: Point, short: number): CityRoad {
  const inner = corners.map((c) => mix(c, middle, Math.min(0.4, (INSET * 1.4) / (short / 2))))
  const points = inner.flatMap((c, k) => {
    const [before, after] = [inner[(k + 3) % 4]!, inner[(k + 1) % 4]!]
    const [a, b] = [mix(c, before, 0.25), mix(c, after, 0.25)]
    return [0, 0.25, 0.5, 0.75, 1].map((t) => mix(mix(a, c, t), mix(c, b, t), t))
  })
  return wayOf([...points, points[0]!])
}

const ringAt = ([x, z]: Point, r: number): CityRoad => wayOf(Array.from({ length: 19 }, (_v, i) => [x + r * Math.cos((i / 18) * Math.PI * 2), z + r * Math.sin((i / 18) * Math.PI * 2)] as const))

/** The ways through each park that has four corners; the map's own parks have others. */
export function pathsOf(green: readonly number[][][]): CityRoad[] {
  return green.flatMap(([ring]) => {
    if (ring?.length !== 8) return []
    const corners = [0, 1, 2, 3].map((k): Point => [ring[2 * k]!, ring[2 * k + 1]!])
    const sides = corners.map((c, k) => mix(c, corners[(k + 1) % 4]!, 0.35 + 0.3 * chance(c[0], c[1], k)))
    const middle = mix(mix(corners[0]!, corners[2]!, 0.5), mix(corners[1]!, corners[3]!, 0.5), 0.5)
    const [a, b] = [long(mix(corners[0]!, corners[1]!, 0.5), mix(corners[2]!, corners[3]!, 0.5)), long(mix(corners[1]!, corners[2]!, 0.5), mix(corners[3]!, corners[0]!, 0.5))]
    const short = Math.min(a, b)
    if (short < SMALL) return []
    const luck = (k: number) => chance(middle[0], middle[1], k)
    const swing = SWINGS * (luck(5) < 0.5 ? -1 : 1) * (0.5 + luck(6))
    // From one long side over to the other: the way people take who only cross it.
    const k = a < b ? 0 : 1
    const through = bent(sides[k]!, sides[k + 2]!, swing)
    if (short < NARROW || luck(7) < 0.3) return [through]
    if (luck(7) < 0.75) return [roundEdge(corners, middle, short), through]
    const r = short * ROUND
    const from = (side: Point) => mix(middle, side, r / (long(middle, side) || 1))
    return [ringAt(middle, r), ...sides.filter((_s, i) => i !== Math.floor(luck(8) * 8)).map((side) => bent(side, from(side), swing * 0.6))]
  })
}
