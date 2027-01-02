import { noise } from '../looks/noise'
import { MOST_REACH, outlineOf } from '../land/outline'
import { insideRing } from './shapes'
import { DRIVE, luck, plotOf, UNBUILT } from './homes/plot'
import type { CityPart, CityPlan, CityRoad, CityStyle, InventOptions } from '../../types/lab/city'

// A city nobody built (ADR-0192), in the same plain numbers as a real one: streets on lines that are not evenly spaced, the whole of it bent a little, blocks
// between them, and in each block what its style builds there. Everything is in metres.

/** Half the width of a city that is not told one, in metres. */
const HALF = 750
/** How far, in halves of the square, buildings go on as a setting, and from where they are made simpler. */
const FAR = 1.75
const NEAR = 1.12
const WALLS = [0xb9aa94, 0xa8968a, 0x8d5a47, 0x9b6a55, 0xc9bfae, 0x7f7a75, 0xb5a27e, 0xd3ccbf, 0x94806c, 0x6f4f43, 0xa9a49c, 0xc2b5a5]
const PLASTER = [0xe2d3b4, 0xd9b98c, 0xcfa98a, 0xe6dcc8, 0xd8c7a8, 0xc9967a, 0xbfb6a4, 0xe0c69e, 0xb7a58c]
const GLASS = [0x7f97a6, 0x6d8494, 0x8fa3a8, 0x5f7688, 0x9aa7a6, 0x7d8c85]
const PAVEMENT = 3
const GARAGE = 2.7
const RIVER = 75
const BANK = 14
/** A street is drawn through a place every so many metres, and no block is built that is narrower than this. */
const [BENDS, LEAST_BLOCK] = [30, 12]

/** A yard among houses that is narrower than this, in metres, is a paved one. */
const LEAST_YARD = 9

interface Streets { across: [number, number]; along: [number, number]; wide: number; usual: [number, number]; boulevards: number; bend: number; loose: number }
const STREETS: Record<CityStyle, Streets> = {
  modern: { across: [66, 118], along: [58, 84], wide: 24, usual: [13, 16], boulevards: 0.22, bend: 1, loose: 0 },
  old: { across: [48, 86], along: [44, 72], wide: 15, usual: [8, 11], boulevards: 0.12, bend: 2.4, loose: 13 },
  low: { across: [120, 180], along: [60, 74], wide: 12, usual: [8, 9], boulevards: 0.1, bend: 1.8, loose: 5 },
}
const TALLEST: Record<CityStyle, number> = { modern: 190, old: 55, low: 8 }

type Point = readonly [number, number]

/**
 * The seed a page gives, or else the one of the experiment it is (domain/labCode.ts), which `off` tells apart where one page needs several. Outside an
 * experiment, what has none said is different every time it is made.
 */
export function seedOf(given: unknown, off = 0): number {
  const is = (v: unknown): v is number => typeof v === 'number' && Number.isFinite(v) && v >= 0
  if (is(given)) return Math.floor(given)
  const { labSeed } = globalThis as { labSeed?: unknown }
  return (is(labSeed) ? labSeed : Math.floor(Math.random() * 1000)) + off
}

export function randomOf(seed: number): () => number {
  let s = Math.imul(Math.floor(seed) + 1, 2654435761) >>> 0
  return () => {
    s = (s + 0x6d2b79f5) >>> 0
    let t = s
    t = Math.imul(t ^ (t >>> 15), t | 1)
    t ^= t + Math.imul(t ^ (t >>> 7), t | 61)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}

/** A block between four streets, with u and v from 0 to 1 along its sides, and its sides in metres. */
interface Block { at: (u: number, v: number) => Point; wide: number; deep: number; off: number; near: boolean; high: number; /** Whether there is a street along its first and its last side. */ streets: readonly [boolean, boolean] }

export function invent({ style, tallest = TALLEST[style], park, river, seed, width: across = 2 * HALF }: InventOptions): CityPlan {
  const half = across / 2
  /** A small town's river does not swing as far as a great one's. */
  const swings = Math.min(1, half / HALF)
  const random = randomOf(seed)
  const drives: CityRoad[] = []
  const between = (a: number, b: number) => a + (b - a) * random()
  const pick = (list: readonly number[]) => list[Math.floor(random() * list.length)]!
  const plan: CityPlan = { half, parts: [], roads: [], water: [], green: [], yards: [] }
  const streets = STREETS[style]
  // How far it goes is another way each way: no town is round.
  const { reach } = outlineOf(seed)
  const far = half * FAR * MOST_REACH

  const linesOf = ([a, b]: [number, number]) => {
    const out = [0]
    while (out[out.length - 1]! < far) out.push(out[out.length - 1]! + between(a, b))
    while (out[0]! > -far) out.unshift(out[0]! - between(a, b))
    return out.map((at) => ({ at, width: random() < streets.boulevards ? streets.wide : between(streets.usual[0], streets.usual[1]) }))
  }
  const [xs, zs] = [linesOf(streets.across), linesOf(streets.along)]
  const turn = between(0.15, 0.5)
  const [cos, sin] = [Math.cos(turn), Math.sin(turn)]
  const bend = (x: number, z: number): Point => {
    const u = x + streets.bend * (26 * Math.sin(z / 310 + 0.4) + 6 * Math.sin(z / 97 + seed))
    const v = z + streets.bend * (22 * Math.sin(x / 270 + 1.1) + 5 * Math.sin(x / 83 + seed * 2))
    return [u * cos + v * sin, -u * sin + v * cos]
  }
  // Where two streets cross is moved a little, for the blocks and the streets there alike: an old town has no straight lines.
  const crossings = xs.map(() => zs.map((): Point => [between(-1, 1) * streets.loose, between(-1, 1) * streets.loose]))
  const node = (i: number, j: number): Point => [xs[i]!.at + crossings[i]![j]![0], zs[j]!.at + crossings[i]![j]![1]]
  /** The places a street is drawn through from one crossing up to the next, before it is bent. */
  const between1 = (p: Point, q: Point): Point[] => {
    const steps = Math.max(1, Math.round(Math.hypot(q[0] - p[0], q[1] - p[1]) / BENDS))
    return Array.from({ length: steps }, (_v, s) => [p[0] + ((q[0] - p[0]) * s) / steps, p[1] + ((q[1] - p[1]) * s) / steps] as const)
  }
  /** The four corners of a block, behind the pavements of the streets round it as they are drawn: a street that leans or bows into the block pushes its side
   * back. Null where nothing is left between them. */
  function blockOf(i: number, j: number): [Point, Point, Point, Point] | null {
    const round = [node(i, j), node(i + 1, j), node(i + 1, j + 1), node(i, j + 1)] as const
    const middle = bend(...([0, 1].map((k) => round.reduce((sum, p) => sum + p[k]!, 0) / 4) as unknown as Point))
    const widths = [zs[j]!, xs[i + 1]!, zs[j + 1]!, xs[i]!].map((line) => line.width / 2 + PAVEMENT)
    const sides = round.map((p, k) => {
      const q = round[(k + 1) % 4]!
      const [a, b] = [bend(...p), bend(...q)]
      const long = Math.hypot(b[0] - a[0], b[1] - a[1]) || 1
      const way = Math.sign((middle[0] - a[0]) * (a[1] - b[1]) + (middle[1] - a[1]) * (b[0] - a[0])) / long
      const [nx, nz] = [(a[1] - b[1]) * way, (b[0] - a[0]) * way]
      // From the crossing at either end, whichever way the street is drawn: its places are the same.
      const bows = Math.max(0, ...(k < 2 ? between1(p, q) : between1(q, p)).map((o) => { const at = bend(...o); return (at[0] - a[0]) * nx + (at[1] - a[1]) * nz }))
      return { nx, nz, off: a[0] * nx + a[1] * nz + widths[k]! + bows }
    })
    const corners = sides.map((s, k): Point => {
      const before = sides[(k + 3) % 4]!
      const turn = before.nx * s.nz - before.nz * s.nx
      return [(before.off * s.nz - s.off * before.nz) / turn, (before.nx * s.off - s.nx * before.off) / turn]
    }) as [Point, Point, Point, Point]
    // Where the streets come too near each other the corners change places.
    const [a, b, c, d] = corners
    const open = sides.every((s, k) => { const o = corners[(k + 2) % 4]!; return o[0] * s.nx + o[1] * s.nz - s.off > LEAST_BLOCK })
    return open ? [a, b, d, c] : null
  }
  const riverAt = (x: number) => half * 0.34 + 90 * swings * Math.sin(x / (420 * swings) + seed)

  // Heights gather round one middle, with a smaller second one, as real cities do.
  const heart: Point = [between(-0.12, 0.12) * half, between(-0.12, 0.12) * half]
  const second: Point = [between(0.45, 0.7) * half * (random() < 0.5 ? -1 : 1), between(0.35, 0.7) * half * (random() < 0.5 ? -1 : 1)]
  const highAt = ([x, z]: Point) => {
    const [a, b] = [Math.hypot(x - heart[0], z - heart[1]) / half, Math.hypot(x - second[0], z - second[1]) / half]
    return Math.max(Math.exp(-a * a * 3.4), 0.55 * Math.exp(-b * b * 9))
  }

  const add = (block: Block, [u0, u1, v0, v1]: readonly [number, number, number, number], base: number, height: number, color: number, pitched = false) => {
    const part: CityPart = { rings: [[block.at(u0, v0), block.at(u1, v0), block.at(u1, v1), block.at(u0, v1)].flat()], base, height, color }
    if (pitched) part.pitched = true
    plan.parts.push(part)
  }
  /** Splits a length into lots, as shares of it. */
  const lots = (length: number, a: number, b: number) => {
    const out: [number, number][] = []
    for (let at = 0; at < length - 1;) {
      const left = length - at
      const w = left < a + b ? left / Math.max(1, Math.round((2 * left) / (a + b))) : between(a, b)
      out.push([at / length, Math.min(1, (at + w) / length)])
      at += w
    }
    return out
  }

  function tower(block: Block, u0: number, u1: number) {
    const top = Math.max(54, tallest * (0.28 + 0.72 * block.high) * (0.42 + 0.58 * random() ** 1.4))
    const color = random() < 0.62 ? pick(GLASS) : pick(WALLS)
    const foot = between(9, 20)
    add(block, [u0, u1, 0, 1], 0, foot, random() < 0.5 ? pick(WALLS) : color)
    // A square plan of at most 46 metres on the foot, once, or in steps.
    const [w, d] = [(u1 - u0) * block.wide, block.deep]
    const [a, b] = [(Math.min(w * between(0.66, 0.92), 46) / block.wide) / 2, (Math.min(d * between(0.6, 0.88), 46) / block.deep) / 2]
    const [mu, mv] = [(u0 + u1) / 2, 0.5]
    const steps = random() < 0.45 ? [[1, 1]] : [[between(0.5, 0.75), 1], [0.9, 0.76], [1, 0.5]]
    let from = foot
    for (const [share, size] of steps as [number, number][]) {
      const to = foot + (top - foot) * share
      add(block, [mu - a * size, mu + a * size, mv - b * size, mv + b * size], from, to, color)
      from = to
    }
  }
  function modern(block: Block) {
    for (const [u0, u1] of lots(block.wide, 14, 30)) {
      if (block.near && (u1 - u0) * block.wide > 17 && random() < block.high * 0.8 && tallest > 50) { tower(block, u0, u1); continue }
      const height = () => Math.min(tallest, (block.off > 1 ? 6 + 18 * random() ** 2 : 11 + 24 * Math.sqrt(block.high)) * between(0.75, 1.35))
      if (!block.near) add(block, [u0, u1, 0.05, 0.95], 0, height(), pick(WALLS))
      else for (const [v0, v1] of [[0, between(0.4, 0.48)], [between(0.52, 0.6), 1]] as const) add(block, [u0, u1, v0, v1], 0, height(), pick(WALLS))
    }
  }
  /** Houses side by side round a yard. */
  function old(block: Block) {
    const usual = Math.min(tallest, 11 + 8 * Math.sqrt(block.high))
    const deep = Math.min(0.36, 11 / block.deep)
    const wide = Math.min(0.36, 11 / block.wide)
    const house = (lot: readonly [number, number, number, number]) => add(block, lot, 0, usual * between(0.8, 1.2), pick(PLASTER), true)
    if (block.near && random() < 0.02 * (1 + block.high)) {
      // A church: a nave and its tower.
      const [w, d] = [9 / block.wide, 22 / block.deep]
      add(block, [0.5 - w, 0.5 + w, Math.max(0.1, 0.5 - d), Math.min(0.9, 0.5 + d)], 0, Math.min(tallest, 20), 0xc2b9a6, true)
      add(block, [0.5 - w * 0.5, 0.5 + w * 0.5, Math.max(0.02, 0.5 - d - 9 / block.deep), Math.max(0.1, 0.5 - d)], 0, tallest * between(0.7, 1), 0xb8ae9a, true)
      return
    }
    const step = block.near ? ([9, 17] as const) : ([18, 34] as const)
    for (const [u0, u1] of lots(block.wide, step[0], step[1])) { house([u0, u1, 0, deep]); house([u0, u1, 1 - deep, 1]) }
    for (const [v0, v1] of lots(block.deep * (1 - 2 * deep), step[0], step[1])) {
      const [a, b] = [deep + v0 * (1 - 2 * deep), deep + v1 * (1 - 2 * deep)]
      house([0, wide, a, b])
      house([1 - wide, 1, a, b])
    }
    if (Math.min((1 - 2 * wide) * block.wide, (1 - 2 * deep) * block.deep) > LEAST_YARD) plan.yards!.push([[block.at(wide, deep), block.at(1 - wide, deep), block.at(1 - wide, 1 - deep), block.at(wide, 1 - deep)].flat()])
  }
  function low(block: Block) {
    const whole = [block.at(0, 0), block.at(1, 0), block.at(1, 1), block.at(0, 1)].flat()
    plan.green.push([whole])
    for (const [u0, u1] of lots(block.wide, 14, 21)) for (const side of [0, 1]) {
      if (random() < 0.06) continue
      const [deep, height, color] = [between(8, 11), Math.min(tallest, between(5.5, 8)), random() < 0.5 ? pick(PLASTER) : pick(WALLS)]
      if (!block.streets[side as 0 | 1]) continue
      // Square to its street, whatever the form of the block: a house whose corners were off the square had no roof for its wings.
      const [[px, pz], [qx, qz], [bx, bz]] = [block.at(u0, side), block.at(u1, side), block.at((u0 + u1) / 2, 1 - side)]
      const front = Math.hypot(qx - px, qz - pz) || 1
      const [ux, uz] = [(qx - px) / front, (qz - pz) / front]
      const into = Math.sign((bx - px) * -uz + (bz - pz) * ux)
      const place = (u: number, v: number): Point => [px + ux * u - uz * v * into, pz + uz * u + ux * v * into]
      const { house, garage, drive } = plotOf(front, deep, (k) => luck(px, pz, k))
      // Seen from the other side of the street the corners go round the other way.
      const ring = (corners: readonly (readonly [number, number])[]) => (side ? [...corners].reverse() : corners).flatMap(([u, v]) => place(u, v))
      // At a corner that is not square one may not fit: there the garden goes on to the street.
      const within = (corners: readonly number[]) => corners.every((x, i) => i % 2 === 1 || insideRing(whole, x, corners[i + 1]!))
      if (!within(ring(house))) continue
      plan.parts.push({ rings: [ring(house)], base: 0, height, color, pitched: true })
      if (!block.near) continue
      if (garage && within(ring(garage))) plan.parts.push({ rings: [ring(garage)], base: 0, height: GARAGE, color })
      drives.push({ width: DRIVE, line: drive.flatMap(([u, v]) => place(u, v)) })
    }
  }
  const fill = { modern, old, low }[style]
  /** Whether a street was built from one crossing to the next: a suburb has dead ends and long blocks, and is no net. Its main streets run through. */
  const built = (way: 'across' | 'along', i: number, j: number) => {
    const { width } = way === 'across' ? xs[i]! : zs[j]!
    return style !== 'low' || width === streets.wide || i % 5 === 0 && way === 'across' || luck(i + seed * 0.37, j, way === 'across' ? 1 : 2) > UNBUILT[way]
  }

  for (let i = 0; i < xs.length - 1; i++) for (let j = 0; j < zs.length - 1; j++) {
    const corners = blockOf(i, j)
    if (!corners) continue
    const [a, b, c, d] = corners
    const at = (u: number, v: number): Point => [0, 1].map((k) => (a[k]! * (1 - u) + b[k]! * u) * (1 - v) + (c[k]! * (1 - u) + d[k]! * u) * v) as unknown as Point
    const middle = at(0.5, 0.5)
    // Ragged as well: one block is built where the next is still a field.
    const off = Math.hypot(middle[0], middle[1]) / half / reach(middle[0], middle[1]) + 0.5 * Math.max(0, noise(middle[0] / 240, seed, middle[1] / 240, 3))
    if (off > FAR) continue
    // Where a street was left out its ground is part of the gardens.
    for (const [way, p, q, line] of [['across', node(i, j), node(i, j + 1), xs[i]!], ['along', node(i, j), node(i + 1, j), zs[j]!]] as const) {
      if (built(way, i, j)) continue
      const wide = line.width / 2 + PAVEMENT + streets.loose
      const beside = ([x, z]: Point, by: number) => (way === 'across' ? bend(x + by, z) : bend(x, z + by))
      const along = [p, ...between1(p, q).slice(1), q]
      plan.green.push([[...along.map((o) => beside(o, -wide)), ...along.map((o) => beside(o, wide)).reverse()].flat()])
    }
    const [z0, z1] = [zs[j]!.at + zs[j]!.width / 2 + PAVEMENT, zs[j + 1]!.at - zs[j + 1]!.width / 2 - PAVEMENT]
    const wet = river && [xs[i]!, xs[i + 1]!].some(({ at: x }) => z0 < riverAt(x) + RIVER / 2 + BANK && z1 > riverAt(x) - RIVER / 2 - BANK)
    if (wet || (random() < park && off > 0.15)) { plan.green.push([[a, b, d, c].flat()]); continue }
    fill({ at, wide: Math.hypot(b[0] - a[0], b[1] - a[1]), deep: Math.hypot(c[0] - a[0], c[1] - a[1]), off, near: off < NEAR, high: highAt(middle), streets: [built('along', i, j), built('along', i, j + 1)] })
  }

  const wetAt = (x: number, z: number) => river && Math.abs(z - riverAt(x)) < RIVER / 2 + BANK
  /** A street through its crossings, bent between them as the blocks beside it are. It ends at the river unless it has a bridge. */
  const run = (width: number, nodes: readonly Point[], bridge: boolean, there: (k: number) => boolean) => {
    let line: number[] = []
    const end = () => { if (line.length > 2) plan.roads.push({ width, line } satisfies CityRoad); line = [] }
    nodes.forEach((p, k) => {
      const q = nodes[k + 1]
      if (!q) return
      if (!there(k)) {
        if (line.length) line.push(...bend(...p))
        end()
        return
      }
      for (const [x, z] of between1(p, q)) {
        const at = bend(x, z)
        if (Math.hypot(at[0], at[1]) < half * FAR * reach(at[0], at[1]) && (bridge || !wetAt(x, z))) line.push(at[0], at[1])
        else end()
      }
    })
    end()
  }
  xs.forEach(({ width }, i) => run(width, zs.map((_z, j) => node(i, j)), width === streets.wide || i % 5 === 0, (j) => built('across', i, j)))
  zs.forEach(({ width }, j) => run(width, xs.map((_x, i) => node(i, j)), false, (i) => built('along', i, j)))
  if (drives.length) plan.bare = { walks: drives, trails: [], rails: [], sand: [], rock: [], wild: [] }
  if (river) {
    const bank = (side: number) => Array.from({ length: 81 }, (_v, k) => { const x = (k / 40 - 1) * far * 1.6; return bend(x, riverAt(x) + (side * RIVER) / 2) })
    plan.water.push([[...bank(-1), ...bank(1).reverse()].flat()])
  }
  return plan
}
