import { BufferAttribute, BufferGeometry, ShapeUtils, Vector2 } from 'three'
import type { CityPart, CityPlan, CityRoad, CitySolid } from '../../types/lab/city'
import { wingsOf } from './homes/wings'

// The shapes of a city's plan (ADR-0192), real or invented: all its walls and roofs in one mesh, whose points know their building, and what lies flat.

/** What a point of a wall is on, for the shader (look.ts): a wall with windows, one of glass, a roof, or something plain. */
export const KIND = { wall: 0, glass: 1, roof: 2, plain: 3 } as const
const TOWER = 52
/** The edge of a flat roof stands so high over it, in metres. */
const PARAPET = 0.9
const TILES = [0x8a4a36, 0x7a4334, 0x5b5d62, 0x7d5a45, 0x96573f]
const ROOFS = [0x8a8680, 0x6d6c6b, 0x9b958b, 0x55565a]
const PLAIN = [0x9a9c9e, 0x7b7d80, 0xb4afa6, 0x5f6062]
const WALLS = [0xc9b79c, 0xb8a58a, 0x9d8f80, 0xd6cdbd, 0xa8765a, 0x8c8f93, 0xbcb8ae, 0x94604a, 0xcfc4b0, 0xa39684]
const GLASS = [0x6f8698, 0x5f7484, 0x8494a0, 0x7f9196]


export const chance = (x: number, z: number, k = 0) => {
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

/** Whether a place lies in one of some areas, each an outline with its holes. */
export function areasOf(areas: readonly number[][][]) {
  const boxed = areas.map((rings) => {
    const [xs, zs] = [0, 1].map((k) => rings[0]!.filter((_v, i) => i % 2 === k))
    return { rings, x0: Math.min(...xs!), x1: Math.max(...xs!), z0: Math.min(...zs!), z1: Math.max(...zs!) }
  })
  return (x: number, z: number) => boxed.some((a) => x >= a.x0 && x <= a.x1 && z >= a.z0 && z <= a.z1 && a.rings.reduce((inside, ring) => (insideRing(ring, x, z) ? !inside : inside), false))
}

/** Something that finds what lies near a place without looking at everything. */
export function gridOf<T>(cell: number) {
  const cells = new Map<number, T[]>()
  /** One number for a square; a text for each took most of the time a city is made in. */
  const of = (i: number, k: number) => i * 131072 + k
  const key = (x: number, z: number) => of(Math.floor(x / cell), Math.floor(z / cell))
  return {
    add(item: T, ring: readonly number[]) {
      let [x0, x1, z0, z1] = [Infinity, -Infinity, Infinity, -Infinity]
      for (let i = 0; i < ring.length; i += 2) { x0 = Math.min(x0, ring[i]!); x1 = Math.max(x1, ring[i]!); z0 = Math.min(z0, ring[i + 1]!); z1 = Math.max(z1, ring[i + 1]!) }
      for (let x = Math.floor(x0 / cell); x <= x1 / cell; x++) for (let z = Math.floor(z0 / cell); z <= z1 / cell; z++) {
        const k = of(x, z)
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

/** Numbers one after the other, for a list that grows to some hundred thousand. */
function growing(size: number) {
  let data = new Float32Array(1 << 14)
  let used = 0
  return {
    size,
    get count() { return used / size },
    add(a: number, b: number, c = 0, d = 0) {
      if (used + 4 > data.length) { const next = new Float32Array(data.length * 2); next.set(data); data = next }
      data[used] = a; data[used + 1] = b
      if (size > 2) data[used + 2] = c
      if (size > 3) data[used + 3] = d
      used += size
    },
    all: () => data.slice(0, used),
  }
}

/** Less air than this under a part is a seam of the map, and no gap; a floating part narrower than this is a piece of a frame and no house; its colour. */
const [SEAM, SLENDER, STEEL] = [0.5, 12, 0xc5c9cd]
/** Whether all that stands on this foot hangs in the air: a piece of a wheel, a bridge of a frame, and no building. */
const hangs = (s: CitySolid) => s.parts.every((p) => p.base > SEAM)
/** Whether nothing carries it: it begins over the street, and no other part on its foot reaches up to it. */
const floats = (part: CityPart, all: readonly CityPart[]) => part.base > SEAM && !all.some((o) => o !== part && o.base < part.base && o.height >= part.base - SEAM)

/** A building as it is seen from far off: the box round it, as tall and as roofed, with nothing on its roof. Where there is air between its parts there is air
 * between the boxes: one box from the street up would turn a wheel or an arch into a tower. */
export function farOf(s: CitySolid): CitySolid {
  const [c, k] = [Math.cos(s.turn) / 2, Math.sin(s.turn) / 2]
  const ring = [[-1, -1], [1, -1], [1, 1], [-1, 1]].flatMap(([u, v]) => [s.x + u! * s.width * c + v! * s.depth * k, s.z - u! * s.width * k + v! * s.depth * c])
  const top = s.parts.reduce((a, b) => (b.height > a.height ? b : a))
  const levels: { base: number; height: number }[] = []
  for (const part of [...s.parts].sort((a, b) => a.base - b.base)) {
    const under = levels[levels.length - 1]
    if (under && part.base <= under.height + SEAM) under.height = Math.max(under.height, part.height)
    else levels.push({ base: part.base > SEAM ? part.base : 0, height: part.height })
  }
  return { ...s, parts: levels.map((l, i) => ({ rings: [ring], ...l, color: top.color, pitched: i === levels.length - 1 && top.pitched })) }
}

/** The colour of a part's walls: the map's own, or one by what it is and by its chance. */
function wallOf(part: CityPart, s: CitySolid, seed: number, bar: boolean): number {
  if (part.color >= 0) return part.color
  if (bar) return STEEL
  return s.height > TOWER && seed < 0.7 ? GLASS[Math.floor(seed * 97) % GLASS.length]! : WALLS[Math.floor(seed * 971) % WALLS.length]!
}
/** What a building is painted: its walls and its roof, for what is left of it when it comes down. */
export function paintOf(s: CitySolid): { wall: number; roof: number } {
  const top = s.parts.reduce((a, b) => (b.height > a.height ? b : a))
  const seed = chance(s.x, s.z, s.parts.indexOf(top) ? 1 : 0)
  const roofs = top.pitched ? TILES : ROOFS
  return { wall: wallOf(top, s, seed, false), roof: top.pitched && top.roof !== undefined ? top.roof : roofs[Math.floor(seed * 613) % roofs.length]! }
}

/** `whoOf`: the number each has in the city's table, where these are only some of them. `bare`: with nothing on the flat roofs. */
export function shapeOf(solids: readonly CitySolid[], whoOf: (i: number) => number = (i) => i, bare = false): BufferGeometry {
  const [position, normal, color, wall, look, foot] = [growing(3), growing(3), growing(3), growing(2), growing(4), growing(4)]
  const lights = new Map<number, readonly [number, number, number]>()
  const lightOf = (c: number) => { let l = lights.get(c); if (!l) lights.set(c, (l = [light(c >> 16), light(c >> 8), light(c)])); return l }
  const index: number[] = []
  let solid = solids[0]!
  let who = 0
  const point = (x: number, y: number, z: number, n: readonly number[], c: number, w: readonly number[], l: readonly number[]) => {
    const own = lightOf(c)
    position.add(x, y, z)
    normal.add(n[0]!, n[1]!, n[2])
    color.add(own[0], own[1], own[2])
    wall.add(w[0]!, w[1]!)
    look.add(l[0]!, l[1]!, l[2], l[3])
    foot.add(solid.x, solid.z, solid.height, who)
    return position.count - 1
  }
  /** Flat, facing one way: a, b, c and more, in the order that is seen from outside. */
  const face = (corners: readonly (readonly [number, number, number])[], c: number, kind: number, seed: number) => {
    const [a, b, d] = [corners[0]!, corners[1]!, corners[corners.length - 1]!]
    const [e, f] = [[b[0] - a[0], b[1] - a[1], b[2] - a[2]], [d[0] - a[0], d[1] - a[1], d[2] - a[2]]] as [number[], number[]]
    const n = [e[1]! * f[2]! - e[2]! * f[1]!, e[2]! * f[0]! - e[0]! * f[2]!, e[0]! * f[1]! - e[1]! * f[0]!]
    const long = Math.hypot(...n) || 1
    // How far along it each corner is as well as how high, or the grain of a gable is drawn out into stripes.
    const way = Math.hypot(n[0]!, n[2]!) || 1
    const at = corners.map((p) => point(...p, n.map((v) => v / long), c, [((p[0] - a[0]) * n[2]! - (p[2] - a[2]) * n[0]!) / way, p[1]], [1, kind, seed, p[1]]))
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
    who = whoOf(i)
    s.parts.forEach((part, k) => {
      const outline = part.rings[0]!
      const [sx, sz] = [outline[0]!, outline[1]!]
      const seed = chance(s.x, s.z, k ? 1 : 0)
      const tall = s.height > TOWER
      const span = boxOf(outline)
      const open = floats(part, s.parts)
      const bar = (open || hangs(s)) && Math.min(span.width, span.depth) < SLENDER
      const c = wallOf(part, s, seed, bar)
      // Blue-grey walls of something high are glass.
      const kind = bar ? KIND.plain : tall && (c & 255) >= ((c >> 16) & 255) ? KIND.glass : KIND.wall
      const four = part.pitched && outline.length === 8 && part.rings.length === 1
      // A house of several wings has a ridge over each.
      const wings = part.pitched && !four && part.rings.length === 1 ? wingsOf(outline) : []
      const riseOf = (across: number) => Math.min(across * 0.42, (part.height - part.base) * 0.45, 5)
      const rise = four ? riseOf(Math.min(span.width, span.depth)) : Math.max(0, ...wings.map((w) => riseOf(w.across)))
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
      // Seen from below, what floats would else be open.
      if (open) {
        const all = rings.flat()
        const from = position.count
        const [first, ...holes] = rings as [Vector2[], ...Vector2[][]]
        for (const p of all) point(p.x, part.base, p.y, [0, -1, 0], c, [p.x, p.y], [0, KIND.plain, seed, part.height])
        for (const [a, b, d] of ShapeUtils.triangulateShape(first, holes) as [number, number, number][]) {
          const [p, q, r] = [all[a]!, all[b]!, all[d]!]
          const down = (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x) > 0
          index.push(from + a, from + (down ? b : d), from + (down ? d : b))
        }
      }
      /** A roof over four corners, the first two along a long side: the ridge runs the long way, from the middle of one short side to that of the other. */
      const pitch = (p: readonly Vector2[], ridge: number) => {
        const low = p.map((v) => [v.x, top, v.y] as const)
        const mid = (a: Vector2, b: Vector2) => [(a.x + b.x) / 2, ridge, (a.y + b.y) / 2] as const
        const [e, w] = [mid(p[1]!, p[2]!), mid(p[3]!, p[0]!)]
        const tile = part.roof ?? TILES[Math.floor(seed * 613) % TILES.length]!
        face([low[0]!, low[1]!, e, w], tile, KIND.roof, seed)
        face([low[2]!, low[3]!, w, e], tile, KIND.roof, seed)
        face([low[1]!, low[2]!, e], c, KIND.plain, seed)
        face([low[3]!, low[0]!, w], c, KIND.plain, seed)
      }
      if (four) {
        const p = [...rings[0]!].reverse()
        if (p[0]!.distanceTo(p[1]!) < p[1]!.distanceTo(p[2]!)) p.push(p.shift()!)
        pitch(p, part.height)
        return
      }
      for (const { corners, across } of wings) {
        const p = corners.map(([x, z]) => new Vector2(x, z))
        // Seen from above they go the way those of a box do, whichever way the map has them.
        pitch(ShapeUtils.area(p) > 0 ? [p[1]!, p[0]!, p[3]!, p[2]!] : p, top + riseOf(across))
      }
      const [first, ...holes] = rings as [Vector2[], ...Vector2[][]]
      const roof = ROOFS[Math.floor(seed * 613) % ROOFS.length]!
      const all = rings.flat()
      const from = position.count
      // Under the ridges it is closed at the height of the eaves, where a bay sticks out from under them.
      const flatTop = wings.length ? top : part.height - part.base > 5 ? part.height - PARAPET : part.height
      for (const p of all) point(p.x, flatTop, p.y, [0, 1, 0], roof, [p.x, p.y], [0, KIND.roof, seed, part.height])
      for (const [a, b, d] of ShapeUtils.triangulateShape(first, holes) as [number, number, number][]) {
        const [p, q, r] = [all[a]!, all[b]!, all[d]!]
        const up = (q.x - p.x) * (r.y - p.y) - (q.y - p.y) * (r.x - p.x) < 0
        index.push(from + a, from + (up ? b : d), from + (up ? d : b))
      }
      // What stands on a flat roof: a lift's housing, plant, a mast on the highest.
      if (bare || bar || wings.length || part.height < 9 || span.width * span.depth < 110 || part.height < s.height || Math.abs(sx) + Math.abs(sz) > 1700) return
      for (let b = 0; b < 1 + (Math.abs(sx) + Math.abs(sz) > 1100 ? 0 : 1 + 5 * chance(sx, sz, 3)) * Math.min(1, (span.width * span.depth) / 420); b++) {
        const [u, v] = [(chance(sx, sz, b + 5) - 0.5) * 0.72 * span.width, (chance(sx, sz, b + 9) - 0.5) * 0.72 * span.depth]
        const [cos, sin] = [Math.cos(span.turn), Math.sin(span.turn)]
        const [x, z] = [span.x + u * cos + v * sin, span.z - u * sin + v * cos]
        const size = Math.min(span.width, span.depth) * (b ? 0.05 + 0.1 * chance(sx, sz, b) : 0.16 + 0.1 * chance(sx, sz, b))
        if (insideRing(outline, x, z)) box(x, flatTop, z, size * (1 + 1.2 * chance(sz, sx, b + 2)), b ? 0.8 + 1.4 * chance(sz, sx, b) : 2.6 + chance(sz, sx, b), size, span.turn, PLAIN[(b + Math.floor(seed * 31)) % PLAIN.length]!, seed)
      }
      if (part.height > 110 && seed < 0.5 && insideRing(outline, span.x, span.z)) box(span.x, part.height, span.z, 0.9, 14 + 24 * seed, 0.9, span.turn, 0x8b8f93, seed)
    })
  })
  const geometry = new BufferGeometry()
  for (const [name, list] of Object.entries({ position, normal, color, wall, look, foot })) geometry.setAttribute(name, new BufferAttribute(list.all(), list.size))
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

/** At a sharp bend the outer corner goes out no farther than this, against half the width. */
const MITRE = 1.8
/** Which way is aside at each place of a line, and how much longer than half its width its edge is from there: across a bend both of its parts end on one line. Laid
 * as boards, each a little over the next, every bend was a saw's tooth and its kerb line broke. */
export function asidesOf(line: readonly number[]): (readonly [number, number])[] {
  const n = line.length / 2
  const closed = n > 3 && line[0] === line[2 * n - 2] && line[1] === line[2 * n - 1]
  const way = (i: number): readonly [number, number] | null => {
    if (i < 0 || i > n - 2) return null
    const [dx, dz] = [line[2 * i + 2]! - line[2 * i]!, line[2 * i + 3]! - line[2 * i + 1]!]
    const long = Math.hypot(dx, dz)
    return long ? [-dz / long, dx / long] : null
  }
  return Array.from({ length: n }, (_v, i): readonly [number, number] => {
    const after = way(i) ?? (closed ? way(0) : null)
    const before = way(i - 1) ?? (closed ? way(n - 2) : null)
    const [p, q]: (readonly [number, number])[] = [before ?? after ?? [0, 1], after ?? before ?? [0, 1]]
    const [x, z] = [p[0] + q[0], p[1] + q[1]]
    const long = Math.hypot(x, z)
    if (long < 1e-3) return q
    const out = Math.min(MITRE, 2 / long) / long
    return [x * out, z * out]
  })
}

/** The streets as ribbons, each `more` metres wider than it is. */
export function ribbonsOf(roads: readonly CityRoad[], more: number, y: number): BufferGeometry {
  const position: number[] = []
  const index: number[] = []
  for (const { width, line } of roads) {
    const w = (width + more) / 2
    const aside = asidesOf(line)
    const last = line.length - 4
    for (let i = 0; i <= last; i += 2) {
      const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
      const long = Math.hypot(bx - ax, bz - az)
      if (!long) continue
      const [ux, uz] = [((bx - ax) / long) * w, ((bz - az) / long) * w]
      const k = position.length / 3
      // Only at its two ends is it a little longer than it is, to lie under what it meets.
      for (const [x, z, e, [jx, jz]] of [[ax, az, i ? 0 : -0.5, aside[i / 2]!], [bx, bz, i < last ? 0 : 0.5, aside[i / 2 + 1]!]] as const) for (const s of [1, -1]) position.push(x + ux * e + jx * w * s, y, z + uz * e + jz * w * s)
      index.push(k, k + 2, k + 1, k + 1, k + 2, k + 3)
    }
  }
  return flat(position, index)
}
