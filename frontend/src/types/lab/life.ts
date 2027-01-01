import type { Object3D } from 'three'

// People and animals in a scene of the Lab (ADR-0196, lab/life/life.ts).

export type LabBeing = 'person' | 'bird' | 'cow' | 'horse' | 'sheep' | 'deer' | 'dog' | 'elephant' | 'giraffe' | 'camel'

export interface LabLifeOptions {
  kind?: LabBeing
  count?: number
  /** Where they are about, and how far from there they go, in the scene's units. */
  at?: readonly [number, number]
  spread?: number
  /** A way they go along, to its end and back, in place of going about. */
  path?: readonly (readonly [number, number])[]
  /** False for ones that stay where they stand. */
  walks?: boolean
  /** The height of the ground; left out, that of fx.land, and 0 without one. */
  ground?: (x: number, z: number) => number
  /** One metre, in the scene's units; left out, that of the scene. */
  metre?: number
  seed?: number
}
/** One of them, in the units of its herd. A page may set where it is and which way it looks (`turn`, in radians, 0 along x). */
export interface LabMember { x: number; y: number; z: number; turn: number; /** Along the ground, a second. */ speed: number; /** 0 to 1: how far the head is lowered. */ bows: number; gone: boolean
  /** 0 to 1: how far one has fallen; for how much longer one lies; the last blast whose wave has met them (lab/life/knock.ts). */ down?: number; lies?: number; struck?: number
  /** How steep the ground is under one, as height over way: along where one looks, and towards one's right. */ rises?: number; leans?: number }

/** The bodies of some of one kind, drawn at once; whoever has them says where each is. */
export interface LabHerd { mesh: Object3D; members: LabMember[]; /** Half of how long or wide one is, whichever is more, and how tall, in the scene's units. */ room: number; tall: number; /** Draws them as they are now, after `dt` seconds. */ show(dt: number): void }
export type LabHerdMaker = (kind: LabBeing, count: number, metre: number, seed: number) => LabHerd

/** The side on which one goes round what is in the way, 1 for the right, and for how much longer, in seconds (lab/life/steer.ts). */
export interface LabSteered { side: number; keeps: number }
