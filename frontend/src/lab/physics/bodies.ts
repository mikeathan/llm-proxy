import { Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { LabEngine as Engine, LabSolid } from '../../types/lab/physics'

// The shapes things have for the engine (ADR-0193): the simple form where a mesh has one, the smallest solid without hollows for a loose thing, and every
// triangle for one that stays where it is.

/** Flatter than this share of its length a shape has no thickness of its own. */
const FLAT = 1e-3
/** How thick a flat floor reaches down, and how thick any other sheet is, in metres. */
const FLOOR = 1
const SHEET = 0.02
const MOST_HULL = 1200

/** The box round shapes in the frame of their body. */
export function boxOf(solids: readonly LabSolid[]): { half: Vector3; middle: Vector3 } {
  const [low, high, v] = [new Vector3(Infinity, Infinity, Infinity), new Vector3(-Infinity, -Infinity, -Infinity), new Vector3()]
  for (const { points } of solids) for (let i = 0; i < points.length; i += 3) { v.fromArray(points, i); low.min(v); high.max(v) }
  if (!(high.x >= low.x)) return { half: new Vector3(), middle: new Vector3() }
  return { half: high.clone().sub(low).multiplyScalar(0.5), middle: high.add(low).multiplyScalar(0.5) }
}

/** What was built to stay fits its neighbours to the last digit, or runs into them a little. Once it is let go it has so much play, as a share of its size: without any, those gripped it from all
 * sides, and the released part of a dam stood where it was while the lake ran through it (ADR-0224). */
export const PLAY = 0.99

/** Shapes with that play all round, about their common middle. */
export function eased(solids: readonly LabSolid[]): LabSolid[] {
  const { middle } = boxOf(solids)
  const to = (v: Vector3) => v.clone().sub(middle).multiplyScalar(PLAY).add(middle)
  return solids.map((solid) => {
    const points = Float32Array.from(solid.points, (v, i) => { const m = middle.getComponent(i % 3); return m + (v - m) * PLAY })
    const { form } = solid
    const less = !form ? form : form.kind === 'box' ? { ...form, half: form.half.clone().multiplyScalar(PLAY) }
      : form.kind === 'ball' ? { ...form, radius: form.radius * PLAY } : { ...form, half: form.half * PLAY, radius: form.radius * PLAY }
    return { ...solid, points, form: less, at: to(solid.at) }
  })
}

/** The points of a flat shape as a sheet, so that it can break; any other as they are. */
export function thickened(points: Float32Array, metre: number): Float32Array {
  const sides = boxOf([{ points } as LabSolid]).half.toArray()
  const thin = sides.indexOf(Math.min(...sides))
  if (!points.length || sides[thin]! >= FLAT * Math.max(...sides)) return points
  const both = new Float32Array(points.length * 2)
  both.set(points)
  both.set(points, points.length)
  for (let i = thin; i < both.length; i += 3) both[i]! += ((i < points.length ? 1 : -1) * SHEET * metre) / 2
  return both
}

function thinned(points: Float32Array): Float32Array {
  const every = Math.ceil(points.length / 3 / MOST_HULL)
  if (every < 2) return points
  const few: number[] = []
  for (let i = 0; i < points.length / 3; i += every) few.push(points[3 * i]!, points[3 * i + 1]!, points[3 * i + 2]!)
  return new Float32Array(few)
}

/** A flat shape as a slab. A floor reaches down from its face, so that nothing falls through; any other sheet has its face in the middle. */
function slab(R: Engine, solid: LabSolid, thin: number, up: Vector3, metre: number): RAPIER.ColliderDesc | null {
  const { half, middle } = boxOf([solid])
  const normal = new Vector3().setComponent(thin, 1)
  const facing = normal.dot(up)
  const isFloor = Math.abs(facing) > 0.9
  const thick = (isFloor ? FLOOR : SHEET) * metre
  const [from, to] = isFloor ? (facing > 0 ? [-thick, 0] : [0, thick]) : [-thick / 2, thick / 2]
  const [a, b] = [0, 1, 2].filter((k) => k !== thin) as [number, number]
  // A sheet whose corners are all there is a rectangle; any other keeps its outline.
  const corners = [[-1, -1], [1, -1], [1, 1], [-1, 1]].map(([s, t]) => new Vector3().copy(middle).setComponent(a, middle.getComponent(a) + s! * half.getComponent(a)).setComponent(b, middle.getComponent(b) + t! * half.getComponent(b)))
  const v = new Vector3()
  const near = 1e-3 * half.length()
  const met = corners.filter((c) => { for (let i = 0; i < solid.points.length; i += 3) if (v.fromArray(solid.points, i).distanceTo(c) < near) return true; return false })
  const rim = met.length === 4 ? new Float32Array(corners.flatMap((c) => c.toArray())) : thinned(solid.points)
  const both = new Float32Array(rim.length * 2)
  for (let i = 0; i < rim.length; i += 3) for (const [k, off] of [[0, from], [1, to]] as const) v.fromArray(rim, i).addScaledVector(normal, off).toArray(both, i + k * rim.length)
  return R.ColliderDesc.convexHull(both)
}

/** `up` is the way up in the frame of the body. */
export function colliderOf(R: Engine, solid: LabSolid, fixed: boolean, up: Vector3, metre: number): RAPIER.ColliderDesc | null {
  const { form, points } = solid
  const C = R.ColliderDesc
  if (form) {
    const least = 1e-4 * metre
    const desc = form.kind === 'box' ? C.cuboid(Math.max(least, form.half.x), Math.max(least, form.half.y), Math.max(least, form.half.z))
      : form.kind === 'ball' ? C.ball(form.radius)
      : form.kind === 'cylinder' ? C.cylinder(form.half, form.radius) : form.kind === 'cone' ? C.cone(form.half, form.radius) : C.capsule(form.half, form.radius)
    return desc.setTranslation(solid.at.x, solid.at.y, solid.at.z).setRotation(solid.turn)
  }
  if (points.length < 9) return null
  const { half } = boxOf([solid])
  const sides = half.toArray()
  const thin = sides.indexOf(Math.min(...sides))
  if (sides[thin]! < FLAT * Math.max(...sides)) return slab(R, solid, thin, fixed ? up : new Vector3(), metre)
  if (fixed) return C.trimesh(points, solid.index ?? Uint32Array.from({ length: Math.floor(points.length / 9) * 3 }, (_v, i) => i), R.TriMeshFlags.FIX_INTERNAL_EDGES)
  return C.convexHull(thinned(points)) ?? C.cuboid(half.x, half.y, half.z)
}

/** How much of the air or water its box would meet a shape really meets: a box all of it, a ball its round face times how easily it is passed. */
const SLIP = { box: 1, ball: 0.37, cylinder: 0.7, cone: 0.5, capsule: 0.45 } as const
/** By the largest of its shapes; 1 where that one has no simple form. */
export function slipOf(solids: readonly LabSolid[]): number {
  let [most, slip] = [0, 1]
  for (const solid of solids) {
    const { half } = boxOf([solid])
    const size = half.x * half.y * half.z
    if (size > most) [most, slip] = [size, solid.form ? SLIP[solid.form.kind] : 1]
  }
  return slip
}

/** The turn that lays the x axis along a direction. */
export const alongX = (way: Vector3) => new Quaternion().setFromUnitVectors(new Vector3(1, 0, 0), way.clone().normalize())
