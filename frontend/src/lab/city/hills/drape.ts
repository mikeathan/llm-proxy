import { BufferAttribute, BufferGeometry, ShapeUtils, Vector2 } from 'three'
import type { LabNet } from '../../../types/lab/hills'
import { areasOf } from '../shapes'

// Lays what is flat, such as a street or a park, on a ground with hills (ADR-0229). It is cut along the very triangles the ground is drawn with, so each piece is
// even with what lies under it: cut any other way the ground comes up through a street at every crease.

/** Less than this of a piece, in square metres, is left out. */
const SLIVER = 1e-5

/** The line before a place. */
function before(lines: readonly number[], v: number): number {
  let [a, b] = [0, lines.length - 2]
  while (a < b) { const m = (a + b + 1) >> 1; if (lines[m]! <= v) a = m; else b = m - 1 }
  return a
}

/** A corner: its x and z, and then all else it has, which runs evenly over the shape. */
type Corner = readonly number[]
/** The part of a shape where `side` is not below 0; `side` runs evenly from place to place. */
function keep(shape: readonly Corner[], side: (c: Corner) => number): readonly Corner[] {
  const sides = shape.map(side)
  if (sides.every((v) => v >= 0)) return shape
  const out: Corner[] = []
  for (let i = 0; i < shape.length; i++) {
    const j = (i + 1) % shape.length
    const [p, q, a, b] = [shape[i]!, shape[j]!, sides[i]!, sides[j]!]
    if (a >= 0) out.push(p)
    if ((a > 0 && b < 0) || (a < 0 && b > 0)) { const t = a / (a - b); out.push(p.map((v, k) => v + (q[k]! - v) * t)) }
  }
  return out
}
function areaOf(shape: readonly Corner[]): number {
  let sum = 0
  for (let i = 0; i < shape.length; i++) { const [p, q] = [shape[i]!, shape[(i + 1) % shape.length]!]; sum += p[0]! * q[1]! - q[0]! * p[1]! }
  return Math.abs(sum) / 2
}
const between = (shape: readonly Corner[], axis: 0 | 1) => shape.reduce<[number, number]>(([a, b], c) => [Math.min(a, c[axis]!), Math.max(b, c[axis]!)], [Infinity, -Infinity])

/** Calls with what of a shape and its holes lies in each triangle of the net, with the corners of that triangle. `skips` names squares that are not asked about. */
function eachPiece(rings: readonly (readonly Corner[])[], { lines, cutAt }: LabNet, act: (pieces: (readonly Corner[])[], tri: Tri) => void, skips?: (i: number, k: number) => boolean) {
  const some = (of: readonly (readonly Corner[])[], side: (c: Corner) => number) => of.map((ring) => keep(ring, side)).filter((ring, r) => !r || ring.length > 2)
  const [low, high] = between(rings[0]!, 1)
  for (let k = before(lines, low); k <= before(lines, high); k++) {
    const [z0, z1] = [lines[k]!, lines[k + 1]!]
    const row = some(some(rings, (c) => c[1]! - z0), (c) => z1 - c[1]!)
    if (row[0]!.length < 3) continue
    const [left, right] = between(row[0]!, 0)
    for (let i = before(lines, left); i <= before(lines, right); i++) {
      if (skips?.(i, k)) continue
      const [x0, x1] = [lines[i]!, lines[i + 1]!]
      const square = some(some(row, (c) => c[0]! - x0), (c) => x1 - c[0]!)
      if (square[0]!.length < 3) continue
      // How far across the square a place lies.
      const [u, w] = [(c: Corner) => (c[0]! - x0) / (x1 - x0), (c: Corner) => (c[1]! - z0) / (z1 - z0)]
      const halves: readonly (readonly [(c: Corner) => number, Tri])[] = cutAt(i, k)
        ? [[(c) => 1 - u(c) - w(c), [[i, k], [i + 1, k], [i, k + 1]]], [(c) => u(c) + w(c) - 1, [[i + 1, k + 1], [i, k + 1], [i + 1, k]]]]
        : [[(c) => u(c) - w(c), [[i, k], [i + 1, k], [i + 1, k + 1]]], [(c) => w(c) - u(c), [[i, k], [i, k + 1], [i + 1, k + 1]]]]
      for (const [side, tri] of halves) { const half = some(square, side); if (half[0]!.length > 2 && areaOf(half[0]!) > SLIVER) act(half, tri) }
    }
  }
}
type Tri = readonly [readonly [number, number], readonly [number, number], readonly [number, number]]

/** What is laid so far: numbers for each name, `sizes` of them to a point, the first being the height over the ground. */
function layer(net: LabNet, base: number, names: readonly string[], sizes: readonly number[], over?: (x: number, z: number) => number) {
  const { lines } = net
  const [position, normal, index]: [number[], number[], number[]] = [[], [], []]
  const out = names.map((): number[] => [])
  return {
    /** Puts the corners of pieces on one triangle of the ground, and gives the number of the first. */
    put(corners: readonly Corner[], [[ai, ak], [bi, bk], [ci, ck]]: Tri): number {
      const from = position.length / 3
      const [ax, az, bx, bz, cx, cz] = [lines[ai]!, lines[ak]!, lines[bi]!, lines[bk]!, lines[ci]!, lines[ck]!]
      const whole = (bx - ax) * (cz - az) - (cx - ax) * (bz - az)
      for (const c of corners) {
        const [x, z] = [c[0]!, c[1]!]
        const v = ((x - ax) * (cz - az) - (cx - ax) * (z - az)) / whole
        const w = ((bx - ax) * (z - az) - (x - ax) * (bz - az)) / whole
        const mix = (a: number, b: number, d: number) => a * (1 - v - w) + b * v + d * w
        position.push(x, c[2]! + Math.max(mix(net.y(ai, ak), net.y(bi, bk), net.y(ci, ck)) - base, over?.(x, z) ?? -Infinity), z)
        for (const axis of [0, 1, 2] as const) normal.push(mix(net.normal(ai, ak, axis), net.normal(bi, bk, axis), net.normal(ci, ck, axis)))
        let k = 3
        names.forEach((_name, n) => { for (let s = 0; s < sizes[n]!; s++) out[n]!.push(c[k++]!) })
      }
      return from
    },
    /** A triangle of three of them, the way round that is seen from above. */
    face(a: number, b: number, c: number) {
      const at = (v: number) => [position[3 * v]!, position[3 * v + 2]!] as const
      const [[px, pz], [qx, qz], [rx, rz]] = [at(a), at(b), at(c)]
      if ((qz - pz) * (rx - px) - (qx - px) * (rz - pz) >= 0) index.push(a, b, c)
      else index.push(a, c, b)
    },
    geometry() {
      const made = new BufferGeometry()
      made.setAttribute('position', new BufferAttribute(new Float32Array(position), 3))
      made.setAttribute('normal', new BufferAttribute(new Float32Array(normal), 3))
      names.forEach((name, k) => made.setAttribute(name, new BufferAttribute(new Float32Array(out[k]!), sizes[k]!)))
      made.setIndex(index)
      return made
    },
  }
}

/** Which squares of the net the edges of an area cross, and which lie whole in it. */
function squaresOf(area: number[][], lines: readonly number[]) {
  const n = lines.length
  const crossed = new Set<number>()
  let [x0, x1, z0, z1] = [Infinity, -Infinity, Infinity, -Infinity]
  for (const ring of area) for (let i = 0; i < ring.length; i += 2) {
    const [ax, az, bx, bz] = [ring[i]!, ring[i + 1]!, ring[(i + 2) % ring.length]!, ring[(i + 3) % ring.length]!]
    ;[x0, x1, z0, z1] = [Math.min(x0, ax), Math.max(x1, ax), Math.min(z0, az), Math.max(z1, az)]
    const [low, high] = [Math.min(az, bz), Math.max(az, bz)]
    const xAt = (z: number) => ax + ((bx - ax) * (Math.max(low, Math.min(high, z)) - az)) / (bz - az)
    for (let k = before(lines, low); k <= before(lines, high); k++) {
      // The part of the edge in this row.
      const [p, q] = bz === az ? [ax, bx] : [xAt(lines[k]!), xAt(lines[k + 1]!)]
      for (let j = before(lines, Math.min(p, q)); j <= before(lines, Math.max(p, q)); j++) crossed.add(k * n + j)
    }
  }
  const inside = areasOf([area])
  const whole: [number, number][] = []
  for (let k = before(lines, z0); k <= before(lines, z1); k++) {
    // From one edge to the next it is all in or all out.
    let now: boolean | null = null
    for (let i = before(lines, x0); i <= before(lines, x1); i++) {
      if (crossed.has(k * n + i)) { now = null; continue }
      now ??= inside((lines[i]! + lines[i + 1]!) / 2, (lines[k]! + lines[k + 1]!) / 2)
      if (now) whole.push([i, k])
    }
  }
  return { crossed, whole }
}

/** An area of the map may be several that lie apart, one after the other: a ring that turns as the first is a new one, and the others are its holes. */
function apart(area: readonly number[][]): number[][][] {
  const turnOf = (ring: readonly number[]) => Math.sign(ShapeUtils.area(Array.from({ length: ring.length / 2 }, (_v, i) => new Vector2(ring[2 * i]!, ring[2 * i + 1]!))))
  const out: number[][][] = []
  let first = 0
  for (const ring of area) {
    const turn = turnOf(ring)
    first ||= turn
    if (!turn) continue
    if (turn === first) out.push([ring])
    else out[out.length - 1]!.push(ring)
  }
  return out
}

/** Areas laid on the ground so high over it, all as one. Squares that lie whole in one are laid as they are, and only those at its edge are cut: a lake came out as
 * a hundred thousand slivers. */
export function drapeAreas(areas: readonly number[][][], y: number, net: LabNet, base: number): BufferGeometry {
  const n = net.lines.length
  const laid = layer(net, base, [], [])
  const corner = (i: number, k: number): Corner => [net.lines[i]!, net.lines[k]!, y]
  for (const area of areas.flatMap(apart)) {
    const { crossed, whole } = squaresOf(area, net.lines)
    for (const [i, k] of whole) {
      const from = laid.put([corner(i, k), corner(i + 1, k), corner(i, k + 1)], [[i, k], [i + 1, k], [i, k + 1]])
      laid.put([corner(i + 1, k + 1)], [[i + 1, k + 1], [i, k + 1], [i + 1, k]])
      if (net.cutAt(i, k)) { laid.face(from, from + 1, from + 2); laid.face(from + 1, from + 2, from + 3) } else { laid.face(from, from + 1, from + 3); laid.face(from, from + 2, from + 3) }
    }
    const rings = area.map((ring) => Array.from({ length: ring.length / 2 }, (_v, i): Corner => [ring[2 * i]!, ring[2 * i + 1]!, y]))
    eachPiece(rings, net, (pieces, tri) => {
      const [outline, ...holes] = pieces.map((piece) => piece.map((c) => new Vector2(c[0], c[1])))
      const from = laid.put(pieces.flat(), tri)
      for (const [a, b, c] of ShapeUtils.triangulateShape(outline!, holes) as [number, number, number][]) laid.face(from + a, from + b, from + c)
    }, (i, k) => !crossed.has(k * n + i))
  }
  return laid.geometry()
}

/** Whether a shape of four corners bulges everywhere, so that it may be cut as one. */
function bulges(shape: readonly Corner[]): boolean {
  const turns = shape.map((p, i) => { const [q, r] = [shape[(i + 1) % 4]!, shape[(i + 2) % 4]!]; return (q[0]! - p[0]!) * (r[1]! - q[1]!) - (q[1]! - p[1]!) * (r[0]! - q[0]!) })
  return turns.every((t) => t > 0) || turns.every((t) => t < 0)
}

/** Lays ribbons, such as streets, with all that their points know. `base` is the height of the ground in the net where that of the city is 0; `over` may hold what is
 * higher than the ground, as a bridge does. */
export function drape(flat: BufferGeometry, net: LabNet, base: number, over?: (x: number, z: number) => number): BufferGeometry {
  const names = Object.keys(flat.attributes).filter((name) => name !== 'normal' && name !== 'position')
  const laid = layer(net, base, names, names.map((name) => flat.attributes[name]!.itemSize), over)
  const [at, index] = [flat.attributes.position!, flat.index!]
  const corner = (v: number): Corner => [at.getX(v), at.getZ(v), at.getY(v), ...names.flatMap((name) => { const a = flat.attributes[name]!; return Array.from({ length: a.itemSize }, (_v, c) => a.getComponent(v, c)) })]
  const lay = (shape: readonly Corner[]) => eachPiece([shape], net, ([piece], tri) => {
    const from = laid.put(piece!, tri)
    for (let i = 1; i < piece!.length - 1; i++) laid.face(from, from + i, from + i + 1)
  })
  for (let t = 0; t < index.count; t += 3) {
    const [a, b, c] = [0, 1, 2].map((k) => index.getX(t + k)) as [number, number, number]
    // The two halves of one length of a ribbon (shapes.ts, streets.ts), where it is no bend that folds on itself.
    if (t + 5 < index.count && index.getX(t + 3) === c && index.getX(t + 4) === b) {
      const four = [a, b, index.getX(t + 5), c].map(corner)
      if (bulges(four)) { lay(four); t += 3; continue }
    }
    lay([a, b, c].map(corner))
  }
  flat.dispose()
  return laid.geometry()
}
