import type { ColorRepresentation, Mesh } from 'three'

// Thick liquids of the Lab's scenes (ADR-0197): what a page writes with fx.liquid, and the flow under it (lab/liquid/flow.ts).

export type LabLiquidKind = 'lava' | 'metal' | 'mud' | 'oil' | 'honey' | 'slime'

/** How a liquid behaves, whatever the size of its scene. */
export interface LabThickness {
  /** How fast it runs: 1 crosses a scene in some 20 seconds on a slope. */
  speed: number
  /** The slope, at its usual depth, on which it still stands: 0 levels out, more stops in a heap. */
  stands: number
  /** Seconds until it has cooled where it lies at its usual depth, and hardens; 0 is never. */
  cools: number
}
export interface LabThickFlowOptions extends LabThickness { size: number; cells: number; ground: (x: number, z: number) => number }
/** Where it comes out. All of it may be changed as time goes on. */
export interface LabLiquidSource { x: number; z: number; radius: number; /** 1 is an ordinary stream for the size of the scene, 0 shuts it. */ rate: number }

/** A thick liquid at a place, for what stands or lies in it, in the scene's units: its surface, what it runs on, how fast it runs, how hot it is (0 to 1) and how heavy, in kilograms a cubic metre. */
export interface LabThickFelt { top: number; floor: number; depth: number; runX: number; runZ: number; heat: number; dense: number }

/** The flow, on a square grid: what still runs lies on what has hardened, and that on the ground. */
export interface LabThickFlow {
  cell: number
  /** The depth an ordinary stream has here. */
  usual: number
  ground: Float32Array
  rock: Float32Array
  depth: Float32Array
  /** 0 to 1. */
  heat: Float32Array
  runX: Float32Array
  runZ: Float32Array
  /** Says whether a place lies under water, at a height. */
  wet: ((x: number, z: number, y: number) => boolean) | null
  xOf(i: number): number
  zOf(i: number): number
  indexOf(x: number, z: number): number
  /** Lets time pass, in seconds; says whether anything changed. */
  advance(dt: number, step?: number): boolean
  source(x: number, z: number, options?: { radius?: number; rate?: number }): LabLiquidSource
  pour(x: number, z: number, radius: number, depth: number): void
  /** Reads the ground anew, after a hole was dug in it. */
  survey(): void
  reset(): void
}

export interface LabLiquidLook extends LabThickness { dense: number; color: string; roughness: number; opacity: number }
export interface LabLiquidOptions extends Partial<LabThickness> {
  kind?: LabLiquidKind
  /** The side of the square it runs in; left out, that of fx.land. */
  size?: number
  cells?: number
  /** The height of the ground; left out, that of fx.land, or 0. */
  ground?: (x: number, z: number) => number
  color?: ColorRepresentation
}
/** `from` is the height it is poured from, as a strand that falls: left out, it wells up from the ground. */
export interface LabPourOptions { radius?: number; rate?: number; from?: number }
export interface LabLiquid {
  mesh: Mesh
  source(x: number, z: number, options?: LabPourOptions): LabLiquidSource & { from?: number }
  pour: LabThickFlow['pour']
  /** Lets it run ahead so many seconds at once, for an opening picture in which it is on its way already. */
  run(seconds: number): void
  /** How deep it lies at a place, hardened or not. */
  depthAt(x: number, z: number): number
  heightAt(x: number, z: number): number
  heatAt(x: number, z: number): number
  reset(): void
}
