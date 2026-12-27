import { Color, Matrix4, Quaternion, Vector3 } from 'three'
import { randomOf } from '../city/invent'
import type { LabHouse, LabLandPlan, LabPlant, LabStand } from '../../types/labLand'
import { CLIMATES } from './climates'
import { ADOBE_WALLS, HOUSE_WALLS, houseOf } from './houses'
import type { settleOf } from './settle'
import { shapesOf } from './shapes'
import { CHARRED, FALLEN, GONE, standsOf, WHOLE } from './stands'

// What stands on the land: trees, stones, grass, and the houses of its villages and suburbs. Fewer are drawn on a phone and where the pictures come too slowly.
// Nothing stands where the page's own things do, in water or on a steep place.

/** The most that stand, also beyond a town, where they are small, and the most drawn with their near shape. */
const MOST = { trees: 4200, beyond: 3000, rocks: 420, tufts: 2600, houses: 6400 }
const NEAR = { trees: 260, rocks: 90, tufts: 700, houses: 90 }
const FEW = 0.42
/** Trees and stones stand out to here, grass to here, in sizes; so many of the first stand about as near as the grass. */
const TREES_TO = 5
const TUFTS_TO = 0.75
const NEARBY = 0.3
const STEEP = 0.24
/** So built up is a suburb where blocks of flats stand. */
const DENSE = 0.8
const UP = new Vector3(0, 1, 0)

type Kind = LabPlant | LabHouse
const HOUSES: readonly Kind[] = ['cottage', 'house', 'flats', 'church', 'adobe']
interface Land { heightAt(x: number, z: number): number; slopeAt(x: number, z: number): number }

export function plantsOf(plan: LabLandPlan, few: boolean, woods: (x: number, z: number) => number, settled: ReturnType<typeof settleOf>) {
  const { size, level, treeHeight, metre } = plan
  const climate = CLIMATES[plan.climate]
  const share = few ? FEW : 1
  const stands = standsOf<Kind>(size, !plan.town)
  const planted: LabStand<Kind>[] = []
  const grow = (kind: LabPlant, room: number, most: number) => {
    const stand = stands.add(kind, shapesOf(kind), Math.round(room), most, { shadow: kind !== 'tuft', double: kind === 'palm' || kind === 'tuft' })
    if (stand) planted.push(stand)
  }
  for (const [kind, part] of climate.plants) grow(kind, (plan.town ? MOST.beyond : MOST.trees) * share * part * Math.min(1, plan.trees * 1.6) * climate.grows, NEAR.trees * share * part)
  grow('rock', MOST.rocks * share * plan.rocks, NEAR.rocks * share)
  if (climate.grows) grow('tuft', MOST.tufts * share * plan.grass * (climate.tufts ?? 1) * Math.min(1, climate.grows * 1.5), NEAR.tufts * share)

  const [m, q, at, scale, tint] = [new Matrix4(), new Quaternion(), new Vector3(), new Vector3(), new Color()]
  /** Each is a little off its colour, in tone, strength and light. */
  const varied = (color: string, random: () => number, by: number) => tint.set(color).offsetHSL((random() - 0.5) * by * 0.5, (random() - 0.5) * by * 2, (random() - 0.5) * by)

  function build(land: Land, taken: (x: number, z: number, wide: number) => boolean) {
    const random = randomOf(plan.seed + 47)
    const houses = settled.houses(MOST.houses * share, land, (x, z) => plan.allows(x, z) && !taken(x, z, 7 * metre) && (!!plan.town || Math.max(Math.abs(x), Math.abs(z)) > size * 0.52))
    const flat = climate.flatRoofs
    const kindOf = (h: (typeof houses)[number]): LabHouse => {
      if (flat) return 'adobe'
      if (h.church) return 'church'
      if (plan.suburbs?.flats && h.built > DENSE && h.chance < 0.75) return 'flats'
      return h.chance < 0.5 ? 'cottage' : 'house'
    }
    const kinds = houses.map(kindOf)
    for (const kind of new Set(kinds)) {
      const stand = stands.add(kind, houseOf(kind), kinds.filter((k) => k === kind).length, NEAR.houses * share)!
      houses.forEach((h, i) => {
        if (kinds[i] !== kind) return
        const s = metre * (0.92 + 0.2 * random())
        m.compose(at.set(h.x, land.heightAt(h.x, h.z), h.z), q.setFromAxisAngle(UP, h.turn), scale.set(s * (0.9 + 0.3 * random()), s, s))
        stands.put(stand, m, varied((flat ? ADOBE_WALLS : HOUSE_WALLS)[Math.floor(random() * (flat ? ADOBE_WALLS : HOUSE_WALLS).length)]!, random, 0.05))
      })
    }
  }
  /** Stands all of it on the land; `taken` says where something of the page is. */
  function plant(land: Land, taken: (x: number, z: number, wide: number) => boolean) {
    if (settled.any) build(land, taken)
    const random = randomOf(plan.seed + 31)
    const widths: Partial<Record<Kind, number>> = { tuft: 0.02, rock: 0.1 }
    const suits = (kind: Kind, x: number, z: number, y: number) => {
      if (level !== null && y <= level + 0.022 * size) return false
      if (!plan.allows(x, z) || taken(x, z, (widths[kind] ?? 0.34) * treeHeight) || settled.busy(x, z)) return false
      return kind === 'rock' || (land.slopeAt(x, z) < STEEP && y / size < climate.snowline + (plan.climate === 'snow' ? 1 : 0.02))
    }
    const highOf = (kind: Kind) => kind === 'tuft' ? 0.07 * (0.6 + 0.8 * random()) : kind === 'rock' ? 0.05 + 0.3 * random() ** 4 : 0.62 + 0.62 * random()
    const coloursOf = (kind: Kind): readonly string[] => {
      if (kind === 'rock') return [String(plan.colors.rock ?? climate.rock)]
      if (kind === 'tuft') return [climate.tuft]
      return (kind === 'conifer' ? climate.needles : null) ?? climate.leaves
    }
    for (const stand of planted) {
      const { kind, room } = stand
      const isTree = kind !== 'rock' && kind !== 'tuft'
      const [reach, colours] = [kind === 'tuft' ? TUFTS_TO : TREES_TO, coloursOf(kind)]
      stand.count = 0
      for (let tries = 0; tries < room * 7 && stand.count < room; tries++) {
        // Even near the scene, and ever thinner beyond it.
        const near = kind === 'tuft' || random() < NEARBY
        const [far, turn] = [plan.town * 0.9 + size * (near ? TUFTS_TO * Math.sqrt(random()) : TUFTS_TO + (reach - TUFTS_TO) * random() ** 1.4), random() * Math.PI * 2]
        const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
        // Inside the square a few stand alone, as in gardens; the woods are beyond.
        const alone = 0.05 * plan.trees + 0.5 * settled.builtAt(x, z)
        const thick = isTree ? Math.max(woods(x, z), alone) * (Math.max(Math.abs(x), Math.abs(z)) < size * 0.5 ? 0.3 : 1) : 1
        if (random() > thick) continue
        const y = land.heightAt(x, z)
        if (!suits(kind, x, z, y)) continue
        const high = treeHeight * highOf(kind)
        m.compose(at.set(x, y - high * (isTree ? 0.015 : 0.05), z), q.setFromAxisAngle(UP, random() * 6.283), scale.set(high * (0.85 + 0.3 * random()), high, high * (0.85 + 0.3 * random())))
        stands.put(stand, m, varied(colours[Math.floor(random() * colours.length)]!, random, 0.06))
      }
    }
    stands.anew()
  }
  /** Burns what stands within a distance of a place: near the middle nothing is left of a tree, and little of a house. */
  function burn(x: number, z: number, radius: number, power = 1) {
    stands.mark((kind, px, pz) => {
      const hard = power * (1 - Math.hypot(px - x, pz - z) / radius)
      if (hard <= 0) return WHOLE
      if (HOUSES.includes(kind)) return hard > 0.5 ? FALLEN : CHARRED
      return kind !== 'rock' && (hard > 0.55 || kind === 'tuft') ? GONE : CHARRED
    })
  }
  /** Knocks over the trees within a distance of a place. */
  const fell = (x: number, z: number, radius: number, goesX: number, goesZ: number) => stands.fell((kind) => !HOUSES.includes(kind) && kind !== 'rock' && kind !== 'tuft', x, z, radius, goesX, goesZ)
  return { stands, plant, burn, fell }
}
