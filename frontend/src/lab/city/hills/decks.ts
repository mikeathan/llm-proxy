import { BoxGeometry, type BufferGeometry, Euler, Matrix4, Quaternion, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { CityPlan, CityRoad } from '../../../types/lab/city'
import type { CityDecks } from '../../../types/lab/hills'
import { areasOf, gridOf } from '../shapes'

// The bridges of a real city (ADR-0229). Its water lies lower than its banks, so a street that crosses it goes from bank to bank in a straight line, and is held up.

/** How far apart a street is looked at, and how far onto its banks a bridge reaches, in metres. */
const [EACH, ONTO] = [3, 9]
/** How far beyond the street its bridge goes to each side: under the pavements. */
const BESIDE = 3.4
/** How thick a bridge is, how high and wide its walls are, and how far apart its piers stand, each so wide, in metres. */
const [THICK, WALL, BROAD, APART, PIER] = [1.3, 1.05, 0.35, 26, 2.2]
/** What is lower over the ground than this has no pier. */
const LOW = 2
/** Under the street that lies on it, in metres. */
const SUNK = 0.05

interface Span { ax: number; az: number; ay: number; bx: number; bz: number; by: number; half: number; over: boolean; road: number }

/** Streets that the map has in pieces which meet over the water, each pair as one: a piece that ends there has no bank to start from. */
function joined(roads: readonly CityRoad[], wet: (x: number, z: number) => boolean): CityRoad[] {
  const all = roads.map(({ width, line }) => ({ width, line: [...line] }))
  const endOf = (r: CityRoad, last: boolean): [number, number] => (last ? [r.line[r.line.length - 2]!, r.line[r.line.length - 1]!] : [r.line[0]!, r.line[1]!])
  const turned = (line: readonly number[]) => Array.from({ length: line.length }, (_v, i) => line[line.length - 2 - 2 * Math.floor(i / 2) + (i % 2)]!)
  for (let i = 0; i < all.length; i++) for (const last of [true, false]) for (let more = true; more;) {
    more = false
    const r = all[i]!
    const [x, z] = endOf(r, last)
    if (!wet(x, z)) break
    const k = all.findIndex((o, j) => j > i && [true, false].some((e) => { const [a, b] = endOf(o, e); return Math.hypot(a - x, b - z) < 1 }))
    if (k < 0) break
    const o = all[k]!
    const [a, b] = endOf(o, !last)
    const line = Math.hypot(a - x, b - z) < 1 ? o.line : turned(o.line)
    r.line = last ? [...r.line, ...line.slice(2)] : [...line.slice(0, -2), ...r.line]
    all.splice(k, 1)
    more = true
  }
  return all
}

export function decksOf({ roads, water }: Pick<CityPlan, 'roads' | 'water'>, riseAt: (x: number, z: number) => number): CityDecks {
  const wet = areasOf(water)
  const spans: Span[] = []
  for (const [road, { width, line }] of (water.length ? joined(roads, wet) : []).entries()) {
    const places: [number, number, number][] = []
    let long = 0
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
      const far = Math.hypot(bx - ax, bz - az)
      const parts = Math.max(1, Math.ceil(far / EACH))
      for (let p = i ? 1 : 0; p <= parts; p++) places.push([ax + ((bx - ax) * p) / parts, az + ((bz - az) * p) / parts, long + (far * p) / parts])
      long += far
    }
    const over = places.map(([x, z]) => wet(x, z))
    for (let i = 0; i < places.length; i++) {
      if (!over[i]) continue
      let [from, to] = [i, i]
      while (to + 1 < places.length && over[to + 1]) to++
      const [start, end] = [places[from]![2] - ONTO, places[to]![2] + ONTO]
      while (from > 0 && places[from]![2] > start) from--
      while (to + 1 < places.length && places[to]![2] < end) to++
      const [a, b] = [places[from]!, places[to]!]
      let [ya, yb] = [riseAt(a[0], a[1]), riseAt(b[0], b[1])]
      // One that the map ends over the water, such as a pier, goes out level.
      if (over[from]) ya = yb
      if (over[to]) yb = over[from] ? ya : riseAt(a[0], a[1])
      const yAt = (k: number) => ya + ((yb - ya) * (places[k]![2] - a[2])) / (b[2] - a[2] || 1)
      for (let k = from; k < to; k++) spans.push({ ax: places[k]![0], az: places[k]![1], ay: yAt(k), bx: places[k + 1]![0], bz: places[k + 1]![1], by: yAt(k + 1), half: width / 2 + BESIDE, over: over[k]! || over[k + 1]!, road })
      i = to
    }
  }
  const near = gridOf<Span>(20)
  for (const s of spans) near.add(s, [Math.min(s.ax, s.bx) - s.half, Math.min(s.az, s.bz) - s.half, Math.max(s.ax, s.bx) + s.half, Math.max(s.az, s.bz) + s.half])
  /** The highest way over a place, but for that of the street `own`. */
  const over = (x: number, z: number, own = -1) => {
    let top = -Infinity
    for (const { ax, az, ay, bx, bz, by, half, road } of near.at(x, z)) {
      if (road === own) continue
      const [dx, dz] = [bx - ax, bz - az]
      const t = Math.max(0, Math.min(1, ((x - ax) * dx + (z - az) * dz) / (dx * dx + dz * dz || 1)))
      if (Math.hypot(x - ax - dx * t, z - az - dz * t) <= half) top = Math.max(top, ay + (by - ay) * t)
    }
    return top
  }
  return {
    at: (x, z) => over(x, z),
    shape(groundAt) {
      const made: BufferGeometry[] = []
      const [m, q, one] = [new Matrix4(), new Quaternion(), new Vector3(1, 1, 1)]
      let since = APART / 2
      for (const { ax, az, ay, bx, bz, by, half, over: wet1, road } of spans) {
        const long = Math.hypot(bx - ax, by - ay, bz - az)
        if (!(long > 0)) continue
        const turn = Math.atan2(-(bz - az), bx - ax)
        q.setFromEuler(new Euler(0, turn, Math.asin((by - ay) / long), 'YXZ'))
        const put = (w: number, h: number, d: number, y: number, side: number) => made.push(new BoxGeometry(w, h, d).translate(0, y, side).applyMatrix4(m.compose(new Vector3((ax + bx) / 2, (ay + by) / 2, (az + bz) / 2), q, one)))
        put(long + 0.1, THICK, 2 * half, -THICK / 2 - SUNK, 0)
        // Streets side by side over the water are one bridge, with no wall between them.
        const beside = (s: number) => [((ax + bx) / 2) - ((bz - az) / long) * (half - BROAD) * s, ((az + bz) / 2) + ((bx - ax) / long) * (half - BROAD) * s] as const
        if (wet1) for (const s of [1, -1]) if (over(...beside(s), road) === -Infinity) put(long + 0.1, WALL, BROAD, WALL / 2, s * (half - BROAD / 2))
        since += long
        const ground = groundAt(ax, az)
        if (since < APART || ay - ground < LOW) continue
        since = 0
        const high = ay - THICK - ground + 1
        made.push(new BoxGeometry(PIER, high, 2 * half * 0.8).rotateY(turn).translate(ax, ground - 1 + high / 2, az))
      }
      return made.length ? mergeGeometries(made) : null
    },
  }
}
