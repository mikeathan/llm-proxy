import { Box3, DirectionalLight, HemisphereLight, Mesh, NeutralToneMapping, type Object3D, PCFShadowMap, PlaneGeometry, PMREMGenerator, ShadowMaterial, Vector3, type Scene as ThreeScene, type Texture, type WebGLRenderer } from 'three'
import { RoomEnvironment } from 'three/examples/jsm/environments/RoomEnvironment.js'
import type { Scene, SceneLighting } from '../../types/canvas'

// The look of a scene (ADR-0128): how a renderer is set up, the light a scene is seen in and the ground its shadows fall on. A model writes the
// data and one word of light; every number here is the renderer's. One place, used by the still picture (sceneRender) and the live view (liveScene).

const DEG = Math.PI / 180

/** The shadow map's side in pixels, and how far the key light's own direction is turned from the camera's (so the first view is lit from the side, not from behind it). */
const SHADOW_MAP = 2048
export const KEY_TURN = 40 * DEG
/** The ground only shows shadows: this dark where a shadow falls, nothing elsewhere. */
const GROUND_SHADOW = 0.28
/** The ground reaches this many radii of the framed scene round its middle, and lies this fraction of a radius below the lowest solid (a solid ground plane of the scene's own is not fought with). */
const GROUND_REACH = 8
const GROUND_SINK = 0.002

interface Look { sky: number; floor: number; fill: number; key: number; keyIntensity: number; elevation: number; environment: number }

const LOOKS: ReadonlyMap<SceneLighting, Look> = new Map<SceneLighting, Look>([
  ['studio', { sky: 0xffffff, floor: 0x8a8f99, fill: 0.35, key: 0xffffff, keyIntensity: 2.2, elevation: 50, environment: 0.9 }],
  ['sunset', { sky: 0xffc9a0, floor: 0x3a2f4a, fill: 0.3, key: 0xffa860, keyIntensity: 2.6, elevation: 18, environment: 0.45 }],
  ['night', { sky: 0x2a3a66, floor: 0x0a0a14, fill: 0.25, key: 0x8fa8ff, keyIntensity: 0.9, elevation: 45, environment: 0.25 }],
])

/** The renderer's colour and shadow settings, once when it is made (turning shadows on later would recompile every material). Safe on a renderer that lacks them (a test's stand-in). */
export function configureRenderer(gl: WebGLRenderer): void {
  gl.toneMapping = NeutralToneMapping
  if (gl.shadowMap) {
    gl.shadowMap.enabled = true
    gl.shadowMap.type = PCFShadowMap
  }
}

// One room-lit environment per renderer: a texture belongs to the context that made it. Built in the browser from three.js's own room
// (no file, no request), so reflections cost no network.
const environments = new WeakMap<WebGLRenderer, Texture | null>()

/** The reflection environment of this renderer's context, made once; null where it cannot be made (no WebGL2 features, a stand-in renderer). */
export function environmentFor(gl: WebGLRenderer): Texture | null {
  if (environments.has(gl)) return environments.get(gl) ?? null
  let texture: Texture | null = null
  try {
    const generator = new PMREMGenerator(gl)
    const room = new RoomEnvironment()
    texture = generator.fromScene(room, 0.04).texture
    room.dispose()
    generator.dispose()
  } catch {
    texture = null
  }
  environments.set(gl, texture)
  return texture
}

/** Frees the environment of a renderer that is being dropped (a lost context, or one never lent again). */
export function releaseEnvironment(gl: WebGLRenderer): void {
  environments.get(gl)?.dispose()
  environments.delete(gl)
}

/** Lets the scene's solids reflect the room. Called at every draw: the world does not know which renderer draws it. */
export function attachEnvironment(world: ThreeScene, gl: WebGLRenderer): void {
  world.environment = environmentFor(gl)
}

/** Puts the key light beside the camera's own direction (`facing`, an angle round y), aims it at the framed sphere and fits its shadow to it. */
export function aimKeyLight(key: DirectionalLight, elevation: number, { centre, radius }: { centre: Vector3; radius: number }, facing: number): void {
  const azimuth = facing + KEY_TURN
  const up = elevation * DEG
  key.position.copy(centre).add(new Vector3(Math.sin(azimuth) * Math.cos(up), Math.sin(up), Math.cos(azimuth) * Math.cos(up)).multiplyScalar(radius * 2))
  key.target.position.copy(centre)
  key.castShadow = true
  key.shadow.mapSize.set(SHADOW_MAP, SHADOW_MAP)
  const cam = key.shadow.camera
  cam.left = -radius * 1.1
  cam.right = radius * 1.1
  cam.top = radius * 1.1
  cam.bottom = -radius * 1.1
  cam.near = radius * 0.5
  cam.far = radius * 3.5
  key.shadow.bias = -0.0004
  key.shadow.normalBias = radius * 0.004
}

/**
 * Lights the scene and puts a ground under it: a soft sky and floor light, one key light that casts shadows, and a plane that shows only
 * the shadows. Everything added is tagged `userData.stage` so framing leaves it out, and everything with GPU memory is returned to be disposed.
 * The key light's shadow camera is fitted to the framed sphere (its default covers a few units; a scene may be a thousand wide).
 */
export function stageScene(world: ThreeScene, scene: Scene, frame: { centre: Vector3; radius: number }, solids: readonly Object3D[]): { dispose(): void }[] {
  const look = LOOKS.get(scene.lighting) as Look
  const { centre, radius } = frame
  const disposables: { dispose(): void }[] = []
  const hemi = new HemisphereLight(look.sky, look.floor, look.fill)
  const key = new DirectionalLight(look.key, look.keyIntensity)
  aimKeyLight(key, look.elevation, frame, Math.atan2(scene.camera[0], scene.camera[2]))
  const lights = [hemi, key, key.target]
  for (const l of lights) l.userData.stage = true
  world.add(...lights)
  world.environmentIntensity = look.environment
  disposables.push(key.shadow)
  if (scene.ground) disposables.push(...addGround(world, centre, radius, solids))
  return disposables
}

/** A plane at the foot of the framed solids that shows only the shadows. The foot is the lowest of the solids inside the frame, so a far-off speck does not sink it. */
function addGround(world: ThreeScene, centre: Vector3, radius: number, solids: readonly Object3D[]): { dispose(): void }[] {
  let foot = Infinity
  for (const m of solids) if (m.position.distanceTo(centre) <= radius) foot = Math.min(foot, new Box3().setFromObject(m).min.y)
  if (!Number.isFinite(foot)) foot = centre.y - radius
  const geometry = new PlaneGeometry(radius * GROUND_REACH, radius * GROUND_REACH)
  const material = new ShadowMaterial({ opacity: GROUND_SHADOW })
  const ground = new Mesh(geometry, material)
  ground.rotation.x = -Math.PI / 2
  ground.position.set(centre.x, foot - radius * GROUND_SINK, centre.z)
  ground.receiveShadow = true
  ground.userData.stage = true
  world.add(ground)
  return [geometry, material]
}
