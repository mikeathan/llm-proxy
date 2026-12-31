import type { ColorRepresentation, Group, Mesh, Vector3, Vector4 } from 'three'
import type { LabPoint } from './labPhysics'

// Space for the Lab's stage (src/lab/space/space.ts, ADR-0201).

export type LabWorldName = 'mercury' | 'venus' | 'earth' | 'moon' | 'mars' | 'jupiter' | 'saturn' | 'uranus' | 'neptune' | 'pluto'
/** Worlds that are not of our sun. */
export type LabWorldKind = 'rocky' | 'gas' | 'ice' | 'lava' | 'ocean'

/** What is known of a world. */
export interface LabWorldFacts {
  name: string
  /** Kilometres. */
  radius: number
  /** Million kilometres from what it goes round. */
  distance: number
  /** Days for once round it, and hours for once round itself (under 0: the other way). */
  year: number
  day: number
  /** Degrees its axis leans, and its way leans against that of the Earth. */
  tilt: number
  slope: number
  /** 0 is a circle. */
  oval: number
  moons: number
}

/** How the surface of a world is drawn (src/lab/space/looks.ts). */
export interface LabWorldLook {
  ground: 'rocky' | 'gas' | 'earth' | 'ocean' | 'lava'
  colors: readonly [string, string, string, string]
  /** How rough its relief is, how many craters and how much ice at its poles, 0 to 1. */
  relief?: number
  craters?: number
  ice?: number
  /** For one of gas: how many bands, how much they curl, and a great storm. */
  bands?: number
  curls?: number
  storm?: string
  clouds?: number
  air?: string
  /** How far the air can be seen, in radii. */
  high?: number
  rings?: LabRingLook
}
/** Rings from one distance to another, in radii of their world. */
export interface LabRingLook { from: number; to: number; color: string; kind: 'saturn' | 'thin' }

/** The way of one body round another; the slope in degrees. */
export interface LabWay { distance: number; oval: number; slope: number }
/** What lights a world: a place (w 1) or a direction (w 0). */
export interface LabLamp { value: Vector4 }
export interface LabSpaceOptions { stars?: number; milkyWay?: number }
export interface LabSunOptions { radius?: number; at?: LabPoint; color?: ColorRepresentation; light?: number }
/** What something goes round, and how: distances in the scene's units, times in seconds. */
export interface LabOrbitOptions { around?: LabBody | LabPoint; distance?: number; year?: number; start?: number; slope?: number; oval?: number; path?: boolean | ColorRepresentation }
export interface LabPlanetOptions extends LabOrbitOptions {
  radius?: number
  at?: LabPoint
  day?: number
  tilt?: number
  rings?: boolean
  air?: boolean | ColorRepresentation
  clouds?: boolean
  colors?: ColorRepresentation[]
  seed?: number
}
export interface LabBody {
  /** All of it: to put things beside it, follow it or aim at it. It stands where the body is and does not turn with its day. */
  group: Group
  /** The ball alone, which turns. */
  ball: Mesh
  position: Vector3
  radius: number
}
/** The craters of one world: where on its ball and how wide (angular radius in w), and how hot each still is. */
export interface LabStruck { impacts: { value: Vector4[] }; impactHeat: { value: number[] }; impactCount: { value: number } }
/** A world that can be struck (lab/space/impacts.ts). */
export interface LabImpact { ball: Mesh; radius: number; struck: LabStruck }

export interface LabPlanet extends LabBody {
  /** Seconds for once round, and for once round itself; to be set as time goes on. */
  year: number
  day: number
  distance: number
}
export interface LabSpace {
  sun(options?: LabSunOptions): LabBody
  planet(name: LabWorldName | LabWorldKind, options?: LabPlanetOptions): LabPlanet
  facts: Record<LabWorldName, LabWorldFacts>
  /** How fast all orbits and days go: 1 as given. */
  speed: number
  reset(): void
}
