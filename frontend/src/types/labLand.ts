import type { BufferGeometry, ColorRepresentation, InstancedMesh, MeshStandardMaterial, Object3D } from 'three'
import type { LabStage } from './lab'

// The land round a scene of the Lab (ADR-0195, lab/land.ts).

export type LabClimate = 'meadow' | 'autumn' | 'tropical' | 'savanna' | 'desert' | 'snow' | 'volcanic' | 'moon' | 'mars'
export type LabAround = 'plain' | 'hills' | 'mountains' | 'sea'
/** Names of what grows or lies about; each has a shape for near and one for far (lab/land/shapes.ts). */
export type LabPlant = 'broadleaf' | 'conifer' | 'palm' | 'acacia' | 'cactus' | 'dead' | 'rock' | 'tuft'
export type LabHouse = 'cottage' | 'house' | 'flats' | 'church' | 'adobe'
/** One kind of plant, stone or house: all of its copies, and the two meshes that draw them near and far (lab/land/stands.ts). */
export interface LabStand<K = string> { kind: K; count: number; room: number; most: number; high: number; matrices: Float32Array; colors: Float32Array; state: Uint8Array; near: InstancedMesh; far: InstancedMesh }
export interface LabLandColors { grass?: ColorRepresentation; grass2?: ColorRepresentation; soil?: ColorRepresentation; rock?: ColorRepresentation; sand?: ColorRepresentation; snow?: ColorRepresentation }

export interface LabLandOptions {
  /** The side of the square the page works in; the land goes on beyond it to the horizon by itself. */
  size?: number
  /** The height of the ground inside that square. Left out, it is level in the middle and rolls a little beyond. */
  height?: (x: number, z: number) => number
  /** The surface of the sea, where the scene has one: the shore is sand, and nothing grows under it. */
  level?: number
  climate?: LabClimate
  around?: LabAround
  /** 0 to 1. */
  trees?: number
  rocks?: number
  /** 0 to 1: villages on the land beyond the square, with roads between them. */
  villages?: number
  grass?: number
  treeHeight?: number
  colors?: LabLandColors
  /** A colour of the page's own for a place, such as a path or a field; nothing for the land's own. */
  paint?: (x: number, z: number) => ColorRepresentation | null | undefined
  /** Where nothing is to grow, besides where the page's own things stand. */
  clear?: (x: number, z: number) => boolean
  seed?: number
}

/** A town on the land: half its side, whether it is the piece of a real one, and whether blocks of flats stand at its edge. */
export interface LabTown { half: number; mapped: boolean; flats: boolean }
/** What the land is made from, in units of its own: fx.land gives the scene's, a city its metres. */
export interface LabLandPlan {
  size: number
  height: (x: number, z: number) => number
  level: number | null
  climate: LabClimate
  trees: number
  rocks: number
  grass: number
  treeHeight: number
  colors: LabLandColors
  paint: LabLandOptions['paint']
  /** Where something may grow. */
  allows: (x: number, z: number) => boolean
  seed: number
  /** 0 to 1: how much of the level ground is farmed, in fields. */
  fields?: number
  /** The land is built over up to this distance from the middle. */
  town: number
  /** The town goes on in suburbs. */
  suburbs?: LabTown
  villages: number
  /** One metre, in its units. */
  metre: number
  /** One of its units, in the scene's. */
  scale: number
  parent: Object3D
  /** What another part adds to the shader of the ground. */
  dress?: (material: MeshStandardMaterial) => MeshStandardMaterial
}

/** One kind of plant or stone: where each stands, and its two shapes. */
export interface LabPlantShapes { near: BufferGeometry; far: BufferGeometry }

/** What another part may ask of the land: the world lays its solid ground by it. */
export interface LabLandShare { size: number; level: number | null; /** One metre, in the scene's units, by its trees. */ metre: number; /** Whether something of the page stands within so far of a place, as it was when this was first asked. */ taken?(x: number, z: number, room: number): boolean; readonly dug: number; heightAt(x: number, z: number): number; burn?(x: number, z: number, radius: number, power?: number): void; /** Knocks trees over, the way something goes. */ fell?(x: number, z: number, radius: number, goesX: number, goesZ: number): void }
/** The land as a city stands on it: made from a plan, in the units of its parent. */
export type LabLandMaker = (stage: LabStage, plan: LabLandPlan) => { mesh: Object3D; heightAt(x: number, z: number): number; burn(x: number, z: number, radius: number, power?: number): void; reset(): void }
