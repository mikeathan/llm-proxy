import type { LabRoadStep } from '../../../types/lab/land'

// The roads as ground (ADR-0195): what falls, walks, drives or flows comes to the road that is built there and not to the soil under it, in which it would sink. A bridge is
// none of it, for water and whoever swims pass under one: its deck is given to the world of things as a shape (physics/around.ts).

/** They are looked up by squares so wide, in the widths of a road with its banks. */
const SQUARE = 1.5
/** A step reaches a little past its ends, so that no gap opens on the outside of a bend, as a share of the half width. */
const LAPS = 0.2

const key = (i: number, k: number) => i * 131072 + k

export function surfaceOf(steps: readonly LabRoadStep[], soilAt: (x: number, z: number) => number) {
  const squares = new Map<number, LabRoadStep[]>()
  const widest = steps.reduce((most, s) => Math.max(most, 2 * s.half + 2 * s.bank), 0)
  const wide = Math.max(1e-6, widest * SQUARE)
  for (const s of steps) {
    const room = s.half + s.bank
    for (let i = Math.floor((Math.min(s.ax, s.bx) - room) / wide); i <= Math.floor((Math.max(s.ax, s.bx) + room) / wide); i++) {
      for (let k = Math.floor((Math.min(s.az, s.bz) - room) / wide); k <= Math.floor((Math.max(s.az, s.bz) + room) / wide); k++) {
        const own = squares.get(key(i, k))
        if (own) own.push(s)
        else squares.set(key(i, k), [s])
      }
    }
  }
  const first = steps.map(({ ay, by }) => [ay, by] as const)
  const torn = new Set<LabRoadStep>()

  /** How high a step lies at a place, or null beside it. */
  function over(s: LabRoadStep, x: number, z: number, soil: number): number | null {
    const [wx, wz] = [s.bx - s.ax, s.bz - s.az]
    const long = Math.hypot(wx, wz)
    if (!(long > 0)) return null
    const along = ((x - s.ax) * wx + (z - s.az) * wz) / long
    const lap = LAPS * s.half
    if (along < -lap || along > long + lap) return null
    const side = (-(x - s.ax) * wz + (z - s.az) * wx) / long
    const out = Math.abs(side) - s.half
    if (out > s.bank) return null
    const t = along / long
    const at = Math.max(-s.half, Math.min(s.half, side))
    const top = s.ay + (s.by - s.ay) * t + (s.aLeans + (s.bLeans - s.aLeans) * t) * at
    return out <= 0 ? top : top + (soil - top) * (out / s.bank)
  }
  return {
    /** The ground with its roads on it. */
    heightAt(x: number, z: number): number {
      const soil = soilAt(x, z)
      const near = squares.get(key(Math.floor(x / wide), Math.floor(z / wide)))
      if (!near) return soil
      let high = soil
      for (const s of near) {
        if (torn.size && torn.has(s)) continue
        const y = over(s, x, z, soil)
        if (y !== null && y > high) high = y
      }
      return high
    },
    /** Whether a place is on the paved width of a road, or within so far of it. */
    on(x: number, z: number, room = 0): boolean {
      return (squares.get(key(Math.floor(x / wide), Math.floor(z / wide))) ?? []).some((s) => {
        const [wx, wz] = [s.bx - s.ax, s.bz - s.az]
        const t = Math.max(0, Math.min(1, ((x - s.ax) * wx + (z - s.az) * wz) / (wx * wx + wz * wz || 1)))
        return Math.hypot(x - s.ax - wx * t, z - s.az - wz * t) < s.half + room
      })
    },
    /** A crater is dug through it with `dig`: it is torn away within `gone` of the middle, and goes up and down with the soil as far as `thrown`. */
    dug(x: number, z: number, gone: number, thrown: number, dig: () => void) {
      const met = steps.flatMap((s) => [['ay', s.ax, s.az] as const, ['by', s.bx, s.bz] as const].flatMap(([end, px, pz]) => {
        const far = Math.hypot(px - x, pz - z)
        if (far < gone) torn.add(s)
        return far < thrown ? [[s, end, px, pz, soilAt(px, pz)] as const] : []
      }))
      dig()
      for (const [s, end, px, pz, was] of met) s[end] += soilAt(px, pz) - was
    },
    reset() {
      torn.clear()
      steps.forEach((s, i) => { [s.ay, s.by] = first[i]! })
    },
  }
}
