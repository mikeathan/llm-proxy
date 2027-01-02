import { Color, Matrix4, Quaternion, Vector3 } from 'three'
import type { CityPlan, CityRoad } from '../../types/lab/city'
import type { LabPlant } from '../../types/lab/land'
import { CLIMATES } from '../land/climates'
import { growingIn } from './homes/climate'
import { shapesOf } from '../land/shapes'
import { CHARRED, GONE, WHOLE } from '../land/stand/states'
import { standsOf } from '../land/stands'
import { chance, gridOf, insideRing } from './shapes'

// The trees of a city (ADR-0192), in its parks and along the wide streets.

const MOST_TREES = 2200
const UP = new Vector3(0, 1, 0)
/** How high a tree of a street is, in metres; how many are drawn with their near shape; and their colours. */
const TREE = 10
const NEAR_TREES = 90
/** How far from the edge of a road a trunk stands at least, in metres. */
const ROOM_FOR_A_TRUNK = 0.5
/** How far beside a street its trees stand, in metres: by the kerb, so that people pass between them and the walls (street/folk.ts). */
const BY_THE_KERB = 0.7
/** How wide a crown is, from its trunk, against the height of its tree; how much of it may touch a wall, in metres; how near a wall a trunk stands at the
 * nearest; and the smallest tree that is planted, against the usual one. */
const [CROWN, BRUSHES, OFF_A_WALL, SAPLING] = [0.34, 0.5, 1, 0.3]
/** How thick a trunk is from its middle, against the height of its tree, and the most room that is asked for beside one, in metres. */
const [TRUNK, WALKER] = [0.02, 2.5]
const LEAVES = ['#4f6638', '#5d7345', '#435834', '#6b7a49']

/** Whether a place is on a road: a tree beside one street may else stand on the one that crosses it. */
function pavedOf(roads: readonly CityRoad[]) {
  const near = gridOf<[number, number, number, number, number]>(80)
  for (const { width, line } of roads) for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const half = width / 2 + ROOM_FOR_A_TRUNK
    near.add([ax, az, bx, bz, half], [Math.min(ax, bx) - half, Math.min(az, bz) - half, Math.max(ax, bx) + half, Math.max(az, bz) + half])
  }
  return (x: number, z: number) => near.at(x, z).some(([ax, az, bx, bz, half]) => {
    const [dx, dz] = [bx - ax, bz - az]
    const along = Math.max(0, Math.min(1, ((x - ax) * dx + (z - az) * dz) / (dx * dx + dz * dz || 1)))
    return Math.hypot(x - ax - dx * along, z - az - dz * along) < half
  })
}

/** How far from a place the nearest wall is, up to `most`, told by looking round it ever farther out. */
function roomAt(x: number, z: number, most: number, taken: (x: number, z: number) => boolean): number {
  for (let far = OFF_A_WALL; far < most; far += 0.6) for (let k = 0; k < 8; k++) if (taken(x + far * Math.cos(k * Math.PI / 4), z + far * Math.sin(k * Math.PI / 4))) return far - 0.3
  return most
}

/** How far out trees stand one by one, in halves of the city. */
const REACH = 1.3
/** `paths`: the ways through its parks, which stay clear as its streets do. `rise`: how high the ground lies. */
export function treesOf(plan: CityPlan, taken: (x: number, z: number) => boolean, random: () => number, paths: readonly CityRoad[] = [], rise: (x: number, z: number) => number = () => 0) {
  const at: [number, number, number][] = []
  const near = (x: number, z: number) => Math.hypot(x, z) < plan.half * REACH
  const wet = gridOf<number[]>(80)
  for (const [outline] of plan.water) if (outline) wet.add(outline, outline)
  const paved = pavedOf([...plan.roads, ...paths])
  const free = (x: number, z: number) => near(x, z) && !taken(x, z) && !paved(x, z) && !wet.at(x, z).some((ring) => insideRing(ring, x, z))
  // A wood is in the green as well, and is planted again far closer.
  const areas = [...plan.green.map((a) => [a, 160] as const), ...(plan.yards ?? []).map((a) => [a, 190] as const), ...(plan.woods ?? []).map((a) => [a, 45] as const)]
  for (const [area, apart] of areas) {
    const ring = area[0]
    if (!ring) continue
    const [xs, zs] = [ring.filter((_v, i) => i % 2 === 0), ring.filter((_v, i) => i % 2 === 1)]
    // Only the part of a large park that is near is planted.
    const side = (list: number[]) => [Math.max(-plan.half * REACH, Math.min(...list)), Math.min(plan.half * REACH, Math.max(...list))] as const
    const [[x0, x1], [z0, z1]] = [side(xs), side(zs)]
    if (x1 <= x0 || z1 <= z0) continue
    for (let k = 0; k < Math.min(500, ((x1 - x0) * (z1 - z0)) / apart); k++) {
      const [x, z] = [x0 + (x1 - x0) * random(), z0 + (z1 - z0) * random()]
      if (insideRing(ring, x, z) && free(x, z)) at.push([x, z, 0.7 + 0.9 * random()])
    }
  }
  for (const { width, line } of plan.roads) {
    if (width < 11) continue
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
      const long = Math.hypot(bx - ax, bz - az)
      for (let t = 9; t < long; t += 13) for (const s of [-1, 1]) {
        if (random() > 0.62) continue
        const off = (width / 2 + BY_THE_KERB) * s
        const [x, z] = [ax + ((bx - ax) * t - (bz - az) * off) / long, az + ((bz - az) * t + (bx - ax) * off) / long]
        if (free(x, z)) at.push([x, z, 0.5 + 0.4 * random()])
      }
    }
  }
  while (at.length > MOST_TREES) at[Math.floor(random() * at.length)] = at.pop()!
  // The trees of the land (lab/land), one by one where a park or a street has them.
  const stands = standsOf<LabPlant>(plan.half * 2)
  const trunks = gridOf<{ x: number; z: number; r: number }>(8)
  // By its place and not by the next number, so that the trees of a temperate city stand as they always did.
  const slim = CLIMATES[plan.climate ?? 'meadow'].slim ?? 1
  const growing = growingIn(plan.climate ?? 'meadow', LEAVES)
  const kindAt = (x: number, z: number) => { let pick = chance(x, z, 3); return Math.max(0, growing.findIndex(([, share]) => (pick -= share) < 0)) }
  const kinds = growing.map(([kind], i) => stands.add(kind, shapesOf(kind), at.reduce((n, [x, z]) => n + Number(kindAt(x, z) === i), 0), NEAR_TREES))
  const [m, q, color] = [new Matrix4(), new Quaternion(), new Color()]
  for (const [x, z, k] of at) {
    // Its crown has room beside the walls, or it is a smaller tree; where there is none for any, none is planted.
    const asked = TREE * k * (0.85 + 0.3 * random())
    const room = roomAt(x, z, asked * CROWN, taken)
    const high = Math.min(asked, (room + BRUSHES) / CROWN)
    if (room < OFF_A_WALL || high < TREE * SAPLING) continue
    trunks.add({ x, z, r: high * TRUNK }, [x - WALKER, z - WALKER, x + WALKER, z + WALKER])
    const kind = kindAt(x, z)
    const wide = growing[kind]![0] === 'conifer' ? high * slim : high
    m.compose(new Vector3(x, rise(x, z), z), q.setFromAxisAngle(UP, random() * 6.3), new Vector3(wide * (0.8 + 0.3 * random()), high, wide * (0.8 + 0.3 * random())))
    const colours = growing[kind]![2]
    stands.put(kinds[kind]!, m, color.set(colours[Math.floor(random() * colours.length)]!).offsetHSL((random() - 0.5) * 0.04, (random() - 0.5) * 0.1, (random() - 0.5) * 0.06))
  }
  return {
    stands,
    /** Whether a trunk stands within so far of a place, `room` no more than a few metres. */
    trunk: (x: number, z: number, room: number) => trunks.at(x, z).some((t) => Math.hypot(t.x - x, t.z - z) < t.r + Math.min(room, WALKER)),
    roots: stands.roots(() => 'tree', TRUNK),
    /** Burns the crowns, and with `whole` takes the trunks as well. */
    strike(struck: (x: number, z: number) => boolean, whole = false) { stands.mark((_kind, x, z) => (struck(x, z) ? (whole ? GONE : CHARRED) : WHOLE)) },
    reset: stands.reset,
  }
}
