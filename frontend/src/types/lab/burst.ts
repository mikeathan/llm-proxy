import type { ColorRepresentation, Object3D } from 'three'
import type { LabPoint } from './physics'

/** What is thrown out: molten rock with ash, burning gas with black smoke, water with steam, or soil with dust. */
export type LabBurstKind = 'lava' | 'fire' | 'water' | 'earth'

export interface LabBurstOptions {
  kind?: LabBurstKind
  /** Where it comes out. */
  at?: LabPoint
  /** How high the highest of it gets at power 1, in the scene's units. */
  height?: number
  /** The radius of what it comes out of. */
  width?: number
  /** From 0, a narrow jet, to 1, to all sides. */
  spread?: number
  /** Which way it goes; up when left out. */
  direction?: LabPoint
  /** The usual time between two bursts that come by themselves, in seconds; 0: only those that are asked for. */
  every?: number
  power?: number
  /** The colour of its smoke, ash, steam or dust. */
  color?: ColorRepresentation
  /** The ground what is thrown out comes down on, where the scene has none of its own. */
  ground?: (x: number, z: number) => number
}

export interface LabBurst {
  readonly mesh: Object3D
  /** Goes off once, now; at another place, where one is given. */
  go(power?: number, at?: LabPoint): void
  /** These may be set as time goes on. */
  power: number
  every: number
  height: number
  /** Whether something is coming out at this moment. */
  readonly going: boolean
  reset(): void
}

/** One thrown piece as it leaves: its place, speed and radius. */
export interface LabClot { x: number; y: number; z: number; vx: number; vy: number; vz: number; radius: number }
/** What the pieces in the air fall by, land on and sink in. */
export interface LabClotsAround { gravity: number; groundAt: (x: number, z: number) => number; waterAt: (x: number, z: number) => number | null
  /** The highest they could land on, coming down from a height: a roof before the ground; left out, the ground. */ landsOn?: (x: number, z: number, from: number) => number
  /** Whether a place is inside something that stands there. */ within?: (x: number, y: number, z: number) => boolean }
