import { Box3, BoxGeometry, Color, ConeGeometry, CylinderGeometry, DirectionalLight, DoubleSide, FrontSide, AmbientLight, Mesh, MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, Scene as ThreeScene, SphereGeometry, TorusGeometry, Vector3, WebGLRenderer, type BufferGeometry } from 'three'
import { CANVAS_MIN_SIZE, CANVAS_SCENE_NO_WEBGL, sceneCroppedNote, SCENE_FRAME_MARGIN, SCENE_FRAME_MIN_OBJECTS, SCENE_FRAME_OUTLIER, SCENE_VIEW } from '../../constants/canvas'
import type { CanvasImage, Scene, SceneObject, Vec3 } from '../../types/canvas'

// A checked scene (parseScene) drawn once to a picture. One renderer, so one WebGL context for the whole page however many scenes
// there are (a browser allows only a few); it draws, the picture is read, and the next scene reuses it. A turn of the view is
// another picture from another angle, never a live context.

const DEG = Math.PI / 180
let renderer: WebGLRenderer | null = null

function sharedRenderer(): WebGLRenderer | null {
  if (renderer) return renderer
  try {
    renderer = new WebGLRenderer({ antialias: true, alpha: true, preserveDrawingBuffer: true })
    renderer.setSize(SCENE_VIEW.width, SCENE_VIEW.height, false)
    // A lost context (a graphics reset, or a tab left idle) leaves a renderer that draws nothing: forget it, and the next scene makes a new one.
    renderer.domElement.addEventListener('webglcontextlost', () => { renderer = null })
    return renderer
  } catch {
    return null
  }
}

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
 * The sphere the camera frames, and how many solids lie outside it. A small scene is framed whole. From SCENE_FRAME_MIN_OBJECTS solids
 * it is framed round the middle one on every solid within SCENE_FRAME_OUTLIER times the middle solid's own reach, so a few far-off specks
 * (a backdrop of stars) are cropped, and the person is told, instead of shrinking everything that matters to a dot. An evenly spread
 * scene (a grid, a row) has no solid that far out and is framed whole.
 */
export function frameOf(world: ThreeScene): { centre: Vector3; radius: number; cropped: number } {
  const meshes = world.children.filter((c): c is Mesh => c instanceof Mesh)
  const whole = new Box3().setFromObject(world)
  if (meshes.length < SCENE_FRAME_MIN_OBJECTS) {
    return { centre: whole.getCenter(new Vector3()), radius: Math.max(whole.getSize(new Vector3()).length() / 2, CANVAS_MIN_SIZE), cropped: 0 }
  }
  const median = (axis: 'x' | 'y' | 'z') => meshes.map((m) => m.position[axis]).sort((a, b) => a - b)[Math.floor(meshes.length / 2)] as number
  const centre = new Vector3(median('x'), median('y'), median('z'))
  const reach = meshes
    .map((m) => m.position.distanceTo(centre) + new Box3().setFromObject(m).getSize(new Vector3()).length() / 2)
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
function frameCamera(camera: PerspectiveCamera, world: ThreeScene, direction: Vec3, angle: number): number {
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
  return cropped
}

/** Draws the scene seen from `turn` degrees around its vertical axis. */
export function renderScene(scene: Scene, turn: number): CanvasImage {
  const gl = sharedRenderer()
  if (!gl) return { ok: false, problem: CANVAS_SCENE_NO_WEBGL }
  const world = new ThreeScene()
  const disposables: { dispose(): void }[] = []
  for (const o of scene.objects) {
    const geo = geometry(o)
    const material = new MeshStandardMaterial({ color: new Color(o.color), side: o.shape === 'plane' ? DoubleSide : FrontSide })
    disposables.push(geo, material)
    const mesh = new Mesh(geo, material)
    mesh.position.set(...o.position)
    mesh.rotation.set(o.rotation[0] * DEG, o.rotation[1] * DEG, o.rotation[2] * DEG)
    world.add(mesh)
  }
  const sun = new DirectionalLight(SCENE_VIEW.sun, 2.2)
  sun.position.set(5, 10, 7)
  world.add(sun, new AmbientLight(SCENE_VIEW.sun, 0.8))
  const camera = new PerspectiveCamera(SCENE_VIEW.fov, SCENE_VIEW.width / SCENE_VIEW.height)
  const cropped = frameCamera(camera, world, scene.camera, turn * DEG)
  if (scene.background) gl.setClearColor(new Color(scene.background), 1)
  else gl.setClearColor(0x000000, 0)
  gl.render(world, camera)
  const url = gl.domElement.toDataURL('image/png')
  disposables.forEach((d) => d.dispose())
  return cropped > 0 ? { ok: true, url, note: sceneCroppedNote(cropped) } : { ok: true, url }
}
