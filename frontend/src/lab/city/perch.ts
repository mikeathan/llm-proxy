import { BufferAttribute, type BufferGeometry, PlaneGeometry } from 'three'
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

/** Where less than this share of a town finds a place on the land as it lies, its ground is made for it, so many metres over the water at least. */
const [PLACED, RAISED] = [0.35, 2]

/** Whether enough of a town was built on the ground it was given. */
export const placed = (built: CityPlan, whole: CityPlan) => built !== whole && built.parts.length >= PLACED * whole.parts.length

/** How high the ground that is made for a town is to lie: in the middle of the heights under it, and out of the water. A town asked for in a bay stood in the sea up
 * to its roofs, and one on a mountain hung over its side. */
export function madeAt(solids: readonly CitySolid[], metre: number, heightAt: (x: number, z: number) => number, level: number | null | undefined): number {
  const under = solids.map((s) => heightAt(s.x * metre, s.z * metre)).sort((a, b) => a - b)
  return Math.max(under[Math.floor(under.length / 2)] ?? 0, (level ?? -Infinity) + RAISED * metre)
}

/** Whether ground so high over the city's level, in metres, can be built on. */
export const bears = (high: number) => Math.abs(high) <= FITS

/** The plan without what the ground has no place for; all of it where there is no place at all. `highAt` is in metres over the city's level, and -Infinity
 * under the sea. */
export function fitted(plan: CityPlan, highAt: (x: number, z: number) => number): CityPlan {
  const fits = (x: number, z: number) => bears(highAt(x, z))
  // Its corners, the middle of each side, and its own middle: with corners alone a house stood round the top of a hill, which came up through its roof.
  const all = (ring: readonly number[]) => {
    const n = ring.length
    let [x, z] = [0, 0]
    for (let i = 0; i < n; i += 2) {
      const [a, b] = [ring[i]!, ring[i + 1]!]
      if (!fits(a, b) || !fits((a + ring[(i + 2) % n]!) / 2, (b + ring[(i + 3) % n]!) / 2)) return false
      x += a
      z += b
    }
    return fits((2 * x) / n, (2 * z) / n)
  }
  const parts = plan.parts.filter((p) => all(p.rings[0]!))
  if (!parts.length) return plan
  return { ...plan, roads: cutTo(plan.roads, fits), parts, green: plan.green.filter((a) => all(a[0]!)), water: plan.water.filter((a) => all(a[0]!)) }
}

/** So many squares a side has the paved ground of a town, and so far round its houses it goes, in metres. */
const [SQUARES, ROUND] = [72, 22]

/** The paved ground of a town on a land of the scene's own: only where its houses stand, and thinning out beyond them. As one whole square it lay out over the sea
 * and hung over the valley beside it. `may` says where the ground bears it. The last of its four colours is how much of it there is. */
export function pavedOf(plan: CityPlan, may: (x: number, z: number) => boolean): BufferGeometry {
  const wide = plan.half * 2
  const geometry = new PlaneGeometry(wide, wide, SQUARES, SQUARES).rotateX(-Math.PI / 2)
  const [side, step] = [SQUARES + 1, wide / SQUARES]
  const built = new Uint8Array(side * side)
  const reach = Math.ceil(ROUND / step)
  for (const { rings: [ring] } of plan.parts) for (let i = 0; i < ring!.length; i += 2) {
    const [a, b] = [Math.round((ring![i]! + plan.half) / step), Math.round((ring![i + 1]! + plan.half) / step)]
    for (let k = Math.max(0, b - reach); k <= Math.min(side - 1, b + reach); k++) for (let j = Math.max(0, a - reach); j <= Math.min(side - 1, a + reach); j++) built[k * side + j] = 1
  }
  const at = geometry.attributes.position!
  const colour = new Float32Array(at.count * 4).fill(1)
  for (let v = 0; v < at.count; v++) colour[4 * v + 3] = built[v] && may(at.getX(v), at.getZ(v)) ? 1 : 0
  geometry.setAttribute('color', new BufferAttribute(colour, 4))
  // Squares with nothing of it are not drawn at all.
  const index = Array.from(geometry.index!.array)
  geometry.setIndex(index.filter((_v, i) => { const t = i - (i % 3); return [0, 1, 2].some((k) => colour[4 * index[t + k]! + 3]! > 0) }))
  return geometry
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
