import { Quaternion, Vector3 } from 'three'
import type { LabPiece, LabWallPart } from '../../types/lab/physics'
import type { Thing } from './thing'

// What is left of a fixed thing that was hit in one place (ADR-0217): a wall has a hole where the ball went through, and stands on. Its pieces hold each other
// where they touch, down to those that stand on the ground or lie on what carries them; what has lost that comes down.

/** What is this many times as high as it is thick stands on its foot; what is flatter hangs between its ends. */
const STANDS = 1.5
/** Longer than so many times its width, it is a beam or a bridge, held at its two ends only. */
const LONG = 2
/** A piece reaches the foot or an end when it comes this near to it, as a share of the whole. */
const REACHES = 0.02
/** Two pieces touch where one is so near the other, as a share of the whole. */
const TOUCHES = 0.004
/** How far from the middle of a triangle to its corners it is asked as well what lies behind it. */
const ASIDE = 0.7

const [a, b, c, out, spot, side] = [new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3(), new Vector3()]

/** The triangles of a piece, in the frame of the whole: for each its way out, how far off its plane lies, and places on it. */
function sidesOf({ points, at }: LabPiece): { out: Vector3; far: number; spots: Vector3[] }[] {
  const sides = []
  for (let i = 0; i + 8 < points.length; i += 9) {
    a.fromArray(points, i).add(at)
    b.fromArray(points, i + 3).add(at)
    c.fromArray(points, i + 6).add(at)
    out.crossVectors(spot.subVectors(b, a), side.subVectors(c, a))
    if (!(out.lengthSq() > 1e-18)) continue
    out.normalize()
    const middle = a.clone().add(b).add(c).divideScalar(3)
    sides.push({ out: out.clone(), far: out.dot(a), spots: [middle, ...[a, b, c].map((v) => middle.clone().lerp(v, ASIDE))] })
  }
  return sides
}

/** Which of the pieces touch each other, and which are held by what is not part of the thing. `turn` is how the whole stands in the scene. */
export function wallOf(cuts: readonly LabPiece[], turn: Quaternion): { founded: boolean; beside: number[] }[] {
  const [low, high] = [new Vector3(Infinity, Infinity, Infinity), new Vector3(-Infinity, -Infinity, -Infinity)]
  const boxes = cuts.map(({ points, at }) => {
    const [from, to] = [new Vector3(Infinity, Infinity, Infinity), new Vector3(-Infinity, -Infinity, -Infinity)]
    for (let i = 0; i < points.length; i += 3) { spot.fromArray(points, i).add(at); from.min(spot); to.max(spot) }
    low.min(from)
    high.max(to)
    return { from, to }
  })
  const size = high.clone().sub(low)
  const near = TOUCHES * Math.max(size.x, size.y, size.z)
  // Which of its own ways is up, as it stands in the scene.
  const up = new Vector3(0, 1, 0).applyQuaternion(turn.clone().invert())
  const ways = [0, 1, 2] as const
  const tall = ways.reduce((most, k) => (Math.abs(up.getComponent(k)) > Math.abs(up.getComponent(most)) ? k : most), 0 as 0 | 1 | 2)
  const [long, wide] = ways.filter((k) => k !== tall).sort((k, l) => size.getComponent(l) - size.getComponent(k)) as [number, number]
  const at = (k: number, box: { from: Vector3; to: Vector3 }, top: boolean) => {
    const room = REACHES * size.getComponent(k)
    return top ? box.to.getComponent(k) >= high.getComponent(k) - room : box.from.getComponent(k) <= low.getComponent(k) + room
  }
  const stands = size.getComponent(tall) >= STANDS * size.getComponent(wide)
  const held = (box: { from: Vector3; to: Vector3 }) => {
    if (stands) return at(tall, box, up.getComponent(tall) < 0)
    return at(long, box, true) || at(long, box, false) || (size.getComponent(long) < LONG * size.getComponent(wide) && (at(wide, box, true) || at(wide, box, false)))
  }
  const sides = cuts.map(sidesOf)
  const behind = (i: number, k: number) => sides[i]!.some((s) => s.spots.some((p) => sides[k]!.every((o) => o.out.dot(spot.copy(p).addScaledVector(s.out, near)) <= o.far + near / 4)))
  const beside: number[][] = cuts.map(() => [])
  for (let i = 0; i < cuts.length; i++) for (let k = i + 1; k < cuts.length; k++) {
    const apart = ways.some((w) => boxes[i]!.from.getComponent(w) > boxes[k]!.to.getComponent(w) + near || boxes[k]!.from.getComponent(w) > boxes[i]!.to.getComponent(w) + near)
    if (apart || !(behind(i, k) || behind(k, i))) continue
    beside[i]!.push(k)
    beside[k]!.push(i)
  }
  return cuts.map((_c, i) => ({ founded: held(boxes[i]!), beside: beside[i]! }))
}

/** Those that no longer hang together with one that is held. */
export function fallen(wall: ReadonlySet<LabWallPart>): LabWallPart[] {
  const stays = (part: LabWallPart) => part.thing.fixed && !part.thing.gone && !part.thing.broken
  const held = new Set([...wall].filter((p) => p.founded && stays(p)))
  for (const part of held) for (const next of part.beside) if (stays(next)) held.add(next)
  return [...wall].filter((p) => stays(p) && !held.has(p))
}

/** Puts the pieces of a part of a wall in its place: they hold on to what it held on to, each where it is near enough. */
export function putIn(wall: Set<LabWallPart>, was: LabWallPart | null, parts: LabWallPart[]): void {
  for (const part of parts) wall.add(part)
  if (!was) return
  wall.delete(was)
  for (const next of was.beside) {
    next.beside.delete(was)
    for (const part of parts) if (meets(part.thing, next.thing)) { part.beside.add(next); next.beside.add(part) }
  }
  for (const part of parts) part.founded &&= was.founded
}
/** Whether two bodies touch: asked of the engine, since the two were cut at different times. */
const meets = (one: Thing, other: Thing) => {
  const [x, y] = [one.rigid?.collider(0), other.rigid?.collider(0)]
  return !!x && !!y && x.contactCollider(y, TOUCHES * Math.max(one.radius, other.radius)) !== null
}
