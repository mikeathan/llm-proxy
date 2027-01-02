import type { LabNet } from './hills'
import type { BufferGeometry, ColorRepresentation, InstancedMesh, Matrix4, MeshStandardMaterial, Object3D, Vector4, Color, Vector3 } from 'three'
import type { LabStage } from '.'
import type { CityLand, CityRoad } from './city'

// The land round a scene of the Lab (ADR-0195, lab/land/land.ts).

export type LabClimate = 'meadow' | 'autumn' | 'mediterranean' | 'boreal' | 'tropical' | 'savanna' | 'desert' | 'snow' | 'volcanic' | 'moon' | 'mars'
export type LabAround = 'plain' | 'hills' | 'mountains' | 'sea'
/** Names of what grows or lies about; each has a shape for near and one for far (lab/land/shapes.ts). */
export type LabPlant = 'broadleaf' | 'conifer' | 'palm' | 'acacia' | 'cactus' | 'dead' | 'rock' | 'tuft'
export type LabHouse = 'cottage' | 'house' | 'flats' | 'church' | 'adobe'
/** One kind of plant, stone or house: all of its copies, and the two meshes that draw them near and far (lab/land/stands.ts). */
export interface LabStand<K = string> { kind: K; count: number; room: number; most: number; high: number; matrices: Float32Array; colors: Float32Array; state: Uint8Array; near: InstancedMesh; far: InstancedMesh }
export interface LabLandColors { grass?: ColorRepresentation; grass2?: ColorRepresentation; soil?: ColorRepresentation; rock?: ColorRepresentation; sand?: ColorRepresentation; snow?: ColorRepresentation }

export type LabLandForm = 'island' | 'great-island' | 'volcano' | 'archipelago' | 'atoll' | 'coast' | 'mountains' | 'valley' | 'hills' | 'lake' | 'river'

/** How a form is shaped; 0 to 1 with 0.5 its own, and `islets` a count. */
export interface LabLandShaping { rough?: number | undefined; cliffs?: number | undefined; beach?: number | undefined; islets?: number | undefined
  /** Shallow sea floor off the beaches, so wide and so deep in units; none where either is left out. An atoll has its own, and land with no sea has none. */
  shelf?: { width: number; depth: number } | undefined }

/** A forest or a field of rocks where a page asks for one. */
export interface LabLandPatch {
  x: number
  z: number
  radius: number
  /** 0 to 1. */
  density?: number
  /** The kind of tree of a forest; the climate's own where none is said. */
  kind?: LabPlant
}

/** A form of land: the height in the square, what stands beyond it, and what lies round it. */
export interface LabLandShape {
  height: (x: number, z: number) => number
  beyond?: ((x: number, z: number) => number) | undefined
  around: LabAround
  endless?: boolean
  /** No sea and no water: the land's own level is none. */
  dry?: boolean
  /** Where the water of a lake or a river is, to look for its shore from. */
  inner?: readonly [number, number] | undefined
  /** Snow lies from this height, in sizes. */
  snow?: number | undefined
}

export interface LabLandOptions extends LabLandShaping {
  /** A whole shape of land by its name, in place of a height (lab/land/forms.ts). */
  form?: LabLandForm
  /** How high the summit of a form is, in units. */
  peak?: number
  /** The side of the square the page works in; the land goes on beyond it to the horizon by itself. */
  size?: number
  /** The height of the ground inside that square. Left out, it is level in the middle and rolls a little beyond. */
  height?: (x: number, z: number) => number
  /** The surface of the sea, where the scene has one: the shore is sand, and nothing grows under it. */
  level?: number
  climate?: LabClimate
  around?: LabAround
  /** Forests, each where it is asked for, beside what `trees` stands. */
  woods?: readonly LabLandPatch[]
  /** Fields of rocks and boulders. */
  outcrops?: readonly LabLandPatch[]
  /** Snow lies from this height, in units. */
  snow?: number
  /** 0 to 1. */
  trees?: number
  rocks?: number
  /** 0 to 1: villages on the land beyond the square, with roads between them. */
  villages?: number
  grass?: number
  /** 0 to 1: lakes on the level ground round the square, and forests in the open country. */
  lakes?: number
  forests?: number
  treeHeight?: number
  colors?: LabLandColors
  /** A colour of the page's own for a place, such as a path or a field; nothing for the land's own. */
  paint?: (x: number, z: number) => ColorRepresentation | null | undefined
  /** Where nothing is to grow, besides where the page's own things stand. */
  clear?: (x: number, z: number) => boolean
  seed?: number
}

/** A town on the land: half its side, whether it is the piece of a real one, and whether blocks of flats stand at its edge. */
export interface LabTown { half: number; mapped: boolean; flats: boolean; /** 0 to 1: how closely it is built, which its suburbs take after. */ dense?: number; /** What its edge is shaped by (outline.ts). */ seed?: number }
/** The streets round a town (lab/land/road/field.ts): how far each of n by n points is from the edge of the nearest, and the lines themselves, all in metres. */
export interface LabStreetMap { half: number; n: number; edge: Uint8Array; lines: CityRoad[] }
/** Where a house stands by a street, which way it is turned, how closely others stand round it and how wide it is against the usual. */
export interface LabPlot { x: number; z: number; turn: number; built: number; wide: number }
/** What the land is made from, in units of its own: fx.land gives the scene's, a city its metres. */
export interface LabLandPlan {
  /** Its scale is a guess, and is told here when the page's other things say another. */
  guessed?: ((metre: number) => void) | undefined
  /** How far out the ground is drawn beyond the square, in sizes of it. */
  reach?: number
  /** The land in the square is a form's own and not under the page's things: it is wooded. */
  wild?: boolean
  /** It is an island or islands in the sea: its villages are on it, as all round it is water. */
  isle?: boolean
  /** Its ground is drawn with twice the points: a great island's coast and ridges are lost on fewer. */
  fine?: boolean
  woods?: readonly LabLandPatch[]
  outcrops?: readonly LabLandPatch[]
  /** Snow lies from this height, in sizes, in place of the climate's. */
  snowline?: number | undefined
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
  /** The real country round a real city, in metres: it says what each place is, in place of what would be made up (lab/land/use.ts). */
  map?: CityLand | undefined
  /** Its houses have flat white roofs, in a climate where others have tiles. */
  flat?: boolean | undefined
  /** How much of the ground is under houses in the square of that city, 0 to 1: its own houses stand there, so none are painted. */
  crowded?: (x: number, z: number) => number
  /** 0 to 1: how much of the level ground is farmed, in fields. */
  fields?: number
  /** 0 to 1 each; none where left out (lab/land/use.ts). */
  lakes?: number
  forests?: number
  parks?: number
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

/** What the land round a scene is used for (lab/land/use.ts), in the plan's units. */
export interface LabLandUse {
  /** Middle x and z, radius, and what turns its edge. */
  lakes: Vector4[]
  /** What its sums are turned by. */
  seed: number
  /** Whether a place is water, or within so many metres of it. */
  wetAt(x: number, z: number, by?: number): boolean
  forestAt(x: number, z: number): boolean
  parkAt(x: number, z: number): boolean
  /** Whether the real map has bare sand, rock or ice there. */
  bareAt(x: number, z: number): boolean
  /** How closely houses stand where the real map covers the place, 0 to 1; null where it does not. */
  builtOn(x: number, z: number): number | null
  uniforms: Record<string, { value: unknown }>
}

/** One kind of plant or stone: where each stands, and its two shapes. */
/** Where a house is to stand (lab/land/sites.ts): its middle, which way it is turned, and how large it is along its front and all over, in units a metre. */
export interface LabSiteAsk { x: number; z: number; turn: number; wide: number; scale: number }
/** Where its floor lies. */
export interface LabSite { y: number }
export interface LabSiteRules {
  metre: number
  heightAt(x: number, z: number): number
  /** Whether a place is on a road or a street. */
  onWay(x: number, z: number): boolean
}

export interface LabPlantShapes { near: BufferGeometry; far: BufferGeometry }

/** What another part may ask of the land: the world lays its solid ground by it. */
/** The land as a fire needs it (lab/land/wildfire.ts). */
export interface LabWildfireGround {
  size: number
  level: number | null
  treeHeight: number
  /** Nothing grows between the trees: bare ground, sand or snow. */
  bare: boolean
  heightAt: (x: number, z: number) => number
  eachTree: (to: (x: number, z: number) => void) => void
  /** Blackens the ground round a place. */
  scorch: (x: number, z: number, radius: number) => void
  /** Blackens the trees and houses that stand where it says. */
  char: (burnt: (x: number, z: number) => boolean) => void
}
export interface LabWildfire {
  ignite: (x: number, z: number) => boolean
  /** Nothing is left to burn within so far of a place. */
  spent: (x: number, z: number, radius: number, open?: (x: number, z: number) => boolean) => void
  /** The nearest of what burns within so far of a place. */
  near: (x: number, z: number, within: number) => { x: number; z: number } | null
  scorched: (x: number, z: number) => boolean
  readonly burning: number
  reset: () => void
}
/** A square round the middle that is levelled to a height, in the scene's units: how far beyond it the ground goes over into what it was, and up to how much
 *  higher or lower ground is levelled at all. */
export interface LabGrading { half: number; y: number; blend: number; most: number; /** Raises what lies under the sea as well. */ fill?: boolean }
/** What lies on the ground, as water that runs over it feels it (water/cover.ts). */
export type LabCover = 'paved' | 'sand' | 'grass' | 'rock' | 'snow'
export interface LabLandShare { /** Levels the ground for what is built there. */ grade?(to: LabGrading): void; /** Whether a trunk, a rock or a house of it stands within so far of a place. */ stands?(x: number, z: number, room: number): boolean; /** Calls with what stands there, as something to run into. */ roots?: LabRoots; /** Whether a lake lies there, which is painted on the ground and has no water of its own to ask. */ lake?(x: number, z: number): boolean; /** Calls once the first picture has planted it, where that is still to come. */ planted?(run: () => void): void; /** As the land was before anything happened to it. */ reset?(): void; /** Lights a fire there, which spreads by itself; false where nothing there would burn. */ ignite?(x: number, z: number): boolean | void; /** The decks of its bridges, as shapes to stand on: under one the ground is the ground. */ decks?(): { geometry: BufferGeometry; index: Uint32Array } | null; /** What its ground is there, for what runs over it. */ cover?(x: number, z: number): LabCover; /** Which way and how fast, in units a second, a river runs at a place; 0 off its course. */ current?(x: number, z: number): { x: number; z: number }; size: number; level: number | null; /** One metre, in the scene's units, by its trees. */ metre: number; /** The same, where the page said how high its trees are: it then means a size. */ scaled?: number | undefined; /** Whether something of the page stands within so far of a place, as it was when this was first asked. */ taken?(x: number, z: number, room: number): boolean; readonly dug: number; heightAt(x: number, z: number): number; burn?(x: number, z: number, radius: number, power?: number): void; /** Knocks trees over, the way something goes, and says how many. */ fell?(x: number, z: number, radius: number, goesX: number, goesZ: number): number | void; /** The one thing that stands at a root. */ one?(x: number, z: number): LabStanding | null; /** Digs a hole, and burns what is round it. */ crater?(x: number, z: number, radius: number): void; /** The same of water, which when `hard` takes the houses too. */ wash?(x: number, z: number, radius: number, goesX: number, goesZ: number, hard: boolean): number | void }
/** The land as a city stands on it: made from a plan, in the units of its parent. */
export type LabLandMaker = (stage: LabStage, plan: LabLandPlan) => { mesh: Object3D; net: LabNet; heightAt(x: number, z: number): number; burn(x: number, z: number, radius: number, power?: number, open?: (x: number, z: number) => boolean): void; reset(): void }
/** The edge of a town or a village (lab/land/outline.ts). */
export interface LabOutline { /** Height and turn of each wave. */ waves: [number, number][]; /** Which way each arm goes, and how far beyond the rest. */ arms: [number, number][]; /** How far it reaches towards a place, in times the usual. */ reach(x: number, z: number): number }

/** A place on a road that is being built: its height, how much it rises to its side in metres a metre, and what it is on. */
export interface LabRoadPoint { x: number; z: number; y: number; leans: number; /** How far over the ground it lies, in metres. */ over: number; on: 'land' | 'water' | 'bridge' | 'houses' | 'own' }

/** A road as the places it goes through: x and z of each in turn. */
export type LabStreetEnd = readonly [x: number, z: number, wayX?: number, wayZ?: number]
export type LabRoadLine = readonly number[]
/** What the roads of a land are planned from (land/road/routes.ts). */
export interface LabRouteSpec {
  metre: number
  level: number | null
  heightAt(x: number, z: number): number
  /** Where no road goes: what the page built. */
  blocked(x: number, z: number): boolean
  villages: readonly { x: number; z: number; r: number }[]
  /** Where streets that are already there end, as a city's: each place, and which way the street runs there if that is known. Of those on one side of the town that
   * say so, a road takes one. */
  ends: readonly LabStreetEnd[]
  /** Whether a house stands there, which no road leaves the town through. */
  built?(x: number, z: number): boolean
  /** Whether a village needs lanes of its own: it has no streets otherwise. */
  lanes: boolean
}
/** A step of a road that lies on the ground, from one place to the next: how high its middle lies and how much it leans at each end, half its width, and how wide its bank is. */
export interface LabRoadStep { ax: number; az: number; ay: number; aLeans: number; bx: number; bz: number; by: number; bLeans: number; half: number; bank: number }
/** What the roads of a land are: what is drawn of them, their steps on the ground, and the triangles of it that are the decks of bridges. */
export interface LabRoadsMade { geometry: BufferGeometry; steps: LabRoadStep[]; decks: Uint32Array }
export type LabPlace = readonly [number, number]
/** The picture of a land that its roads are planned on, in squares (land/road/ways.ts). */
export interface LabRoadWays {
  cell: number
  /** 1 where a road runs. */
  road: Uint8Array
  placeOf(square: number): LabPlace
  squareAt(place: LabPlace): number
  /** Notes that a road runs over a square. */
  pave(square: number): void
  /** The cheapest way from one square to another, or null where there is none. */
  way(from: number, to: number): number[] | null
  /** Whether the last search, which found no way and so went everywhere it could, came to a square or right beside it. */
  reached(square: number): boolean
}
export interface LabRoadRules {
  metre: number
  level: number | null
  /** Among houses, where no road is laid but a bridge may still land. */
  closed(x: number, z: number): boolean
  /** What is the page's own, where neither is laid. */
  own(x: number, z: number): boolean
  /** Whether a street ends there that the road goes on from: it comes down to it. */
  street?(x: number, z: number): boolean
  /** Whether a village's own street, drawn on the ground, runs through a place: a road that comes among the houses goes on until it meets one. */
  meets?(x: number, z: number): boolean
}

/** One tree, rock or house of the library as something solid (land/roots.ts), the same one at every call. Places and sizes are the scene's. */
export interface LabRoot {
  what: 'tree' | 'rock' | 'house'
  readonly x: number
  readonly y: number
  readonly z: number
  /** How far it reaches from its middle, how high it is and how thick its trunk is, from its middle. */
  readonly reach: number
  readonly high: number
  readonly thick: number
  /** What became of it (land/states.ts); one that lies or is gone is not called with. */
  readonly state: number
  shape: BufferGeometry
  /** Where its shape is, in the scene. */
  place(into: Matrix4): Matrix4
  /** Brought down by something that came that way: a tree falls, a house falls in, and a rock stays. */
  struck(goesX: number, goesZ: number): void
}
export type LabRoots = (x: number, z: number, far: number, to: (root: LabRoot) => void) => void

/** One of the things that stand on the land, to be acted on by itself (land/plants.ts). */
export interface LabStanding {
  what: 'tree' | 'house' | 'rock' | 'tuft'
  /** Neither felled, burnt nor fallen. */
  whole: boolean
  at: Vector3
  wide: number
  high: number
  color: Color
  /** Knocks a tree over the way something goes. */
  fell(goesX: number, goesZ: number): void
  /** Leaves what burning or breaking leaves: a black tree, or what remains of a house. */
  end(): void
}
