import { randomOf } from '../city/invent'
import { noise } from '../looks/noise'
import { MOST_REACH, outlineOf } from './outline'
import { builtBlock } from './use'
import type { LabLandPlan, LabLandUse, LabRoadsMade, LabRouteSpec, LabStreetEnd, LabTown } from '../../types/lab/land'
import { smooth } from './relief'
import { roadsOf } from './road/roads'
import { leadsOf, routesOf } from './road/routes'
import { offStreet } from './road/field'
import { plotsOf } from './road/plots'

// Where people live on the land (ADR-0195): a town that thins out into its suburbs, and villages, each round a church, with roads between them to the horizon.
// All houses stand on one net of bent streets, worked out here for the houses and in the shader for the streets, so that neither need be told of the other.

/** So far out, in halves of a real city, its map has the streets, and none are made up. */
const OWN_STREETS = 1.15

/** The net, in metres: from street to street, from side street to side street, how wide a lot is and how far a house stands from the middle of its street. */
export const NET = { street: 64, side: 160, lot: 20, off: 16, bend: 26, over: 190, turn: 0.31, half: 3.4 }
const LOTS = NET.side / NET.lot
/** How much farther back the fronts of one street stand than those of another, in metres. */
export const FRONTS = 7
/** The same sum as in the shader (soil.ts), whose painted roofs stand where the houses do. */
const frontOf = (i: number, k: number, side: number) => FRONTS * (0.5 + 0.5 * Math.sin(i * 1.9 + k * 2.3 + side * 0.8))
/** The same number from 0 to 1 for the same lot each time. */
const lotLuck = (i: number, k: number, n: number) => { const v = Math.sin(i * 12.9898 + k * 78.233 + n * 37.719) * 43758.5453; return v - Math.floor(v) }
/** No house stands nearer to the edge of a street than this, in metres. */
const VERGE = 1
/** Suburbs begin here and end about there, in halves of the town; the town of a map goes on further, as it is a piece of one. */
const SUBURBS = { from: 1.75, to: 4.2, mapped: 5.6 }
const VILLAGES = 9
const GOLDEN = 2.39996
const [COS, SIN] = [Math.cos(NET.turn), Math.sin(NET.turn)]
const STEEP = 0.16
/** By a real street people have built on steeper ground than where a place is made up. */
const STREET_STEEP = 1.8
/** Where houses stand this closely a road from outside ends. */
const BUILT_UP = 0.25
/** Where houses stand more thinly than this no street is drawn; and a road that comes so near the middle of one, in metres, has met it. */
const [DRAWN, MEETS] = [0.3, 1.6]
/** In metres: no house or tree stands within so far of the middle of a road, and the roads are looked up by squares so wide. */
const [ROAD_ROOM, PAVED] = [8, 24]
/** So far from a street's end, in metres, a road may lie on what the page built: it joins the street there. */
const JOINS = 40

/** How high above the sea, in sizes, the houses of an island begin; and how many places are tried for each of its villages, most of which are water or steep. */
const [ISLE_DRY, ISLE_TRIES, ISLE_HIGH] = [0.009, 60, 0.075]
/** How much an island's village may fall across, against its width: its shores rise more than a plain does, and each house still asks for level ground. */
const ISLE_FALL = 1.2
/** A village of an island is so many metres from its middle to its edge and no wider than this share of the square; its houses stand at least so far apart; and so
 * many farms lie round it, so many times as far out. */
const [ISLE_VILLAGE, ISLE_WIDEST, APART, FARMS, FARMS_TO] = [[110, 100] as const, 0.09, 13, 14, 2.6]
/** How many places are tried in a village for each house it has room for. */
const TRIED = 6
/** A great island has so many times the villages, and so many of them are towns, the largest so many times as wide. */
const [GREAT_VILLAGES, GREAT_TOWNS, GREAT_TOWN] = [2.5, 2, 4]

interface Village { x: number; z: number; r: number }
interface House { x: number; z: number; turn: number; built: number; chance: number; church?: boolean; wide?: number }
type Land = { heightAt(x: number, z: number): number; slopeAt(x: number, z: number): number }

export function settleOf(plan: LabLandPlan, use?: LabLandUse) {
  const { size, metre, seed, height, level } = plan
  const town: LabTown | null = plan.suburbs ?? null
  const much = Math.max(0, Math.min(1, plan.villages))
  const villages: Village[] = []
  /** The real streets round a real city: its houses stand by them, and neither a net nor a road nor a village is made up. */
  const streets = plan.map?.streets
  /** How far a place is from the edge of a real street, in metres. */
  const off = (x: number, z: number) => (streets ? offStreet(streets, x / metre, z / metre) : null) ?? Infinity
  const random = randomOf(seed + 5)
  // On an island people live low, by the shore, and inland of the sand.
  const above = (plan.isle ? ISLE_DRY : 0.03) * size
  const dry = (x: number, z: number) => (level === null || height(x, z) > level + above) && !use?.wetAt(x, z, 14)
  /** An island's villages grew as they are, with no net of streets: their houses are placed one by one. */
  const grown = !!plan.isle && !town
  /** And they keep to the low ground: not on a summit, however level, or in a crater. */
  const low = (x: number, z: number) => !grown || height(x, z) < (level ?? 0) + ISLE_HIGH * size
  const many = streets ? 0 : Math.round(VILLAGES * much * (plan.fine ? GREAT_VILLAGES : 1))
  const tries = many * (plan.isle ? ISLE_TRIES : 3)
  for (let k = 0; k < tries && villages.length < many; k++) {
    // A great island has a town or two among its villages, the first and largest of them.
    const great = plan.fine && villages.length < GREAT_TOWNS ? GREAT_TOWN - villages.length : 1
    const r = town ? (150 + 190 * random()) * metre : plan.isle ? Math.min(ISLE_WIDEST * size, (ISLE_VILLAGE[0] + ISLE_VILLAGE[1] * random()) * metre) * (plan.fine ? great : 1) : (60 + 90 * random()) * metre
    const [far, turn] = [plan.isle ? size * (0.06 + 0.32 * random()) : (town ? town.half * (town.mapped ? 6.2 : 4.2) + size * 3 * random() : size * (0.75 + 2.6 * (k / (VILLAGES * 3)) + 0.5 * random()) + r), seed + k * GOLDEN + random()]
    const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
    const level1 = Math.abs(height(x + r, z) - height(x - r, z)) + Math.abs(height(x, z + r) - height(x, z - r))
    if (dry(x, z) && low(x, z) && level1 < r * (grown ? ISLE_FALL : STEEP * 4) && villages.every((v) => Math.hypot(v.x - x, v.z - z) > (v.r + r) * 1.6)) villages.push({ x, z, r })
  }
  const any = !!town || villages.length > 0
  // Neither the town nor a village is round: each reaches its own way (outline.ts).
  const edge = outlineOf(town?.seed ?? seed, false, town?.mapped ? 1 : undefined)
  const shapes = villages.map((_v, k) => outlineOf(seed + 31 * (k + 1), true))
  /** 0 to 1: how closely houses stand at a place. */
  function builtAt(x: number, z: number): number {
    if (!any) return 0
    const known = use?.builtOn(x, z) ?? null
    if (known !== null) return known
    let most = 0
    if (town) {
      const far = Math.hypot(x, z)
      const finger = noise((x / (far || 1)) * 1.6 + seed, 1.5, (z / (far || 1)) * 1.6, 2) + 0.6 * noise((x / town.half) * 1.1, seed, (z / town.half) * 1.1, 2)
      most = 1 - smooth(SUBURBS.from, (town.mapped ? SUBURBS.mapped : SUBURBS.to) + Math.max(-0.6, finger) * 1.5, far / town.half / edge.reach(x, z))
    }
    villages.forEach((v, k) => {
      const off = Math.hypot(x - v.x, z - v.z)
      if (off < v.r * 1.4 * MOST_REACH) most = Math.max(most, 1 - smooth(0.5, 1, off / v.r / shapes[k]!.reach(x - v.x, z - v.z) + 0.35 * noise((x / v.r) * 1.9, v.x, (z / v.r) * 1.9, 2)))
    })
    return most
  }
  /** Whether a place is in a village, or close by it. */
  const wholeAt = (x: number, z: number) => villages.some((v) => Math.hypot(v.x - x, v.z - z) < v.r * 1.4)
  /** Whether a street of the net is drawn at a place, as soil.ts draws them, and runs through it. A road that comes from outside ends there. */
  function meetsStreet(x: number, z: number): boolean {
    const built = grown ? 0 : builtAt(x, z)
    if (built < DRAWN) return false
    const [u, v] = onNet(x, z)
    const [i, k] = [Math.round(u / NET.side), Math.round(v / NET.street)]
    const row = Math.abs(v - k * NET.street) < MEETS
    if (!row && Math.abs(u - i * NET.side) >= MEETS) return false
    if (wholeAt(x, z) || (use?.builtOn(x, z) ?? null) !== null) return true
    return !use?.parkAt(x, z) && (built > 0.9 || builtBlock(Math.floor(u / NET.side), k, built, use?.seed ?? 0))
  }
  /** A place on the net, in metres along and across its streets. */
  function onNet(x: number, z: number): [number, number] {
    const [a, b] = [(x * COS + z * SIN) / metre, (-x * SIN + z * COS) / metre]
    return [a + NET.bend * Math.sin(b / NET.over + seed), b + NET.bend * Math.sin(a / NET.over + seed + 1.7)]
  }
  function fromNet(u: number, v: number): [number, number] {
    let [a, b] = [u, v]
    for (let i = 0; i < 5; i++) [a, b] = [u - NET.bend * Math.sin(b / NET.over + seed), v - NET.bend * Math.sin(a / NET.over + seed + 1.7)]
    return [(a * COS - b * SIN) * metre, (a * SIN + b * COS) * metre]
  }
  /** The crossing of two drawn streets nearest to the middle of a village, where the roads to it lead; its middle where it has none. */
  function crossingOf(v: Village): Village {
    const [u, w] = onNet(v.x, v.z)
    const [i0, k0] = [Math.round(u / NET.side), Math.round(w / NET.street)]
    const all = [-1, 0, 1].flatMap((i) => [-1, 0, 1].map((k) => fromNet((i0 + i) * NET.side, (k0 + k) * NET.street)))
    // Or else the nearest place of a street.
    const some = [...all, fromNet(u, k0 * NET.street)].filter(([x, z]) => meetsStreet(x, z)).sort((a, b) => Math.hypot(a[0] - v.x, a[1] - v.z) - Math.hypot(b[0] - v.x, b[1] - v.z))
    return some[0] ? { ...v, x: some[0][0], z: some[0][1] } : v
  }
  /** All houses, at most so many: with too many of them they are left out where they stand thin. */
  function houses(most: number, land: Land, allows: (x: number, z: number) => boolean): House[] {
    if (!any) return []
    if (grown) return grownHouses(most, land, allows)
    if (streets) return mappedHouses(most, land, allows)
    const draw = randomOf(seed + 9)
    const out: House[] = []
    const discs = [...(town ? [{ x: 0, z: 0, r: town.half * ((town.mapped ? SUBURBS.mapped : SUBURBS.to) + 1.5) * MOST_REACH }] : []), ...villages.map((v) => ({ ...v, r: v.r * 1.4 * MOST_REACH }))]
    const seen = new Set<string>()
    for (const disc of discs) {
      const [u0, v0] = onNet(disc.x, disc.z)
      const [across, along] = [Math.ceil(disc.r / metre / NET.side) + 1, Math.ceil(disc.r / metre / NET.street) + 1]
      const [i0, k0] = [Math.round(u0 / NET.side), Math.round(v0 / NET.street)]
      for (let k = k0 - along; k <= k0 + along; k++) for (let i = i0 - across; i <= i0 + across; i++) {
        if (seen.has(`${i}/${k}`)) continue
        seen.add(`${i}/${k}`)
        const [bx, bz] = fromNet((i + 0.5) * NET.side, k * NET.street)
        if (builtAt(bx, bz) < 0.04 && !villages.some((v) => Math.hypot(v.x - bx, v.z - bz) < v.r + NET.side * metre)) continue
        for (let lot = 0; lot < LOTS; lot++) for (const side of [1, -1]) {
          const chance = draw()
          // Each side of each street has its own line of fronts.
          const [u, v] = [(i + (lot + 0.5) / LOTS) * NET.side, k * NET.street + side * (NET.off + 3 * draw() + frontOf(i, k, side))]
          const [x, z] = fromNet(u, v)
          const built = builtAt(x, z)
          // A block that is built on is built up; one that is not stays open. A village is all of one piece.
          const whole = !use || use.builtOn(x, z) !== null || wholeAt(x, z)
          if (chance > (whole ? built * 1.15 - 0.03 : builtBlock(i, k, built, use.seed) ? 0.88 : -1) || use?.parkAt(x, z) || !allows(x, z) || !dry(x, z) || land.slopeAt(x, z) > STEEP) continue
          const [ax, az] = fromNet(u + 5, v)
          out.push({ x, z, built, wide: 0.82 + 0.5 * lotLuck(i * LOTS + lot, k, side * 4), chance: draw(), turn: Math.atan2(-(az - z), ax - x) + (side > 0 ? Math.PI : 0) })
        }
      }
    }
    for (const v of villages) {
      let near: House | null = null
      for (const h of out) if (!near || Math.hypot(h.x - v.x, h.z - v.z) < Math.hypot(near.x - v.x, near.z - v.z)) near = h
      if (near && Math.hypot(near.x - v.x, near.z - v.z) < v.r) near.church = true
    }
    if (out.length <= most) return out
    // The villages keep theirs, and the town its nearest: further out the ground's own paint has the roofs (soil.ts). Thinned all over, they were a speckle.
    const rank = (h: House) => (h.church || villages.some((v) => Math.hypot(h.x - v.x, h.z - v.z) < v.r * 1.4) ? 0 : Math.hypot(h.x, h.z) / (0.4 + h.built))
    return out.map((h) => [rank(h), h] as const).sort((a, b) => a[0] - b[0]).slice(0, most).map(([, h]) => h)
  }
  /** By the real streets. Those nearest to the city first: farther out the ground's own paint has the roofs. */
  function mappedHouses(most: number, land: Land, allows: (x: number, z: number) => boolean): House[] {
    const out: House[] = []
    const plots = plotsOf(streets!, (x, z) => (off(x * metre, z * metre) < VERGE || use?.parkAt(x * metre, z * metre) ? 0 : builtAt(x * metre, z * metre)), town?.dense, (x, z) => off(x * metre, z * metre))
    for (const [, p] of plots.map((p) => [Math.hypot(p.x, p.z) / (0.4 + p.built), p] as const).sort((a, b) => a[0] - b[0])) {
      if (out.length >= most) break
      const [x, z] = [p.x * metre, p.z * metre]
      if (allows(x, z) && dry(x, z) && land.slopeAt(x, z) <= STEEP * STREET_STEEP) out.push({ ...p, x, z, chance: 1 - ((out.length * GOLDEN) % 1) })
    }
    return out
  }
  /** Where the houses of a grown village stand, by squares, so that none is put on another and no tree through one. */
  const stood = new Map<string, { x: number; z: number }[]>()
  const squareOf = (v: number) => Math.floor(v / (APART * metre))
  function near(x: number, z: number, within: number): boolean {
    for (let i = squareOf(x) - 1; i <= squareOf(x) + 1; i++) for (let k = squareOf(z) - 1; k <= squareOf(z) + 1; k++) {
      if (stood.get(`${i}/${k}`)?.some((h) => Math.hypot(h.x - x, h.z - z) < within)) return true
    }
    return false
  }
  /** Thick in the middle, thinner outwards, and farms beyond; each house turned about towards the middle, more or less. */
  function grownHouses(most: number, land: Land, allows: (x: number, z: number) => boolean): House[] {
    const draw = randomOf(seed + 9)
    const out: House[] = []
    stood.clear()
    villages.forEach((v, k) => {
      const room = Math.round((v.r / metre / APART) ** 2)
      const try1 = (far: number, turn: number, built: number) => {
        const [x, z] = [v.x + Math.cos(turn) * far, v.z + Math.sin(turn) * far]
        const [spin, chance] = [(draw() - 0.5) * 1.4, draw()]
        if (near(x, z, APART * metre) || !allows(x, z) || !dry(x, z) || !low(x, z) || land.slopeAt(x, z) > STEEP) return false
        const key = `${squareOf(x)}/${squareOf(z)}`
        stood.set(key, [...(stood.get(key) ?? []), { x, z }])
        out.push({ x, z, built, chance, turn: Math.atan2(z - v.z, v.x - x) + spin })
        return true
      }
      const first = out.length
      for (let i = 0; i < room * TRIED && out.length - first < room; i++) {
        const [way, share] = [draw() * Math.PI * 2, draw() ** 0.7]
        try1(share * v.r * shapes[k]!.reach(Math.cos(way), Math.sin(way)), way, 1 - share * 0.6)
      }
      if (out.length > first) out[first]!.church = true
      for (let i = 0, farms = 0; i < FARMS * TRIED && farms < FARMS; i++) if (try1(v.r * (1.2 + (FARMS_TO - 1.2) * draw()), draw() * Math.PI * 2, 0.3)) farms++
    })
    // Too many are thinned evenly: cut off at the end, the last villages stood empty.
    return out.length > most ? out.filter((_h, i) => Math.floor(((i + 1) * most) / out.length) > Math.floor((i * most) / out.length)) : out
  }
  /** Whether a street or a house may be here, so that no tree stands in one. */
  function busy(x: number, z: number): boolean {
    if (onRoad(x, z)) return true
    if (grown) return near(x, z, APART * metre * 0.6)
    if (streets) return off(x, z) < VERGE * 2
    if (builtAt(x, z) < 0.05) return false
    const [u, v] = onNet(x, z)
    const away = Math.abs(v - Math.round(v / NET.street) * NET.street)
    return away < NET.off + 9 || Math.abs(u - Math.round(u / NET.side) * NET.side) < 6
  }
  /** Whether a place is on one of the net's streets. Only where people live are they drawn; a grown village has none. */
  function onStreet(x: number, z: number): boolean {
    if (streets) return off(x, z) < VERGE
    if (grown || !any) return false
    const [u, v] = onNet(x, z)
    return Math.abs(v - Math.round(v / NET.street) * NET.street) < NET.half + VERGE || Math.abs(u - Math.round(u / NET.side) * NET.side) < NET.half + VERGE
  }
  /** Where a road runs, by squares, so that no house and no tree stands on it. */
  const paved = new Map<string, [number, number][]>()
  const square = (v: number) => Math.floor(v / (PAVED * metre))
  function onRoad(x: number, z: number, room = ROAD_ROOM * metre): boolean {
    for (let i = square(x - room); i <= square(x + room); i++) for (let k = square(z - room); k <= square(z + room); k++) {
      if (paved.get(`${i}/${k}`)?.some(([px, pz]) => Math.hypot(px - x, pz - z) < room)) return true
    }
    return false
  }
  function pave(line: readonly number[]) {
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
      const steps = Math.max(1, Math.ceil(Math.hypot(bx - ax, bz - az) / (ROAD_ROOM * metre * 0.5)))
      for (let s = 0; s <= steps; s++) {
        const [x, z] = [ax + ((bx - ax) * s) / steps, az + ((bz - az) * s) / steps]
        const key = `${square(x)}/${square(z)}`
        if (!paved.has(key)) paved.set(key, [])
        paved.get(key)!.push([x, z])
      }
    }
  }
  /** The roads between the villages, to the town and to where a city's streets end, planned over the land (road/routes.ts) and laid on it. */
  function roads(land: Land, taken: (x: number, z: number, room: number) => boolean, ends: readonly LabStreetEnd[], built?: (x: number, z: number) => boolean): LabRoadsMade | null {
    if (streets || (!villages.length && !ends.length)) return null
    const wet = (x: number, z: number) => !!use?.wetAt(x, z)
    const spec: LabRouteSpec = {
      metre, level, heightAt: (x, z) => land.heightAt(x, z), villages: grown ? villages : villages.map(crossingOf), lanes: grown,
      blocked: (x, z) => taken(x, z, 4 * metre) || wet(x, z),
      ends: town ? [...ends, [0, 0]] : ends, built,
    }
    const lines = routesOf(spec)
    const leads = leadsOf(spec)
    /** On the way from a street's end out of the town, or by it. */
    const leaves = (x: number, z: number) => leads.some(({ end, at }) => {
      const [wx, wz] = [at[0] - end[0], at[1] - end[1]]
      const t = Math.max(0, Math.min(1, ((x - end[0]) * wx + (z - end[1]) * wz) / (wx * wx + wz * wz || 1)))
      return Math.hypot(x - end[0] - wx * t, z - end[1] - wz * t) < JOINS * metre
    })
    /** Inside a real city the map's own streets are all there are: made-up ones ran across them and ended in its fields. */
    const mapped = (x: number, z: number) => !!plan.crowded && Math.max(Math.abs(x), Math.abs(z)) < plan.town * OWN_STREETS - 2 * metre
    paved.clear()
    lines.forEach(pave)
    return roadsOf(lines, {
      metre, level,
      // Among houses the village's own streets take over; a grown village has none, and the road goes through it.
      closed: (x, z) => !grown && builtAt(x, z) > BUILT_UP,
      street: (x, z) => leads.some(({ end }) => Math.hypot(x - end[0], z - end[1]) < metre),
      meets: grown ? undefined : meetsStreet,
      // By a street's end the road runs up to the street, on the town's own ground.
      own: (x, z) => mapped(x, z) || (taken(x, z, 0) && !leaves(x, z)) || wet(x, z),
    }, land)
  }
  return { any, villages, builtAt, wholeAt, busy, houses, roads, onRoad, onStreet, onNet, fromNet }
}
