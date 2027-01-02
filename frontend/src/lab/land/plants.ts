import { Color, Matrix4, Quaternion, Vector3 } from 'three'
import { randomOf } from '../city/invent'
import type { LabStanding, LabHouse, LabLandPatch, LabLandPlan, LabLandUse, LabPlant, LabPlantShapes, LabStand } from '../../types/lab/land'
import { CLIMATES } from './climates'
import { patchRadius } from './patches'
import { ADOBE_WALLS, HOUSE_WALLS, houseOf, WHITE_WALLS } from './houses'
import type { settleOf } from './settle'
import { shapesOf } from './shapes'
import { FALL, sitesOf } from './sites'
import { CHARRED, FALLEN, GONE, WHOLE } from './stand/states'
import { standsOf } from './stands'

// What stands on the land: trees, stones, grass, and the houses of its villages and suburbs. Fewer are drawn on a phone and where the pictures come too slowly.
// Nothing stands where the page's own things do, in water or on a steep place.

/** The most that stand, also beyond a town, where they are small, and the most drawn with their near shape. */
const MOST = { trees: 7000, beyond: 3600, rocks: 900, tufts: 2600, houses: 6400 }
const NEAR = { trees: 120, rocks: 90, tufts: 700, houses: 90 }
const FEW = 0.42
/** Trees and stones stand out to here, grass to here, in sizes; so many of the first stand about as near as the grass. */
const TREES_TO = 5
const TUFTS_TO = 0.75
const NEARBY = 0.3
/** How fast they thin out beyond that: 0.5 would be even over all the land, more gathers them nearer. */
const THINS = 0.7
/** Where the land in the square is a form's own, most of them stand on it. */
const WILD_NEARBY = 0.75
const STEEP = 0.24
/** As steep as jungle stands, and how many places are tried for each of its trees: much of the square is sea. */
const [JUNGLE_STEEP, JUNGLE_TRIES, TRIES] = [0.55, 30, 7]
/** So built up is a suburb where blocks of flats stand. */
const DENSE = 0.8
/** A forest that was asked for has a tree each so many tree heights, and all of them together no more than these; rocks likewise. */
const PATCH = { trees: 2400, rocks: 600, apart: 0.55, rocksApart: 0.6 }
/** In metres: half of what a house takes up and how deep it is, by which it is told whether a slope is one to build on; and how far its walls stay from the
 * middle of a road. */
const [LOT, LOT_DEEP, ROAD_CLEAR] = [6, 8, 5]
/** The front of a narrow house, against its usual one; and how far a trunk or a stone stays from a wall, in tree heights. */
const [NARROW, BY_A_WALL] = [0.85, 0.2]
/** How thick a trunk is against its tree's height and half a rock against its own; how high the lowest rock is that one goes round, in metres; and by squares
 * how wide they are looked up, in tree heights. */
const [TRUNK, ROCK, LOW_ROCK, TRUNKS] = [0.035, 0.6, 0.8, 1]
/** Land that rises by more than so many metres has a tree line, at such a share of its rise; its heights are looked at in so many places a side. */
const [HIGH, TREELINE, LOOKED] = [90, { cold: 0.5, mild: 0.68 }, 25] as const
const UP = new Vector3(0, 1, 0)

type Kind = LabPlant | LabHouse
const HOUSES: readonly Kind[] = ['cottage', 'house', 'flats', 'church', 'adobe']
interface Land { heightAt(x: number, z: number): number; slopeAt(x: number, z: number): number; /** Whether a road or its bank lies there. */ banked?(x: number, z: number): boolean }

export function plantsOf(plan: LabLandPlan, few: boolean, woods: (x: number, z: number) => number, settled: ReturnType<typeof settleOf>, use?: LabLandUse) {
  const { size, level, treeHeight, metre } = plan
  const climate = CLIMATES[plan.climate]
  const lush = plan.wild && level !== null ? (climate.lush ?? 0) : 0
  const share = few ? FEW : 1
  const stands = standsOf<Kind>(size)
  const planted: LabStand<Kind>[] = []
  /** Each patch that was asked for, the kind that stands in it and how many, cut down together where they ask for too much. */
  const patched = (patches: readonly LabLandPatch[], kindOfPatch: (p: LabLandPatch) => LabPlant | undefined, apart: number, most: number) => {
    const asked = patches.flatMap((p) => {
      const kind = kindOfPatch(p)
      return kind ? [{ ...p, kind, count: (p.density! * Math.PI * p.radius ** 2) / (apart * treeHeight) ** 2 }] : []
    })
    const cut = Math.min(1, (most * share) / asked.reduce((sum, p) => sum + p.count, 0))
    return asked.map((p) => ({ ...p, count: Math.round(p.count * cut) }))
  }
  const isPlant = (kind: unknown): kind is LabPlant => ['broadleaf', 'conifer', 'palm', 'acacia', 'cactus', 'dead'].includes(kind as string)
  const forests = patched(plan.woods ?? [], (p) => (isPlant(p.kind) ? p.kind : climate.plants[0]?.[0]), PATCH.apart, PATCH.trees)
  const fields = patched(plan.outcrops ?? [], () => 'rock', PATCH.rocksApart, PATCH.rocks)
  const grow = (kind: LabPlant, general: number, most: number) => {
    const asked = [...forests, ...fields].reduce((sum, p) => sum + (p.kind === kind ? p.count : 0), 0)
    // A kind that grows only where it was asked for has its near shapes too.
    const stand = stands.add(kind, shapesOf(kind), Math.round(general) + asked, Math.round(most + Math.min(asked, NEAR.trees * share * 0.4)), { shadow: kind !== 'tuft', double: kind === 'palm' || kind === 'tuft' })
    if (stand) planted.push(stand)
  }
  // Up to a half as it always was, and on from there to half as many again at 1.
  const trees = plan.trees <= 0.5 ? plan.trees * 1.6 : 0.8 + (plan.trees - 0.5) * 1.4
  const kinds = new Map<LabPlant, number>(climate.plants)
  for (const { kind } of forests) if (!kinds.has(kind)) kinds.set(kind, 0)
  for (const [kind, part] of kinds) grow(kind, (plan.town ? MOST.beyond : MOST.trees) * share * part * trees * climate.grows, NEAR.trees * share * part)
  grow('rock', MOST.rocks * share * plan.rocks, NEAR.rocks * share)
  if (climate.grows) grow('tuft', MOST.tufts * share * plan.grass * (climate.tufts ?? 1) * Math.min(1, climate.grows * 1.5), NEAR.tufts * share)

  const [m, q, at, scale, tint] = [new Matrix4(), new Quaternion(), new Vector3(), new Vector3(), new Color()]
  /** Each is a little off its colour, in tone, strength and light. */
  const varied = (color: string, random: () => number, by: number) => tint.set(color).offsetHSL((random() - 0.5) * by * 0.5, (random() - 0.5) * by * 2, (random() - 0.5) * by)

  /** Where the houses are, once they stand. */
  let sites: ReturnType<typeof sitesOf> | null = null
  /** What stands where one kind does not fit: the smallest last. */
  const SMALLER: Partial<Record<LabHouse, LabHouse>> = { church: 'house', flats: 'house', house: 'cottage' }
  /** Whether the ground about a place is level enough for any house at all. */
  const buildable = (land: Land, x: number, z: number) => {
    const [a, b, c, d] = [[LOT, 0], [-LOT, 0], [0, LOT], [0, -LOT]].map(([dx, dz]) => land.heightAt(x + dx! * metre, z + dz! * metre)) as [number, number, number, number]
    return Math.hypot(a - b, c - d) * (LOT_DEEP / (2 * LOT)) < FALL * metre
  }
  function build(land: Land, taken: (x: number, z: number, wide: number) => boolean) {
    const random = randomOf(plan.seed + 47)
    const allowed = (x: number, z: number) => plan.allows(x, z) && !taken(x, z, 7 * metre) && !settled.onRoad(x, z) && (!!plan.town || !!plan.isle || Math.max(Math.abs(x), Math.abs(z)) > size * 0.52) && buildable(land, x, z)
    const houses = settled.houses(MOST.houses * share, land, allowed)
    const flat = climate.flatRoofs || plan.flat
    const walls = plan.flat && !climate.flatRoofs ? WHITE_WALLS : flat ? ADOBE_WALLS : climate.walls ?? HOUSE_WALLS
    const kindOf = (h: (typeof houses)[number]): LabHouse => {
      if (flat) return 'adobe'
      if (h.church) return 'church'
      // The more closely a city is built, the more of its suburbs are flats: a country town had them along its lanes.
      if (plan.suburbs?.flats && h.built > DENSE && h.chance < 0.75 * (plan.suburbs.dense ?? 1)) return 'flats'
      return h.chance < 0.5 ? 'cottage' : 'house'
    }
    const shapes = new Map<LabHouse, LabPlantShapes>()
    const shapeOf = (kind: LabHouse) => {
      if (!shapes.has(kind)) shapes.set(kind, houseOf(kind))
      const shape = shapes.get(kind)!
      if (!shape.far.boundingBox) shape.far.computeBoundingBox()
      return shape
    }
    sites = sitesOf({ metre, heightAt: land.heightAt, onWay: (x, z) => settled.onStreet(x, z) || settled.onRoad(x, z, ROAD_CLEAR * metre) || !!land.banked?.(x, z) })
    // The churches choose first: there is one to a village.
    const stood = [...houses].sort((a, b) => Number(!!b.church) - Number(!!a.church)).flatMap((h) => {
      const scale = metre * (0.92 + 0.2 * random())
      const ask = { x: h.x, z: h.z, turn: plan.isle ? sites!.turned(h.x, h.z, h.turn) : h.turn, wide: scale * (0.9 + 0.3 * random()) * (h.wide ?? 1), scale }
      const first = kindOf(h)
      for (let kind: LabHouse | undefined = first; kind; kind = SMALLER[kind]) {
        const site = sites!.take(ask, shapeOf(kind).far.boundingBox!)
        if (site) return [{ kind, ...ask, ...site }]
      }
      // On a corner there is room for a narrow one.
      const [kind, narrow] = [flat ? first : ('cottage' as const), { ...ask, wide: scale * NARROW }]
      const site = sites!.take(narrow, shapeOf(kind).far.boundingBox!)
      return site ? [{ kind, ...narrow, ...site }] : []
    })
    for (const kind of new Set(stood.map((h) => h.kind))) {
      const own = stood.filter((h) => h.kind === kind)
      const stand = stands.add(kind, shapeOf(kind), own.length, NEAR.houses * share)!
      for (const h of own) {
        m.compose(at.set(h.x, h.y, h.z), q.setFromAxisAngle(UP, h.turn), scale.set(h.wide, h.scale, h.scale))
        stands.put(stand, m, varied(walls[Math.floor(random() * walls.length)]!, random, 0.05))
      }
    }
  }
  /** Where trees end on high mountains, from the last full wood to the last single tree: by how high the land rises, lower where it is cold. Null where it is not high
   * enough, or too warm for it. */
  function treeline(land: Land): readonly [number, number] | null {
    if (climate.snowline >= 1) return null
    let [low, top] = [Infinity, -Infinity]
    for (let i = 0; i < LOOKED ** 2; i++) {
      const y = land.heightAt(((i % LOOKED) / (LOOKED - 1) - 0.5) * size, (Math.floor(i / LOOKED) / (LOOKED - 1) - 0.5) * size)
      ;[low, top] = [Math.min(low, y), Math.max(top, y)]
    }
    const rise = top - low
    const line = climate.snowline < 0.1 ? TREELINE.cold : TREELINE.mild
    return rise > HIGH * metre ? [low + (line - 0.12) * rise, low + (line + 0.1) * rise] : null
  }
  /** Stands all of it on the land; `taken` says where something of the page is. */
  function plant(land: Land, taken: (x: number, z: number, wide: number) => boolean) {
    if (settled.any) build(land, taken)
    const random = randomOf(plan.seed + 31)
    const widths: Partial<Record<Kind, number>> = { tuft: 0.02, rock: 0.1 }
    const line = treeline(land)
    const suits = (kind: Kind, x: number, z: number, y: number) => {
      if (level !== null && y <= level + (plan.wild ? 0.012 : 0.022) * size) return false
      if (!plan.allows(x, z) || taken(x, z, (widths[kind] ?? 0.34) * treeHeight) || settled.busy(x, z) || sites?.covers(x, z, BY_A_WALL * treeHeight) || use?.wetAt(x, z, 5) || (kind !== 'rock' && use?.bareAt(x, z))) return false
      if (line && kind !== 'rock' && kind !== 'tuft' && y > line[0] && random() < (y - line[0]) / (line[1] - line[0])) return false
      const steep = plan.wild ? STEEP * 1.6 : STEEP
      return kind === 'rock' || (land.slopeAt(x, z) < (lush && kind !== 'tuft' ? Math.max(steep, JUNGLE_STEEP * lush) : steep) && y / size < (plan.snowline ?? climate.snowline) + (plan.climate === 'snow' ? 1 : 0.02))
    }
    // A cactus is mostly shorter than a man or two; a tree is its full height.
    const highOf = (kind: Kind) => kind === 'tuft' ? 0.07 * (0.6 + 0.8 * random()) : kind === 'rock' ? 0.05 + 0.3 * random() ** 4 : kind === 'cactus' ? 0.22 + 0.5 * random() ** 2 : 0.62 + 0.62 * random()
    const coloursOf = (kind: Kind): readonly string[] => {
      if (kind === 'rock') return [String(plan.colors.rock ?? climate.rock)]
      if (kind === 'tuft') return [climate.tuft]
      return (kind === 'conifer' ? climate.needles : null) ?? climate.leaves
    }
    for (const stand of planted) {
      const { kind, room } = stand
      const isTree = kind !== 'rock' && kind !== 'tuft'
      const [reach, colours] = [kind === 'tuft' ? TUFTS_TO : TREES_TO, coloursOf(kind)]
      const stood = (x: number, z: number, y: number, high: number) => {
        const wide = kind === 'conifer' ? high * (climate.slim ?? 1) : high
        m.compose(at.set(x, y - high * (isTree ? 0.015 : 0.05), z), q.setFromAxisAngle(UP, random() * 6.283), scale.set(wide * (0.85 + 0.3 * random()), high, wide * (0.85 + 0.3 * random())))
        stands.put(stand, m, varied(colours[Math.floor(random() * colours.length)]!, random, 0.06))
      }
      stand.count = 0
      // What was asked for stands first; a forest's trees and a field's rocks grow on slopes too, and boulders are among the rocks.
      for (const patch of [...forests, ...fields]) {
        if (patch.kind !== kind) continue
        const want = Math.min(room, stand.count + patch.count)
        for (let tries = 0; tries < patch.count * 4 && stand.count < want; tries++) {
          const [out, turn] = [Math.sqrt(random()), random() * Math.PI * 2]
          const far = out * patchRadius(patch, turn, plan.seed)
          const [x, z] = [patch.x + Math.cos(turn) * far, patch.z + Math.sin(turn) * far]
          const y = land.heightAt(x, z)
          if ((level !== null && y <= level + 0.004 * size) || use?.wetAt(x, z) || settled.busy(x, z) || sites?.covers(x, z, BY_A_WALL * treeHeight) || !plan.allows(x, z) || taken(x, z, (widths[kind] ?? 0.34) * treeHeight) || (isTree && land.slopeAt(x, z) >= STEEP * 1.6)) continue
          stood(x, z, y, treeHeight * (kind === 'rock' ? 0.12 + 0.8 * random() ** 3 : highOf(kind)))
        }
      }
      const many = lush && isTree ? JUNGLE_TRIES : TRIES
      for (let tries = 0, asked = stand.count; tries < (room - asked) * many && stand.count < room; tries++) {
        // Even near the scene, and ever thinner beyond it.
        const near = kind === 'tuft' || random() < (plan.wild ? WILD_NEARBY : NEARBY)
        const [far, turn] = [plan.town * 0.9 + size * (near ? TUFTS_TO * Math.sqrt(random()) : TUFTS_TO + (reach - TUFTS_TO) * random() ** THINS), random() * Math.PI * 2]
        const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
        // Inside the square a few stand alone, as in gardens; the woods are beyond. A form's own land is wooded all over.
        const alone = (plan.wild ? 0.45 + 0.55 * lush : 0.05) * plan.trees + 0.5 * settled.builtAt(x, z)
        // Where the real map covers the place its woods are where the trees are.
        const thick = isTree ? Math.max(use?.builtOn(x, z) == null ? woods(x, z) : 0, alone, use?.forestAt(x, z) ? 0.95 : 0) * (!plan.wild && Math.max(Math.abs(x), Math.abs(z)) < size * 0.5 ? 0.3 : 1) : 1
        if (random() > thick) continue
        const y = land.heightAt(x, z)
        if (!suits(kind, x, z, y)) continue
        stood(x, z, y, treeHeight * highOf(kind))
      }
    }
    stands.anew()
    trunks = null
  }
  /** Trunks and rocks by squares, for who walks among them: made when somebody first asks. */
  let trunks: Map<string, { stand: LabStand<Kind>; i: number; x: number; z: number; thick: number }[]> | null = null
  const square = (v: number) => Math.floor(v / (TRUNKS * treeHeight))
  function standsAt(x: number, z: number, room: number): boolean {
    if (!trunks) {
      trunks = new Map()
      for (const stand of planted) {
        if (stand.kind === 'tuft') continue
        for (let i = 0; i < stand.count; i++) {
          const [px, pz, wide, high] = [stand.matrices[i * 16 + 12]!, stand.matrices[i * 16 + 14]!, Math.hypot(stand.matrices[i * 16]!, stand.matrices[i * 16 + 2]!), stand.matrices[i * 16 + 5]!]
          // A stone that is stepped over is in nobody's way.
          if (stand.kind === 'rock' && high < LOW_ROCK * metre) continue
          const key = `${square(px)}/${square(pz)}`
          const cell = trunks.get(key) ?? []
          cell.push({ stand, i, x: px, z: pz, thick: stand.kind === 'rock' ? wide * ROCK : wide * TRUNK })
          trunks.set(key, cell)
        }
      }
    }
    if (sites?.covers(x, z, room)) return true
    for (let i = square(x) - 1; i <= square(x) + 1; i++) for (let k = square(z) - 1; k <= square(z) + 1; k++) {
      if (trunks.get(`${i}/${k}`)?.some((t) => Math.hypot(t.x - x, t.z - z) < t.thick + room && (t.stand.state[t.i] === WHOLE || t.stand.state[t.i] === CHARRED))) return true
    }
    return false
  }
  /** As near as a tree has to be to be the one that is felled. */
  const ROOT_REACH = 0.01
  /** Burns what stands within a distance of a place: near the middle nothing is left of a tree, and little of a house. */
  function burn(x: number, z: number, radius: number, power = 1, open?: (x: number, z: number) => boolean) {
    stands.mark((kind, px, pz) => {
      const hard = power * (1 - Math.hypot(px - x, pz - z) / radius)
      if (hard <= 0 || open?.(px, pz) === false) return WHOLE
      if (HOUSES.includes(kind)) return hard > 0.5 ? FALLEN : CHARRED
      // What digs (a power over 1) throws the stones out too: left, they hung in the air over the hole.
      return (kind !== 'rock' || power > 1) && (hard > 0.55 || kind === 'tuft') ? GONE : CHARRED
    })
  }
  const isTree = (kind: Kind) => !HOUSES.includes(kind) && kind !== 'rock' && kind !== 'tuft'
  /** Calls with the place of each tree. */
  const eachTree = (to: (x: number, z: number) => void) => stands.mark((kind, x, z) => { if (isTree(kind)) to(x, z); return WHOLE })
  /** Whether a tree there is one the fire leaves nothing of: about half, the same ones at every look. */
  const consumed = (x: number, z: number) => Math.abs(Math.sin(x * 12.9898 + z * 78.233) * 43758.5453) % 1 < 0.55
  /** Blackens what a fire has been through, where half the trees are gone and a house falls in. */
  const char = (burnt: (x: number, z: number) => boolean) => stands.mark((kind, x, z) => (kind === 'rock' || !burnt(x, z) ? WHOLE : HOUSES.includes(kind) ? FALLEN : kind === 'tuft' || consumed(x, z) ? GONE : CHARRED))
  /** Knocks over the trees within a distance of a place. */
  const fell = (x: number, z: number, radius: number, goesX: number, goesZ: number) => stands.fell((kind) => !HOUSES.includes(kind) && kind !== 'rock' && kind !== 'tuft', x, z, radius, goesX, goesZ)
  /** What water running that way does to what stands within a distance of a place. */
  function wash(x: number, z: number, radius: number, goesX: number, goesZ: number, hard: boolean) {
    let knocked = fell(x, z, radius, goesX, goesZ)
    if (hard) stands.mark((kind, px, pz) => {
      if (!HOUSES.includes(kind) || Math.hypot(px - x, pz - z) > radius) return WHOLE
      knocked++
      return FALLEN
    })
    /** How many things it brought down. */
    return knocked
  }
  /** The one thing that stands at a place. */
  function one(x: number, z: number): LabStanding | null {
    const found = stands.find(x, z)
    if (!found) return null
    const { stand, i } = found
    const { kind, matrices, state } = stand
    const what = HOUSES.includes(kind) ? 'house' : kind === 'rock' || kind === 'tuft' ? kind : 'tree'
    const box = stand.far.geometry.boundingBox ?? (stand.far.geometry.computeBoundingBox(), stand.far.geometry.boundingBox!)
    const [wide, tall] = [Math.hypot(matrices[i * 16]!, matrices[i * 16 + 2]!), matrices[i * 16 + 5]!]
    return {
      what, whole: state[i] === WHOLE,
      at: new Vector3().fromArray(matrices, i * 16 + 12), wide: (box.max.x - box.min.x) * wide, high: box.max.y * tall,
      color: new Color().fromArray(stand.colors, i * 3),
      fell(goesX, goesZ) { stands.fell((k) => k === kind, matrices[i * 16 + 12]!, matrices[i * 16 + 14]!, ROOT_REACH, goesX, goesZ) },
      end() {
        state[i] = what === 'house' ? FALLEN : CHARRED
        stands.anew()
      },
    }
  }
  const roots = stands.roots((kind) => (HOUSES.includes(kind) ? 'house' : kind === 'rock' ? kind : kind === 'tuft' ? null : 'tree'), TRUNK)
  return { stands, plant, burn, fell, wash, eachTree, char, one, standsAt, roots }
}
