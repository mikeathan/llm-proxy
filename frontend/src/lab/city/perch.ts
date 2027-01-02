import { BufferAttribute, type BufferGeometry, PlaneGeometry } from 'three'
import type { CityGround, CityPlan, CitySolid } from '../../types/lab/city'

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
  return { ...plan, roads: cutTo(plan.roads, fits), parts, green: plan.green.filter((a) => all(a[0]!)), yards: (plan.yards ?? []).filter((a) => all(a[0]!)), water: plan.water.filter((a) => all(a[0]!)), ...(plan.bare ? { bare: bareWithin(plan.bare, fits) } : {}) }
}

/** What share of a town's square is under its houses, from a place in the country (0) to the middle of a great city (1). */
const COVERED = { open: 0.18, full: 0.42 }
export function densityOf({ parts, half }: Pick<CityPlan, 'parts' | 'half'>): number {
  const within = (ring: readonly number[]) => Math.abs(ring[0]!) < half && Math.abs(ring[1]!) < half
  const sum = parts.filter(({ rings, base }) => !base && within(rings[0]!)).reduce((all, { rings: [ring] }) => all + Math.abs(ring!.reduce((a, x, i, r) => (i % 2 ? a : a + x * r[(i + 3) % r.length]! - r[(i + 2) % r.length]! * r[i + 1]!), 0)) / 2, 0)
  return Math.max(0, Math.min(1, (sum / (4 * half * half) - COVERED.open) / (COVERED.full - COVERED.open)))
}

/** What the map knows of its ground, as far as `may` says. */
export function bareWithin({ walks, trails, rails, sand, rock, wild }: CityGround, may: (x: number, z: number) => boolean): CityGround {
  const all = ([ring]: readonly number[][]) => ring!.every((v, i) => i % 2 === 1 || may(v, ring![i + 1]!))
  return { walks: cutTo(walks, may), trails: cutTo(trails, may), rails: cutTo(rails, may), sand: sand.filter(all), rock: rock.filter(all), wild }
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

/** How much of the ground about a place is under houses, 0 to 1, looked at in squares so wide, in metres, and even from one to the next. */
const CROWD = 40
export function crowdOf({ parts }: CityPlan): (x: number, z: number) => number {
  const squares = new Map<string, number>()
  for (const { rings: [ring], base } of parts) {
    if (base > 0) continue
    const [xs, zs] = [0, 1].map((k) => ring!.filter((_v, i) => i % 2 === k)) as [number[], number[]]
    const mid = (v: number[]) => Math.floor(v.reduce((sum, a) => sum + a, 0) / v.length / CROWD)
    const key = `${mid(xs)},${mid(zs)}`
    squares.set(key, (squares.get(key) ?? 0) + Math.abs(xs.reduce((sum, x, i) => { const j = (i + 1) % xs.length; return sum + x * zs[j]! - xs[j]! * zs[i]! }, 0)) / 2)
  }
  const of = (i: number, k: number) => Math.min(1, (squares.get(`${i},${k}`) ?? 0) / CROWD ** 2)
  return (x, z) => {
    const [a, b] = [x / CROWD - 0.5, z / CROWD - 0.5]
    const [i, k] = [Math.floor(a), Math.floor(b)]
    const [u, v] = [a - i, b - k]
    return (of(i, k) * (1 - u) + of(i + 1, k) * u) * (1 - v) + (of(i, k + 1) * (1 - u) + of(i + 1, k + 1) * u) * v
  }
}

/** Where a street goes over from where it may be to where it may not is found in so many halvings. */
const HALVINGS = 12
/** The streets where they may be: each in as many pieces as that leaves of it, and each up to where it ends. */
export function cutTo(roads: CityPlan['roads'], may: (x: number, z: number) => boolean): CityPlan['roads'] {
  return roads.flatMap(({ width, line }) => {
    const runs: number[][] = [[]]
    for (let i = 0; i < line.length; i += 2) {
      const [x, z] = [line[i]!, line[i + 1]!]
      const here = may(x, z)
      if (i > 0) {
        const [px, pz] = [line[i - 2]!, line[i - 1]!]
        if (may(px, pz) !== here) {
          let [good, bad] = here ? [1, 0] : [0, 1]
          for (let k = 0; k < HALVINGS; k++) { const t = (good + bad) / 2; if (may(px + (x - px) * t, pz + (z - pz) * t)) good = t; else bad = t }
          if (good > 0 && good < 1) runs[runs.length - 1]!.push(px + (x - px) * good, pz + (z - pz) * good)
        }
      }
      if (here) runs[runs.length - 1]!.push(x, z)
      else runs.push([])
    }
    return runs.filter((run) => run.length > 2).map((run) => ({ width, line: run }))
  })
}
