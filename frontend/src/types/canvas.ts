import type { Material } from 'three'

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

/** A file a canvas can be exported as besides its own picture: `source` is the text it was written in. */
export type CanvasExportFormat = 'glb' | 'obj' | 'stl' | 'png' | 'source'

export type SceneShape = 'box' | 'sphere' | 'cylinder' | 'cone' | 'torus' | 'plane'
  /** Extras taught only to a message about a scene (ADR-0129); `wedge` is made only by a pie chart, never named by a model. */
  | 'group' | 'text' | 'extrude' | 'lathe' | 'tube' | 'wedge'

/** A surface a model may name; `satin` is what a solid with no (or an unknown) material word gets, and is not a word the model is taught. */
export type SceneMaterial = 'satin' | 'matte' | 'glossy' | 'metal' | 'glass' | 'glow'

/** A solid's material (a three.js material) and whether it casts and receives shadows. */
export interface Surfaced { material: Material; castShadow: boolean; receiveShadow: boolean }

/** The light a scene may be seen in. */
export type SceneLighting = 'studio' | 'sunset' | 'night'

export type Vec3 = readonly [number, number, number]

/** One solid in a scene. Sizes are in scene units; rotation is in degrees. */
export interface SceneObject {
  shape: SceneShape
  size: Vec3
  position: Vec3
  rotation: Vec3
  color: string
  /** Degrees per second about the solid's own axes; a live view turns it. [0,0,0] is still. */
  spin: Vec3
  /** Degrees per second round the vertical axis through the origin; a live view moves the solid along that circle. 0 is still. */
  orbit: number
  material: SceneMaterial
  /** 0.1 to 1; below 1 the solid is see-through whatever its material. */
  opacity: number
  /** A group's solids, placed in the group's own frame. */
  children?: SceneObject[]
  /** A label's words (clean, at most SCENE_MAX_TEXT characters); its `size[0]` is the letter height. */
  text?: string
  /** An outline [x, z] (extrude), a profile [radius, height] (lathe) or a curve [x, y, z] (tube). */
  points?: number[][]
  /** How far an extruded outline is lifted (up). */
  depth?: number
  /** A tube's radius. */
  radius?: number
  /** A smooth closed loop the solid glides along, and how long one lap takes in seconds. */
  path?: Vec3[]
  duration?: number
  /** A pie wedge: where it starts and how far it goes, in radians round the vertical axis. */
  arc?: readonly [number, number]
}

/** What one parse may still take: solids left (every group member and chart part counts), labels left, and what was left out. */
export interface ParseBudget {
  left: number
  labels: number
  skipped: number
}

/** A checked scene: only these fields ever reach the renderer, never model text as code. */
export interface Scene {
  background: string | null
  camera: Vec3
  lighting: SceneLighting
  /** Whether the solids stand on a ground that catches their shadows. */
  ground: boolean
  objects: SceneObject[]
  /** How many objects had no known shape and were left out. */
  skipped: number
}

/** A scene is either checked or refused with a reason the card shows. */
export type SceneResult = { ok: true; scene: Scene } | { ok: false; problem: string }

/** What the one canvas drawer answers: a picture's address, or why it could not be drawn. */
export type CanvasImage = { ok: true; url: string; note?: string } | { ok: false; problem: string }

/** A scene drawn live (liveScene) on a WebGL context lent by the pool (liveContexts). */
export interface LiveScene {
  /** Turns the view by this many degrees around the vertical axis (the Turn buttons). */
  turn(degrees: number): void
  /** Zooms by this factor (above 1 closer, below 1 farther), within the limits set round the framed distance; a button press stops the auto-turn. */
  zoom(factor: number): void
  /** Back to the framed view, turning by itself again where motion is allowed. */
  reset(): void
  /** Looks straight down on the scene (a plan view): the nearest thing to a flat picture, kept on the same camera and controls. Turning from there works as usual. */
  top(): void
  /** The expanded view takes the whole window: one finger turns it any way, a plain wheel zooms. Inline, a vertical swipe and a plain wheel belong to the page. */
  setExpanded(on: boolean): void
  /** The view as it is now, as a PNG address (what Download saves). */
  snapshot(): string
  /** Shows another scene on the same context (the source changed). */
  setScene(scene: Scene): void
  /** Draws only while on screen. A view that left the screen keeps its context until another view needs it. */
  setOnScreen(on: boolean): void
  /** The one exit: stops drawing, frees the scene and returns the context. Safe to call twice. */
  end(): void
}

/** A live view as the context pool sees it. */
export interface ContextOwner {
  /** When it left the screen (a timestamp), or null while it is on screen. */
  seenAt(): number | null
  /** Asks it to give its context back: it ends. */
  evict(): void
}

/** How round a solid is drawn (sceneShapes). */
export interface SceneDetail { round: number; sphere: [number, number]; side: number; torus: [number, number]; curve: number }

/** What a scene gets from post-processing (sceneEffects). */
export interface SceneEffects {
  bloom: boolean
  occlusion: boolean
  /** How bright a grey or white surface must be before it glows, where that is more than a coloured one: sunlit snow is no lamp. */
  pale?: number
}

/** A composer for one world, camera and size, and the way to draw it and free it (sceneEffects). */
export interface SceneRig { render(): void; resize(width: number, height: number): void; dispose(): void }

/** A built export: the file and its name (canvasExport). */
export interface ExportedFile { blob: Blob; filename: string }
