import type { ColorRepresentation, DirectionalLight, Object3D, PerspectiveCamera, Scene, Vector3, WebGLRenderer } from 'three'
import type { OrbitControls } from 'three/examples/jsm/controls/OrbitControls.js'
import type { ScriptBuildView } from './agentHousekeeping'
import type { WidgetFault } from './widgets'

export type LabState = 'building' | 'ready' | 'failed'

/** An experiment as the list shows it. */
export interface LabBrief {
  id: string
  title: string
  pinned: boolean
  state: LabState
  updated_at: string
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
}

/** An open experiment, with how far its build has got while one runs. */
export interface LabExperiment {
  id: string
  title: string
  pinned?: boolean
  model?: string
  created_at: string
  updated_at: string
  versions: LabVersion[]
  build?: ScriptBuildView
}

/** What a change asks for: something in the owner's words, or the place the page stopped at. */
export type LabChange = { request: string } | { error: WidgetFault }

/** A request to start from: what it is called, what kind of thing it is, and the words that go in the box. */
export interface LabExample {
  title: string
  kind: '3D' | 'Simulation' | 'Explore' | 'Code'
  request: string
}

/** The light a stage is seen in; none leaves the lights to the experiment. */
export type LabLight = 'studio' | 'sunset' | 'night' | 'space' | 'none'

export interface LabStageOptions {
  height?: number
  background?: string
  light?: LabLight
  /** What is brighter than white shines past its edge. */
  glow?: boolean
}

/** The ready stage a script in the Lab's frame gets from stage3d (src/lab/stage.ts). */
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
  /** Moves the camera so that all of the scene, or of one object, is in view. */
  fit(subject?: Object3D): void
}
export type LabStep = (dt: number, time: number) => void

/** The parts of the frame's library: an experiment is handed only those its code names. */
export type LabLibraryPart = 'scene' | 'effects' | 'code'

export type LabParticleKind = 'smoke' | 'fire' | 'spray' | 'sparks'
export interface LabParticleOptions { kind?: LabParticleKind; max?: number; gravity?: number; drag?: number; turbulence?: number; flow?: LabFlow }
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
export interface LabSkyOptions { top?: ColorRepresentation; horizon?: ColorRepresentation; sun?: [number, number, number]; sunColor?: ColorRepresentation; clouds?: number; stars?: number }
export type LabWaterSide = 'left' | 'right' | 'front' | 'back'
export interface LabWaterOptions {
  size?: number
  cells?: number
  level?: number
  deep?: ColorRepresentation
  shallow?: ColorRepresentation
  sky?: ColorRepresentation
  ripples?: number
  /** The height of the water where the experiment works it out itself. */
  height?: (x: number, z: number, time: number) => number
  /** The height of the land: the water is then simulated and flows round and over it. */
  ground?: (x: number, z: number) => number
}

export interface LabCodepadOptions { code?: string; height?: number; terminal?: boolean }
