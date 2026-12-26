import { BackSide, type Material, type Mesh, type Object3D, type PerspectiveCamera, Raycaster, type Scene, Vector2, Vector3 } from 'three'
import type { LabStage } from '../types/lab'

// Zooming goes to what is pointed at, as on a map, and right up to it. By itself the camera only nears the one point the page looks at, often the middle of
// everything, so a house at the side was never seen from near.

/** Ticks of a wheel that follow each other this closely are one zoom: what is pointed at is looked for once. */
const ONE_ZOOM_MS = 250
/** What lies farther off than this, in times the distance the picture opened at, is a sky or a far setting and nothing to go to. */
const FARTHEST = 4
/** The nearest the camera comes by itself; a page may set its own. */
const NEAREST = 0.02
/** Twice the usual: from over a whole city to one door is a long way. */
const SPEED = 2

/** A glow, a flash or a sky is looked through, and so is what is there only to be framed or for its shadow. */
const isThere = (m: Material) => m.visible && m.colorWrite && m.depthWrite && m.side !== BackSide

function seen(scene: Object3D): Mesh[] {
  const found: Mesh[] = []
  scene.traverseVisible((o) => {
    const mesh = o as Mesh
    if (mesh.isMesh && [mesh.material].flat().every(isThere)) found.push(mesh)
  })
  return found
}

/** How deep in the picture the nearest thing under a point of it (-1 to 1 each way) lies, the ground too; null where there is none. */
export function depthAt(scene: Scene, camera: PerspectiveCamera, at: Vector2): number | null {
  camera.updateMatrixWorld()
  scene.updateMatrixWorld()
  const ray = new Raycaster()
  ray.setFromCamera(at, camera)
  const place = ray.intersectObjects(seen(scene), false)[0]?.point
  return place ? place.sub(camera.position).dot(camera.getWorldDirection(new Vector3())) : null
}

/** Makes every zoom of the stage go to what is pointed at. Gives back the same for a zoom without a pointer, which goes to the middle of the picture. */
export function zoomToThings({ scene, camera, controls, renderer }: LabStage, opened: () => number): () => void {
  const canvas = renderer.domElement
  controls.zoomToCursor = true
  controls.minDistance = NEAREST
  controls.zoomSpeed = SPEED
  const middle = new Vector2()
  /** Looks the same way as before, at the depth of what is there: the picture does not move, and each step of a zoom is a share of the way to it. */
  const aim = (at: Vector2) => {
    // Without perspective (stageView.ts) the distance is the size of the picture and has to stay.
    if (!controls.zoomToCursor) return
    const depth = depthAt(scene, camera, at)
    if (!depth || depth < controls.minDistance || depth > controls.maxDistance || depth > opened() * FARTHEST) return
    controls.target.copy(camera.position).addScaledVector(camera.getWorldDirection(new Vector3()), depth)
  }
  const placeOf = (x: number, y: number) => {
    const r = canvas.getBoundingClientRect()
    return new Vector2(((x - r.left) / r.width) * 2 - 1, 1 - ((y - r.top) / r.height) * 2)
  }
  let last = -Infinity
  canvas.addEventListener('wheel', (e) => {
    if (e.deltaY < 0 && e.timeStamp - last > ONE_ZOOM_MS) aim(placeOf(e.clientX, e.clientY))
    last = e.timeStamp
  }, { capture: true, passive: true })
  const fingers = new Map<number, PointerEvent>()
  canvas.addEventListener('pointerdown', (e) => {
    if (e.pointerType !== 'touch') return
    fingers.set(e.pointerId, e)
    const [a, b] = [...fingers.values()]
    if (a && b && fingers.size === 2) aim(placeOf((a.clientX + b.clientX) / 2, (a.clientY + b.clientY) / 2))
  }, { capture: true })
  canvas.addEventListener('pointermove', (e) => { if (fingers.has(e.pointerId)) fingers.set(e.pointerId, e) }, { capture: true, passive: true })
  // The controls hold the pointer, so its end is told to the canvas wherever the finger is lifted.
  for (const name of ['pointerup', 'pointercancel'] as const) canvas.addEventListener(name, (e) => { fingers.delete(e.pointerId) }, true)
  return () => aim(middle)
}
