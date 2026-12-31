import { Box3, type InstancedMesh, type Mesh, type Object3D, Vector3 } from 'three'
import type { LabHidden } from '../../types/lab/field'
import { behindHill, LOW } from './hill'

// What stands behind something solid is shielded from a blast (ADR-0215): a wall or a rock of the page as high as it and across the way there from where the
// blast went off, or a hill over its top. Close in,
// nothing shields: a wave goes round and over. One answer for every kind of thing: the field gives it with the cause.

/** Within so much of what the blast wrecks, nothing is shielded. */
const CLOSE = 0.35
/** How high what shields is, in the heights of what it shields. */
const HIGH_ENOUGH = 0.75
/** How high at least, in metres: also how high what is asked about is where nothing says so. */
const LEAST = 2
/** So many answers are kept for one blast: more than the ground of a city and of the land round it have points, or each pass of the front works all of them out again. */
const KEPT = 250_000
/** Places, floors and heights are told apart to a part of a metre. */
const [PARTS, WIDE, TALL] = [4, 2 ** 21, 2 ** 20]

interface Wall { box: Box3; of: Object3D }

/** How much of the line between two places, seen from above, passes over the foot of a box, from 0 at the first to 1 at the second; null where none does. */
function crosses(box: Box3, from: { x: number; z: number }, to: { x: number; z: number }): [number, number] | null {
  let [near, far] = [0, 1]
  for (const axis of ['x', 'z'] as const) {
    const way = to[axis] - from[axis]
    const [a, b] = [(box.min[axis] - from[axis]) / way, (box.max[axis] - from[axis]) / way]
    if (!way) { if (from[axis] < box.min[axis] || from[axis] > box.max[axis]) return null; continue }
    near = Math.max(near, Math.min(a, b))
    far = Math.min(far, Math.max(a, b))
  }
  return near < far ? [near, far] : null
}

/** The solid things of a scene: not what is drawn behind all, nor what the library builds of its own ground and houses (`yields`). */
function walls(scene: Object3D, metre: number): Wall[] {
  const out: Wall[] = []
  const size = new Vector3()
  const look = (o: Object3D) => {
    const own = o.userData
    if (!o.visible || own.yields || own.backdrop || own.water || own.weather || own.afloat || own.shadowed) return
    const mesh = o as Mesh
    if (mesh.isMesh && !(o as InstancedMesh).isInstancedMesh) {
      const box = new Box3().setFromObject(o, false)
      if (box.getSize(size).y >= LEAST * metre) out.push({ box, of: o })
    }
    o.children.forEach(look)
  }
  scene.children.forEach(look)
  return out
}

function under(o: Object3D | null, some: Set<Object3D>): boolean {
  for (; o; o = o.parent) if (some.has(o)) return true
  return false
}

/** Whether a box stands across the sight line from where a blast is to a place, as high as what is there. */
function screens(box: Box3, blast: Vector3, at: Vector3, high: number): boolean {
  if (box.max.y < high) return false
  const over = crosses(box, blast, at)
  if (!over) return false
  // The line must pass through it: not under what hangs in the air, nor over what is low.
  const [one, other] = over.map((t) => blast.y + (high - blast.y) * t) as [number, number]
  return box.min.y <= Math.max(one, other) && box.max.y >= Math.min(one, other)
}

/** What one blast that went off at a place is hidden by. The walls are looked for once, at the first asking. `forget` lets go of the answers kept. */
export function shelterOf(scene: Object3D, metre: number, x: number, z: number, up = 0, ground?: (x: number, z: number) => number) {
  let found: Wall[] | null = null
  /** What was found behind something, by the floor and height asked and then by place, for a front is told of many times. How close in nothing is shielded
   * grows with the front, and is not kept. */
  const known = new Map<number, Map<number, boolean>>()
  let kept = 0
  function behind(atX: number, atZ: number, foot: number, height: number, own?: Set<Object3D>): boolean {
    if (ground && behindHill(ground, { x, z, up }, { x: atX, z: atZ }, foot + height, metre)) return true
    found ??= walls(scene, metre)
    // With no land of the library the ground is taken to be level with what is asked about.
    const blast = new Vector3(x, (ground?.(x, z) ?? foot) + LOW * metre + up, z)
    const at = new Vector3(atX, foot + height / 2, atZ)
    return found.some(({ box, of }) => screens(box, blast, at, foot + height * HIGH_ENOUGH) && !box.containsPoint(at) && !box.containsPoint(new Vector3(x, box.min.y, z)) && !(own && under(of, own)))
  }
  function answers(foot: number | undefined, height: number): Map<number, boolean> {
    const [floor, tall] = [foot === undefined ? 0 : Math.round((foot / metre) * PARTS), Math.round((height / metre) * PARTS)]
    // A floor that was not said is told apart from one said to be 0.
    const key = (floor * TALL + tall) * 2 + (foot === undefined ? 0 : 1)
    let of = known.get(key)
    if (!of) known.set(key, (of = new Map()))
    return of
  }
  /** `near` is how far from its middle the blast brings down what stands. */
  const reaching = (near: number): LabHidden => (atX, atZ, foot, height = LEAST * metre, own) => {
    if (Math.hypot(atX - x, atZ - z) <= near * CLOSE) return false
    // How high the ground is there is asked only where no answer is kept: it is not free either.
    const stands = () => foot ?? ground?.(atX, atZ) ?? 0
    // What is left out of its own shielding differs from one asking to the next.
    if (own) return behind(atX, atZ, stands(), height, own)
    const [i, k] = [atX, atZ].map((v) => Math.round((v / metre) * PARTS) + WIDE / 2) as [number, number]
    const place = i * WIDE + k
    let is = answers(foot, height).get(place)
    if (is === undefined) {
      if (kept >= KEPT) { known.clear(); kept = 0 }
      answers(foot, height).set(place, (is = behind(atX, atZ, stands(), height)))
      kept++
    }
    return is
  }
  return Object.assign(reaching, { forget: () => { known.clear(); kept = 0 } })
}
