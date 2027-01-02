import { VectorTile, type VectorTileFeature } from '@mapbox/vector-tile'
import { PbfReader } from 'pbf'
import type { GeoPoint, MapTile } from '../../types/places'
import type { CityPart, CityPlan } from '../../types/lab/city'
import { homesOf } from './cityHomes'
import { wingsOf } from '../../lab/city/homes/wings'

// A real place as a plan of plain numbers (ADR-0192), from the tiles that draw the map of Around me: outlines, heights, streets, water and parks round a point,
// in metres. No name, number or position goes on. The tiles are another server's, so all of it is bounded and what cannot be read is left out.

const ZOOM = 14
const HALF = 750
/** A river does not end where the city does: its water is read so far round the point, from coarser squares, which are few. */
const WIDE_ZOOM = 12
const WIDE = 3500
const EQUATOR = 40075016.7
/** Near the poles a square of the map is small; so many are more than any city needs. */
const MOST_TILES = 16
const MOST_PARTS = 5000
const MOST_CORNERS = 60_000
const MOST_LINES = 6000
/** The map writes this height where none is known. */
const UNKNOWN = 5
const STOREY = 3.2
const TALLEST = 1000
/** How far a tile shows its neighbours' ground, in its own units of 4096, less a little. A shape that reaches so far was cut there. */
const RIM = 60 / 4096
const LOW = 12
/** No street that comes near goes on further than this in one tile. */
const FARTHEST = 5000
const SMALL = 320
const STREAMS: Readonly<Record<string, number>> = { river: 24, canal: 12, stream: 4 }
const ROADS: Readonly<Record<string, number>> = { motorway: 22, trunk: 18, primary: 16, secondary: 13, tertiary: 11, minor: 8, service: 4 }

/** A street that goes one way only is so much narrower than one of its class that goes both, and no narrower than this, in metres: under it a street has no pavement
 * (lab/city.ts) and is no main one (lab/city/ends.ts). */
const ONE_WAY = { share: 0.6, least: 8 }
/** How wide a street of the map is, in metres; nothing where it is none. */
export function widthOf({ properties: { class: kind, oneway } }: VectorTileFeature): number {
  const whole = ROADS[String(kind)] ?? 0
  return whole && oneway ? Math.min(whole, Math.max(ONE_WAY.least, whole * ONE_WAY.share)) : whole
}
/** A corner this near the line from the one before it to the next is none, in metres: the map has many along a straight wall. */
const STRAIGHT = 0.25

/** How wide the ways on foot and on rails are, in metres, and how many lines of them are read: they never take the place of a street or of water. */
const ON_FOOT: Readonly<Record<string, number>> = { footway: 2, cycleway: 2.4, pedestrian: 5, steps: 2.2, path: 1.6, bridleway: 2, corridor: 0 }
const [TRACK, RAIL, MOST_WAYS] = [3, 3.4, 4000]

type Point = readonly [number, number]
const clamp = (v: number, a: number, b: number) => Math.max(a, Math.min(b, v))

export const across = (at: GeoPoint, zoom = ZOOM) => {
  const n = 2 ** zoom
  return { x: ((at.lon + 180) / 360) * n, y: ((1 - Math.asinh(Math.tan((at.lat * Math.PI) / 180)) / Math.PI) / 2) * n, metres: (EQUATOR * Math.cos((at.lat * Math.PI) / 180)) / n }
}

export function squaresOf(at: GeoPoint, zoom: number, reach: number): MapTile[] {
  const { x, y, metres } = across(at, zoom)
  const r = reach / metres
  const n = 2 ** zoom
  const out: MapTile[] = []
  for (let j = Math.max(0, Math.floor(y - r)); j <= Math.min(n - 1, y + r); j++) for (let i = Math.floor(x - r); i <= x + r; i++) out.push({ z: zoom, x: (i + n) % n, y: j })
  return out.slice(0, MOST_TILES)
}
/** The squares of the map that hold the city round a point. */
export const mapSquares = (at: GeoPoint): MapTile[] => squaresOf(at, ZOOM, HALF)
/** The squares that hold the water round it, further out than the city. */
export const waterSquares = (at: GeoPoint): MapTile[] => squaresOf(at, WIDE_ZOOM, WIDE)

export const areaOf = (ring: readonly number[]): number => {
  let sum = 0
  for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) sum += ring[j]! * ring[i + 1]! - ring[i]! * ring[j + 1]!
  return sum / 2
}

/** Cuts a ring off at the sides of a square from 0 to 1. */
function cut(ring: Point[]): Point[] {
  let out = ring
  for (const [k, side, keep] of [[0, 0, 1], [0, 1, -1], [1, 0, 1], [1, 1, -1]] as const) {
    const from = out
    out = []
    from.forEach((p, i) => {
      const q = from[(i + 1) % from.length]!
      const [pin, qin] = [(p[k] - side) * keep >= 0, (q[k] - side) * keep >= 0]
      if (pin) out.push(p)
      if (pin === qin) return
      const t = (side - p[k]) / (q[k] - p[k])
      out.push([p[0] + (q[0] - p[0]) * t, p[1] + (q[1] - p[1]) * t])
    })
  }
  return out
}

/** The rings of a feature with 0 to 1 across its tile, without the point that closes each. */
function ringsOf(f: VectorTileFeature): Point[][] {
  return f.loadGeometry().map((ring) => {
    const points = ring.map((p): Point => [p.x / f.extent, p.y / f.extent])
    const [first, last] = [points[0], points[points.length - 1]]
    if (first && last && points.length > 1 && first[0] === last[0] && first[1] === last[1]) points.pop()
    return points
  }).filter((ring) => ring.length > 1)
}

const colourOf = (v: unknown) => (typeof v === 'string' && /^#[0-9a-f]{6}$/i.test(v) ? parseInt(v.slice(1), 16) : -1)
const numberOf = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) ? v : 0)
/** The same number from 0 to 1 for the same place each time, so a city opened again is the same city. */
const chance = (x: number, z: number) => {
  const v = Math.sin(x * 12.9898 + z * 78.233) * 43758.5453
  return v - Math.floor(v)
}

export function planOf(at: GeoPoint, tiles: readonly { square: MapTile; body: Uint8Array }[]): CityPlan {
  const plan: CityPlan = { half: HALF, parts: [], roads: [], water: [], green: [], woods: [], streams: [], bare: { walks: [], trails: [], rails: [], sand: [], rock: [], wild: [] } }
  let corners = 0
  let [lines, ways] = [0, 0]
  const bare = plan.bare!
  /** Where the map says that people live. */
  const lived: number[][][] = []
  const near = (line: readonly number[]) => line.some((_v, i) => i % 2 === 0 && Math.abs(line[i]!) < HALF && Math.abs(line[i + 1]!) < HALF)

  for (const { square, body } of tiles) {
    if (!body.length) continue
    const layers = new VectorTile(new PbfReader(body)).layers
    const middle = across(at, square.z)
    const n = 2 ** square.z
    const wide = square.z < ZOOM
    const left = ((((square.x - middle.x) % n) + n * 1.5) % n) - n / 2
    const metres = (ring: readonly Point[]) => ring.flatMap(([x, y]) => [Math.round((left + x) * middle.metres * 10) / 10, Math.round((square.y + y - middle.y) * middle.metres * 10) / 10])
    const each = (name: string, take: (f: VectorTileFeature) => void) => {
      const layer = layers[name]
      // A coarse square is read for its water alone.
      for (let i = 0; layer && i < layer.length && (!wide || name === 'water'); i++) take(layer.feature(i))
    }
    /** A building over the edge of a tile is in both. It is taken from the one its middle lies in, or, when it was cut, from each its own piece. */
    const own = (rings: Point[][]): Point[][] => {
      const all = rings[0]!.flat()
      if (all.every((v) => v >= 0 && v <= 1)) return rings
      if (all.some((v) => v < -RIM || v > 1 + RIM)) return rings.map(cut).filter((ring) => ring.length > 2)
      const mid = (k: 0 | 1) => { const v = rings[0]!.map((p) => p[k]); return (Math.min(...v) + Math.max(...v)) / 2 }
      return mid(0) >= 0 && mid(0) < 1 && mid(1) >= 0 && mid(1) < 1 ? rings : []
    }
    each('building', (f) => {
      if (f.type !== 3 || f.properties.hide_3d) return
      let turn = 0
      const solids: Point[][][] = []
      for (const ring of ringsOf(f)) {
        const way = Math.sign(areaOf(ring.flat()))
        if (!way || ring.length < 3) continue
        turn ||= way
        if (way === turn) solids.push([ring])
        else solids[solids.length - 1]?.push(ring)
      }
      const [height, base, color] = [numberOf(f.properties.render_height), clamp(numberOf(f.properties.render_min_height), 0, TALLEST), colourOf(f.properties.colour)]
      for (const solid of solids) {
        const rings = own(solid).map(metres)
        const size = rings.reduce((sum, r) => sum + r.length / 2, 0)
        if (!rings.length || !near(rings[0]!) || plan.parts.length >= MOST_PARTS || corners + size > MOST_CORNERS) continue
        corners += size
        plan.parts.push({ rings, base, height: height === UNKNOWN && !base ? 0 : clamp(height, base + 1, TALLEST), color })
      }
    })
    /** A way on foot or on rails, by what the map calls it. */
    const way = (f: VectorTileFeature) => {
      const [kind, sub] = [String(f.properties.class), String(f.properties.subclass)]
      const width = kind === 'rail' ? RAIL : kind === 'track' ? TRACK : kind === 'path' ? ON_FOOT[sub] ?? ON_FOOT.path! : 0
      if (f.type !== 2 || !width || f.properties.brunnel === 'tunnel') return
      const into = kind === 'rail' ? bare.rails : kind === 'track' || sub === 'path' || sub === 'bridleway' || f.properties.surface === 'unpaved' ? bare.trails : bare.walks
      for (const line of ringsOf(f).map(metres)) if (near(line) && line.every((v) => Math.abs(v) < FARTHEST) && ways++ < MOST_WAYS) into.push({ width, line })
    }
    each('transportation', (f) => {
      way(f)
      const width = widthOf(f)
      if (f.type !== 2 || !width || f.properties.brunnel === 'tunnel') return
      for (const line of ringsOf(f).map(metres)) if (near(line) && line.every((v) => Math.abs(v) < FARTHEST) && lines++ < MOST_LINES) plan.roads.push({ width, line })
    })
    const flat = (into: number[][][]) => (f: VectorTileFeature) => {
      const rings = f.type === 3 ? ringsOf(f).map(cut).filter((r) => r.length > 2) : []
      if (rings.length && lines++ < MOST_LINES) into.push(rings.map(metres))
    }
    each('water', (f) => { if (f.properties.brunnel !== 'tunnel') flat(plan.water)(f) })
    each('park', flat(plan.green))
    each('landuse', (f) => { if (f.properties.class === 'residential') flat(lived)(f) })
    each('landcover', (f) => {
      if (['grass', 'wood'].includes(String(f.properties.class))) {
        const before = plan.green.length
        flat(plan.green)(f)
        bare.wild.push(...plan.green.slice(before))
      }
      if (f.properties.class === 'wood') flat(plan.woods!)(f)
      if (f.properties.class === 'sand') flat(bare.sand)(f)
      if (f.properties.class === 'rock') flat(bare.rock)(f)
    })
    // A stream is a line on the map and no area; a river that has its area is not drawn twice to any harm.
    each('waterway', (f) => {
      const width = STREAMS[String(f.properties.class)]
      if (f.type !== 2 || !width || f.properties.brunnel === 'tunnel') return
      for (const line of ringsOf(f).map(metres)) if (near(line) && line.every((v) => Math.abs(v) < FARTHEST) && lines++ < MOST_LINES) plan.streams!.push({ width, line })
    })
  }
  guessHeights(plan.parts)
  plan.parts.push(...homesOf(plan, lived))
  return plan
}

/** An outline without the points that only lie along its walls. */
function cornersOf(outline: readonly number[]): number[] {
  let ring = [...outline]
  for (let i = 0; i < ring.length && ring.length > 8;) {
    const n = ring.length
    const [ax, az, bx, bz] = [ring[(i + n - 2) % n]!, ring[(i + n - 1) % n]!, ring[(i + 2) % n]!, ring[(i + 3) % n]!]
    const off = Math.abs((ring[i]! - ax) * (bz - az) - (ring[i + 1]! - az) * (bx - ax)) / (Math.hypot(bx - ax, bz - az) || 1)
    if (off < STRAIGHT) { ring = ring.filter((_v, k) => k !== i && k !== i + 1); i = 0 } else i += 2
  }
  return ring
}

/** Where the map knows no height a building is given one like those of its city, or that of a house where the map knows hardly any. */
function guessHeights(parts: CityPart[]): void {
  const known = parts.filter((p) => p.height && !p.base).map((p) => p.height).sort((a, b) => a - b)
  const usual = known.length > parts.length / 10 ? Math.min(20, known[Math.floor(known.length / 2)]!) : 0
  for (const p of parts) {
    const outline = p.rings[0]!
    const area = Math.abs(areaOf(outline))
    if (!p.height) {
      const luck = chance(outline[0]!, outline[1]!)
      if (area < 30) p.height = STOREY
      else if (usual) p.height = usual * (0.7 + 0.6 * luck)
      else p.height = area < 200 ? 6 + 2.5 * luck : 7 + 5 * luck
    }
    if (p.base || p.rings.length > 1 || p.height > LOW || area <= 25 || area >= SMALL) continue
    const corners = cornersOf(outline)
    // A house of several wings has a ridge over each; one of another form keeps its flat roof.
    if (corners.length === 8 || wingsOf(corners).length) { p.rings = [corners]; p.pitched = true }
  }
}
