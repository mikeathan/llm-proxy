import type { LabOutline } from '../../types/lab/land'

// The edge of a town or a village. No place where people live is round: it is drawn out along one way, sends arms along its roads and leaves bays between them
// (ADR-0210). How far it reaches each way is a few waves round its middle, which the shader of the ground works out the same (land/soil.ts).

/** How many times round its middle each wave goes, and how high it is, at least and at most, for a town and for a village. */
const WAVES = [2, 3, 5] as const
const TOWN = [[0.18, 0.24], [0.05, 0.09], [0.04, 0.07]] as const
const VILLAGE = [[0.34, 0.42], [0.06, 0.12], [0.04, 0.08]] as const
/** The arms a town sends out along its main roads: how many, how much longer than the rest and how narrow (a power of the cosine). */
export const ARMS = 4
export const NARROW = 24
const ARM = [0.18, 0.4] as const
export const [LEAST_REACH, MOST_REACH] = [0.5, 1.45]


/** `least`: 1 round a real place, whose own buildings the invented ones round it would otherwise stand on. */
export function outlineOf(seed: number, village = false, least = LEAST_REACH): LabOutline {
  let s = Math.imul(Math.floor(seed) + 7, 2246822519) >>> 0
  const random = () => {
    s = (s + 0x6d2b79f5) >>> 0
    const t = Math.imul(s ^ (s >>> 15), s | 1)
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
  const waves = (village ? VILLAGE : TOWN).map(([a, b]): [number, number] => [a + (b - a) * random(), random() * Math.PI * 2])
  // Spread round it, so that two seldom lie on each other.
  const first = random() * Math.PI * 2
  const arms = Array.from({ length: ARMS }, (_v, k): [number, number] => [first + ((k + 0.6 * random()) / ARMS) * Math.PI * 2, village ? 0 : ARM[0] + (ARM[1] - ARM[0]) * random()])
  return {
    waves, arms,
    reach(x, z) {
      const way = Math.atan2(z, x)
      let out = waves.reduce((sum, [high, turn], i) => sum + high * Math.cos(WAVES[i]! * way + turn), 1)
      for (const [to, long] of arms) out += long * Math.max(0, Math.cos(way - to)) ** NARROW
      return Math.max(least, Math.min(MOST_REACH, out))
    },
  }
}
