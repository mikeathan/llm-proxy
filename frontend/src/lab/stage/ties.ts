import { type Material, type Mesh, type Object3D, ShaderMaterial } from 'three'
import { isBackdrop } from '../camera/framing'

// Two faces on one plane, such as a stripe whose side lies in the side of a hull, are decided anew for every pixel by the last digit of a depth, and flicker as
// anything moves. Pages are written without seeing their picture, so the stage settles it: each material is drawn a hair nearer than the one the page added
// before it. The hair is a few steps of the depth buffer: faces that lie apart, even by little, are drawn as they stand.

/** How many places there are in one object; materials past the last one share it. */
const LAST = 8
/** A place is so many steps of the depth buffer nearer, and so much more on a face seen at a slant. What the library lays over a floor (water, liquid, roads)
 * is set nearer than the last place. */
const UNITS = 2
const SLANT = 0.1

const places = new WeakMap<Material, number>()

/** The object a mesh is part of: the group that stands in the scene, or the scene itself for a mesh that stands there alone. */
function objectOf(scene: Object3D, o: Object3D): Object3D {
  let top = o
  while (top.parent && top.parent !== scene) top = top.parent
  return top === o ? scene : top
}

export function breakTies(scene: Object3D): void {
  /** The highest place taken in each object, as far as it has been gone through. */
  const taken = new Map<Object3D, number>()
  scene.traverse((o) => {
    const mesh = o as Mesh
    if (!mesh.isMesh || isBackdrop(o)) return
    const object = objectOf(scene, o)
    for (const m of [mesh.material].flat()) {
      const at = place(m, Math.min(LAST, (taken.get(object) ?? -1) + 1))
      if (at !== undefined) taken.set(object, Math.max(at, taken.get(object) ?? 0))
    }
  })
}

/** The place of a material, given `next` where it has none yet; undefined for one that is left alone. */
function place(m: Material, next: number): number | undefined {
  const known = places.get(m)
  // An offset the page set is its own; a copy of one of ours carries the mark, and gets a place of its own.
  if (known !== undefined || m instanceof ShaderMaterial || (m.polygonOffset && !m.userData.tie)) return known
  places.set(m, next)
  m.userData.tie = true
  Object.assign(m, next ? { polygonOffset: true, polygonOffsetUnits: -UNITS * next, polygonOffsetFactor: -SLANT * next } : { polygonOffset: false })
  return next
}
