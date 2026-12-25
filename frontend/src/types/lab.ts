import type { PerspectiveCamera, Scene } from 'three'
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
  kind: '3D' | 'Simulation' | 'Explore'
  request: string
}

export interface LabStageOptions {
  height?: number
  background?: string
}

/** The ready stage a script in the Lab's frame gets from stage3d (src/lab/library.ts). */
export interface LabStage {
  scene: Scene
  camera: PerspectiveCamera
  controls: OrbitControls
  paused: boolean
  /** Called for every picture with the seconds since the last and since the start; not while paused. */
  onFrame(step: (dt: number, time: number) => void): void
  /** Moves the camera so that all of the scene is in view. */
  fit(): void
}
