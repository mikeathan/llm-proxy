import type { Object3D } from 'three'
/** Whether what stands at a place is behind something solid, seen from where a blast went off (lab/field/shelter.ts). `foot` is what it stands on and `height`
 *  its own; `own` are things that do not shield one another. */
export type LabHidden = (x: number, z: number, foot?: number, height?: number, own?: Set<Object3D>) => boolean

/** Something that goes out from a place and harms by how far off a thing is (lab/field/field.ts). In the units of the scene. */
export interface LabCause {
  /** The same for a cause that is told of again as its front goes out. */
  id: number
  x: number
  z: number
  /** How far it has reached. */
  radius: number
  /** How hard a place so far off is met: above 1 at the middle of a great blast, 0 past the radius. */
  force: (far: number) => number
  /** How high over the ground it went off; on it where nothing is said. */
  up?: number
  /** Within this, what burns is set alight. */
  heat?: number
  /** The ground is gone over only so far: the front that is seen. */
  ground?: number
  /** Carried by the air, which a place without air has none of; `crater` is what it still does there. */
  wave?: boolean
  crater?: number
  /** What is behind something from this cause; the field says it, not who strikes. */
  hidden?: LabHidden
}

/** How hard water that runs meets what stands at a place: its depth in metres times its speed, and which way it goes. */
export type LabFloodForce = (x: number, z: number, metre: number) => { much: number; runX: number; runZ: number }
/** What breaks off what comes down, to float away. */
export type LabSpill = (x: number, z: number, pieces: number) => void

/** A kind of thing that the causes of a scene act on. It is registered once and names no cause. */
export interface LabReactor {
  react?(cause: LabCause): void
  /** Takes a hole out of the ground; false where this ground is not the one that is there. */
  dig?(x: number, z: number, radius: number): boolean
  ignite?(x: number, z: number): void
  /** The nearest of what burns within so far of a place. */
  fire?(x: number, z: number, within: number): { x: number; z: number } | null
  /** Whether anything of it burns at all. */
  burning?(): boolean
  /** Where water that has broken out runs, within so far of a place. */
  surge?(x: number, z: number, within: number): { x: number; z: number } | null
  /** Whether a fire has left the ground black there. */
  scorched?(x: number, z: number): boolean
  /** Water has run over the scene for so long. */
  flood?(force: LabFloodForce, seconds: number, spill?: LabSpill): void
  /** The ground moves: by how many metres what is 100 m high swings, at this step. */
  shake?(metres: number, seconds: number): void
  /** The water starts anew: what it did before is forgotten. */
  dry?(): void
}

/** What a living thing knows of a place: where the harm came from, and whether it is so great there that nobody is left. */
export interface LabAlarm {
  x: number
  z: number
  gone: boolean
  /** A blast's wave is here: it throws one down, and where its flash burns they do not get up. */
  felled?: 'down' | 'hurt'
  /** The blast whose wave that is: each throws one down once. */
  by?: number
}

export interface LabField {
  /** `early` digs before what was registered without it: a city before the land round it. */
  add(reactor: LabReactor, early?: boolean): void
  strike(cause: LabCause): void
  /** What is behind something from a blast that goes off there, `near` being how far it brings down what stands. With the blast's `id`, its answers are kept
   * for the next time it is told of. */
  shelter(x: number, z: number, near: number, up?: number, id?: number): LabHidden
  dig(x: number, z: number, radius: number): void
  ignite(x: number, z: number): void
  fire(x: number, z: number, within: number): { x: number; z: number } | null
  scorched(x: number, z: number): boolean
  surge(x: number, z: number, within: number): { x: number; z: number } | null
  burning(): boolean
  flood(force: LabFloodForce, seconds: number, spill?: LabSpill): void
  dry(): void
  /** Told at every step of a quake. */
  shake(metres: number, seconds: number): void
  /** Whether the ground moved just now. */
  shaking(): boolean
  /** Harm that was done at a place by whatever did it: it is not calm there again until the scene is put back. */
  frighten(x: number, z: number, radius: number): void
  alarm(x: number, z: number): LabAlarm | null
  /** Runs what would reach a reactor a second time, without it. */
  without(reactor: LabReactor, run: () => void): void
  /** An id for a cause that is new. */
  next(): number
  clear(): void
}
