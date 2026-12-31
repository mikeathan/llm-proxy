import { VectorTile, type VectorTileFeature } from '@mapbox/vector-tile'
import { PbfReader } from 'pbf'
import type { GeoPoint, MapTile } from '../../types/places'
import type { CityLand, HeightTile, LandTile } from '../../types/lab/city'
import { across, squaresOf } from './cityTiles'

// The country round a real city (ADR-0211): a camera sees kilometres past its square, and what was made up there looked it. The same map at a coarser zoom says
// what each place is, out to 8 km, and the map's heights say how the ground lies. Both become plain grids of numbers: no name and no position goes on.

export const LAND = { open: 0, water: 1, wood: 2, park: 3, built: 4, farm: 5, road: 6, works: 7 } as const
export const LAND_HALF = 8000
/** 25 m to a cell. */
const CELLS = 640
const HEIGHTS = 129
const LAND_ZOOM = 12
const HEIGHT_ZOOM = 11
export const landSquares = (at: GeoPoint): MapTile[] => squaresOf(at, LAND_ZOOM, LAND_HALF)
export const heightSquares = (at: GeoPoint): MapTile[] => squaresOf(at, HEIGHT_ZOOM, LAND_HALF)

/** How wide what the map draws as a line is, in metres. */
const WAYS: Readonly<Record<string, number>> = { motorway: 30, trunk: 24, primary: 18, secondary: 14, runway: 45 }
const STREETS = new Set(['minor', 'tertiary', 'secondary', 'primary', 'service'])
const RIVERS: Readonly<Record<string, number>> = { river: 30, canal: 16, stream: 6 }
const GROUNDS: Readonly<Record<string, number>> = {
  residential: LAND.built, commercial: LAND.built, retail: LAND.built, school: LAND.built, university: LAND.built, college: LAND.built, hospital: LAND.built,
  industrial: LAND.works, railway: LAND.works, quarry: LAND.works, military: LAND.works,
  cemetery: LAND.park, pitch: LAND.park, playground: LAND.park, track: LAND.park, zoo: LAND.park, stadium: LAND.park,
  wood: LAND.wood, farmland: LAND.farm, grass: LAND.park, wetland: LAND.park,
}
/** Streets thick enough in a window this many cells round make a built-up place, where the map names no houses; a lane across fields does not. */
const AROUND = 4
const DENSE = 0.2

type Point = readonly [number, number]

/** Fills the rings of one feature, holes and all, with a kind. */
export function fill(grid: Uint8Array, n: number, rings: readonly (readonly Point[])[], kind: number): void {
  let [low, high] = [n, 0]
  for (const ring of rings) for (const [, y] of ring) { low = Math.min(low, y); high = Math.max(high, y) }
  for (let j = Math.max(0, Math.floor(low)); j <= Math.min(n - 1, high); j++) {
    const at = j + 0.5
    const cuts: number[] = []
    for (const ring of rings) for (let i = 0, k = ring.length - 1; i < ring.length; k = i, i++) {
      const [a, b] = [ring[k]!, ring[i]!]
      if ((a[1] <= at) !== (b[1] <= at)) cuts.push(a[0] + ((at - a[1]) / (b[1] - a[1])) * (b[0] - a[0]))
    }
    cuts.sort((a, b) => a - b)
    for (let c = 0; c + 1 < cuts.length; c += 2) {
      const [from, to] = [Math.max(0, Math.round(cuts[c]!)), Math.min(n, Math.round(cuts[c + 1]!))]
      if (to > from) grid.fill(kind, j * n + from, j * n + to)
    }
  }
}

/** Draws a line so many cells wide. */
function stroke(grid: Uint8Array, n: number, line: readonly Point[], wide: number, kind: number): void {
  for (let i = 1; i < line.length; i++) {
    const [a, b] = [line[i - 1]!, line[i]!]
    const steps = Math.max(1, Math.ceil(Math.hypot(b[0] - a[0], b[1] - a[1]) * 2))
    for (let s = 0; s <= steps; s++) {
      const [x, y] = [a[0] + ((b[0] - a[0]) * s) / steps, a[1] + ((b[1] - a[1]) * s) / steps]
      for (let dy = 0; dy < wide; dy++) for (let dx = 0; dx < wide; dx++) {
        const [px, py] = [Math.floor(x - (wide - 1) / 2) + dx, Math.floor(y - (wide - 1) / 2) + dy]
        if (px >= 0 && py >= 0 && px < n && py < n) grid[py * n + px] = kind
      }
    }
  }
}

/** Makes open ground built where the streets on it are thick. */
function buildUp(kinds: Uint8Array, streets: Uint8Array, n: number): void {
  // A sum table, so that each window costs four reads.
  const sums = new Uint32Array((n + 1) * (n + 1))
  for (let j = 0; j < n; j++) for (let i = 0; i < n; i++) sums[(j + 1) * (n + 1) + i + 1] = streets[j * n + i]! + sums[j * (n + 1) + i + 1]! + sums[(j + 1) * (n + 1) + i]! - sums[j * (n + 1) + i]!
  for (let j = 0; j < n; j++) for (let i = 0; i < n; i++) {
    const at = j * n + i
    if (kinds[at] !== LAND.open && kinds[at] !== LAND.farm) continue
    const [x0, x1, y0, y1] = [Math.max(0, i - AROUND), Math.min(n, i + AROUND + 1), Math.max(0, j - AROUND), Math.min(n, j + AROUND + 1)]
    const some = sums[y1 * (n + 1) + x1]! - sums[y0 * (n + 1) + x1]! - sums[y1 * (n + 1) + x0]! + sums[y0 * (n + 1) + x0]!
    if (some / ((x1 - x0) * (y1 - y0)) > DENSE) kinds[at] = LAND.built
  }
}

export function landOfMap(at: GeoPoint, tiles: readonly LandTile[], rise: Float32Array | null): CityLand {
  const n = CELLS
  const kinds = new Uint8Array(n * n)
  const streets = new Uint8Array(n * n)
  const cell = (LAND_HALF * 2) / n
  const grounds: [Point[][], number][] = []
  const waters: Point[][][] = []
  const rivers: [Point[], number][] = []
  const ways: [Point[], number][] = []
  for (const { square, body } of tiles) {
    if (!body.length) continue
    const layers = new VectorTile(new PbfReader(body)).layers
    const middle = across(at, square.z)
    const world = 2 ** square.z
    const left = ((((square.x - middle.x) % world) + world * 1.5) % world) - world / 2
    const cells = (f: VectorTileFeature): Point[][] => f.loadGeometry().map((ring) => ring.map((p): Point => [
      ((left + p.x / f.extent) * middle.metres + LAND_HALF) / cell,
      ((square.y + p.y / f.extent - middle.y) * middle.metres + LAND_HALF) / cell,
    ]))
    const each = (name: string, take: (f: VectorTileFeature, kind: string) => void) => {
      const layer = layers[name]
      for (let i = 0; layer && i < layer.length; i++) { const f = layer.feature(i); take(f, String(f.properties.class)) }
    }
    for (const name of ['landuse', 'landcover']) each(name, (f, kind) => { if (f.type === 3 && GROUNDS[kind] !== undefined) grounds.push([cells(f), GROUNDS[kind]!]) })
    each('water', (f) => { if (f.type === 3 && f.properties.brunnel !== 'tunnel') waters.push(cells(f)) })
    each('waterway', (f, kind) => { if (f.type === 2 && RIVERS[kind] && f.properties.brunnel !== 'tunnel') for (const line of cells(f)) rivers.push([line, RIVERS[kind]!]) })
    for (const name of ['transportation', 'aeroway']) each(name, (f, kind) => {
      if (f.type !== 2 || f.properties.brunnel === 'tunnel') return
      for (const line of cells(f)) {
        if (STREETS.has(kind)) stroke(streets, n, line, 1, 1)
        if (WAYS[kind]) ways.push([line, WAYS[kind]!])
      }
    })
  }
  // What covers little is laid over what covers much: towns first, then fields and grass, then woods.
  const order: number[] = [LAND.built, LAND.works, LAND.farm, LAND.park, LAND.wood]
  grounds.sort((a, b) => order.indexOf(a[1]) - order.indexOf(b[1]))
  for (const [rings, kind] of grounds) fill(kinds, n, rings, kind)
  buildUp(kinds, streets, n)
  for (const rings of waters) fill(kinds, n, rings, LAND.water)
  for (const [line, metres] of rivers) stroke(kinds, n, line, Math.max(1, Math.round(metres / cell)), LAND.water)
  for (const [line, metres] of ways) stroke(kinds, n, line, Math.max(1, Math.round(metres / cell)), LAND.road)
  return { half: LAND_HALF, n, kinds, m: HEIGHTS, rise }
}

/** How high the ground lies round a place, in metres above the place itself; null without a square for the place. */
export function riseOfMap(at: GeoPoint, tiles: readonly HeightTile[]): Float32Array | null {
  const middle = across(at, HEIGHT_ZOOM)
  const read = (east: number, south: number): number | null => {
    const [x, y] = [middle.x + east / middle.metres, middle.y + south / middle.metres]
    const tile = tiles.find((t) => t.square.x === Math.floor(x) && t.square.y === Math.floor(y))
    if (!tile) return null
    const [i, j] = [(x - Math.floor(x)) * tile.side, (y - Math.floor(y)) * tile.side].map((v) => Math.min(tile.side - 1, Math.floor(v))) as [number, number]
    return tile.metres[j * tile.side + i]!
  }
  const base = read(0, 0)
  if (base === null) return null
  const out = new Float32Array(HEIGHTS * HEIGHTS)
  for (let j = 0; j < HEIGHTS; j++) for (let i = 0; i < HEIGHTS; i++) {
    const h = read((i / (HEIGHTS - 1) - 0.5) * 2 * LAND_HALF, (j / (HEIGHTS - 1) - 0.5) * 2 * LAND_HALF)
    out[j * HEIGHTS + i] = h === null ? 0 : h - base
  }
  return out
}
