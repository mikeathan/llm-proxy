import { BufferAttribute, type BufferGeometry, Color, DataTexture, LinearFilter, LinearMipmapLinearFilter, type Mesh, MeshStandardMaterial, type MeshStandardMaterialParameters, type Object3D, RepeatWrapping, RGBAFormat, SRGBColorSpace, type Texture, Vector3 } from 'three'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import { tiled } from './noise'
import type { LabPhoto, LabPhotos, LabSceneShares, LabSurface, LabSurfaceOptions } from '../../types/lab'

// Ready surfaces and parts for the shapes of an experiment (fx.surface, fx.box, fx.fit): what a wall, a plank or a hull looks like from near, worked out here,
// since the frame can load no picture. Each is one square that repeats without a seam, with its colour, its relief and how rough it is. Over what is worked out lies the
// grain of a photograph, once that has been read (grain.ts).

const SIDE = 256
/** How strongly the relief bends the light. */
const RELIEF = 2.5
const EDGE_SHARE = 0.06
const EDGE_STEPS = 3

/** A point of a surface: how light its colour is (1: as given), how high it stands from 0 to 1, how rough it is, and how far its colour goes to the second one. */
interface Point { light: number; high: number; rough: number; other?: number }
interface Kind { color: string; other: string; metal?: number; relief?: number; at: (u: number, v: number) => Point }

/** How deep the grain of a photograph is felt. */
const GRAIN_HIGH = 0.5
/** Whose grain a surface has; what is glazed, woven or made of metal keeps its own. */
const GRAIN: Partial<Record<LabSurface, LabPhoto>> = { brick: 'earth', concrete: 'earth', stone: 'stone', wood: 'wood', asphalt: 'asphalt', earth: 'earth' }

const clamp = (n: number) => Math.max(0, Math.min(1, n))
const smooth = (from: number, to: number, n: number) => { const t = clamp((n - from) / (to - from)); return t * t * (3 - 2 * t) }
/** A number from 0 to 1 that belongs to one cell. */
const chance = (a: number, b: number) => { const n = Math.sin(a * 127.1 + b * 311.7 + 7) * 43758.5453; return n - Math.floor(n) }
/** Blocks in rows: which one a point is in, and how far from its joint, from 0 in the joint to 1 on the block. Every other row may be shifted by half. */
function blocks(u: number, v: number, across: number, rows: number, joint: number, shifted = true) {
  const row = Math.floor(v * rows)
  const x = u * across + (shifted && row % 2 ? 0.5 : 0)
  const [fx, fy] = [x - Math.floor(x), v * rows - row]
  const inside = Math.min(Math.min(fx, 1 - fx) / across, Math.min(fy, 1 - fy) / rows)
  return { id: chance(Math.floor(x) % across, row), on: smooth(joint * 0.5, joint, inside), fx, fy }
}

const KINDS: Record<LabSurface, Kind> = {
  brick: { color: '#9c4f3a', other: '#b9b0a3', at: (u, v) => {
    const { id, on } = blocks(u, v, 4, 8, 0.012)
    const grain = tiled(u, v, 24, 3, 1)
    return { light: 0.72 + id * 0.36 + (grain - 0.5) * 0.35, high: on * (0.75 + grain * 0.25), rough: 0.9, other: 1 - on }
  } },
  concrete: { color: '#a3a29d', other: '#6f6e6a', at: (u, v) => {
    const [stain, grain, pits] = [tiled(u, v, 3, 5, 2), tiled(u, v, 40, 2, 3), smooth(0.7, 0.8, tiled(u, v, 26, 2, 4))]
    return { light: 0.94 + (grain - 0.5) * 0.18 - pits * 0.25, high: 0.6 + (grain - 0.5) * 0.25 - pits * 0.5, rough: 0.92, other: smooth(0.45, 0.8, stain) * 0.55 }
  } },
  stone: { color: '#8d8a83', other: '#4e4b46', relief: 1.4, at: (u, v) => {
    const { id, on } = blocks(u, v, 3, 5, 0.022)
    const rock = tiled(u, v, 9, 5, 5)
    return { light: 0.72 + id * 0.35 + (rock - 0.5) * 0.6, high: on * (0.45 + rock * 0.55), rough: 0.95, other: (1 - on) * 0.9 }
  } },
  wood: { color: '#a9713f', other: '#5b3517', at: (u, v) => {
    const { id, on } = blocks(u, v, 1, 5, 0.006, false)
    const bend = tiled(u, v, 4, 3, 6 + Math.floor(id * 9))
    const grain = 0.5 + 0.5 * Math.sin((v * 90 + bend * 14 + id * 20))
    const fibre = tiled(u, v, 48, 2, 7)
    return { light: 0.8 + id * 0.3 + (fibre - 0.5) * 0.15, high: on * (0.8 + grain * 0.12 + fibre * 0.08), rough: 0.62 + grain * 0.15, other: Math.max(1 - on, grain ** 3 * 0.5) }
  } },
  metal: { color: '#b4b8bd', other: '#7c8187', metal: 1, relief: 0.35, at: (u, v) => {
    // Brushed one way: fine lines along u, a little uneven on their length.
    const line = chance(Math.floor(v * SIDE), 3)
    const worn = tiled(u, v, 5, 4, 8)
    return { light: 0.92 + (line - 0.5) * 0.14, high: 0.5 + (line - 0.5) * 0.3, rough: 0.26 + line * 0.12 + worn * 0.16, other: smooth(0.55, 0.85, worn) * 0.4 }
  } },
  rust: { color: '#8b8d8c', other: '#8a4318', metal: 0.55, at: (u, v) => {
    const [spread, grain] = [tiled(u, v, 4, 6, 9), tiled(u, v, 36, 3, 10)]
    const eaten = smooth(0.42, 0.56, spread)
    return { light: 0.85 + (grain - 0.5) * 0.6 * eaten, high: 0.5 + eaten * (grain - 0.3) * 0.6, rough: 0.4 + eaten * 0.55, other: eaten }
  } },
  tiles: { color: '#dfe3e2', other: '#7d807d', relief: 0.8, at: (u, v) => {
    const { id, on } = blocks(u, v, 4, 4, 0.01, false)
    return { light: 0.94 + id * 0.1 + (tiled(u, v, 8, 3, 11) - 0.5) * 0.06, high: on, rough: 0.16 + (1 - on) * 0.7, other: 1 - on }
  } },
  panels: { color: '#c3c8cc', other: '#3b4046', metal: 0.6, at: (u, v) => {
    const { id, on, fx, fy } = blocks(u, v, 2, 3, 0.007)
    // Rivets along the edge of each plate.
    const [rx, ry] = [Math.abs(((fx * 8) % 1) - 0.5) / 8 / 2, Math.min(Math.abs(fy - 0.07), Math.abs(fy - 0.93)) / 3]
    const rivet = 1 - smooth(0.003, 0.006, Math.hypot(rx, ry))
    const dirt = tiled(u, v, 6, 5, 12)
    return { light: 0.84 + id * 0.2 + rivet * 0.08, high: on * 0.6 + rivet * 0.4, rough: 0.36 + dirt * 0.3, other: Math.max((1 - on) * 0.9, smooth(0.6, 0.9, dirt) * 0.3) }
  } },
  asphalt: { color: '#46474a', other: '#8b8a86', at: (u, v) => {
    const [stone, wear] = [tiled(u, v, 64, 2, 13), tiled(u, v, 4, 4, 14)]
    return { light: 0.8 + wear * 0.35 + (stone - 0.5) * 0.5, high: stone, rough: 0.94, other: smooth(0.68, 0.8, stone) * 0.45 }
  } },
  grass: { color: '#4f7a2e', other: '#9a9a4a', relief: 1.5, at: (u, v) => {
    const [blade, patch] = [tiled(u, v, 60, 3, 15), tiled(u, v, 4, 4, 16)]
    return { light: 0.45 + blade * 0.95, high: blade, rough: 0.97, other: smooth(0.5, 0.85, patch) * 0.55 }
  } },
  earth: { color: '#7a5a3c', other: '#4a3524', relief: 1.3, at: (u, v) => {
    const [clod, crumb, damp] = [tiled(u, v, 12, 4, 18), tiled(u, v, 48, 2, 19), tiled(u, v, 3, 4, 20)]
    return { light: 0.62 + clod * 0.5 + (crumb - 0.5) * 0.4, high: clod * 0.7 + crumb * 0.3, rough: 0.97, other: smooth(0.45, 0.8, damp) * 0.6 }
  } },
  fabric: { color: '#5a6f94', other: '#2d3850', at: (u, v) => {
    const [x, y] = [u * 32, v * 32]
    const over = (Math.floor(x) + Math.floor(y)) % 2 === 0
    const thread = Math.sin(((over ? y : x) % 1) * Math.PI)
    return { light: 0.75 + thread * 0.35 + (tiled(u, v, 30, 2, 17) - 0.5) * 0.15, high: thread * (over ? 1 : 0.8), rough: 0.96, other: (1 - thread) * 0.6 }
  } },
  marble: { color: '#e4e0d8', other: '#66636b', relief: 0.5, at: (u, v) => {
    // Veins: a wave across the square, bent out of true by noise. Its turns are whole numbers, so that it repeats without a seam.
    const bend = tiled(u, v, 3, 4, 19)
    const vein = (1 - Math.abs(Math.sin(Math.PI * (2 * u + v + bend * 1.6)))) ** 9
    const fine = (1 - Math.abs(Math.sin(Math.PI * (u - 3 * v + tiled(u, v, 4, 4, 20) * 2)))) ** 16
    return { light: 0.95 + (tiled(u, v, 3, 4, 21) - 0.5) * 0.22, high: 0.6 - vein * 0.12, rough: 0.14 + vein * 0.1, other: Math.min(1, vein * 0.85 + fine * 0.4) }
  } },
}
export const SURFACES = Object.keys(KINDS) as LabSurface[]
/** What a surface there is not looks like: a model also names what fx.world is made of, or a word of its own, and one word may not stop a whole scene. */
const UNKNOWN: LabSurface = 'concrete'
const known = (name: string): LabSurface | undefined => (name === 'cloth' ? 'fabric' : SURFACES.find((s) => s === name))

function picture(data: Uint8Array): DataTexture {
  const t = new DataTexture(data, SIDE, SIDE, RGBAFormat)
  t.wrapS = t.wrapT = RepeatWrapping
  t.magFilter = LinearFilter
  t.minFilter = LinearMipmapLinearFilter
  t.generateMipmaps = true
  t.anisotropy = 8
  t.needsUpdate = true
  return t
}
/** A wide flat ground on which one picture would be drawn out over more than the first, in metres, has it laid again and again, each so wide. */
const [DRAWN_OUT, LAID] = [14, 5]
/** How often the pictures of a ground repeat along its two sides, or null where they lie well as they are: only for a sheet that lies flat, with one picture over all of it. */
export function laidOn(shape: BufferGeometry, scale: Vector3, metre: number): readonly [number, number] | null {
  const uv = shape.attributes.uv
  if (!uv || uv.count > 70_000) return null
  if (!shape.boundingBox) shape.computeBoundingBox()
  const size = shape.boundingBox!.getSize(new Vector3()).multiply(scale).divideScalar(metre)
  const sides = [size.x, size.y, size.z].sort((a, b) => b - a) as [number, number, number]
  // A sheet may have hills in it, which its page has made.
  if (sides[0] < DRAWN_OUT || sides[2] > (shape.type === 'PlaneGeometry' ? 0.7 : 0.1) * sides[1]) return null
  let [u, v] = [0, 0]
  for (let i = 0; i < uv.count; i++) { u = Math.max(u, uv.getX(i)); v = Math.max(v, uv.getY(i)) }
  if (u > 1.001 || v > 1.001) return null
  // A plane has its u along x, and its v along y, or along z once it has been laid down.
  const along = (long: number) => Math.max(1, Math.round(long / LAID))
  return [along(size.x), along(Math.max(size.y, size.z))]
}

const byte = (n: number) => clamp(n) * 255

type Maps = Required<Pick<MeshStandardMaterialParameters, 'map' | 'normalMap' | 'roughnessMap'>>
/** All of a kind that its colours do not change: its relief, its shine, and for each point how light it is and how far it goes to the second colour. */
interface Form { light: Float64Array; other: Float64Array; normalMap: DataTexture; roughnessMap: DataTexture; /** Calls when the grain of its photograph has been laid on it, if that is still to come. */ later(then: () => void): void }
const forms = new Map<string, Form>()
/** Which way each point of a relief faces, written into its picture. */
function slope(slopes: Uint8Array, high: Float32Array, strength: number): void {
  for (let y = 0; y < SIDE; y++) {
    const row = y * SIDE
    const above = ((y + SIDE - 1) % SIDE) * SIDE
    const below = ((y + 1) % SIDE) * SIDE
    for (let x = 0; x < SIDE; x++) {
      const nx = (high[row + ((x + SIDE - 1) % SIDE)]! - high[row + ((x + 1) % SIDE)]!) * strength
      const ny = (high[above + x]! - high[below + x]!) * strength
      const long = Math.hypot(nx, ny, 1)
      const at = (row + x) * 4
      slopes[at] = byte((nx / long) * 0.5 + 0.5)
      slopes[at + 1] = byte((ny / long) * 0.5 + 0.5)
      slopes[at + 2] = byte((1 / long) * 0.5 + 0.5)
      slopes[at + 3] = 255
    }
  }
}
// These loops run for every point before a scene is seen, so nothing is made in them: no lists and no functions.
function formOf(kind: Kind, name: string): Form {
  const held = forms.get(name)
  if (held) return held
  const [slopes, rough] = [new Uint8Array(SIDE * SIDE * 4), new Uint8Array(SIDE * SIDE * 4)]
  const [light, other, high] = [new Float64Array(SIDE * SIDE), new Float64Array(SIDE * SIDE), new Float32Array(SIDE * SIDE)]
  for (let i = 0; i < high.length; i++) {
    const p = kind.at(((i % SIDE) + 0.5) / SIDE, (Math.floor(i / SIDE) + 0.5) / SIDE)
    light[i] = p.light
    other[i] = clamp(p.other ?? 0)
    high[i] = p.high
    rough[i * 4] = rough[i * 4 + 2] = rough[i * 4 + 3] = 255
    rough[i * 4 + 1] = byte(p.rough)
  }
  const strength = RELIEF * (kind.relief ?? 1)
  slope(slopes, high, strength)
  const [normalMap, roughnessMap] = [picture(slopes), picture(rough)]
  const photo = GRAIN[name as LabSurface]
  const photos = photo && (globalThis as { labPhotos?: LabPhotos }).labPhotos
  let waiting = false
  if (photo && photos) {
    waiting = true
    photos.when(photo, (grain) => {
      waiting = false
      for (let i = 0; i < high.length; i++) {
        light[i]! *= grain[i]!
        high[i]! += (grain[i]! - 1) * GRAIN_HIGH
      }
      slope(slopes, high, strength)
      normalMap.needsUpdate = true
    })
  }
  const later = (then: () => void) => { if (waiting) photos!.when(photo!, then) }
  const form = { light, other, normalMap, roughnessMap, later }
  forms.set(name, form)
  return form
}

const made = new Map<string, Maps>()
function mapsOf(kind: Kind, name: string, color: string, other: string): Maps {
  const key = [name, color, other].join()
  const held = made.get(key)
  if (held) return held
  const form = formOf(kind, name)
  // Mixed as they are written, not as light: that is how the picture holds them.
  const [a, b] = [color, other].map((c) => new Color(c).getRGB({ r: 0, g: 0, b: 0 }, SRGBColorSpace)) as [{ r: number; g: number; b: number }, { r: number; g: number; b: number }]
  const colours = new Uint8Array(SIDE * SIDE * 4)
  const paint = () => {
    for (let i = 0; i < form.light.length; i++) {
      const t = form.other[i]!
      const light = form.light[i]!
      colours[i * 4] = byte((a.r + (b.r - a.r) * t) * light)
      colours[i * 4 + 1] = byte((a.g + (b.g - a.g) * t) * light)
      colours[i * 4 + 2] = byte((a.b + (b.b - a.b) * t) * light)
      colours[i * 4 + 3] = 255
    }
  }
  paint()
  const map = picture(colours)
  map.colorSpace = SRGBColorSpace
  form.later(() => { paint(); map.needsUpdate = true })
  const maps: Maps = { map, normalMap: form.normalMap, roughnessMap: form.roughnessMap }
  made.set(key, maps)
  return maps
}

/** A material that looks like brick, wood, metal and so on; a name there is not gets a plain one in its one colour. Its pictures are made once for each kind and colour; the material is the caller's own to change. */
export function surface(asked: LabSurface, options: LabSurfaceOptions = {}): MeshStandardMaterial {
  const found = known(asked)
  const name = found ?? UNKNOWN
  const kind = KINDS[name]
  const { color = kind.color, color2 = found ? kind.other : color, repeat = 1, ...more } = options
  const plain = (c: LabSurfaceOptions['color']) => `#${new Color(c).getHexString()}`
  let maps = mapsOf(kind, name, plain(color), plain(color2))
  if (repeat !== 1) {
    // The pictures themselves stay shared; how often they repeat is this material's own.
    const own = (t: Texture | null) => { const c = t!.clone(); c.repeat.set(repeat, repeat); return c }
    const mine = { map: own(maps.map), normalMap: own(maps.normalMap), roughnessMap: own(maps.roughnessMap) }
    // A copy is not told when what it was copied from is painted again.
    formOf(kind, name).later(() => { for (const t of Object.values(mine)) t.needsUpdate = true })
    maps = mine
  }
  const material = new MeshStandardMaterial({ ...maps, metalness: kind.metal ?? 0, roughness: 1, ...more })
  // Its colour without the picture (lowPoly.ts).
  material.userData.plain = new Color(color)
  if (options.repeat === undefined) {
    // Known only when it is first drawn: what it lies on, and how large that is.
    material.onBeforeRender = (_gl, scene, _camera, shape, on) => {
      material.onBeforeRender = () => {}
      const { metre, land } = scene.userData as LabSceneShares
      const laid = (by: BufferGeometry, one: Object3D) => laidOn(by, one.getWorldScale(new Vector3()), metre ?? land?.metre ?? 1)
      if (!laid(shape, on)) return
      // A wall of the same material would be covered in crumbs: then it stays as it is, and whichever of them is drawn first makes no difference.
      const all: (ReturnType<typeof laidOn>)[] = []
      scene.traverse((o) => { const m = o as Mesh; if (m.isMesh && (Array.isArray(m.material) ? m.material.includes(material) : m.material === material)) all.push(laid(m.geometry, m)) })
      const often = all.every(Boolean) ? all[0] : null
      if (!often) return
      for (const name of ['map', 'normalMap', 'roughnessMap'] as const) {
        const shared = material[name]
        if (!shared || shared !== maps[name]) continue
        const own = shared.clone()
        own.repeat.set(...often)
        material[name] = own
        formOf(kind, found ?? UNKNOWN).later(() => { own.needsUpdate = true })
      }
    }
  }
  return material
}

/** Lays a texture on a shape by its real size: one square of it is `size` units wide on every face, however long the face is. */
export function fit<T extends BufferGeometry>(shape: T, size = 1): T {
  const g = (shape.index ? shape.toNonIndexed() : shape) as T
  if (g !== shape) {
    // The caller's own shape is changed, since it may be on a mesh already.
    shape.setIndex(null)
    for (const name of Object.keys(g.attributes)) shape.setAttribute(name, g.attributes[name]!)
  }
  const at = shape.attributes.position!
  const out = new Float32Array(at.count * 2)
  for (let i = 0; i + 2 < at.count; i += 3) {
    // The side a triangle faces most is the side its texture is laid on from.
    const p = [0, 1, 2].map((k) => [at.getX(i + k), at.getY(i + k), at.getZ(i + k)] as const)
    const [e, f] = [[0, 1, 2].map((k) => p[1]![k]! - p[0]![k]!), [0, 1, 2].map((k) => p[2]![k]! - p[0]![k]!)]
    const n = [e[1]! * f[2]! - e[2]! * f[1]!, e[2]! * f[0]! - e[0]! * f[2]!, e[0]! * f[1]! - e[1]! * f[0]!]
    const [x, y, z] = n.map(Math.abs) as [number, number, number]
    p.forEach(([px, py, pz], k) => {
      const [u, v] = y >= x && y >= z ? [px * Math.sign(n[1]!), -pz] : x >= z ? [-pz * Math.sign(n[0]!), py] : [px * Math.sign(n[2]!), py]
      out.set([u / size, v / size], (i + k) * 2)
    })
  }
  shape.setAttribute('uv', new BufferAttribute(out, 2))
  return shape
}

/** A box whose edges are rounded a little, as those of real things are, so that they catch the light; its texture is laid on by its real size. */
export function box(width = 1, height = 1, depth = 1, edge = Math.min(width, height, depth) * EDGE_SHARE, size = 1): BufferGeometry {
  return fit(new RoundedBoxGeometry(width, height, depth, EDGE_STEPS, edge), size)
}
