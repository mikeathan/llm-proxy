import { type Material, type Mesh, type Scene, Vector3 } from 'three'
import { ownGround } from '../camera/cameraFloor'
import { topsOf } from '../camera/groundIndex'
import type { LabSceneShares } from '../../types/lab'
import type { LabFooting } from '../../types/lab/solids'

// The solid ground of a scene at a place, one answer for all that stands, walks, falls or lies: that of the library's land or city, or the one the page drew
// itself, or the bed of the water. Not the surface of the water, which is for the camera (cameraFloor.ts).

/** What is seen through is no ground: a sea that a page drew lies over it. */
const SOLID = 0.95
const FROM_ABOVE = new Vector3(0, Infinity, 0)
const opaque = (mesh: Mesh) => mesh.userData.water !== true && ([mesh.material].flat() as Material[]).every((m) => !m.transparent || m.opacity >= SOLID)

export function footingOf(scene: Scene): LabFooting {
  const shares = scene.userData as LabSceneShares
  if (shares.footing) return shares.footing
  const topOf = topsOf()
  /** Looked for when it is first asked for, and again when it is gone, or when there was none and the page has given the scene something. */
  let own: Mesh | null | undefined
  let things = -1
  function ownOne(): Mesh | null {
    if (own ? !own.parent || !own.visible : things !== scene.children.length) {
      things = scene.children.length
      own = ownGround(scene, FROM_ABOVE, opaque)
    }
    return own ?? null
  }
  const ofPage = (x: number, z: number) => { const mesh = ownOne(); return mesh && topOf(mesh, x, z) }
  const at = (x: number, z: number) => {
    const y = shares.land?.heightAt(x, z) ?? shares.city?.ground.heightAt(x, z) ?? ofPage(x, z) ?? shares.water?.(x, z)?.land
    return Number.isFinite(y) ? y! : 0
  }
  return (shares.footing = Object.assign(at, { own: () => (shares.land || shares.city ? null : ownOne()) }))
}
