import { Euler, Vector3 } from 'three'
import type { LabSceneShares, LabWaterWall } from '../../types/lab'
import type { LabSolid } from '../../types/lab/physics'
import { boxOf } from './bodies'
import type { Thing } from './thing'

// What stands fixed in the flowing water of a scene and rises out of it holds it back (ADR-0209): a dam, a sea wall, a pier. It does so by being there, lets
// the water over it where that stands higher than its top, and through when it breaks, comes loose or is taken away.

/** A wall must stand so much above the land it is on, in metres, to hold anything back. */
const RISES = 0.5
/** A wall says how high a lake behind it may stand only where it is so thick, in metres: a rail or a lamp post on a dam is no part of its height. */
const THICK = 1
/** What is flatter than this share of its narrower side is a floor or a sheet of ground, not a wall. */
const SHEET = 0.15
/** A thing this wide both ways, as a share of the water's square, is the ground itself. */
const GROUND_WIDE = 0.25
/** Places along its longer side where it is asked whether it reaches the land: what stands on legs or spans a gap lets the water under. */
const ALONG = [-0.45, -0.225, 0, 0.225, 0.45]
/** Moved or turned by less than this, a thing stands where it did. */
const STANDS = 0.0005
/** Turned over further than this from upright, a thing is taken as the box round it. */
const UPRIGHT = 0.9

/** `pose` is where the thing stood when its walls were made. */
interface Held { pose: number[]; walls: LabWaterWall[] }

interface Box { x: number; z: number; width: number; deep: number; turn: number; low: number; high: number }

/** Whether a thing is where it was: looked at every step, so nothing is made for it. */
const stays = ({ p, q }: Thing, pose: readonly number[]) =>
  Math.abs(p.x - pose[0]!) < STANDS && Math.abs(p.y - pose[1]!) < STANDS && Math.abs(p.z - pose[2]!) < STANDS && Math.abs(q.y - pose[3]!) < STANDS && Math.abs(q.w - pose[4]!) < STANDS

const [corner, up, turned] = [new Vector3(), new Vector3(), new Euler()]

/** The box one shape of a thing takes up, seen from above and turned as the thing is. Each shape counts by itself: a group of posts and a deck is no solid
 * block, and four walls leave their middle open. */
function placed(thing: Thing, solid: LabSolid): Box {
  const { half, middle } = boxOf([solid])
  const upright = up.set(0, 1, 0).applyQuaternion(thing.q).y > UPRIGHT
  const turn = upright ? turned.setFromQuaternion(thing.q, 'YXZ').y : 0
  const [c, s] = [Math.cos(turn), Math.sin(turn)]
  let [u0, u1, v0, v1, low, high] = [Infinity, -Infinity, Infinity, -Infinity, Infinity, -Infinity]
  for (let i = 0; i < 8; i++) {
    corner.set(i & 1 ? 1 : -1, i & 2 ? 1 : -1, i & 4 ? 1 : -1).multiply(half).add(middle).applyQuaternion(thing.q).add(thing.p)
    const [u, v] = [corner.x * c - corner.z * s, corner.x * s + corner.z * c]
    u0 = Math.min(u0, u); u1 = Math.max(u1, u)
    v0 = Math.min(v0, v); v1 = Math.max(v1, v)
    low = Math.min(low, corner.y); high = Math.max(high, corner.y)
  }
  const [u, v] = [(u0 + u1) / 2, (v0 + v1) / 2]
  return { x: u * c + v * s, z: -u * s + v * c, width: u1 - u0, deep: v1 - v0, turn, low, high }
}

/** Whether a box stands on the land under the water and out of it far enough to hold some back. */
export function holds(box: Box, { size, cells, land }: NonNullable<LabSceneShares['bed']>, metre: number): boolean {
  const { x, z, width, deep, turn, low, high } = box
  if (high - low <= SHEET * Math.min(width, deep) || Math.min(width, deep) > GROUND_WIDE * size) return false
  const cell = size / (cells - 1)
  const at = (v: number) => Math.max(0, Math.min(cells - 1, Math.round((v + size / 2) / cell)))
  const under = (px: number, pz: number) => land[at(pz) * cells + at(px)]!
  if (high - under(x, z) <= RISES * metre) return false
  const [c, s] = [Math.cos(turn), Math.sin(turn)]
  return ALONG.every((share) => {
    const [u, v] = width > deep ? [share * width, 0] : [0, share * deep]
    return low <= under(x + u * c + v * s, z - u * s + v * c) + cell
  })
}

export function damsOf(shares: LabSceneShares) {
  const held = new Map<Thing, Held>()
  const loosen = (thing: Thing) => {
    for (const wall of held.get(thing)?.walls ?? []) wall.remove()
    held.delete(thing)
  }
  /** Called each step: it works out a thing again only when it has moved. */
  return function meet(things: readonly Thing[], metre: number): void {
    const { bed, barrier } = shares
    if (!bed || !barrier) return
    for (const thing of held.keys()) if (!thing.fixed || thing.gone || thing.broken || !thing.rigid) loosen(thing)
    for (const thing of things) {
      if (!thing.fixed || thing.gone || thing.broken || !thing.rigid) continue
      const before = held.get(thing)
      if (before && stays(thing, before.pose)) continue
      loosen(thing)
      const boxes = thing.solids.map((solid) => placed(thing, solid)).filter((box) => holds(box, bed, metre))
      const { p, q } = thing
      held.set(thing, { pose: [p.x, p.y, p.z, q.y, q.w], walls: boxes.map((box) => barrier(box.x, box.z, box.width, box.deep, box.turn, box.high, Math.min(box.width, box.deep) < THICK * metre)) })
    }
  }
}
