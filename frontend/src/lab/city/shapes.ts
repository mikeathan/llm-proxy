import { BufferAttribute, BufferGeometry, ShapeUtils, Vector2 } from 'three'
import type { CityPart, CityPlan, CityRoad, CitySolid } from '../../types/labCity'

// The shapes of a city's plan (ADR-0192), real or invented: all its walls and roofs in one mesh, whose points know their building, and what lies flat.

/** What a point of a wall is on, for the shader (look.ts): a wall with windows, one of glass, a roof, or something plain. */
export const KIND = { wall: 0, glass: 1, roof: 2, plain: 3 } as const
const TOWER = 52
const TILES = [0x8a4a36, 0x7a4334, 0x5b5d62, 0x7d5a45, 0x96573f]
const ROOFS = [0x8a8680, 0x6d6c6b, 0x9b958b, 0x55565a]
const PLAIN = [0x9a9c9e, 0x7b7d80, 0xb4afa6, 0x5f6062]
const WALLS = [0xc9b79c, 0xb8a58a, 0x9d8f80, 0xd6cdbd, 0xa8765a, 0x8c8f93, 0xbcb8ae, 0x94604a, 0xcfc4b0, 0xa39684]
const GLASS = [0x6f8698, 0x5f7484, 0x8494a0, 0x7f9196]


const chance = (x: number, z: number, k = 0) => {
  const v = Math.sin(x * 12.9898 + z * 78.233 + k * 37.719) * 43758.5453
  return v - Math.floor(v)
}
/** A colour as the renderer adds light up: the numbers of 0xrrggbb are those of a screen. */
const light = (byte: number) => (((byte & 255) / 255 + 0.055) / 1.055) ** 2.4
const pointsOf = (ring: readonly number[]) => Array.from({ length: ring.length / 2 }, (_v, i) => new Vector2(ring[2 * i]!, ring[2 * i + 1]!))

export function insideRing(ring: readonly number[], x: number, z: number): boolean {
  let inside = false
  for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) {
    const [ax, az, bx, bz] = [ring[i]!, ring[i + 1]!, ring[j]!, ring[j + 1]!]
    if (az > z !== bz > z && x < ((bx - ax) * (z - az)) / (bz - az) + ax) inside = !inside
  }
  return inside
}

/** Something that finds what lies near a place without looking at everything. */
export function gridOf<T>(cell: number) {
  const cells = new Map<string, T[]>()
  const key = (x: number, z: number) => `${Math.floor(x / cell)}/${Math.floor(z / cell)}`
  return {
    add(item: T, ring: readonly number[]) {
      let [x0, x1, z0, z1] = [Infinity, -Infinity, Infinity, -Infinity]
      for (let i = 0; i < ring.length; i += 2) { x0 = Math.min(x0, ring[i]!); x1 = Math.max(x1, ring[i]!); z0 = Math.min(z0, ring[i + 1]!); z1 = Math.max(z1, ring[i + 1]!) }
      for (let x = Math.floor(x0 / cell); x <= x1 / cell; x++) for (let z = Math.floor(z0 / cell); z <= z1 / cell; z++) {
        const k = `${x}/${z}`
        if (!cells.has(k)) cells.set(k, [])
        cells.get(k)!.push(item)
      }
    },
    at: (x: number, z: number): readonly T[] => cells.get(key(x, z)) ?? [],
  }
}

/** The box round an outline, turned as its longest side runs. */
function boxOf(ring: readonly number[]) {
  let [long, turn] = [0, 0]
  for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) {
    const [dx, dz] = [ring[i]! - ring[j]!, ring[i + 1]! - ring[j + 1]!]
    const length = Math.hypot(dx, dz)
    if (length > long) { long = length; turn = Math.atan2(-dz, dx) }
  }
  const [c, s] = [Math.cos(turn), Math.sin(turn)]
  let [u0, u1, v0, v1] = [Infinity, -Infinity, Infinity, -Infinity]
  for (let i = 0; i < ring.length; i += 2) {
    const [u, v] = [ring[i]! * c - ring[i + 1]! * s, ring[i]! * s + ring[i + 1]! * c]
    u0 = Math.min(u0, u); u1 = Math.max(u1, u); v0 = Math.min(v0, v); v1 = Math.max(v1, v)
  }
  const [u, v] = [(u0 + u1) / 2, (v0 + v1) / 2]
  return { x: u * c + v * s, z: -u * s + v * c, width: u1 - u0, depth: v1 - v0, turn }
}

/** Puts together what stands on one foot: a part that begins above the street belongs to the building under it. */
export function solidsOf(parts: readonly CityPart[]): CitySolid[] {
  const near = gridOf<{ part: CityPart; solid: CitySolid }>(60)
  const out: CitySolid[] = []
  for (const part of [...parts].sort((a, b) => a.base - b.base)) {
    const ring = part.rings[0]!
    const box = boxOf(ring)
    const under = part.base > 0 ? near.at(box.x, box.z).find((o) => o.part.base < part.base && insideRing(o.part.rings[0]!, box.x, box.z)) : undefined
    const solid = under?.solid ?? { ...box, height: 0, parts: [] }
    if (!under) out.push(solid)
    solid.parts.push(part)
    solid.height = Math.max(solid.height, part.height)
    near.add({ part, solid }, ring)
  }
  return out
}

export function shapeOf(solids: readonly CitySolid[]): BufferGeometry {
  const [position, normal, color, wall, look, foot]: number[][] = [[], [], [], [], [], []]
  const index: number[] = []
  let solid = solids[0]!
  let who = 0
  const point = (x: number, y: number, z: number, n: readonly number[], c: number, w: readonly number[], l: readonly number[]) => {
    position!.push(x, y, z)
    normal!.push(...n)
    color!.push(light(c >> 16), light(c >> 8), light(c))
    wall!.push(...w)
    look!.push(...l)
    foot!.push(solid.x, solid.z, solid.height, who)
    return position!.length / 3 - 1
  }
  /** Flat, facing one way: a, b, c and more, in the order that is seen from outside. */
  const face = (corners: readonly (readonly [number, number, number])[], c: number, kind: number, seed: number) => {
    const [a, b, d] = [corners[0]!, corners[1]!, corners[corners.length - 1]!]
    const [e, f] = [[b[0] - a[0], b[1] - a[1], b[2] - a[2]], [d[0] - a[0], d[1] - a[1], d[2] - a[2]]] as [number[], number[]]
    const n = [e[1]! * f[2]! - e[2]! * f[1]!, e[2]! * f[0]! - e[0]! * f[2]!, e[0]! * f[1]! - e[1]! * f[0]!]
    const long = Math.hypot(...n) || 1
    const at = corners.map((p) => point(...p, n.map((v) => v / long), c, [0, p[1]], [1, kind, seed, p[1]]))
    for (let i = 1; i < at.length - 1; i++) index.push(at[0]!, at[i]!, at[i + 1]!)
  }
  const box = (x: number, y: number, z: number, w: number, h: number, d: number, turn: number, c: number, seed: number) => {
    const [cos, sin] = [Math.cos(turn), Math.sin(turn)]
    const p = (u: number, v: number, t: number) => [x + u * w * cos + v * d * sin, y + t * h, z - u * w * sin + v * d * cos] as const
    const [a, b, e, f] = [[-0.5, 0.5], [0.5, 0.5], [0.5, -0.5], [-0.5, -0.5]] as [number, number][]
    for (const [q, r] of [[a, b], [b, e], [e, f], [f, a]] as const) face([p(q![0], q![1], 0), p(r![0], r![1], 0), p(r![0], r![1], 1), p(q![0], q![1], 1)], c, KIND.plain, seed)
    face([a, b, e, f].map((q) => p(q![0], q![1], 1)), c, KIND.plain, seed)
  }

  solids.forEach((s, i) => {
    solid = s
    who = i
    s.parts.forEach((part, k) => {
      const outline = part.rings[0]!
      const [sx, sz] = [outline[0]!, outline[1]!]
      const seed = chance(s.x, s.z, k ? 1 : 0)
      const tall = s.height > TOWER
      const c = part.color >= 0 ? part.color : tall && seed < 0.7 ? GLASS[Math.floor(seed * 97) % GLASS.length]! : WALLS[Math.floor(seed * 971) % WALLS.length]!
      // Blue-grey walls of something high are glass.
      const kind = tall && (c & 255) >= ((c >> 16) & 255) ? KIND.glass : KIND.wall
      const four = part.pitched && outline.length === 8 && part.rings.length === 1
      const span = boxOf(outline)
      const rise = four ? Math.min(Math.min(span.width, span.depth) * 0.42, (part.height - part.base) * 0.45, 5) : 0
      const top = part.height - rise
      const rings = part.rings.map((ring, r) => {
        const points = pointsOf(ring)
        // With x to the right and z towards the eye, a turn like this has its inside on the left; a hole goes the other way.
        return ShapeUtils.area(points) > 0 === (r === 0) ? points : points.reverse()
      })
      for (const ring of rings) for (let a = 0; a < ring.length; a++) {
        const [p, q] = [ring[(a + 1) % ring.length]!, ring[a]!]
        const run = Math.hypot(q.x - p.x, q.y - p.y)
        if (run < 0.05) continue
        const n = [-(q.y - p.y) / run, 0, (q.x - p.x) / run]
        const l = [run, kind, seed, top]
        const at = [point(p.x, part.base, p.y, n, c, [0, part.base], l), point(q.x, part.base, q.y, n, c, [run, part.base], l), point(q.x, top, q.y, n, c, [run, top], l), point(p.x, top, p.y, n, c, [0, top], l)] as const
        index.push(at[0], at[1], at[2], at[0], at[2], at[3])
      }
      if (four) {
        // The ridge runs the long way, from the middle of one short side to that of the other.
        const p = [...rings[0]!].reverse()
        if (p[0]!.distanceTo(p[1]!) < p[1]!.distanceTo(p[2]!)) p.push(p.shift()!)
        const low = p.map((v) => [v.x, top, v.y] as const)
        const mid = (a: Vector2, b: Vector2) => [(a.x + b.x) / 2, part.height, (a.y + b.y) / 2] as const
        const [e, w] = [mid(p[1]!, p[2]!), mid(p[3]!, p[0]!)]
        const tile = TILES[Math.floor(seed * 613) % TILES.length]!
        face([low[0]!, low[1]!, e, w], tile, KIND.roof, seed)
        face([low[2]!, low[3]!, w, e], tile, KIND.roof, seed)
        face([low[1]!, low[2]!, e], c, KIND.plain, seed)
        face([low[3]!, low[0]!, w], c, KIND.plain, seed)
        return
      }
      const [first, ...holes] = rings as [Vector2[], ...Vector2[][]]
      const roof = ROOFS[Math.floor(seed * 613) % ROOFS.length]!
      const all = rings.flat()
      const from = position!.length / 3
      for (const p of all) point(p.x, part.height, p.y, [0, 1, 0], roof, [p.x, p.y], [0, KIND.roof, seed, part.height])
      for (const [a, b, d] of ShapeUtils.triangulateShape(first, holes) as [number, number, number][]) {
        const [p, q, r] = [all[a]!, all[b]!, all[d]!]
        const up = (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x) < 0
        index.push(from + a, from + (up ? b : d), from + (up ? d : b))
      }
      // What stands on a flat roof: a lift's housing, plant, a mast on the highest.
      if (part.height < 12 || span.width * span.depth < 160 || part.height < s.height || Math.abs(sx) + Math.abs(sz) > 1700) return
      for (let b = 0; b < 1 + 2 * chance(sx, sz, 3); b++) {
        const [u, v] = [(chance(sx, sz, b + 5) - 0.5) * 0.5 * span.width, (chance(sx, sz, b + 9) - 0.5) * 0.5 * span.depth]
        const [cos, sin] = [Math.cos(span.turn), Math.sin(span.turn)]
        const [x, z] = [span.x + u * cos + v * sin, span.z - u * sin + v * cos]
        const size = Math.min(span.width, span.depth) * (0.12 + 0.12 * chance(sx, sz, b))
        if (insideRing(outline, x, z)) box(x, part.height, z, size * 1.4, 1.5 + 2 * chance(sz, sx, b), size, span.turn, PLAIN[(b + Math.floor(seed * 31)) % PLAIN.length]!, seed)
      }
      if (part.height > 110 && seed < 0.5 && insideRing(outline, span.x, span.z)) box(span.x, part.height, span.z, 0.9, 14 + 24 * seed, 0.9, span.turn, 0x8b8f93, seed)
    })
  })
  const geometry = new BufferGeometry()
  for (const [name, list, size] of [['position', position, 3], ['normal', normal, 3], ['color', color, 3], ['wall', wall, 2], ['look', look, 4], ['foot', foot, 4]] as const) geometry.setAttribute(name, new BufferAttribute(new Float32Array(list!), size))
  geometry.setIndex(index)
  return geometry
}

/** Everything that lies flat of one kind, such as all water, as one shape. */
export function flatOf(areas: CityPlan['water'], y: number): BufferGeometry {
  const position: number[] = []
  const index: number[] = []
  for (const rings of areas) {
    // An area may be several apart, one after the other: a ring that turns as the first is a new one.
    let first = 0
    const each: Vector2[][][] = []
    for (const ring of rings) {
      const points = pointsOf(ring)
      const way = Math.sign(ShapeUtils.area(points))
      if (!way) continue
      first ||= way
      if (way === first) each.push([points])
      else each[each.length - 1]?.push(points)
    }
    for (const [outline, ...holes] of each) {
      const all = [outline!, ...holes].flat()
      const from = position.length / 3
      for (const p of all) position.push(p.x, y, p.y)
      for (const [a, b, c] of ShapeUtils.triangulateShape(outline!, holes) as [number, number, number][]) {
        const [p, q, r] = [all[a]!, all[b]!, all[c]!]
        const up = (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x) < 0
        index.push(from + a, from + (up ? b : c), from + (up ? c : b))
      }
    }
  }
  return flat(position, index)
}

function flat(position: number[], index: number[]): BufferGeometry {
  const geometry = new BufferGeometry()
  geometry.setAttribute('position', new BufferAttribute(new Float32Array(position), 3))
  geometry.setAttribute('normal', new BufferAttribute(new Float32Array(position.map((_v, i) => (i % 3 === 1 ? 1 : 0))), 3))
  geometry.setIndex(index)
  return geometry
}

/** The streets as ribbons, each `more` metres wider than it is. */
export function ribbonsOf(roads: readonly CityRoad[], more: number, y: number): BufferGeometry {
  const position: number[] = []
  const index: number[] = []
  for (const { width, line } of roads) {
    const w = (width + more) / 2
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
      const long = Math.hypot(bx - ax, bz - az)
      if (!long) continue
      const [ux, uz] = [((bx - ax) / long) * w, ((bz - az) / long) * w]
      const k = position.length / 3
      // A little longer than it is, so that no gap shows where it bends.
      for (const [x, z, e, s] of [[ax, az, -0.5, 1], [ax, az, -0.5, -1], [bx, bz, 0.5, 1], [bx, bz, 0.5, -1]] as const) position.push(x + ux * e - uz * s, y, z + uz * e + ux * s)
      index.push(k, k + 2, k + 1, k + 1, k + 2, k + 3)
    }
  }
  return flat(position, index)
}
