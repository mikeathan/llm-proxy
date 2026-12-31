import { Box3, type InstancedMesh, type Mesh, type Object3D, Vector3 } from 'three'
import type { LabHidden } from '../../types/lab/field'
import { behindHill } from './hill'

// What stands behind something solid is shielded from a blast (ADR-0215): a wall or a rock of the page as high as it, or a hill over its top. Close in,
// nothing shields: a wave goes round and over. One answer for every kind of thing: the field gives it with the cause.

/** Within so much of what the blast wrecks, nothing is shielded. */
const CLOSE = 0.35
/** How high what shields is, in the heights of what it shields. */
const HIGH_ENOUGH = 0.75
/** How high at least, in metres: also how high what is asked about is where nothing says so. */
const LEAST = 2
/** So many answers are kept for one blast. */
const KEPT = 20_000

interface Wall { box: Box3; of: Object3D }

/** Whether the line between two places, seen from above, passes over the foot of a box. */
function crosses(box: Box3, from: { x: number; z: number }, to: { x: number; z: number }): boolean {
  let [near, far] = [0, 1]
  for (const axis of ['x', 'z'] as const) {
    const way = to[axis] - from[axis]
    const [a, b] = [(box.min[axis] - from[axis]) / way, (box.max[axis] - from[axis]) / way]
    if (!way) { if (from[axis] < box.min[axis] || from[axis] > box.max[axis]) return false; continue }
    near = Math.max(near, Math.min(a, b))
    far = Math.min(far, Math.max(a, b))
  }
  return near < far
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

/** What one blast that went off at a place is hidden by. The walls are looked for once, at the first asking. */
export function shelterOf(scene: Object3D, metre: number, x: number, z: number, up = 0, ground?: (x: number, z: number) => number) {
  let found: Wall[] | null = null
  /** What was found behind something, for a front is told of many times. How close in nothing is shielded grows with the front, and is not kept. */
  const known = new Map<string, boolean>()
  function behind(atX: number, atZ: number, foot: number, height: number, own?: Set<Object3D>): boolean {
    if (ground && behindHill(ground, { x, z, up }, { x: atX, z: atZ }, foot + height, metre)) return true
    // One that went off high in the air comes over every wall.
    if (up > LEAST * metre) return false
    found ??= walls(scene, metre)
    const at = new Vector3(atX, foot + height / 2, atZ)
    return found.some(({ box, of }) => box.max.y >= foot + height * HIGH_ENOUGH && crosses(box, { x, z }, at) && !box.containsPoint(at) && !box.containsPoint(new Vector3(x, box.min.y, z)) && !(own && under(of, own)))
  }
  /** `near` is how far from its middle the blast brings down what stands. */
  return (near: number): LabHidden => (atX, atZ, foot = ground?.(atX, atZ) ?? 0, height = LEAST * metre, own) => {
    if (Math.hypot(atX - x, atZ - z) <= near * CLOSE) return false
    // What is left out of its own shielding differs from one asking to the next.
    if (own) return behind(atX, atZ, foot, height, own)
    const key = `${atX} ${atZ} ${foot} ${height}`
    let is = known.get(key)
    if (is === undefined) {
      if (known.size >= KEPT) known.clear()
      known.set(key, (is = behind(atX, atZ, foot, height)))
    }
    return is
  }
}
