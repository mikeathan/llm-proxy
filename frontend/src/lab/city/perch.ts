import type { CitySolid } from '../../types/lab/city'

// A city on a ground of the scene's own (ADR-0192) is made level at nought, and a land of the same scene may lie far above that: the city was then under
// all of it, with its roofs on the grass and its streets dry in a flood.

/** How far under the lowest ground, in metres, is under all of it. */
const BURIED = 1
/** How much higher or lower than the city's own level the land under a house may be. */
const FITS = 2
/** Where the city's level lies among the heights under its houses: low, so that it is the floor of a valley and not its sides. */
const LOW = 0.2

/** For a city that the land would bury: how high it is to stand, in the scene's units, and the houses there is level land for. */
export function perched(solids: CitySolid[], metre: number, heightAt: (x: number, z: number) => number): { lift: number; solids: CitySolid[] } {
  const under = solids.map((s) => heightAt(s.x * metre, s.z * metre))
  const sorted = [...under].sort((a, b) => a - b)
  if (!(sorted[0]! > BURIED * metre)) return { lift: 0, solids }
  const lift = sorted[Math.floor(sorted.length * LOW)]!
  return { lift, solids: solids.filter((_s, i) => Math.abs(under[i]! - lift) <= FITS * metre) }
}
