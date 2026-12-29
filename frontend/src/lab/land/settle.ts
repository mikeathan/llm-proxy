import { BufferAttribute, BufferGeometry } from 'three'
import { randomOf } from '../city/invent'
import { noise } from '../noise'
import { MOST_REACH, outlineOf } from '../outline'
import { builtBlock } from './use'
import type { LabLandPlan, LabLandUse, LabTown } from '../../types/labLand'
import { smooth } from './relief'

// Where people live on the land (ADR-0195): a town that thins out into its suburbs, and villages, each round a church, with roads between them to the horizon.
// All houses stand on one net of bent streets, worked out here for the houses and in the shader for the streets, so that neither need be told of the other.

/** The net, in metres: from street to street, from side street to side street, how wide a lot is and how far a house stands from the middle of its street. */
export const NET = { street: 64, side: 160, lot: 20, off: 16, bend: 26, over: 190, turn: 0.31, half: 3.4 }
const LOTS = NET.side / NET.lot
/** Suburbs begin here and end about there, in halves of the town; the town of a map goes on further, as it is a piece of one. */
const SUBURBS = { from: 1.75, to: 4.2, mapped: 5.6 }
const VILLAGES = 9
const GOLDEN = 2.39996
const [COS, SIN] = [Math.cos(NET.turn), Math.sin(NET.turn)]
const STEEP = 0.16
/** A road is told its height this often, in metres. */
const STEP = 24
const ROAD = { wide: 7, over: 0.35 }

interface Village { x: number; z: number; r: number }
interface House { x: number; z: number; turn: number; built: number; chance: number; church?: boolean }
type Land = { heightAt(x: number, z: number): number; slopeAt(x: number, z: number): number }

export function settleOf(plan: LabLandPlan, use?: LabLandUse) {
  const { size, metre, seed, height, level } = plan
  const town: LabTown | null = plan.suburbs ?? null
  const much = Math.max(0, Math.min(1, plan.villages))
  const villages: Village[] = []
  const random = randomOf(seed + 5)
  const dry = (x: number, z: number) => (level === null || height(x, z) > level + 0.03 * size) && !use?.wetAt(x, z, 14)
  for (let k = 0; k < VILLAGES * much * 3 && villages.length < Math.round(VILLAGES * much); k++) {
    const r = (town ? 150 + 190 * random() : 60 + 90 * random()) * metre
    const [far, turn] = [(town ? town.half * (town.mapped ? 6.2 : 4.2) + size * 3 * random() : size * (0.75 + 2.6 * (k / (VILLAGES * 3)) + 0.5 * random()) + r), seed + k * GOLDEN + random()]
    const [x, z] = [Math.cos(turn) * far, Math.sin(turn) * far]
    const level1 = Math.abs(height(x + r, z) - height(x - r, z)) + Math.abs(height(x, z + r) - height(x, z - r))
    if (dry(x, z) && level1 < r * STEEP * 4 && villages.every((v) => Math.hypot(v.x - x, v.z - z) > (v.r + r) * 1.6)) villages.push({ x, z, r })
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
  /** All houses, at most so many: with too many of them they are left out where they stand thin. */
  function houses(most: number, land: Land, allows: (x: number, z: number) => boolean): House[] {
    if (!any) return []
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
          const [u, v] = [(i + (lot + 0.5) / LOTS) * NET.side, k * NET.street + side * (NET.off + 3 * draw())]
          const [x, z] = fromNet(u, v)
          const built = builtAt(x, z)
          // A block that is built on is built up; one that is not stays open. A village is all of one piece.
          const whole = !use || use.builtOn(x, z) !== null || villages.some((v) => Math.hypot(v.x - x, v.z - z) < v.r * 1.4)
          if (chance > (whole ? built * 1.15 - 0.03 : builtBlock(i, k, built, use.seed) ? 0.88 : -1) || use?.parkAt(x, z) || !allows(x, z) || !dry(x, z) || land.slopeAt(x, z) > STEEP) continue
          const [ax, az] = fromNet(u + 5, v)
          out.push({ x, z, built, chance: draw(), turn: Math.atan2(-(az - z), ax - x) + (side > 0 ? Math.PI : 0) })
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
  /** Whether a street or a house may be here, so that no tree stands in one. */
  function busy(x: number, z: number): boolean {
    if (builtAt(x, z) < 0.05) return false
    const [u, v] = onNet(x, z)
    const away = Math.abs(v - Math.round(v / NET.street) * NET.street)
    return away < NET.off + 9 || Math.abs(u - Math.round(u / NET.side) * NET.side) < 6
  }
  /** The roads between the villages, and from the town to them and on, laid over the land. */
  function roads(land: Land): BufferGeometry | null {
    if (!villages.length) return null
    const [position, index]: number[][] = [[], []]
    const start = town ? town.half * SUBURBS.from : 0
    const lines: [number, number, number, number][] = []
    villages.forEach((v, i) => {
      const from = villages.slice(0, i).reduce<Village | null>((best, o) => (!best || Math.hypot(o.x - v.x, o.z - v.z) < Math.hypot(best.x - v.x, best.z - v.z) ? o : best), null)
      const far = Math.hypot(v.x, v.z)
      if (town && (!from || Math.hypot(from.x - v.x, from.z - v.z) > far - start)) lines.push([(v.x / far) * start, (v.z / far) * start, v.x, v.z])
      else if (from) lines.push([from.x, from.z, v.x, v.z])
      if (i % 2) lines.push([v.x, v.z, v.x * 2.4, v.z * 2.4])
    })
    const w = (ROAD.wide / 2) * metre
    for (const [ax, az, bx, bz] of lines) {
      const long = Math.hypot(bx - ax, bz - az)
      const steps = Math.min(400, Math.ceil(long / (STEP * metre)))
      const [nx, nz] = [-(bz - az) / long, (bx - ax) / long]
      let last = false
      for (let s = 0; s <= steps; s++) {
        const t = s / steps
        const sway = Math.sin(t * Math.PI) * (noise((t * long) / (420 * metre), ax, bz, 2) * 0.16 * long)
        const [x, z] = [ax + (bx - ax) * t + nx * sway, az + (bz - az) * t + nz * sway]
        // It keeps out of the middle, which is the page's own, and out of the water.
        const goes = dry(x, z) && (town ? true : Math.max(Math.abs(x), Math.abs(z)) > size * 0.52)
        if (goes) for (const e of [w, -w]) position!.push(x + nx * e, land.heightAt(x + nx * e, z + nz * e) + ROAD.over * metre, z + nz * e)
        const k = position!.length / 3
        if (goes && last) index!.push(k - 4, k - 2, k - 3, k - 3, k - 2, k - 1)
        last = goes
      }
    }
    if (!index!.length) return null
    const g = new BufferGeometry()
    g.setAttribute('position', new BufferAttribute(new Float32Array(position!), 3))
    g.setAttribute('normal', new BufferAttribute(new Float32Array(position!.length).map((_v, i) => (i % 3 === 1 ? 1 : 0)), 3))
    g.setIndex(index!)
    return g
  }
  return { any, villages, builtAt, busy, houses, roads, onNet, fromNet }
}
