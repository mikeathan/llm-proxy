import type { Box3 } from 'three'
import type { LabSite, LabSiteAsk, LabSiteRules } from '../../types/lab/land'

// Whether a house fits a place on the land (ADR-0195): the whole of it, and not its middle alone. It stands on no road and in no street, in no other house, and
// on ground that its foundation can even out: the floor lies at the highest ground under it, and the foundation goes down to the lowest.

/** The most the ground may fall under a house, in metres, and how far the foundation goes below its floor (houses.ts), which has to be more. */
export const FALL = 3.2
export const FOUNDATION = 4
/** The ground lies so far under the floor where it is highest, in metres, so that no grass comes through it. */
const OVER = 0.1
/** Two houses are at least so far apart, in metres. */
const GAP = 0.6
/** Places asked for along each side of a house: a road is wider than what lies between two of them. */
const ASKED = 4
/** Ground that falls less than this, in metres a metre, does not turn a house about. */
const TILTS = 0.08
/** Over so many metres is it told which way the ground falls. */
const FEELS = 6
/** Houses are looked up by squares so many metres wide: no house is wider. */
const SQUARE = 40

interface Stood { x: number; z: number; cos: number; sin: number; x0: number; x1: number; z0: number; z1: number }

/** How far two outlines are from each other along the sides of the first: over 0 where a gap runs between them. */
function gapOf(a: Stood, b: Stood): number {
  const seen = [[b.x0, b.z0], [b.x1, b.z0], [b.x1, b.z1], [b.x0, b.z1]].map(([u, v]) => {
    const [dx, dz] = [b.x + u! * b.cos + v! * b.sin - a.x, b.z - u! * b.sin + v! * b.cos - a.z]
    return [dx * a.cos - dz * a.sin, dx * a.sin + dz * a.cos] as const
  })
  const [us, vs] = [seen.map((p) => p[0]), seen.map((p) => p[1])]
  return Math.max(Math.min(...us) - a.x1, a.x0 - Math.max(...us), Math.min(...vs) - a.z1, a.z0 - Math.max(...vs))
}

export function sitesOf({ metre, heightAt, onWay }: LabSiteRules) {
  const squares = new Map<string, Stood[]>()
  const square = (v: number) => Math.floor(v / (SQUARE * metre))
  const near = (x: number, z: number) => [-1, 0, 1].flatMap((i) => [-1, 0, 1].flatMap((k) => squares.get(`${square(x) + i}/${square(z) + k}`) ?? []))
  return {
    /** Whether a place is in a house, or within so far of its walls. */
    covers: (x: number, z: number, room: number) => near(x, z).some((o) => gapOf(o, { x, z, cos: 1, sin: 0, x0: 0, x1: 0, z0: 0, z1: 0 }) < room),
    /** Which way a house turns on a slope: its door to the hill, so that it lies along it. As it was on ground that is about level. */
    turned(x: number, z: number, turn: number): number {
      const by = (FEELS / 2) * metre
      const [dx, dz] = [heightAt(x + by, z) - heightAt(x - by, z), heightAt(x, z + by) - heightAt(x, z - by)]
      return Math.hypot(dx, dz) < TILTS * FEELS * metre ? turn : Math.atan2(dx, dz)
    },
    /** Takes the place for a house of this shape and gives how high its floor is; null where it does not fit. */
    take({ x, z, turn, wide, scale }: LabSiteAsk, shape: Box3): LabSite | null {
      const { min, max } = shape
      const own: Stood = { x, z, cos: Math.cos(turn), sin: Math.sin(turn), x0: min.x * wide, x1: max.x * wide, z0: min.z * scale, z1: max.z * scale }
      let [low, high] = [Infinity, -Infinity]
      for (let i = 0; i <= ASKED; i++) for (let k = 0; k <= ASKED; k++) {
        const [u, v] = [own.x0 + ((own.x1 - own.x0) * i) / ASKED, own.z0 + ((own.z1 - own.z0) * k) / ASKED]
        const [px, pz] = [x + u * own.cos + v * own.sin, z - u * own.sin + v * own.cos]
        const y = heightAt(px, pz)
        low = Math.min(low, y)
        high = Math.max(high, y)
        if (!(high - low <= FALL * scale) || onWay(px, pz)) return null
      }
      if (near(x, z).some((o) => Math.max(gapOf(own, o), gapOf(o, own)) < GAP * metre)) return null
      const key = `${square(x)}/${square(z)}`
      squares.set(key, [...(squares.get(key) ?? []), own])
      return { y: high + OVER * scale }
    },
  }
}
