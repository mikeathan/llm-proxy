import type { CityFoot } from './hills'
import type { LabAlarm } from './field'
import type { LabWaterFelt } from '.'
import type { MapTile } from '../places'
import type { LabClimate, LabPlant, LabStreetMap } from './land'
import type { LabLoose, LabLooseHandle } from './physics'
import type { Color, DataTexture, Material, MeshStandardMaterial, Quaternion, Vector2 } from 'three'

// The Lab's cities (ADR-0192): what the page and the frame hand each other, and what the frame draws them from.

/** One solid of a city, in metres from its middle, x to the east and z to the south: its outline first and then its holes, each as x, z, x, z and not closed. */
export interface CityPart {
  rings: number[][]
  /** Where it begins above the street, and its top. */
  base: number
  height: number
  /** 0xrrggbb, or -1 where nothing is known. */
  color: number
  pitched?: boolean
  /** The colour of a pitched roof, where its country has one of its own (lab/city/homes/climate.ts). */
  roof?: number
}
/** What its map knows of the ground of a real place beside its parks and its water (ADR-0231): ways on foot, paved or trodden, railways, and bare sand and rock. */
export interface CityGround { walks: CityRoad[]; trails: CityRoad[]; rails: CityRoad[]; sand: number[][][]; rock: number[][][]; /** Which of its green is grass or wood that grows by itself, and no park. */ wild: number[][][] }
/** A box of a house, seen from above: its four corners in turn, the first side a long one (lab/city/homes/wings.ts). */
export interface CityWing { corners: [number, number][]; long: number; across: number }
/** A kind of tree of a city, how many of a hundred are it, and its colours (lab/city/homes/climate.ts). */
export type CityGrowing = readonly [kind: LabPlant, share: number, colours: readonly string[]]
export interface CityRoad { width: number; line: number[] }
/**
 * A city as plain numbers: what the page reads from the map for a real place, and what the frame makes up for an invented one (ADR-0192). It holds no name and
 * no position. `half` is half the side of the square whose buildings can be asked for and changed; what lies beyond is a setting.
 */
export interface CityPlan { half: number; parts: CityPart[]; roads: CityRoad[]; water: number[][][]; green: number[][][]; /** Woods, which are green as well. */ woods?: number[][][]; /** Yards behind the houses of a block: gardens, with no ways through them. */ yards?: number[][][]; streams?: CityRoad[]; land?: CityLand; bare?: CityGround; climate?: LabClimate; /** Its houses have flat roofs. */ flat?: boolean }
/** The country round a real city, far past its square (utils/lab/cityLand.ts): what each place is, and how high it lies. */
export interface CityLand {
  /** Half the side of what is covered, in metres. */
  half: number
  /** Cells along each side, and the kind of each (LAND), rows from north to south. */
  n: number
  kinds: Uint8Array
  /** Places along each side of the heights, in metres above the middle; null where no heights could be had. */
  m: number
  rise: Float32Array | null
  /** Its real streets, as far as they are drawn one by one. */
  streets?: LabStreetMap
}

/** A square of the map as it came, and one of its heights as read from its picture: metres above the sea, rows from north to south. */
export interface LandTile { square: MapTile; body: Uint8Array }
export interface HeightTile { square: MapTile; side: number; metres: Float32Array }

export type CityStyle = 'modern' | 'old' | 'low'
export interface LabCityOptions {
  /** Read by the page and not by the frame (services/lab/cityMap.ts). */
  place?: string
  size?: number
  /** How many metres across an invented city is; a real one is as its map. */
  width?: number
  style?: CityStyle
  tallest?: number
  park?: number
  /** 0 to 1: lakes and forests in the country round it (lab/land/use.ts). */
  lakes?: number
  forests?: number
  river?: boolean
  /** What grows there and how its houses look; a real place has that of where it lies. */
  climate?: LabClimate
  seed?: number
  night?: number
  traffic?: number
  /** 0 to 1: how many people walk its pavements. */
  people?: number
  /** 0 to 1; left out, only what lies far behind the city fades. */
  haze?: number
  ground?: boolean
}
/** What the cars of a city meet: the water at a place, and how high what stands there is. All in the metres of the city. */
export interface CityWaters {
  waterAt: (x: number, z: number) => LabWaterFelt | null
  topAt: (x: number, z: number) => number
  /** The harm the scene has known at a place (lab/field/field.ts). */
  alarm?: ((x: number, z: number) => LabAlarm | null) | undefined
  /** Whether the ground moves. */
  shaken?: (() => boolean) | undefined
  /** Whether something of the page or the land stands within `room` of a place, in the way of what is so tall (lab/field/solids.ts). */
  stands?: ((x: number, z: number, room: number, tall: number) => boolean) | undefined
  /** Calls with each one who goes about within so far of a place: the number of the city's own car, or -1, and how fast it goes, 0 where that is not known. */
  near?: ((x: number, z: number, far: number, to: (car: number, speed: number, x: number, z: number, room: number) => void) => void) | undefined
  /** Where the scene has a world (fx.world): hands it a box of the city, in metres, for it to move. */
  lend?: ((spec: LabLoose) => LabLooseHandle | null) | undefined
}
export interface LabCityBuilding { x: number; z: number; width: number; depth: number; height: number; turn: number; harm: number; stands: number; index: number; /** How high its foot lies: 0 but in a real place with hills. */ y: number }
/** What the page found for the place an experiment names: its map with the place's full name, or why the city is an invented one. */
export interface CityFound { plan: CityPlan | null; label: string; note: string }

/** What an invented city is made up from (lab/city/invent.ts). */
export interface InventOptions { style: CityStyle; tallest?: number | undefined; park: number; river: boolean; seed: number; width?: number | undefined }
/** One building: what stands on one foot falls together. */
export interface CitySolid { x: number; z: number; width: number; depth: number; turn: number; height: number; parts: CityPart[] }
/** What was done to each building, for the picture and the shadows to read. */
export interface CityTable {
  texture: DataTexture
  set(who: number, harm: number, stands: number, leanX: number, leanZ: number): void
  tint(who: number, color: Color | null): void
  /** What share of a house is still whole, and how black it is, both 0 to 1. */
  wear(who: number, held: number, char: number): void
  /** Where it stands on a hill; that stays when all is made whole. */
  foot(who: number, foot: CityFoot): void
  clear(): void
}
/** What a falling house tells the city that draws it (lab/city/collapse.ts). `metre` is in the units of its sizes. */
/** Where a slab of a fallen house lies, in metres from the city's middle, how long it is, and whether that is within the walls. */
export interface SlabPlace { x: number; z: number; within: boolean; turn: Quaternion; size: number }
export interface LabCollapseShows {
  show(b: LabCityBuilding, leanX: number, leanZ: number, fallen: number): void
  wear(who: number, held: number, char: number): void
  /** A puff at the foot of a house; where so many fall at once that not each can have its own, it stands for `many`. */
  dust(b: LabCityBuilding, fallen: number, many: number): void
  metre: number
  /** So many houses that fall at once there is dust for. */
  crowd: number
}
export interface LabCollapse {
  bring(b: LabCityBuilding, to: { to: number; leanX: number; leanZ: number }): void
  heat(b: LabCityBuilding, much: number): void
  has(b: LabCityBuilding): boolean
  drop(b: LabCityBuilding): void
  /** Forgets that it was ever burnt or broken: it was made whole. */
  mend(b: LabCityBuilding): void
  step(dt: number): void
  clear(): void
}
export interface CityLook { walls: MeshStandardMaterial; shadow: Material; night: { value: number }; low: { value: number }; sway: { value: Vector2 } }
/** What the walls of a city's squares are drawn with (lab/city/blocks.ts). */
export interface CityLooks { walls: Material; shadow: Material; low: (on: boolean) => void }
