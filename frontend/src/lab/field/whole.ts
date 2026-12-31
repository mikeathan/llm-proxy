import { Box3, type Object3D } from 'three'

// The whole thing a mesh of a page is a part of: a wall's house. One answer for what is tapped (touch/touch.ts) and what is run into (physics/around.ts).

/** A thing larger than this, in metres, is ground or a whole town, and is not broken as one. */
const [HIGH, WIDE] = [16, 22]

/** The widest group round a part that is still of a building's size; null where the part itself is larger. */
export function wholeOf(scene: Object3D, part: Object3D, metre: number): Object3D | null {
  const size = new Box3()
  const fits = (o: Object3D) => {
    if (o.userData.backdrop || size.setFromObject(o).isEmpty()) return false
    return size.max.y - size.min.y <= HIGH * metre && Math.max(size.max.x - size.min.x, size.max.z - size.min.z) <= WIDE * metre
  }
  if (!fits(part)) return null
  let thing = part
  while (thing.parent && thing.parent !== scene && fits(thing.parent)) thing = thing.parent
  return thing
}
