import { Box3, BoxGeometry, Color, ConeGeometry, CylinderGeometry, DirectionalLight, DoubleSide, FrontSide, AmbientLight, Mesh, MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, Scene as ThreeScene, SphereGeometry, TorusGeometry, Vector3, type BufferGeometry } from 'three'
import { CANVAS_MIN_SIZE, SCENE_FRAME_MARGIN, SCENE_FRAME_MIN_OBJECTS, SCENE_FRAME_OUTLIER, SCENE_VIEW } from '../../constants/canvas'
import type { Scene, SceneObject, Vec3 } from '../../types/canvas'

// A checked scene (parseScene) built into a three.js world and framed by a camera. The one place that knows how a scene's
// data becomes solids, shared by the still picture (sceneRender) and the live view (liveScene).

export const DEG = Math.PI / 180

/** A solid that moves in a live view: where it starts, and its speeds. */
interface Mover { mesh: Mesh; base: Vector3; rotation: Vec3; spin: Vec3; orbit: number }

function geometry(o: SceneObject): BufferGeometry {
  const [x, y, z] = o.size
  switch (o.shape) {
    case 'box': return new BoxGeometry(x, y, z)
    case 'sphere': return new SphereGeometry(x / 2, 32, 16)
    case 'cylinder': return new CylinderGeometry(x / 2, x / 2, y, 32)
    case 'cone': return new ConeGeometry(x / 2, y, 32)
    case 'torus': return new TorusGeometry(x / 2, Math.min(y / 2, x / 8), 16, 48)
    case 'plane': return new PlaneGeometry(x, y)
  }
}

/**
 * The solids and lights of a scene. `dispose` frees every geometry and material; call it when the world is no longer drawn. `pose(t)` puts every
 * moving solid where it is `t` seconds after the start (absolute, from its start: the same `t` always gives the same picture, and `pose(0)` is the
 * still picture); `moving` says whether any solid moves at all.
 */
export function buildWorld(scene: Scene): { world: ThreeScene; dispose: () => void; moving: boolean; pose: (t: number) => void } {
  const world = new ThreeScene()
  const disposables: { dispose(): void }[] = []
  const movers: Mover[] = []
  for (const o of scene.objects) {
    const geo = geometry(o)
    const material = new MeshStandardMaterial({ color: new Color(o.color), side: o.shape === 'plane' ? DoubleSide : FrontSide })
    disposables.push(geo, material)
    const mesh = new Mesh(geo, material)
    mesh.position.set(...o.position)
    mesh.rotation.set(o.rotation[0] * DEG, o.rotation[1] * DEG, o.rotation[2] * DEG)
    // An orbit round the vertical axis moves nothing that stands on the axis.
    const orbit = o.position[0] !== 0 || o.position[2] !== 0 ? o.orbit : 0
    if (orbit !== 0 || o.spin.some((s) => s !== 0)) {
      geo.computeBoundingSphere()
      // How far the solid reaches from its middle whatever way it is turned (framing counts it, see frameOf).
      mesh.userData.reach = geo.boundingSphere?.radius ?? 0
      mesh.userData.moves = true
    }
    if (orbit !== 0) mesh.userData.orbits = true
    if (mesh.userData.moves) movers.push({ mesh, base: mesh.position.clone(), rotation: o.rotation, spin: o.spin, orbit })
    world.add(mesh)
  }
  const sun = new DirectionalLight(SCENE_VIEW.sun, 2.2)
  sun.position.set(5, 10, 7)
  world.add(sun, new AmbientLight(SCENE_VIEW.sun, 0.8))
  const pose = (t: number) => {
    for (const m of movers) {
      const a = m.orbit * DEG * t
      const c = Math.cos(a)
      const s = Math.sin(a)
      m.mesh.position.set(m.base.x * c + m.base.z * s, m.base.y, -m.base.x * s + m.base.z * c)
      m.mesh.rotation.set((m.rotation[0] + m.spin[0] * t) * DEG, (m.rotation[1] + m.spin[1] * t) * DEG, (m.rotation[2] + m.spin[2] * t) * DEG)
    }
  }
  return { world, dispose: () => disposables.forEach((d) => d.dispose()), moving: movers.length > 0, pose }
}

/** How far a solid reaches from its own middle: for one that turns, whatever way it is turned; for the rest, half its bounding box diagonal. */
const halfDiagonal = (m: Mesh) => (m.userData.reach as number | undefined) ?? new Box3().setFromObject(m).getSize(new Vector3()).length() / 2

/** The farthest an orbiting solid's circle goes from `centre` (its middle, before its own size). */
const sweepReach = (m: Mesh, centre: Vector3) => Math.hypot(Math.hypot(centre.x, centre.z) + Math.hypot(m.position.x, m.position.z), m.position.y - centre.y)

/**
 * The sphere the camera frames, and how many solids lie outside it. A small scene is framed whole. From SCENE_FRAME_MIN_OBJECTS solids
 * it is framed round the middle one on every solid within SCENE_FRAME_OUTLIER times the middle solid's own reach, so a few far-off specks
 * (a backdrop of stars) are cropped, and the person is told, instead of shrinking everything that matters to a dot. An evenly spread
 * scene (a grid, a row) has no solid that far out and is framed whole.
 */
export function frameOf(world: ThreeScene): { centre: Vector3; radius: number; cropped: number } {
  const meshes = world.children.filter((c): c is Mesh => c instanceof Mesh)
  const whole = new Box3().setFromObject(world)
  // A solid that moves is framed as everything it sweeps (an orbit's whole circle, a spin's whole sphere), not where it starts, or it would leave the picture as it moves.
  for (const m of meshes) {
    if (!m.userData.moves) continue
    const h = halfDiagonal(m)
    const r = m.userData.orbits ? Math.hypot(m.position.x, m.position.z) + h : h
    const [cx, cz] = m.userData.orbits ? [0, 0] : [m.position.x, m.position.z]
    whole.expandByPoint(new Vector3(cx + r, m.position.y + h, cz + r)).expandByPoint(new Vector3(cx - r, m.position.y - h, cz - r))
  }
  if (meshes.length < SCENE_FRAME_MIN_OBJECTS) {
    return { centre: whole.getCenter(new Vector3()), radius: Math.max(whole.getSize(new Vector3()).length() / 2, CANVAS_MIN_SIZE), cropped: 0 }
  }
  const median = (axis: 'x' | 'y' | 'z') => meshes.map((m) => m.position[axis]).sort((a, b) => a - b)[Math.floor(meshes.length / 2)] as number
  const centre = new Vector3(median('x'), median('y'), median('z'))
  const reach = meshes
    .map((m) => (m.userData.orbits ? sweepReach(m, centre) : m.position.distanceTo(centre)) + halfDiagonal(m))
    .sort((a, b) => a - b)
  const limit = (reach[Math.floor(reach.length / 2)] as number) * SCENE_FRAME_OUTLIER
  const framed = reach.filter((r) => r <= limit)
  return { centre, radius: Math.max(framed[framed.length - 1] as number, CANVAS_MIN_SIZE), cropped: reach.length - framed.length }
}

/**
 * Puts the camera where the scene is in view (frameOf: the whole of a small scene, most of a crowded one): it looks at the middle of what is framed, from the direction the scene gave (turned
 * around the vertical axis by `angle`), as far back as the scene's size needs. A model's own distance is ignored, so objects placed away from the
 * origin, or a camera too near or too far, still give a picture of the whole.
 */
export function placeCamera(camera: PerspectiveCamera, world: ThreeScene, direction: Vec3, angle: number): { centre: Vector3; cropped: number } {
  const { centre, radius, cropped } = frameOf(world)
  const [dx, dy, dz] = direction
  const turned = new Vector3(dx * Math.cos(angle) + dz * Math.sin(angle), dy, -dx * Math.sin(angle) + dz * Math.cos(angle))
  if (turned.lengthSq() === 0) turned.set(0, 0, 1)
  const distance = (radius / Math.sin((SCENE_VIEW.fov * DEG) / 2)) * SCENE_FRAME_MARGIN
  camera.position.copy(centre).add(turned.normalize().multiplyScalar(distance))
  camera.near = distance / 100
  camera.far = distance * 100
  camera.updateProjectionMatrix()
  camera.lookAt(centre)
  return { centre, cropped }
}
