import { Box3, BufferAttribute, BufferGeometry, DoubleSide, EdgesGeometry, type InstancedMesh, LineBasicMaterial, LineSegments, type Material, Matrix4, type Mesh, type Object3D, type PerspectiveCamera, Plane, Raycaster, type Scene, ShaderMaterial, Vector3 } from 'three'
import { isBackdrop, pointsOf } from './framing'
import type { LabAxis } from '../types/lab'

// What a drawing program lets one do with a model, for any scene of the Lab's stage: see its edges, see through it, cut it open, draw it without perspective,
// and measure it (stageView.ts has the switches). Nothing here changes what the page itself made for good: each gives back how to undo it.

/** An edge is drawn where two faces meet at more than this, in degrees. */
const EDGE_ANGLE = 25
/** More than this is a cloud of lines and a long wait. */
const MOST_CORNERS = 60_000
const MOST_LINE_POINTS = 400_000
const EDGE_COLOUR = '#0b0d10'
const SEEN_THROUGH = 0.22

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

/** The box round all that is seen; null for an empty scene. */
export function sizeOf(scene: Object3D): Box3 | null {
  const points = pointsOf(scene)
  return points.length ? new Box3().setFromPoints(points) : null
}

function copied(lines: BufferGeometry, many: InstancedMesh, room: number): BufferGeometry {
  const one = lines.attributes.position!
  const copies = Math.min(many.count, Math.floor(room / one.count))
  const out = new Float32Array(copies * one.count * 3)
  const [at, p] = [new Matrix4(), new Vector3()]
  for (let c = 0; c < copies; c++) {
    many.getMatrixAt(c, at)
    for (let i = 0; i < one.count; i++) p.fromBufferAttribute(one, i).applyMatrix4(at).toArray(out, (c * one.count + i) * 3)
  }
  lines.dispose()
  return new BufferGeometry().setAttribute('position', new BufferAttribute(out, 3))
}

/** Draws the edges of every solid; they move with it, but those of copies stay where the copies were. */
export function edgesOf(scene: Scene): () => void {
  const material = new LineBasicMaterial({ color: EDGE_COLOUR })
  const drawn: LineSegments[] = []
  let room = MOST_LINE_POINTS
  for (const mesh of solids(scene)) {
    const corners = mesh.geometry?.attributes?.position?.count ?? 0
    if (!corners || corners > MOST_CORNERS || mesh.material instanceof ShaderMaterial) continue
    let lines: BufferGeometry = new EdgesGeometry(mesh.geometry, EDGE_ANGLE)
    const count = lines.attributes.position!.count
    if (!count || count > room) { lines.dispose(); continue }
    if ((mesh as InstancedMesh).isInstancedMesh) lines = copied(lines, mesh as InstancedMesh, room)
    room -= lines.attributes.position!.count
    const line = new LineSegments(lines, material)
    line.userData.backdrop = true
    line.frustumCulled = false
    mesh.add(line)
    drawn.push(line)
  }
  return () => {
    for (const line of drawn) { line.removeFromParent(); line.geometry.dispose() }
    material.dispose()
  }
}

/** Changes some settings of every solid's material, and gives back how they were. */
function changed(scene: Scene, how: (m: Material) => Partial<Material>): () => void {
  const were = new Map<Material, Partial<Material>>()
  for (const mesh of solids(scene)) for (const m of [mesh.material].flat()) {
    if (were.has(m) || m instanceof ShaderMaterial) continue
    const next = how(m)
    were.set(m, Object.fromEntries(Object.keys(next).map((name) => [name, m[name as keyof Material]])))
    Object.assign(m, next, { needsUpdate: true })
  }
  return () => { for (const [m, was] of were) Object.assign(m, was, { needsUpdate: true }) }
}

/** Makes every solid see-through, so that what is inside is seen. */
export const seeThrough = (scene: Scene) => changed(scene, (m) => ({ opacity: m.opacity * SEEN_THROUGH, transparent: true, depthWrite: false }))
/** Draws the inner side of every solid too, for one that is cut open. */
export const insides = (scene: Scene) => changed(scene, () => ({ side: DoubleSide }))

/** The plane that keeps `part` (0 to 1) of the box along an axis, counted from its low side. */
export function sectionPlane(size: Box3, axis: LabAxis, part: number): Plane {
  const at = size.min[axis] + (size.max[axis] - size.min[axis]) * part
  const normal = new Vector3()
  normal[axis] = -1
  return new Plane(normal, at)
}

/** Draws without perspective, as a plan is: what is `off` away keeps its size, and so does all else. Undone by camera.updateProjectionMatrix(). */
export function flatten(camera: PerspectiveCamera, off: number): void {
  const tall = off * Math.tan((camera.fov * Math.PI) / 360) / camera.zoom
  const wide = tall * camera.aspect
  // What stands behind the camera is part of a plan too.
  camera.projectionMatrix.makeOrthographic(-wide, wide, tall, -tall, -off * 10, off * 20)
  camera.projectionMatrixInverse.copy(camera.projectionMatrix).invert()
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
