import type { LabHidden } from './field'
import type { LabFooting, LabSolids } from './solids'
import type { LabField } from './field'
import type { DataTexture, BufferGeometry, Color, ColorRepresentation, DirectionalLight, MeshStandardMaterialParameters, Object3D, PerspectiveCamera, Scene, Vector2, Vector3, WebGLRenderer } from 'three'
import type { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import type { ScriptBuildStage, ScriptBuildView } from '../agentHousekeeping'
import type { LabLandShare } from './land'
import type { LabThickFelt } from './liquid'
import type { LabCityShare, LabThing, LabWorldShare } from './physics'
import type { WidgetFault } from '../widgets'

export type LabState = 'building' | 'ready' | 'failed'
/** What the Lab's tab says: a build is waited for, or one ended that the owner has not seen. */
export type LabMark = LabState

/** What an experiment is for, which decides how its page is written; '' leaves it to the model. */
export type LabPurpose = '' | 'scene' | 'explain' | 'code'

/** An experiment as the list shows it. */
export interface LabBrief {
  id: string
  title: string
  pinned: boolean
  purpose?: LabPurpose
  state: LabState
  updated_at: string
  /** The version whose picture stands for it. */
  picture?: number
}

/** One request and what came of it. The code is read apart. */
export interface LabVersion {
  n: number
  /** What was asked, in the owner's words; none for a fix. */
  request?: string
  fix?: WidgetFault
  /** The version it changes; none for one written from nothing. */
  from?: number
  state: LabState
  at: string
  sentence?: string
  reason?: string
  detail?: string
  /** What it took of its model; none while it is built, when no model answered, and for one from before this was counted. */
  use?: LabUse
  /** Whether the model was shown a picture of the version it changes, and whether a small picture of this one is kept. */
  seen?: boolean
  picture?: boolean
}

/** Tokens in and out, as the provider counted them or, when `estimated`, in part worked out from the length of the texts. */
export interface LabUse { model: string; prompt_tokens: number; completion_tokens: number; estimated?: boolean }

/** What one model did for all the experiments that are kept; nothing is known of the `uncounted` builds. The model is '' where none was noted. */
export interface LabModelTotal extends Required<LabUse> { builds: number; failed: number; uncounted: number }

/** An open experiment, with how far its build has got while one runs. */
export interface LabExperiment {
  id: string
  title: string
  pinned?: boolean
  model?: string
  purpose?: LabPurpose
  created_at: string
  updated_at: string
  versions: LabVersion[]
  build?: ScriptBuildView
}

/** A step a running build was seen to reach: which try it belongs to, and how many seconds the build had run. */
export interface LabBuildStep { stage: ScriptBuildStage; attempt: number; at: number }

/** What the model has written of a running build after a place in it: another `reply` is another text, from its start. */
export interface LabWritten { reply: number; from: number; next: number; text: string }

/** What a change asks for: something in the owner's words, with the picture they chose to send (a JPEG in base64), or the place the page stopped at. */
export type LabChange = { request: string; picture?: string } | { error: WidgetFault }

/** What is changed of an experiment without a build. */
export interface LabEdit { title?: string; pinned?: boolean; purpose?: LabPurpose }

/** A request to start from: what it is called, what it is for, and the words that go in the box. */
export interface LabExample {
  title: string
  purpose: Exclude<LabPurpose, ''>
  request: string
}

export type LabAxis = 'x' | 'y' | 'z'
export type LabIcon = 'tools' | 'close' | 'closer' | 'farther' | 'pan' | 'reset' | 'free' | 'hold'

/** The light a stage is seen in; none leaves the lights to the experiment. */
export type LabLight = 'studio' | 'sunset' | 'night' | 'space' | 'none'

/** What the one who looks does to what they tap (lab/touch/touch.ts). */
export type LabTouchKind = 'push' | 'break' | 'burn'
/** What a tap met, how far off and where. */
export interface LabTouch { on: 'thing' | 'object' | 'growth' | 'water' | 'city' | 'land'; away: number; at: Vector3; object?: Object3D; thing?: LabThing
  /** Where the one copy of what grows that was tapped stands. */
  root?: { x: number; z: number }
  /** Which copy of an InstancedMesh. */
  index?: number }
/** What a page is told of a press on its picture (stage.onPress). */
export interface LabPress { on: LabTouch['on']; at: Vector3; object: Object3D | null; thing: LabThing | null; index: number | null }
/** What is under a place of the picture, and what a tap there does to it (lab/touch/touch.ts). */
export interface LabTouching {
  (kind: LabTouchKind, at: Vector2): LabTouched
  /** With `all`, also a ground that is only a setting. */
  find(at: Vector2, all?: boolean): LabTouch | null
}
/** Flames and pushes on single things (lab/touch/single.ts). */
export interface LabSingles {
  flames(where: (out: Vector3) => Vector3, wide: number, end?: () => void): void
  /** False where it has burnt already. */
  burn(object: Object3D): boolean
  push(object: Object3D, way: Vector3): void
  reset(): void
}
/** Whether anything came of a tap, and what to say of it. */
export interface LabTouched { done: boolean; words: string }

/** How one kind of light looks (lab/stage/stageLight.ts). */
export interface LabStageLight { sky: number; floor: number; fill: number; key: number; power: number; elevation: number; room: number }

export interface LabStageOptions {
  height?: number
  background?: string
  light?: LabLight
  /** What is brighter than white shines past its edge. */
  glow?: boolean
  /** Lets the camera go under the ground and the water: only for a scene that is to be seen from there. */
  below?: boolean
  /** Only where the request itself says low or high poly: the look is then the page's, and there is no switch for it. */
  poly?: 'low' | 'high'
  /** The loose things of fx.world can be dragged and thrown from the start; without it, that is one of the tools. */
  grab?: boolean
}

/** The ready stage a script in the Lab's frame gets from stage3d (src/lab/stage/stage.ts). */
export interface LabStage {
  scene: Scene
  camera: PerspectiveCamera
  controls: OrbitControls
  renderer: WebGLRenderer
  /** The key light, null with light 'none'. */
  sun: DirectionalLight | null
  paused: boolean
  /** Called for every picture with the seconds since the last and since the start; not while paused. */
  onFrame(step: LabStep): void
  /** The page's own onRestart, which is a global: models also write it as a part of the stage. */
  onRestart(run: () => void): void
  /** Called where the picture is pressed, and not at the end of a drag, with what is there. */
  onPress(run: (press: LabPress) => void): void
  /** Moves the camera so that all of the scene, or of one object, is in view, from the usual side or from a direction. */
  fit(subject?: Object3D, from?: Vector3): void
  /** Takes the camera to a place, looking at another, in so many seconds: round what it looks at and never over its top. The owner's hand ends it. */
  fly(to: LabPlace3, target?: LabPlace3, seconds?: number): void
  /** Keeps the camera at an offset from something that moves, until the next `fly` or `follow`. Turned by hand, it still goes along. */
  follow(what: Object3D, from?: LabPlace3, seconds?: number): void
}
export type LabPlace3 = [number, number, number] | Vector3 | Object3D
export type LabStep = (dt: number, time: number) => void

/** The time of the Lab's frame (src/lab/page/clock.ts). */
export interface LabFrameClock {
  playing: boolean
  speed: number
  /** The seconds this page has played since the last `zero`. */
  readonly time: number
  readonly seeking: boolean
  /** Whether a loop of the page's own waits for its next turn. */
  readonly loops: boolean
  /** Whether the page moves by itself. Settled with the first picture. */
  readonly moves: boolean
  goTo(seconds: number | null): void
  zero(): void
  /** Lets the page's loops draw once more while it stands still, for a change made by hand. */
  /** `stepping` also gives what draws by steps (stage.onFrame) one too small to see: for an input of the page that was moved. */
  look(stepping?: boolean): void
  /** Whether the page said how it starts again; `restart` then does that, and lets the library's own parts follow. */
  readonly restarts: boolean
  onRestart(run: () => void): void
  afterRestart(run: () => void): void
  /** For what goes back to its start by itself, before the page does: it does not count as the page's word. */
  beforeRestart(run: () => void): void
  /** The page does not open before this is done, or has failed. */
  waitFor(ready: Promise<unknown>): void
  readonly waiting: boolean
  restart(): void
  /** Told each stretch of time that passes, in seconds. Who asks moves something. */
  onStep(step: (dt: number) => void): void
  /** Called after every picture of the screen, whether time passes or not. */
  onPicture(run: (now: number) => void): void
  /** The browser's own, for what must go on while time stands still. */
  nextFrame(run: (now: number) => void): void
  now(): number
}

/** What the frame says of its time to the page: the first word of a frame is `fresh`. `restarts` says that its page can start again by itself. */
export interface LabClock { time: number; playing: boolean; seeking: boolean; moves: boolean; restarts: boolean; fresh: boolean }
/** What the page asks of the frame's time; what is left out stays as it is. `seek` is a place in seconds. */
export interface LabPlayerOrder { playing?: boolean; speed?: number; seek?: number; again?: boolean }

/** The parts of the frame's library: an experiment is handed only those its code names. */
export type LabLibraryPart = 'clock' | 'scene' | 'effects' | 'land' | 'space' | 'flat' | 'code' | 'city' | 'craft' | 'physics' | 'inputs'

export type LabParticleKind = 'smoke' | 'fire' | 'spray' | 'sparks'
export interface LabParticleOptions { kind?: LabParticleKind; max?: number; gravity?: number | (() => number); drag?: number; turbulence?: number; flow?: LabFlow; /** How far each puff is broken into drops, 0 to 1. */ speckle?: number; /** How the whole cloud shades its own puffs: red, green and blue of its light at a place. */ tone?: LabTone; /** The least light its puffs are lit with, however dark the scene. */ lit?: number }
export type LabTone = (x: number, y: number, z: number) => readonly [number, number, number]
/** The air at a place: the speed it carries a puff with. */
export type LabFlow = (x: number, y: number, z: number, time: number) => readonly [number, number, number]
export interface LabPuff {
  position: Vector3 | [number, number, number]
  velocity?: Vector3 | [number, number, number]
  count?: number
  spread?: number
  scatter?: number
  life?: number
  size?: number
  grow?: number
  color?: ColorRepresentation
  opacity?: number
  heat?: number
}
export interface LabSkyOptions { top?: ColorRepresentation; horizon?: ColorRepresentation; sun?: [number, number, number] | Vector3; sunColor?: ColorRepresentation; clouds?: number; stars?: number }
/** The colours of the air and where its sun stands, shared by all that shows them. */
export interface LabAir { top: Color; horizon: Color; sun: Vector3; sunColor: Color }
/** What a sky may turn into (lab/sky/skyChange.ts). `light` is the share of the stage's own light that is left. */
export interface LabSkyChange extends LabSkyOptions { light?: number }
/** Rain, snow and dust from 0 to 1, and the wind in metres a second (lab/sky/weather.ts). */
export interface LabWeatherOptions { rain?: number; snow?: number; dust?: number; wind?: [number, number, number] | Vector3; lightning?: number }
/** A soft cone of light seen in the air (lab/sky/beam.ts): from a place, towards one or in a direction. */
export interface LabBeamOptions {
  at?: [number, number, number] | Vector3
  to?: [number, number, number] | Vector3
  direction?: [number, number, number] | Vector3
  length?: number
  /** Degrees from side to side, and the radius of the lamp it comes out of. */
  angle?: number
  width?: number
  color?: ColorRepresentation
  power?: number
  /** Seconds for once round, over 0 against the clock seen from above. */
  turns?: number
  /** Whether it lights what it falls on. */
  lights?: boolean
}
export type LabWaterSide = 'left' | 'right' | 'front' | 'back'
/** A wave on its way in over a side: how long its front and its back are, and since when, in seconds, it has been coming. */
export interface LabIncomingWave { side: LabWaterSide; height: number; front: number; back: number; time: number }
/** What flowing water carries, cell by cell: `runs` is its speed along x and along z, two numbers a cell. */
export interface LabCarried { foam: Float32Array; mud: Float32Array; runs: Float32Array; stain: Float32Array }
/** The water at a place, for what stands or floats in it, in the scene's units: its surface, the land under it and how fast it runs. A depth of 0 is dry, and
 * `flood` says that it stands where land is dry at rest. */
export interface LabWaterFelt { top: number; depth: number; land: number; runX: number; runZ: number; flood: boolean }
export interface LabSceneSetting { light: LabLight; plain: boolean }
/** A thing that came into the water: where the surface is there, how fast it came down and how wide it is, in the scene's units. */
export type LabSplash = (at: { x: number; y: number; z: number; speed: number; radius: number }) => void

/** What the parts of the frame's library, which are built apart, tell each other: it is kept on the scene (`userData`), and may come at any time. */
export interface LabSceneShares {
  /** Whether the camera stays where it is whatever the scene does with it (lab/camera/hold.ts). */
  stays?: () => boolean
  /** Whether the water has yet to find the hollows of its lakes: the picture that stands still waits for it. */
  unsettled?: () => boolean
  /** Gives a stage that was asked for without light the light of a sky, 1 as bright as a day's. */
  daylight?: (bright: number) => void
  /** Set by fx.water: what it does where a thing comes into it (lab/water/splash.ts). */
  splash?: LabSplash
  /** The flowing water of the scene; null beyond its square. */
  water?: (x: number, z: number) => LabWaterFelt | null
  /** One metre, in the scene's units, where something in it has a real size. */
  metre?: number
  /** Water of any kind at a place, and beyond the square of what flows. */
  sea?: (x: number, z: number) => LabWaterFelt
  /** The thick liquids of the scene (fx.liquid): what each has at a place, or null. */
  liquids?: ((x: number, z: number) => LabThickFelt | null)[]
  /** Puts so much water, in cubic units, round a place, or takes it away: what a thing pushes aside. */
  displace?: (x: number, z: number, radius: number, volume: number) => void
  /** Stands something solid in the flowing water (fx.world, for what is fixed and dams it). */
  barrier?: (x: number, z: number, width: number, deep: number, turn: number, top: number, thin: boolean) => LabWaterWall
  /** The land under the flowing water: its heights on a square grid, row by row along z. */
  bed?: { size: number; cells: number; land: Float32Array; /** Whether the water has not moved yet, and may read its land again (`relay`). */ readonly fresh?: boolean; relay?: () => boolean }
  /** How fast things fall, in units a second squared, where the scene has a world (fx.world). */
  gravity?: number
  /** The wind, in metres a second. */
  wind?: Vector3
  /** How hard it rains, 0 to 1. */
  rain?: number
  /** How much hangs in the air for light to be seen in: rain, snow or dust, 0 to 1. */
  murk?: number
  /** Lightning just now: how bright, and where from; `last` is when it last struck, in real milliseconds. The sky shows it (lab/effects.ts). */
  flash?: { value: number; from: Vector3; last?: number }
  /** What happens in the scene and what reads it (lab/field/field.ts). */
  field?: LabField
  /** A place with no air (fx.world on the moon or in space): no wave goes out there. Ask `airless` (lab/field/air.ts). */
  vacuum?: boolean
  /** There are worlds of fx.space: with nothing of a place among them, there is no air. */
  orbit?: boolean
  /** The top of the ground or the water at a place, as the camera knows it (lab/camera/cameraFloor.ts). */
  topAt?: (x: number, z: number) => number | null
  /** The solid ground at a place, whoever made it (lab/field/footing.ts). */
  footing?: LabFooting
  /** What stands in the scene and who goes about in it (lab/field/solids.ts). */
  solids?: LabSolids
  /** The light the page chose for its stage, and whether it left the background as it was. */
  setting?: LabSceneSetting
  /** The colours of the sky, where there is one. */
  air?: LabAir
  land?: LabLandShare
  /** The picture of the sky that lights the scene, where one does (lab/sky/skyLight.ts). */
  skyLight?: { dispose(): void }
  /** The share of its pixels the stage draws with just now: under 1 this computer does not keep up (lab/stage/pace.ts). */
  pace?: number
  world?: LabWorldShare
  city?: LabCityShare
  /** The sky of the scene, for what darkens it (lab/events/strike.ts). */
  sky?: { change(asked: LabSkyChange, seconds?: number): void; reset(): void; /** Draws it over with cloud, 0 to 1, in so many seconds from none to all. */ overcast(share: number, dt: number, seconds?: number): void }
  /** How many times farther the haze is seen through than usual, while a great blast is drawn from far off (lab/sky/haze.ts). */
  seesFar?: number
  /** The one who looks holds the view: nothing moves it by itself (lab/camera/hold.ts). */
  held?: boolean
  /** What breaks what a page built (lab/events/ruin.ts). */
  ruins?: LabRuins
  /** The fixed things of fx.world that can break, for what runs against them. */
  sturdy?: () => LabSturdy[]
}
/** A fixed thing that can break. With `root` it is built of parts, which are thrown apart once `take` has taken it out of the world. */
export interface LabSturdy { id: number; x: number; z: number; width: number; depth: number; height: number; break: () => void; root?: Object3D; take?: () => void }
/** How hard water runs at a place: its depth times its speed, in metres, and which way. */
export type LabWaterForce = (x: number, z: number, metre: number) => { much: number; runX: number; runZ: number }
/** A house a page built, as fire sees it. */
export interface LabBlazing { root: Object3D; centre: Vector3; size: Vector3 }
export interface LabRuins {
  /** The ground has moved for so long, by so many metres at 100 m of height. */
  shake: (metres: number, seconds: number) => void
  /** One look at what stands, `seconds` after the last. */
  flood: (force: LabWaterForce, seconds: number) => void
  /** `hidden`: what is behind something from where it went off. */
  blast: (x: number, z: number, radius: number, hidden?: LabHidden) => void
  /** Breaks one thing, whatever its size or make, its parts flying `way`; false where there is no room for a piece of it. */
  knock: (thing: Object3D, way: Vector3) => boolean
  reset: () => void
}
/** Something solid in flowing water, which may be taken away again. */
export interface LabWaterWall { remove(): void }
/** Water that flows, on a square grid (lab/water/water.ts). */
export interface LabFlowingWater {
  cell: number
  /** Less water than this on dry land is only a wet film. It may be set where the scale of the scene is known. */
  film: number
  /** How fast it falls, in units a second squared. */
  gravity: number
  /** One metre, in the scene's units: a unit, where the scene does not say. */
  metre: number
  land: Float32Array
  /** How much the ground of each cell holds back what runs over it, after Manning (the square of his number), and how fast water seeps into it: 1 for a field. */
  rough: Float32Array
  soaks: Float32Array
  /** What the water of a cell stands on: its land, or the top of a wall there. */
  floor: Float32Array
  depth: Float32Array
  /** The depth of the still sea. */
  rest: Float32Array
  /** What stood here to begin with: the sea, and what the page filled. */
  start: Float32Array
  /** How high the still sea lies. */
  level: number
  /** How much a cell of a river has become a part of the flood that runs over it, 0 to 1; nothing in a sea. */
  drowned: (i: number) => number
  advance: (dt: number) => void
  /** Nothing of it moves until something is written to it. */
  readonly still: boolean
  /** Whether a lake's hollow is still to be found, a step after it was filled. */
  readonly unsettled: boolean
  xOf: (i: number) => number
  zOf: (i: number) => number
  indexOf: (x: number, z: number) => number
  runX: (i: number) => number
  runZ: (i: number) => number
  /** How high the waves that come in over a side stand this far outside it: they are seen on their way. Null when none does. */
  offshore: (side: LabWaterSide) => ((off: number) => number) | null
  push: (x: number, z: number, radius: number, amount: number) => void
  displace: (x: number, z: number, radius: number, volume: number) => void
  wave: (side: LabWaterSide, height: number, width?: number) => void
  block: (x: number, z: number, width: number, deep: number, turn?: number, top?: number, thin?: boolean) => LabWaterWall
  /** What is smaller than a cell: it shuts as much of the way between two cells as it stands across. */
  narrow: (x: number, z: number, width: number, deep: number, turn?: number, top?: number) => LabWaterWall
  fill: (x: number, z: number, width: number, deep: number, to: number, turn?: number) => void
  readonly fresh: boolean
  /** Reads the land once more, before the water has moved; false after that. */
  relay: () => boolean
  /** Reads the land where something has dug it while the water runs: what stood there falls into the hole. */
  redig: () => void
  reset: () => void
}
export interface LabWaterOptions {
  size?: number
  cells?: number
  level?: number
  deep?: ColorRepresentation
  shallow?: ColorRepresentation
  /** The colour of a flood that has run over dry land. */
  mud?: ColorRepresentation
  sky?: ColorRepresentation
  ripples?: number
  /** The height of the water where the experiment works it out itself. */
  height?: (x: number, z: number, time: number) => number
  /** The height of the land: the water is then simulated and flows round and over it. */
  ground?: (x: number, z: number) => number
  /** Waves that are worked out on the graphics card, where there is neither a ground nor a height of the page's own. */
  waves?: readonly LabWave[]
}
/** One train of waves: from trough to crest, from crest to crest, and the way it runs. */
export interface LabWave { height: number; length: number; direction?: readonly [number, number] }
export interface LabFloatOptions {
  /** How far above the surface the object's origin stays; by default as the page set it over the level of the water. */
  lift?: number
  /** White water behind it when it moves. */
  wake?: boolean
}

export interface LabShipOptions { kind?: 'cargo' | 'tanker' | 'cruise' | 'yacht' | 'fishing' | 'sailing'; length?: number; color?: ColorRepresentation }
export interface LabVehicleOptions { kind?: 'car' | 'truck' | 'bus'; color?: ColorRepresentation }

/** A photograph whose grain is laid on surfaces (looks/grain.ts). */
export type LabPhoto = 'stone' | 'wood' | 'asphalt' | 'earth' | 'plaster' | 'grass' | 'gravel'
export interface LabPhotos {
  /** Points along each side of a picture. */
  side: number
  /** Its grain as a picture, half grey until it has been read. */
  texture(name: LabPhoto): DataTexture
  /** Calls with its grain, at once or when it has been read; never if it cannot be. */
  when(name: LabPhoto, use: (grain: Float32Array) => void): void
}
export interface LabPhotoHeld { texture: DataTexture; grain?: Float32Array; waiting: ((grain: Float32Array) => void)[] }
export type LabSurface = 'brick' | 'concrete' | 'stone' | 'wood' | 'metal' | 'rust' | 'tiles' | 'panels' | 'asphalt' | 'grass' | 'earth' | 'fabric' | 'marble'
/** Its two colours, how often it repeats on a shape that keeps its own texture places, and anything else a MeshStandardMaterial takes. */
export interface LabSurfaceOptions extends Omit<MeshStandardMaterialParameters, 'color'> { color?: ColorRepresentation; color2?: ColorRepresentation; repeat?: number }

export interface LabSliderOptions { min?: number; max?: number; step?: number }
export interface LabCodepadOptions { code?: string; height?: number; terminal?: boolean }

/** Undoes a switch; `more` puts it on what the page has added since. */
export type LabUndo = (() => void) & { more: () => void }
/** One wave as numbers: how it goes across x and z, how fast its phase runs, and half its height. */
export type LabWaveNumbers = [kx: number, kz: number, turn: number, half: number]

/** A ship's hull (lab/craft/hull.ts): its shapes, and the half width and height of its deck at a place along it. */
export interface LabHull {
  beam(x: number): number
  deck(x: number): number
  under: BufferGeometry
  over: BufferGeometry
  floor: BufferGeometry
}

/** A lake a page filled (lab/water/lakes.ts): how high it stands, the cells it was asked for, and those it spread to. */
export interface Lake { level: number; cells: number[]; added: number[] }
