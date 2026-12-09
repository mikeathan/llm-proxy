/** What a canvas can draw (ADR-0124): an SVG picture, a Mermaid diagram, or a declarative 3D scene. */
export type CanvasKind = 'svg' | 'mermaid' | 'scene'

/** One canvas the model wrote: its kind and its source text. */
export interface CanvasSource {
  kind: CanvasKind
  source: string
}

/** A reply split into runs of markdown and canvases, in order. */
export type CanvasSegment =
  | { type: 'markdown'; text: string }
  | { type: 'canvas'; kind: CanvasKind; source: string }

export type SceneShape = 'box' | 'sphere' | 'cylinder' | 'cone' | 'torus' | 'plane'

export type Vec3 = readonly [number, number, number]

/** One solid in a scene. Sizes are in scene units; rotation is in degrees. */
export interface SceneObject {
  shape: SceneShape
  size: Vec3
  position: Vec3
  rotation: Vec3
  color: string
}

/** A checked scene: only these fields ever reach the renderer, never model text as code. */
export interface Scene {
  background: string | null
  camera: Vec3
  objects: SceneObject[]
  /** How many objects had no known shape and were left out. */
  skipped: number
}

/** A scene is either checked or refused with a reason the card shows. */
export type SceneResult = { ok: true; scene: Scene } | { ok: false; problem: string }

/** What the one canvas drawer answers: a picture's address, or why it could not be drawn. */
export type CanvasImage = { ok: true; url: string; note?: string } | { ok: false; problem: string }
