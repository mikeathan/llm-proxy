import type { Mesh, Object3D } from 'three'

/** How high the solid ground is at a place (lab/field/footing.ts); `own` is the thing a page drew for it, null where the library's own part is the ground. */
export interface LabFooting { (x: number, z: number): number; own(): Mesh | null }

/** Something solid as a box that stands upright (lab/field/solids.ts): its middle, half its sides, how it is turned and from where to where it goes up, in the
 *  scene's units. */
export interface LabSolid { x: number; z: number; halfX: number; halfZ: number; cos: number; sin: number; low: number; high: number; of?: Object3D
  /** Whether one can stand on it: it is as flat above as its box. */ flat?: boolean
  /** Which copy of an instanced thing it is. */ copy?: number }

/** Some who go about: who they are is told by `at`, null for one who is not there; `room` is half of how wide each is. */
export interface LabMovers { count: number; room: number; at(i: number): { x: number; z: number; /** How fast along the ground, a second. */ speed?: number } | null }

/** Something that moves by itself: where it is and how fast it goes along the ground, and the room of its box. */
export interface LabComing { x: number; z: number; runX: number; runZ: number; bulk: number }

/** What stands and who goes about in a scene: one answer for all its parts. */
export interface LabSolids {
  /** Brings it up to date, once for each time however many ask. */
  fresh(time: number): void
  /** Whether something stands within `room` of a place that is in the way of what is `tall` over the ground `foot` there. What one steps over is not. */
  at(x: number, z: number, room: number, foot: number, tall: number): boolean
  /** How high one stands there who comes from the height `foot`: on a pavement, a step or a floor of the page, or else on the ground given. */
  rise(x: number, z: number, ground: number, foot: number): number
  /** The highest one could land on at a place, coming down from `from`: a roof, a floor or the ground. */
  topAt(x: number, z: number, from?: number): number
  /** Whether a place in the air is inside something: what flies there has met its side. */
  within(x: number, y: number, z: number): boolean
  /** Calls with each thing of the page that stands still; `at` tells when they were last found to be others. */
  each(to: (solid: LabSolid) => void): void
  readonly changed: number
  /** Calls with each thing of the page that stands still within so far of a place; one may come more than once. */
  boxes(x: number, z: number, far: number, to: (solid: LabSolid) => void): void
  /** What is too large and uneven to be a box, a landscape or a village in one piece, and the ground the page drew. */
  wide(): readonly Mesh[]
  /** Calls with each thing that moves. */
  movers(to: (mesh: Mesh, solid: LabSolid) => void): void
  /** What moves and is over that place, the fastest of it, with its speed over the ground; null where nothing is. */
  comes(x: number, z: number, room: number, foot: number, tall: number): LabComing | null
  /** Those who go about have been put elsewhere: the next `fresh` looks at them again, whatever the time. */
  stir(): void
  /** Those who go about are known to the others from here on. */
  join(movers: LabMovers): void
  /** Calls with each one who is whose room is within so far of a place. */
  near(x: number, z: number, far: number, to: (x: number, z: number, room: number, of: LabMovers, i: number) => void): void
}
