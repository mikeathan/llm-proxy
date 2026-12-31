import type { CityPlan, CitySolid } from '../../types/lab/city'

// A city on a ground of the scene's own (ADR-0192) is made level at nought, and a land of the same scene may lie far above that, or rise and fall under it: the
// city was then under all of it, or hills stood in its streets. So it is lifted to where most of it can stand, the land is levelled under it as people do, and
// what the land leaves no place for, a hillside or the sea, is not built.

/** How far from the city's own level the ground may lie, in metres, before the city goes to it. */
const NEAR = 1
/** How much higher or lower than the city's level the land under a house or a street may be, once it is levelled. */
const FITS = 0.4
/** Where the city's level lies among the heights under its houses: low, so that it is the floor of a valley and not its sides. */
const LOW = 0.2

/** How high the city is to stand, in the scene's units, for the ground under its houses. `level` is that of the sea. */
export function liftOf(solids: readonly CitySolid[], metre: number, heightAt: (x: number, z: number) => number, level: number | null | undefined): number {
  const under = solids.map((s) => heightAt(s.x * metre, s.z * metre)).filter((y) => y >= (level ?? -Infinity)).sort((a, b) => a - b)
  const lift = under[Math.floor(under.length * LOW)] ?? 0
  return Math.abs(lift) > NEAR * metre ? lift : 0
}

/** The plan without what the ground has no place for; all of it where there is no place at all. `highAt` is in metres over the city's level, and -Infinity
 * under the sea. */
export function fitted(plan: CityPlan, highAt: (x: number, z: number) => number): CityPlan {
  const fits = (x: number, z: number) => Math.abs(highAt(x, z)) <= FITS
  const all = (ring: readonly number[]) => ring.every((_v, i) => i % 2 === 1 || fits(ring[i]!, ring[i + 1]!))
  const parts = plan.parts.filter((p) => all(p.rings[0]!))
  if (!parts.length) return plan
  return { ...plan, roads: cutTo(plan.roads, fits), parts, green: plan.green.filter((a) => all(a[0]!)), water: plan.water.filter((a) => all(a[0]!)) }
}

/** The streets where they may be: each in as many pieces as that leaves of it. */
export function cutTo(roads: CityPlan['roads'], may: (x: number, z: number) => boolean): CityPlan['roads'] {
  return roads.flatMap(({ width, line }) => {
    const runs: number[][] = [[]]
    for (let i = 0; i < line.length; i += 2) {
      if (may(line[i]!, line[i + 1]!)) runs[runs.length - 1]!.push(line[i]!, line[i + 1]!)
      else runs.push([])
    }
    return runs.filter((run) => run.length > 2).map((run) => ({ width, line: run }))
  })
}
