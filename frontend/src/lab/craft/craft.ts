import { type BufferAttribute, CapsuleGeometry, CylinderGeometry, DoubleSide, Group, PlaneGeometry, SphereGeometry } from 'three'
import { bar, block, joined, paint, pole, put } from './craftParts'
import { hullOf } from './hull'
import type { LabHull, LabShipOptions, LabStage } from '../../types/lab'

// Ships (ADR-0207). Built by hand from boxes, a model's ship has faces on one plane, which flicker. Here every part that stands on another is sunk a little
// into it, so no two faces share a plane. In metres; the bow points along +x and the waterline is at y = 0.

/** Each kind's own length, and width and height of side as shares of it. */
export const SHIPS = {
  cargo: { long: 120, wide: 0.16, side: 0.05, hull: '#7a2a22' },
  tanker: { long: 180, wide: 0.17, side: 0.045, hull: '#22262b' },
  cruise: { long: 200, wide: 0.14, side: 0.05, hull: '#f2f4f5' },
  yacht: { long: 24, wide: 0.24, side: 0.08, hull: '#f4f5f3' },
  fishing: { long: 18, wide: 0.3, side: 0.11, hull: '#1f5c8a' },
  sailing: { long: 12, wide: 0.27, side: 0.09, hull: '#efe9dc' },
} as const

const paints = (skin: string) => ({
  skin: paint(skin, { roughness: 0.45 }), below: paint('#8c2318'), deck: paint('#a07c52', { roughness: 0.85 }), white: paint('#e9ecee'), glass: paint('#16293a', { roughness: 0.12, metalness: 0.5 }),
  dark: paint('#2b2f34'), trim: paint('#d8641e'), steel: paint('#8b939a', { metalness: 0.6, roughness: 0.35 }), line: paint('#c9ced2', { metalness: 0.4 }),
})
type Paints = ReturnType<typeof paints>

interface Build { group: Group; own: Paints; hull: LabHull; long: number; wide: number; side: number }

/** A rail round the deck from one end to another: posts and two rails along the edge. */
function rails({ group, own, hull, long }: Build, from: number, to: number, high = long * 0.008) {
  const n = Math.max(4, Math.round(((to - from) / long) * 34))
  const r = long * 0.0006
  for (const s of [-1, 1]) {
    const at = (i: number): [number, number, number] => { const x = from + ((to - from) * i) / n; return [x, hull.deck(x), s * hull.beam(x) * 0.95] }
    for (let i = 0; i <= n; i++) {
      const [x, y, z] = at(i)
      bar(group, own.line, r, [x, y - r, z], [x, y + high, z])
      if (i === n) continue
      const [x2, y2, z2] = at(i + 1)
      for (const h of [0.55, 1]) bar(group, own.line, r * 0.7, [x, y + high * h, z], [x2, y2 + high * h, z2])
    }
  }
}

/** Panes in a row along both sides and across the front of a floor. */
function windows({ group, own, long }: Build, x: number, length: number, width: number, bottom: number, floor: number) {
  const n = Math.max(3, Math.min(40, Math.round(length / (floor * 0.75))))
  const [each, e] = [length / n, long * 0.0006]
  for (let i = 0; i < n; i++) for (const s of [-1, 1]) block(group, own.glass, [each * 0.62, floor * 0.42, e * 3], x - length / 2 + each * (i + 0.5), bottom + floor * 0.34, s * (width / 2 + e))
  const across = Math.max(2, Math.round(width / (floor * 0.8)))
  for (let i = 0; i < across; i++) block(group, own.glass, [e * 3, floor * 0.42, (width / across) * 0.7], x + length / 2 + e, bottom + floor * 0.34, -width / 2 + (width / across) * (i + 0.5))
}

/** Floors one on another, each shorter and narrower, with their windows, a ledge and a rail to each. Gives back how high it got. */
function house(build: Build, x: number, length: number, width: number, floor: number, floors: number): number {
  const { group, own, hull, long, side } = build
  const e = long * 0.001
  const base = hull.deck(x)
  let top = base
  for (let i = 0; i < floors; i++) {
    const [l, w, middle] = [length * (1 - 0.085 * i), width * (1 - 0.06 * i), x - length * 0.025 * i]
    const bottom = base - side * 0.03 + i * floor
    block(group, own.white, [l, floor + e, w], middle, bottom)
    block(group, own.white, [l + floor * 0.3, floor * 0.07, w + floor * 0.3], middle, bottom + floor * 0.93 + e * 0.5)
    windows(build, middle, l * 0.94, w, bottom, floor)
    const r = long * 0.0005
    const posts = Math.max(2, Math.round(l / floor))
    for (const s of [-1, 1]) {
      const z = s * (w / 2 + floor * 0.13)
      bar(group, own.line, r, [middle - l / 2, bottom + floor * 1.3, z], [middle + l / 2, bottom + floor * 1.3, z])
      for (let k = 0; k <= posts; k++) bar(group, own.line, r, [middle - l / 2 + (l * k) / posts, bottom + floor * 0.97, z], [middle - l / 2 + (l * k) / posts, bottom + floor * 1.3, z])
    }
    top = bottom + floor
  }
  return top
}

/** A funnel with its band and its black top. */
function funnel({ group, own }: Build, radius: number, tall: number, x: number, bottom: number) {
  pole(group, own.trim, radius, tall, x, bottom)
  pole(group, own.white, radius * 0.94, tall * 0.16, x, bottom + tall * 0.52)
  pole(group, own.dark, radius * 0.86, tall * 0.2, x, bottom + tall * 0.86)
}

/** A mast with a yard, stays and a turning radar's bar. */
function mast({ group, own, long }: Build, x: number, bottom: number, tall: number) {
  const r = long * 0.0022
  pole(group, own.white, r, tall, x, bottom)
  bar(group, own.white, r * 0.5, [x, bottom + tall * 0.72, -tall * 0.22], [x, bottom + tall * 0.72, tall * 0.22])
  block(group, own.dark, [r * 2.4, r * 1.4, tall * 0.2], x, bottom + tall * 0.9)
  put(group, new SphereGeometry(r * 2.2, 12, 8), own.white, x + r * 3, bottom + tall * 0.55)
  for (const back of [-1, 1]) bar(group, own.line, r * 0.18, [x, bottom + tall * 0.95, 0], [x + back * tall * 0.6, bottom, 0])
}

function lifeboat({ group, own, long, side }: Build, x: number, y: number, z: number) {
  const r = long * 0.0075
  put(group, new CapsuleGeometry(r, r * 4, 4, 10).rotateZ(Math.PI / 2).scale(1, 0.85, 0.9), own.trim, x, y + r, z)
  block(group, own.white, [r * 3, r * 0.5, r * 1.2], x, y + r * 1.6, z)
  for (const end of [-r * 2.2, r * 2.2]) bar(group, own.steel, r * 0.18, [x + end, y - side * 0.12, z - Math.sign(z) * r * 1.4], [x + end, y + r * 2.2, z])
}

/** What every ship has on its deck: an anchor at each bow and bollards fore and aft. */
function fittings({ group, own, hull, long, side }: Build) {
  const r = long * 0.003
  for (const s of [-1, 1]) {
    const x = long * 0.4
    block(group, own.dark, [r * 3, r * 3.4, r], x, hull.deck(x) - side * 0.5, s * (hull.beam(x) * 0.99))
    for (const at of [0.34, 0.37, -0.41, -0.44]) pole(group, own.dark, r * 0.6, r * 2, long * at, hull.deck(long * at) - r * 0.3, s * hull.beam(long * at) * 0.75)
  }
}

const KINDS: Record<keyof typeof SHIPS, (build: Build) => void> = {
  cargo(build) {
    const { group, hull, long, wide, side } = build
    const colors = [paint('#b8462f'), paint('#2f6db8'), paint('#3f8f5a'), paint('#c9962e'), paint('#7d8a93')]
    const [l, h, w] = [long * 0.085, side * 0.42, wide * 0.155]
    for (let row = 0; row < 6; row++) for (let lane = 0; lane < 5; lane++) {
      const x = long * (-0.2 + row * 0.095)
      const z = (lane - 2) * w * 1.08
      if (Math.abs(z) + w / 2 > hull.beam(x + l / 2) * 0.94) continue
      for (let high = 0; high < 1 + ((row * 2 + lane) % 3); high++) {
        const bottom = hull.deck(x) - side * 0.03 + high * h * 1.02
        const colour = colors[(row * 3 + lane * 2 + high) % colors.length]!
        block(group, colour, [l, h, w], x, bottom, z)
        for (let rib = -3; rib <= 3; rib++) block(group, colour, [l * 0.03, h * 0.9, w * 1.03], x + rib * l * 0.13, bottom + h * 0.05, z)
      }
    }
    const top = house(build, -long * 0.34, long * 0.09, wide * 0.8, side * 0.5, 5)
    funnel(build, wide * 0.075, side * 1.1, -long * 0.41, hull.deck(-long * 0.41))
    mast(build, -long * 0.33, top - side * 0.05, side * 1.2)
    mast(build, long * 0.4, hull.deck(long * 0.4), side * 1.1)
    rails(build, -long * 0.48, long * 0.44)
  },
  tanker(build) {
    const { group, own, hull, long, wide, side } = build
    const deck = hull.deck(0)
    for (let i = 0; i < 6; i++) {
      const x = long * (-0.2 + i * 0.095)
      put(group, new SphereGeometry(wide * 0.17, 24, 12, 0, Math.PI * 2, 0, Math.PI / 2).scale(1.3, 0.45, 1), own.trim, x, deck - side * 0.03)
      pole(group, own.steel, wide * 0.025, side * 0.5, x, deck)
    }
    for (const z of [-wide * 0.06, 0, wide * 0.06]) bar(group, own.steel, wide * 0.012, [-long * 0.26, deck + side * 0.42, z], [long * 0.32, deck + side * 0.42, z])
    for (let i = 0; i <= 14; i++) block(group, own.dark, [long * 0.003, side * 0.44, wide * 0.17], long * (-0.25 + i * 0.04), deck - side * 0.02)
    for (const s of [-1, 1]) { pole(group, own.dark, wide * 0.018, side * 1.1, long * 0.02, deck, s * wide * 0.2); bar(group, own.trim, wide * 0.012, [long * 0.02, deck + side * 1.05, s * wide * 0.2], [long * 0.1, deck + side * 1.25, s * wide * 0.34]) }
    const top = house(build, -long * 0.36, long * 0.09, wide * 0.78, side * 0.55, 4)
    funnel(build, wide * 0.07, side * 1.2, -long * 0.43, hull.deck(-long * 0.43))
    mast(build, -long * 0.35, top - side * 0.05, side * 1.3)
    mast(build, long * 0.41, hull.deck(long * 0.41), side * 1.2)
    rails(build, -long * 0.48, long * 0.45)
  },
  cruise(build) {
    const { group, own, hull, long, wide, side } = build
    for (let i = 0; i < 44; i++) for (const s of [-1, 1]) {
      const x = long * (-0.4 + i * 0.018)
      for (const y of [0.3, 0.62]) put(group, new CylinderGeometry(long * 0.0022, long * 0.0022, long * 0.001, 8).rotateX(Math.PI / 2), own.glass, x, side * y, s * (hull.beam(x) * 0.985))
    }
    const floor = side * 0.3
    const top = house(build, -long * 0.03, long * 0.64, wide * 0.88, floor, 7)
    funnel(build, wide * 0.13, side * 1.0, -long * 0.17, top - side * 0.05)
    mast(build, long * 0.12, top - side * 0.05, side * 1.2)
    for (const s of [-1, 1]) for (let i = 0; i < 7; i++) lifeboat(build, long * (-0.25 + i * 0.075), hull.deck(0) + floor * 1.15, s * wide * 0.475)
    block(group, paint('#3fb6d8', { roughness: 0.15 }), [long * 0.07, floor * 0.12, wide * 0.3], -long * 0.4, hull.deck(-long * 0.4) - floor * 0.03)
    rails(build, -long * 0.49, long * 0.45)
  },
  yacht(build) {
    const { group, own, hull, long, wide, side } = build
    const top = house(build, -long * 0.06, long * 0.42, wide * 0.7, side * 0.75, 2)
    mast(build, -long * 0.14, top - side * 0.05, side * 1.4)
    block(group, own.deck, [long * 0.09, side * 0.1, wide * 0.6], -long * 0.455, side * 0.25)
    for (let i = 0; i < 9; i++) for (const s of [-1, 1]) { const x = long * (-0.22 + i * 0.055); put(group, new CylinderGeometry(long * 0.006, long * 0.006, long * 0.002, 10).rotateX(Math.PI / 2), own.glass, x, side * 0.45, s * hull.beam(x) * 0.982) }
    rails(build, -long * 0.46, long * 0.46, long * 0.04)
  },
  fishing(build) {
    const { group, own, hull, long, wide, side } = build
    const top = house(build, long * 0.14, long * 0.24, wide * 0.62, side * 0.85, 1)
    mast(build, long * 0.12, top - side * 0.05, side * 1.8)
    funnel(build, wide * 0.05, side * 0.9, long * 0.0, hull.deck(0))
    const stern = -long * 0.38
    for (const s of [-1, 1]) bar(group, own.trim, long * 0.008, [stern, hull.deck(stern), s * wide * 0.32], [stern, side * 3, s * wide * 0.14])
    bar(group, own.trim, long * 0.008, [stern, side * 3, -wide * 0.14], [stern, side * 3, wide * 0.14])
    put(group, new CylinderGeometry(wide * 0.13, wide * 0.13, wide * 0.5, 16).rotateX(Math.PI / 2), paint('#3f6b4f', { roughness: 1 }), -long * 0.26, hull.deck(-long * 0.26) + wide * 0.13)
    for (let i = 0; i < 4; i++) block(group, paint('#c9962e'), [long * 0.05, side * 0.28, wide * 0.12], -long * 0.12, hull.deck(0) - side * 0.02, (i - 1.5) * wide * 0.15)
    for (const s of [-1, 1]) for (let i = 0; i < 4; i++) { const x = long * (-0.2 + i * 0.12); put(group, new SphereGeometry(long * 0.014, 10, 8), own.trim, x, side * 0.55, s * hull.beam(x) * 1.02) }
    rails(build, -long * 0.46, long * 0.42, long * 0.045)
  },
  sailing(build) {
    const { group, own, hull, long, wide, side } = build
    const foot = hull.deck(long * 0.06)
    const head = foot + long * 1.2
    pole(group, own.steel, long * 0.008, long * 1.22, long * 0.06, foot - side * 0.05)
    const boom = foot + long * 0.12
    bar(group, own.steel, long * 0.006, [long * 0.06, boom, 0], [-long * 0.34, boom, 0])
    for (const end of [[long * 0.49, hull.deck(long * 0.49), 0], [-long * 0.48, hull.deck(-long * 0.48), 0], [long * 0.04, foot, wide * 0.42], [long * 0.04, foot, -wide * 0.42]] as const) bar(group, own.line, long * 0.0012, [long * 0.06, head, 0], [...end])
    const cloth = Object.assign(paint('#f6f3e8', { roughness: 0.9 }), { side: DoubleSide })
    sail(group, cloth, [long * 0.05, boom, 0], [-long * 0.33, boom, 0], [long * 0.05, head * 0.97, 0], long * 0.06)
    sail(group, cloth, [long * 0.47, hull.deck(long * 0.47) + long * 0.02, 0], [long * 0.1, boom, 0], [long * 0.075, head * 0.85, 0], long * 0.045)
    house(build, -long * 0.08, long * 0.28, wide * 0.55, side * 0.5, 1)
    bar(group, own.dark, long * 0.005, [-long * 0.36, hull.deck(-long * 0.36), 0], [-long * 0.36, hull.deck(-long * 0.36) + side * 0.8, 0])
    rails(build, -long * 0.46, long * 0.4, long * 0.05)
  },
}

type Corner = readonly [number, number, number]
/** A sail between three corners, filled by the wind: it bellies out by `full` in its middle. */
function sail(group: Group, material: Paints['white'], tack: Corner, clew: Corner, head: Corner, full: number) {
  const n = 12
  const geometry = new PlaneGeometry(1, 1, n, n)
  const at = geometry.attributes.position as BufferAttribute
  for (let i = 0; i < at.count; i++) {
    const [u, v] = [at.getX(i) + 0.5, at.getY(i) + 0.5]
    const belly = Math.sin(u * Math.PI) * Math.sin(Math.min(1, v * 1.4) * Math.PI * 0.75) * (1 - v) * full
    const p = [0, 1, 2].map((k) => (tack[k]! * (1 - u) + clew[k]! * u) * (1 - v) + head[k]! * v)
    at.setXYZ(i, p[0]!, p[1]!, p[2]! + belly)
  }
  geometry.computeVertexNormals()
  put(group, geometry, material)
}

/** A ship in all its parts, before they are joined by their paint. */
export function shipParts(options: LabShipOptions = {}): Group {
  return built(options).group
}

function built(options: LabShipOptions) {
  const kind = options.kind && options.kind in SHIPS ? options.kind : 'cargo'
  const shape = SHIPS[kind]
  const long = options.length && options.length > 0 ? options.length : shape.long
  const [wide, side] = [long * shape.wide, long * shape.side]
  const own = paints(shape.hull)
  if (options.color !== undefined) own.skin.color.set(options.color)
  const group = new Group()
  const hull = hullOf(long, wide, side, side * 0.75)
  put(group, hull.under, own.below)
  put(group, hull.over, own.skin)
  put(group, hull.floor, own.deck)
  const build: Build = { group, own, hull, long, wide, side }
  KINDS[kind](build)
  fittings(build)
  return { group, own }
}

export function ship(stage: LabStage, options: LabShipOptions = {}): Group {
  const { group: parts, own } = built(options)
  const group = joined(parts, [own.skin, own.below, own.deck])
  stage.scene.add(group)
  return group
}
