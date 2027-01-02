import type { LabHidden } from './field'
import type { BufferGeometry, InstancedMesh, Material, Mesh, Object3D, Quaternion, Vector3 } from 'three'
import type RAPIER from '@dimforge/rapier3d-compat'
import type { Thing } from '../../lab/physics/thing'
import type { LabWaterFelt } from '.'
import type { LabRoots, LabStreetEnd } from './land'
import type { LabThickFelt } from './liquid'

// The physics of the Lab's scenes (ADR-0193): what a page writes with fx.world, and what the parts of the library hand each other for it.

export type LabMaterial = 'wood' | 'stone' | 'brick' | 'concrete' | 'metal' | 'glass' | 'ice' | 'rubber' | 'plastic' | 'foam' | 'paper' | 'snow' | 'earth' | 'cloth' | 'jelly'
/** Where a scene takes place, which sets its gravity and what fills it. */
export type LabPlace = 'earth' | 'moon' | 'mars' | 'space' | 'underwater'
export type LabPoint = Vector3 | readonly [number, number, number]

export interface LabWorldOptions {
  place?: LabPlace
  /** In metres a second squared: 'down' is that of the place. */
  gravity?: 'down' | 'none' | LabPoint
  /** The weight of a cubic metre of what fills the place, in kilograms: 1.2 on the earth, 0 where there is none. */
  air?: number
  /** Metres a second. Under water it is the current. */
  wind?: LabPoint
  /** How long a metre is in the scene's units; left out, that of the city of the scene, or 1. */
  metre?: number
}
export interface LabThingOptions {
  material?: LabMaterial
  /** It stays where it is, or goes where the page puts it, and things meet it. */
  fixed?: boolean
  /** Kilograms, in place of what its size and material come to. */
  weight?: number
  /** Seconds it glows with heat until it has cooled, its pieces as well; not for an InstancedMesh, whose copies have one material. */
  hot?: number
  /** The first speed, in the scene's units a second, and the first turning, in radians a second. */
  speed?: LabPoint
  spin?: LabPoint
  bounce?: number
  grip?: number
  /** The speed of a hit, in metres a second, from which it breaks; false for never. */
  breaks?: number | false
  /** Bends and gives way, as cloth or jelly; by itself for those two materials. */
  soft?: boolean
  /** What of a soft thing is held: a side, or a test of a point of its own shape. */
  pinned?: 'top' | 'left' | 'right' | 'corners' | ((x: number, y: number, z: number) => boolean)
  /** What holds it; nothing: the place where it is. */
  pinnedTo?: LabThing
}
/** One thing of a world. Places and speeds are in the scene's units. */
export interface LabThing {
  readonly mesh: Object3D | null
  readonly material: LabMaterial | 'ground'
  readonly fixed: boolean
  /** Kilograms. */
  readonly weight: number
  readonly position: Vector3
  /** A copy; set it to give another. */
  speed: Vector3
  spin: Vector3
  readonly resting: boolean
  readonly burning: boolean
  readonly broken: boolean
  /** The share of it that is under water. */
  readonly wet: number
  /** Adds to its speed; at a place of it, it also turns. */
  kick(speed: LabPoint, at?: LabPoint): void
  /** A steady force, in newtons, until another is given; null ends it. */
  force(newtons: LabPoint | null): void
  move(to: LabPoint): void
  /** Holds it where it is, or lets it go. */
  hold(on?: boolean): void
  burn(): void
  putOut(): void
  break(): void
  remove(): void
}
export interface LabHit { a: LabThing; b: LabThing | null; speed: number }
export interface LabJoinOptions {
  kind?: 'fixed' | 'hinge' | 'ball' | 'rope' | 'spring'
  /** Where they are joined, in the scene; left out, the middle of the first (rope and spring: the middle of each). */
  at?: LabPoint
  /** What a hinge turns round. */
  axis?: LabPoint
  length?: number
  /** How hard a spring pulls, in newtons for a metre. */
  stiffness?: number
}
export interface LabBlastOptions { reach?: number; power?: number; fire?: boolean }
export interface LabWorld {
  readonly things: readonly LabThing[]
  readonly ready: boolean
  readonly place: LabPlace
  readonly metre: number
  /** Metres a second; the same one that fx.weather blows. */
  wind: Vector3
  add(what: InstancedMesh, options?: LabThingOptions): LabThing[]
  add(what: Object3D, options?: LabThingOptions): LabThing
  floor(y?: number): void
  pull(to: LabThing | Object3D | LabPoint, strength: number): void
  join(a: LabThing, b?: LabThing | null, options?: LabJoinOptions): void
  blast(at: LabPoint, options?: LabBlastOptions): LabThing[]
  onHit(run: (hit: LabHit) => void): void
  onBreak(run: (thing: LabThing, pieces: LabThing[]) => void): void
  /** The first thing from a place in a direction: a ray, a look, a shot. */
  look(from: LabPoint, way: LabPoint, far?: number): { thing: LabThing | null; at: Vector3; away: number } | null
  reset(): void
}

/** What stands in the scene for a body: a mesh, one copy of an instanced one, or a part another library draws. */
export interface LabPart {
  mesh: Object3D | null
  read(p: Vector3, q: Quaternion): void
  write(p: Vector3, q: Quaternion): void
  /** Whether the page itself put it somewhere else since it was last written. */
  moved(): boolean
  gone(): boolean
  show(on: boolean): void
  /** The shapes it is drawn with, in the place of the body, for its collider and its pieces. */
  solids(): LabSolid[]
  look(): Mesh | null
  /** What its pieces are drawn with, where that is not the material of its mesh: a copy may have a colour of its own. */
  paint?(): Material | null
  /** Blackens it by a share, as fire does; 0 gives its own colour back. */
  char(share: number): void
}
/** One shape of a part: its points in the frame of the body, and the simple form it has where it has one. */
export interface LabSolid {
  points: Float32Array
  index: Uint32Array | null
  form: { kind: 'box'; half: Vector3 } | { kind: 'ball'; radius: number } | { kind: 'cylinder' | 'cone' | 'capsule'; half: number; radius: number } | null
  /** Where the middle of the form is. */
  at: Vector3
  turn: Quaternion
}

/** A box another part of the library draws itself and lets the world move: a car, a piece of a house. */
export interface LabLoose {
  material: LabMaterial
  size: Vector3
  weight?: number
  /** Goes its own way until something sets it free: the world then only reads where it is. */
  carried?: boolean
  read(p: Vector3, q: Quaternion): void
  write(p: Vector3, q: Quaternion): void
  speed?: Vector3
  spin?: Vector3
  /** False for what is a broken piece already. */
  breaks?: false
  /** Told when it is no longer carried, and when all starts again. */
  freed?(): void
  reset?(): void
}
/** `back` takes it out of the world again, with all it broke into. */
export interface LabLooseHandle { thing: LabThing; free(speed?: Vector3): void; back(): void }
/** What a world says to the other parts of the library through the scene. */
export interface LabWorldShare {
  /** As the world's own `look`. */
  look?: LabWorld['look']
  /** A tap's Break and Burn (touch.ts): false where nothing came of it. */
  /** `at`: where it is struck; a fixed thing breaks there and stands on. */
  smash?(thing: LabThing, at?: Vector3): boolean
  light?(thing: LabThing): boolean
  loose(spec: LabLoose): LabLooseHandle | null
  /** The nearest way out of what is solid there, and how fast that goes; false in the open. */
  outOf(x: number, y: number, z: number, out: Vector3, goes: Vector3): boolean
}
/** One building or another box that stands, in the scene's units. */
export interface LabStanding { x: number; z: number; width: number; depth: number; height: number; turn: number; /** How high its foot lies, where that is not the ground at its middle. */ foot?: number }
/** How hard a place so far from a blast is met: over 1 nothing is left to stand, under 0.45 nothing comes down. `ground` is how far the land round a town is
 * buried so far. */
export type LabCityForce = ((distance: number) => number) & { id?: number; ground?: number; up?: number; near?: number; hidden?: LabHidden }

export interface LabCityShare {
  /** `dug` counts its craters; with one, its ground is no longer flat (`heightAt`). */
  ground: { half: number; open: boolean; /** A real place on its own hills: its ground is the land, and is nowhere flat. */ hilly?: boolean; readonly dug: number; heightAt(x: number, z: number): number }
  /** Whether the trunk of one of its trees stands within so far of a place. */
  trunk?(x: number, z: number, room: number): boolean
  /** Calls with its trees there, as something to run into. */
  roots?: LabRoots
  /** The height of what stands there, or else of the ground. */
  topAt(x: number, z: number): number
  /** Where its main streets leave it, x and z in the scene: the land's roads lead there. */
  streetEnds(): LabStreetEnd[]
  standing: readonly LabStanding[]
  /** Those that have another height since the world last asked; one that comes down is in it when it lies. */
  changed: Set<number>
  /** `power` is how hard, or how hard at each distance from x, z (a great blast, strike.ts); with the latter `reach` says nothing. */
  hit(x: number, z: number, radius: number, power: number | LabCityForce, reach?: number): unknown[]
  /** Water brings down one of them, by its number in `standing`, coming from x, z: it takes the pieces, and nothing burns. */
  wash(house: number, x: number, z: number, power: number): void
  /** Digs a hole and takes what stood there; false where none can be dug. */
  crater(x: number, z: number, radius: number): boolean
  /** Sets these of its houses alight, with smoke, for so many seconds. */
  burn(houses: readonly unknown[], seconds: number): void
  /** Brings down or sets alight the house at a place (touch.ts); false where none stands. */
  tap(x: number, z: number, burn: boolean): boolean
  /** Stands the whole city as it was. */
  reset(): void
}

// ---- between the files of lab/physics

export interface LabStuff {
  /** Kilograms a cubic metre. */
  dense: number
  grip: number
  bounce: number
  /** The speed of a hit, in metres a second, from which it breaks, and what into. */
  breaks: number
  into: 'chunks' | 'splinters' | 'shards'
  /** How long a piece of a metre burns, in seconds, and how much heat it takes to catch; 0 burns never. */
  burns: number
  catches: number
}
export interface LabAround {
  metre: number
  /** Units a second squared, along y; how it is elsewhere does not lift anything. */
  gravity: number
  air: number
  /** All of the place is water. */
  submerged: boolean
  /** Metres a second. */
  wind: Vector3
  water: ((x: number, z: number) => LabWaterFelt | null) | null
  thick: ((x: number, z: number) => LabThickFelt | null) | null
}
export interface LabPull { to: () => Vector3 | null; /** What of the page they are pulled to. */ of?: Object3D | null; from: Thing | null; radius: () => number; strength: number; later: boolean }
export interface LabJoined { a: Thing; b: Thing | null; options: LabJoinOptions; joint: RAPIER.ImpulseJoint | null; later: boolean }
/** A piece of a fixed thing that stands on where the rest was broken out of it (lab/physics/walls.ts). */
export interface LabWallPart { thing: Thing; /** Held by the ground or by what carries the whole. */ founded: boolean; beside: Set<LabWallPart> }
/** Where a thing was hit, in the scene, and which places of it that breaks. */
export interface LabBroken { at: Vector3; /** About how wide the hole is. */ reach: number; loosens: (place: Vector3) => boolean }
/** What breaks by a hit: how fast that was, where, and how what hit it went before, of which it keeps a share. */
export interface LabBreaking { fast: number; hit: LabBroken; by: Thing | null; went: Vector3 | null; keeps: number }
export interface LabPiece { geometry: BufferGeometry; points: Float32Array; at: Vector3; volume: number }
export interface LabSoftBody {
  body: RAPIER.SoftBody
  weight: number
  /** Cloth, whose every triangle feels the wind; a jelly feels it as a whole. */
  sheet: boolean
  /** Wind and water on each point. `metre` is one metre in the scene's units. */
  blow(wind: Vector3, dense: number, metre: number, dt: number): void
  soak(under: (x: number, z: number) => { top: number; depth: number; runX: number; runZ: number } | null, gravity: number, dense: number, metre: number, dt: number): number
  /** Adds to the speed of all of it. */
  shift(speed: Vector3): void
  keep(): void
  draw(share: number): void
  restore(): void
}
/** What a thing asks of its world. */
export interface LabKeeper {
  readonly metre: number
  breakUp(thing: Thing, fast: number): void
  light(thing: Thing): void
  drop(thing: Thing): void
  /** Gives it another body, as it now is. */
  remake(thing: Thing): void
}
export type LabEngine = typeof RAPIER
