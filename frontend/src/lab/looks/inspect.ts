import { Box3, DoubleSide, Material, type Mesh, type Object3D, type PerspectiveCamera, Plane, Raycaster, type Scene, ShaderMaterial, Vector3 } from 'three'
import { isBackdrop, thingsOf } from '../camera/framing'
import type { LabAxis, LabUndo } from '../../types/lab'

// What a drawing program lets one do with a model, for any scene of the Lab's stage: see its wires, see through it, cut it open and measure it (stageView.ts has the switches). Nothing here changes what the page itself made for good: each gives back how to undo it.

const SEEN_THROUGH = 0.22
/** After all that a page orders itself. */
const SEEN_LAST = 1000

/** Every solid of the scene, without the setting and what is hidden. */
function solids(scene: Object3D): Mesh[] {
  const found: Mesh[] = []
  const visit = (o: Object3D) => {
    if (!o.visible || isBackdrop(o)) return
    if ((o as Mesh).isMesh) found.push(o as Mesh)
    o.children.forEach(visit)
  }
  visit(scene)
  return found
}

/** The box round the things that are seen (thingsOf); null for an empty scene. */
export function sizeOf(scene: Object3D): Box3 | null {
  const points = thingsOf(scene)
  return points.length ? new Box3().setFromPoints(points) : null
}

/** Changes some settings of every solid's material. A material carries how it was, or a copy the page makes of a changed one would be changed again and stay so. */
function changed(scene: Scene, how: (m: Material) => Partial<Material>): LabUndo {
  const mark = `labWas:${Object.keys(how(new Material())).join()}`
  const were = new Map<Material, Partial<Material>>()
  const more = () => {
    for (const mesh of solids(scene)) for (const m of [mesh.material].flat()) {
      if (were.has(m) || m instanceof ShaderMaterial) continue
      const carried = m.userData[mark] as Partial<Material> | undefined
      if (carried) { were.set(m, carried); continue }
      const next = how(m)
      const was = Object.fromEntries(Object.keys(next).map((name) => [name, m[name as keyof Material]]))
      were.set(m, was)
      m.userData[mark] = was
      Object.assign(m, next, { needsUpdate: true })
    }
  }
  more()
  const back = () => {
    more()
    for (const [m, was] of were) {
      Object.assign(m, was, { needsUpdate: true })
      delete m.userData[mark]
    }
  }
  return Object.assign(back, { more })
}

/** Draws every solid as the wires of its triangles. */
export const wireframe = (scene: Scene) => changed(scene, () => ({ wireframe: true }) as Partial<Material>)
/** Makes every solid see-through, so that what is inside is seen. They are drawn last: a see-through solid leaves no depth, so water drawn after it would paint it out. */
export function seeThrough(scene: Scene): LabUndo {
  const were = new Map<Mesh, number>()
  const last = () => {
    // A shader of the page's own or the library's, such as water, is not seen through, and keeps its turn.
    for (const mesh of solids(scene)) {
      if (were.has(mesh) || [mesh.material].flat().some((m) => m instanceof ShaderMaterial)) continue
      // A copy of one that is drawn last has that turn already, and had none of its own.
      were.set(mesh, mesh.renderOrder === SEEN_LAST ? 0 : mesh.renderOrder)
      mesh.renderOrder = SEEN_LAST
    }
  }
  last()
  const material = changed(scene, (m) => ({ opacity: m.opacity * SEEN_THROUGH, transparent: true, depthWrite: false }))
  const back = () => {
    last()
    material()
    for (const [mesh, order] of were) mesh.renderOrder = order
  }
  return Object.assign(back, { more: () => { last(); material.more() } })
}
/** Draws the inner side of every solid too, for one that is cut open. */
export const insides = (scene: Scene) => changed(scene, () => ({ side: DoubleSide }))

/** The plane that keeps `part` (0 to 1) of the box along an axis, counted from its low side. */
export function sectionPlane(size: Box3, axis: LabAxis, part: number): Plane {
  const at = size.min[axis] + (size.max[axis] - size.min[axis]) * part
  const normal = new Vector3()
  normal[axis] = -1
  return new Plane(normal, at)
}

/** The place on a solid under a point of the picture (-1 to 1 each way), or null. The ray is taken from the picture itself, so it is right without perspective too. */
export function hit(scene: Scene, camera: PerspectiveCamera, x: number, y: number): Vector3 | null {
  camera.updateMatrixWorld()
  scene.updateMatrixWorld()
  const from = new Vector3(x, y, -1).unproject(camera)
  const to = new Vector3(x, y, 1).unproject(camera)
  const ray = new Raycaster(from, to.clone().sub(from).normalize(), 0, from.distanceTo(to))
  return ray.intersectObjects(solids(scene), false)[0]?.point ?? null
}
