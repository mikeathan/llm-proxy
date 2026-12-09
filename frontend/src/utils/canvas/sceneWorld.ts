import { Box3, BoxGeometry, ConeGeometry, CylinderGeometry, Group, Mesh, type Object3D, PerspectiveCamera, PlaneGeometry, Scene as ThreeScene, SphereGeometry, TorusGeometry, Vector3, type BufferGeometry } from 'three'
import { RoundedBoxGeometry } from 'three/examples/jsm/geometries/RoundedBoxGeometry.js'
import { CANVAS_MIN_SIZE, SCENE_FRAME_MARGIN, SCENE_FRAME_MIN_OBJECTS, SCENE_FRAME_OUTLIER, SCENE_HEAVY_OBJECTS, SCENE_VIEW } from '../../constants/canvas'
import type { Scene, SceneObject, Vec3 } from '../../types/canvas'
import { stageScene } from './sceneLook'
import { surfaceOf } from './sceneMaterials'

// A checked scene (parseScene) built into a three.js world and framed by a camera. The one place that knows how a scene's
// data becomes solids, shared by the still picture (sceneRender) and the live view (liveScene).

export const DEG = Math.PI / 180

/** The name of the group that holds a scene's solids. */
export const ROOT = 'solids'

/** A solid that moves in a live view: where it starts, and its speeds. */
interface Mover { mesh: Object3D; base: Vector3; rotation: Vec3; spin: Vec3; orbit: number }

/** How round a solid is drawn. A crowded scene keeps the coarse counts: a shadow pass over hundreds of fine solids is too much for a phone. */
interface Detail { round: number; sphere: [number, number]; side: number; torus: [number, number] }
const FINE: Detail = { round: 4, sphere: [64, 32], side: 64, torus: [32, 96] }
const COARSE: Detail = { round: 0, sphere: [32, 16], side: 32, torus: [16, 48] }

function geometry(o: SceneObject, d: Detail): BufferGeometry {
  const [x, y, z] = o.size
  switch (o.shape) {
    // A box has softened edges that catch the light; the radius is a small part of its thinnest side, so a slab stays a slab.
    case 'box': return d.round ? new RoundedBoxGeometry(x, y, z, d.round, 0.08 * Math.min(x, y, z)) : new BoxGeometry(x, y, z)
    case 'sphere': return new SphereGeometry(x / 2, d.sphere[0], d.sphere[1])
    case 'cylinder': return new CylinderGeometry(x / 2, x / 2, y, d.side)
    case 'cone': return new ConeGeometry(x / 2, y, d.side)
    case 'torus': return new TorusGeometry(x / 2, Math.min(y / 2, x / 8), d.torus[0], d.torus[1])
    case 'plane': return new PlaneGeometry(x, y)
  }
}

/**
 * The solids and lights of a scene. `dispose` frees every geometry and material; call it when the world is no longer drawn. `pose(t)` puts every
 * moving solid where it is `t` seconds after the start (absolute, from its start: the same `t` always gives the same picture, and `pose(0)` is the
 * still picture); `moving` says whether any solid moves at all.
 */
export function buildWorld(scene: Scene): { world: ThreeScene; root: Group; dispose: () => void; moving: boolean; pose: (t: number) => void } {
  const world = new ThreeScene()
  // The solids live under one root (what framing, the ground and an export read); lights and the ground are staged beside it.
  const root = new Group()
  root.name = ROOT
  world.add(root)
  const disposables: { dispose(): void }[] = []
  const movers: Mover[] = []
  const detail = scene.objects.length > SCENE_HEAVY_OBJECTS ? COARSE : FINE
  for (const o of scene.objects) {
    const geo = geometry(o, detail)
    const { material, castShadow, receiveShadow } = surfaceOf(o)
    disposables.push(geo, material)
    const mesh = new Mesh(geo, material)
    mesh.castShadow = castShadow
    mesh.receiveShadow = receiveShadow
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
    root.add(mesh)
  }
  // The lights and the ground are fitted to the solids' own frame, so they are staged after the solids are in the world.
  disposables.push(...stageScene(world, scene, frameOf(root), root.children))
  const pose = (t: number) => {
    for (const m of movers) {
      const a = m.orbit * DEG * t
      const c = Math.cos(a)
      const s = Math.sin(a)
      m.mesh.position.set(m.base.x * c + m.base.z * s, m.base.y, -m.base.x * s + m.base.z * c)
      m.mesh.rotation.set((m.rotation[0] + m.spin[0] * t) * DEG, (m.rotation[1] + m.spin[1] * t) * DEG, (m.rotation[2] + m.spin[2] * t) * DEG)
    }
  }
  return { world, root, dispose: () => disposables.forEach((d) => d.dispose()), moving: movers.length > 0, pose }
}

/** How far a solid reaches from its own middle: for one that turns, whatever way it is turned; for the rest, half its bounding box diagonal. */
const halfDiagonal = (m: Object3D) => (m.userData.reach as number | undefined) ?? new Box3().setFromObject(m).getSize(new Vector3()).length() / 2

/** The farthest an orbiting solid's circle goes from `centre` (its middle, before its own size). */
const sweepReach = (m: Object3D, centre: Vector3) => Math.hypot(Math.hypot(centre.x, centre.z) + Math.hypot(m.position.x, m.position.z), m.position.y - centre.y)

/**
 * The sphere the camera frames, and how many solids lie outside it. A small scene is framed whole. From SCENE_FRAME_MIN_OBJECTS solids
 * it is framed round the middle one on every solid within SCENE_FRAME_OUTLIER times the middle solid's own reach, so a few far-off specks
 * (a backdrop of stars) are cropped, and the person is told, instead of shrinking everything that matters to a dot. An evenly spread
 * scene (a grid, a row) has no solid that far out and is framed whole.
 */
export function frameOf(container: Object3D): { centre: Vector3; radius: number; cropped: number } {
  // The solids only (a group counts as one, whole): the ground and the lights are staged for the frame, they do not set it. A world is read through its root.
  const meshes = (container.getObjectByName(ROOT) ?? container).children.filter((c) => !c.userData.stage && (c instanceof Mesh || c instanceof Group))
  container.updateMatrixWorld(true)
  const whole = new Box3()
  for (const m of meshes) whole.union(new Box3().setFromObject(m))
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
