import { Box3, CatmullRomCurve3, Group, Mesh, type Object3D, PerspectiveCamera, Scene as ThreeScene, Vector3 } from 'three'
import { CANVAS_MIN_SIZE, SCENE_FRAME_MARGIN, SCENE_FRAME_MIN_OBJECTS, SCENE_FRAME_OUTLIER, SCENE_HEAVY_OBJECTS, SCENE_VIEW } from '../../constants/canvas'
import type { Scene, SceneDetail, SceneObject, Vec3 } from '../../types/canvas'
import { stageScene } from './sceneLook'
import { surfaceOf } from './sceneMaterials'
import { COARSE, FINE, geometryOf, labelOf } from './sceneShapes'

// A checked scene (parseScene) built into a three.js world and framed by a camera. The one place that knows how a scene's
// data becomes solids, shared by the still picture (sceneRender) and the live view (liveScene).

export const DEG = Math.PI / 180

/** The name of the group that holds a scene's solids. */
export const ROOT = 'solids'

/** A solid that moves in a live view: where it starts, its speeds, and the loop it glides along if it has one. */
interface Mover { node: Object3D; base: Vector3; rotation: Vec3; spin: Vec3; orbit: number; lap?: { curve: CatmullRomCurve3; duration: number } }

/** What building one solid needs to hand on: how round to draw, what to free later, and what moves. */
interface Build { detail: SceneDetail; disposables: { dispose(): void }[]; movers: Mover[] }

/** The radius of the sphere round a solid's own origin that holds all of it, however it turns: a label's half diagonal, a group's farthest member and what that member reaches. */
function reachOf(n: Object3D): number {
  if (n instanceof Mesh) {
    n.geometry.computeBoundingSphere()
    return n.geometry.boundingSphere?.radius ?? 0
  }
  if (n instanceof Group) {
    let far = 0
    for (const c of n.children) {
      const along = (c.userData.pathPoints as Vector3[] | undefined)?.reduce((m, p) => Math.max(m, p.length()), 0) ?? c.position.length()
      far = Math.max(far, along + reachOf(c))
    }
    return far
  }
  return Math.hypot(n.scale.x, n.scale.y) / 2
}

/** The node of one solid (a group builds its members), placed and turned as the scene says, or null when its shape could not be made. */
function nodeOf(o: SceneObject, b: Build): Object3D | null {
  let node: Object3D
  if (o.shape === 'group') {
    const group = new Group()
    for (const c of o.children ?? []) {
      const child = nodeOf(c, b)
      if (child) group.add(child)
    }
    node = group
  } else if (o.shape === 'text') {
    const { sprite, parts } = labelOf(o)
    b.disposables.push(...parts)
    node = sprite
  } else {
    const geo = geometryOf(o, b.detail)
    if (!geo) return null
    const { material, castShadow, receiveShadow } = surfaceOf(o)
    b.disposables.push(geo, material)
    const mesh = new Mesh(geo, material)
    mesh.castShadow = castShadow
    mesh.receiveShadow = receiveShadow
    node = mesh
  }
  node.position.set(...o.position)
  node.rotation.set(o.rotation[0] * DEG, o.rotation[1] * DEG, o.rotation[2] * DEG)
  const lap = o.path && o.path.length >= 2 ? { curve: new CatmullRomCurve3(o.path.map((p) => new Vector3(...p)), true), duration: o.duration ?? 1 } : undefined
  if (lap) {
    node.position.copy(lap.curve.getPoint(0))
    node.userData.pathPoints = lap.curve.points
  }
  // An orbit round the vertical axis moves nothing that stands on the axis; a path replaces it.
  const orbit = !lap && (o.position[0] !== 0 || o.position[2] !== 0) ? o.orbit : 0
  if (lap || orbit !== 0 || o.spin.some((s) => s !== 0)) {
    node.userData.moves = true
    if (orbit !== 0) node.userData.orbits = true
    b.movers.push({ node, base: node.position.clone(), rotation: o.rotation, spin: o.spin, orbit, lap })
  }
  return node
}

/** A group moves when anything in it does (framing then counts the whole sphere it can sweep); every solid that moves records how far it reaches. */
function settle(n: Object3D): boolean {
  let any = n.userData.moves === true
  for (const c of n.children) any = settle(c) || any
  if (any) {
    n.userData.moves = true
    n.userData.reach = reachOf(n)
  }
  return any
}

/** Where a mover is `t` seconds after the start: along its loop, or round the vertical axis, and turned by its spin. */
function place(m: Mover, t: number): void {
  if (m.lap) {
    m.node.position.copy(m.lap.curve.getPoint((((t / m.lap.duration) % 1) + 1) % 1))
  } else {
    const a = m.orbit * DEG * t
    const c = Math.cos(a)
    const s = Math.sin(a)
    m.node.position.set(m.base.x * c + m.base.z * s, m.base.y, -m.base.x * s + m.base.z * c)
  }
  m.node.rotation.set((m.rotation[0] + m.spin[0] * t) * DEG, (m.rotation[1] + m.spin[1] * t) * DEG, (m.rotation[2] + m.spin[2] * t) * DEG)
}

/** How many solids a scene holds, groups and their members counted. */
const countOf = (list: readonly SceneObject[]): number => list.reduce((n, o) => n + 1 + countOf(o.children ?? []), 0)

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
  const build: Build = { detail: countOf(scene.objects) > SCENE_HEAVY_OBJECTS ? COARSE : FINE, disposables: [], movers: [] }
  for (const o of scene.objects) {
    const node = nodeOf(o, build)
    if (!node) continue
    settle(node)
    root.add(node)
  }
  // The lights and the ground are fitted to the solids' own frame, so they are staged after the solids are in the world.
  build.disposables.push(...stageScene(world, scene, frameOf(root), root.children))
  const pose = (t: number) => build.movers.forEach((m) => place(m, t))
  return { world, root, dispose: () => build.disposables.forEach((d) => d.dispose()), moving: build.movers.length > 0, pose }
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
  const meshes = (container.getObjectByName(ROOT) ?? container).children.filter((c) => c.userData.stage !== true && !('isLight' in c))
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
    // A solid on a path is framed along the whole loop.
    for (const p of (m.userData.pathPoints as Vector3[] | undefined) ?? []) whole.expandByPoint(new Vector3(p.x + h, p.y + h, p.z + h)).expandByPoint(new Vector3(p.x - h, p.y - h, p.z - h))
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
