import { Box3, type InstancedMesh, type Mesh, type Object3D, Vector3 } from 'three'

// What stands behind something solid is shielded from a blast (ADR-0215): a wall or a rock of the page as high as it, or a hill over its roof. Close in,
// nothing shields: a wave goes round and over.

/** Within so much of what the blast wrecks, nothing is shielded. */
const CLOSE = 0.35
/** How high what shields is, in the heights of what it shields. */
const HIGH_ENOUGH = 0.75
/** How high at least, in metres, and how many places of the line are asked for a hill. */
const [LEAST, STEPS] = [2, 12]

type At = { x: number; y: number; z: number }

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

/** The solid things of a scene that are not among `houses`, looked for once for each blast. */
function walls(scene: Object3D, houses: Set<Object3D>, metre: number): Box3[] {
  const out: Box3[] = []
  const size = new Vector3()
  const look = (o: Object3D) => {
    const own = o.userData
    if (!o.visible || houses.has(o) || own.backdrop || own.water || own.weather || own.afloat || own.shadowed) return
    const mesh = o as Mesh
    if (mesh.isMesh && !(o as InstancedMesh).isInstancedMesh) {
      const box = new Box3().setFromObject(o, false)
      if (box.getSize(size).y >= LEAST * metre) out.push(box)
    }
    o.children.forEach(look)
  }
  scene.children.forEach(look)
  return out
}

/** For one blast at x, z that wrecks to `radius`: whether something of so great a height, with its middle there, is behind something. */
export function shelterOf(scene: Object3D, houses: Set<Object3D>, metre: number, x: number, z: number, radius: number, ground?: (x: number, z: number) => number) {
  let found: Box3[] | null = null
  return (at: At, height: number): boolean => {
    if (Math.hypot(at.x - x, at.z - z) <= radius * CLOSE) return false
    const foot = at.y - height / 2
    // A hill shields what it rises between: above the line from the blast to the roof, so that nothing below a summit is hidden by its own slope.
    if (ground) {
      const from = ground(x, z) + LEAST * metre
      for (let i = 1; i < STEPS; i++) {
        const t = i / STEPS
        if (ground(x + (at.x - x) * t, z + (at.z - z) * t) > from + (foot + height - from) * t) return true
      }
    }
    found ??= walls(scene, houses, metre)
    return found.some((box) => box.max.y >= foot + height * HIGH_ENOUGH && !box.containsPoint(at as Vector3) && !box.containsPoint(new Vector3(x, box.min.y, z)) && crosses(box, { x, z }, at))
  }
}
