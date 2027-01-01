import { Box3, type Mesh, MeshBasicMaterial, type Object3D, type Scene, Vector3 } from 'three'
import type { LabSceneShares } from '../../types/lab'

// What a page draws over a scene to show a figure, such as rings on the ground for how far a blast reaches, and is no part of it. A scene is looked at as if one stood
// there: its marks are put away until the one who looks switches them on, with a switch the page round the frame shows once there are any. So it is for every
// scene in the open, whatever it shows; a diagram has no land, city or sky and keeps what it draws.

/** What three.js itself has for showing where things are. */
const HELPERS = new Set(['GridHelper', 'PolarGridHelper', 'AxesHelper', 'ArrowHelper', 'BoxHelper', 'Box3Helper', 'PlaneHelper'])
/** A flat ring lit by nothing is a mark from so many metres across, and a painted landing place under it; and how flat it lies, as a share of its width. */
const [WIDE, FLAT] = [30, 0.05]

const [box, size] = [new Box3(), new Vector3()]
const named = (o: Object3D) => HELPERS.has(o.type) || o.userData.mark === true
const ringed = (o: Object3D) => {
  const { isMesh, geometry, material } = o as Mesh
  return !!isMesh && geometry.type === 'RingGeometry' && [material].flat().every((m) => m instanceof MeshBasicMaterial)
}
/** Whether what may be a mark is one: a ring that grows is one once it is wide. */
function isMark(o: Object3D, metre: number): boolean {
  if (named(o)) return true
  const { geometry } = o as Mesh
  if (!geometry.boundingBox) geometry.computeBoundingBox()
  o.updateWorldMatrix(true, false)
  box.copy(geometry.boundingBox!).applyMatrix4(o.matrixWorld).getSize(size)
  const wide = Math.max(size.x, size.z)
  return wide > WIDE * metre && size.y < FLAT * wide
}

export function marksOf(scene: Scene, say: (message: object) => void = (message) => window.parent.postMessage(message, '*')) {
  const shares = scene.userData as LabSceneShares
  /** What may be a mark, and of what is put away the layers it was on. */
  const found = new Map<Object3D, number | null>()
  let [shown, told] = [false, false]
  const look = (from: Object3D) => from.traverse((o) => { if (!found.has(o) && (named(o) || ringed(o))) found.set(o, null) })
  const inScene = (o: Object3D) => { let top = o; while (top.parent) top = top.parent; return top === scene }
  function back(o: Object3D, layers: number | null) {
    if (layers === null) return
    o.layers.mask = layers
    found.set(o, null)
  }
  const away = (o: Object3D) => {
    // Not by `visible`, which is the page's own: it fades its marks in and out and asks for it.
    o.traverse((part) => {
      if (part !== o && (found.get(part) ?? null) !== null) return
      found.set(part, part.layers.mask)
      part.layers.mask = 0
    })
  }
  scene.addEventListener('childadded', ({ child }) => look(child))
  window.addEventListener('message', (e: MessageEvent) => {
    if (e.source !== window.parent || e.data?.type !== 'lab-marks') return
    shown = e.data.show === true
    if (shown) for (const [o, layers] of [...found]) back(o, layers)
  })
  return {
    /** Looks over all of the scene, for what was put into a group that stood in it already. */
    look: () => look(scene),
    /** Before each picture. */
    keep() {
      if (!found.size || !(shares.land || shares.city || shares.air)) return
      const metre = shares.metre ?? shares.land?.metre ?? 1
      for (const [o, layers] of [...found]) {
        if (!inScene(o)) {
          back(o, layers)
          found.delete(o)
        } else if (layers === null && (named(o) || ringed(o)) && isMark(o, metre)) {
          if (!told) say({ type: 'lab-marks' })
          told = true
          if (!shown) away(o)
        }
      }
    },
  }
}
