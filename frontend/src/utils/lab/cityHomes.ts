import type { CityPart, CityPlan } from '../../types/lab/city'

// Houses along the streets of a real place where its map has none (ADR-0230). The map draws every lane of a village, and often not one of its houses: streets with
// lamps and no doors on them. It does say where people live, so there, and only there, plots are laid off along the street, as a town grows: each street has its own
// kind of house and its own line of fronts, and each plot its own width.

/** The streets that people live in, by how wide they are, in metres: no yard, no main road. */
const LIVED = { least: 8, most: 13 }
/** So near to a place, in metres, so many houses of the map say that it knows those of the street: what is open there is open. */
const KNOWN = { near: 70, many: 3 }
/** Room to the side of another house, to the edge of another street and round a bend, in metres. */
const [ASIDE, KERB, END] = [1.5, 4, 7]
/** How far apart an outline and a street are looked at, in metres. */
const EACH = 3
/** Houses laid off for one place at the most. */
const MOST = 1400
/** The kinds: how wide a plot and a house are and by how much they differ, how many stand wall to wall, how deep and how high they are and how far from the street, in
 * metres, and how many in ten have a wing behind. */
const KINDS = [
  { share: 0.45, plot: [14, 7], house: [8.5, 4], row: 1, deep: [7, 2], high: [7, 1.8], front: [6, 4], wing: 4 },
  { share: 0.35, plot: [9, 2.5], house: [7, 1], row: 2, deep: [7.5, 1.5], high: [7.4, 1], front: [6, 2], wing: 3 },
  { share: 0.2, plot: [5.6, 0.8], house: [5.6, 0.8], row: 6, deep: [8, 1], high: [7.6, 0.8], front: [3.2, 1], wing: 2 },
] as const

/** The same number from 0 to 1 for the same place each time. */
const chance = (x: number, z: number, k: number) => { const v = Math.sin(x * 12.9898 + z * 78.233 + k * 37.719) * 43758.5453; return v - Math.floor(v) }

/** Round things that are found by where they lie. */
function thingsIn(cell: number) {
  const cells = new Map<string, [number, number, number][]>()
  let widest = 0
  return {
    add(x: number, z: number, r = 0) {
      widest = Math.max(widest, r)
      const key = `${Math.floor(x / cell)},${Math.floor(z / cell)}`
      const own = cells.get(key)
      if (own) own.push([x, z, r])
      else cells.set(key, [[x, z, r]])
    },
    /** How many lie within so far of a place, to their edges. */
    near(x: number, z: number, room: number) {
      let many = 0
      const far = room + widest
      for (let i = Math.floor((x - far) / cell); i <= Math.floor((x + far) / cell); i++) for (let k = Math.floor((z - far) / cell); k <= Math.floor((z + far) / cell); k++) for (const [px, pz, r] of cells.get(`${i},${k}`) ?? []) if (Math.hypot(px - x, pz - z) < room + r) many++
      return many
    },
  }
}
const inRing = (ring: readonly number[], x: number, z: number) => {
  let yes = false
  for (let i = 0, j = ring.length - 2; i < ring.length; j = i, i += 2) if (ring[i + 1]! > z !== ring[j + 1]! > z && x < ((ring[j]! - ring[i]!) * (z - ring[i + 1]!)) / (ring[j + 1]! - ring[i + 1]!) + ring[i]!) yes = !yes
  return yes
}
const within = (areas: readonly number[][][], x: number, z: number) => areas.some((rings) => rings.reduce((yes, ring) => (inRing(ring, x, z) ? !yes : yes), false))

/** `lived` is where the map says that people live. Gives the houses that are missing there. */
export function homesOf(plan: Pick<CityPlan, 'parts' | 'roads' | 'water' | 'green'>, lived: readonly number[][][]): CityPart[] {
  if (!lived.length) return []
  const out: CityPart[] = []
  const [known, taken, paved] = [thingsIn(40), thingsIn(12), thingsIn(12)]
  // By its outline at every few metres, so that a long wall is met as well.
  const stand = (ring: readonly number[]) => along([...ring, ring[0]!, ring[1]!], (x, z) => taken.add(x, z))
  for (const { rings: [ring], base } of plan.parts) if (!base) { known.add(ring![0]!, ring![1]!); stand(ring!) }
  for (const { width, line } of plan.roads) along(line, (x, z) => paved.add(x, z, width / 2))
  const free = (x: number, z: number) => within(lived, x, z) && !taken.near(x, z, ASIDE) && !paved.near(x, z, KERB) && !within(plan.water, x, z) && !within(plan.green, x, z)
  const clear = (ring: readonly number[]) => ring.every((x, i) => {
    if (i % 2) return true
    const [z, bx, bz] = [ring[i + 1]!, ring[(i + 2) % ring.length]!, ring[(i + 3) % ring.length]!]
    return free(x, z) && free((x + bx) / 2, (z + bz) / 2)
  })
  const made: number[][] = []
  for (const { width, line } of plan.roads) {
    if (width < LIVED.least || width > LIVED.most) continue
    const [sx, sz] = [Math.round(line[0]! / 40), Math.round(line[1]! / 40)]
    let pick = chance(sx, sz, 1)
    const kind = KINDS.find((k) => (pick -= k.share) < 0) ?? KINDS[0]
    const sized = ([least, more]: readonly [number, number], x: number, z: number, k: number) => least + more * chance(x, z, k)
    for (const side of [1, -1]) {
      const front = width / 2 + 2 + sized(kind.front, sx, sz, 2 + side)
      let [next, count, row]: number[] = [END, 0, kind.row]
      const long = lengthOf(line)
      while (next < long - END && out.length < MOST) {
        const [ax, az] = placeOn(line, next)
        const plot = sized(kind.plot, ax, az, 4)
        const wide = Math.min(plot, sized(kind.house, ax, az, 5))
        const [x, z, ux, uz] = placeOn(line, next + plot / 2)
        next += plot
        // After each row there is a way through to the gardens.
        if (++count % row === 0) { next += kind.row > 1 ? 3 + 4 * chance(ax, az, 6) : 0; row = Math.max(1, kind.row - Math.floor(2.9 * chance(ax, az, 7)) * (kind.row > 2 ? 1 : 0)); count = 0 }
        if (known.near(x, z, KNOWN.near) >= KNOWN.many) continue
        const [nx, nz] = [-uz * side, ux * side]
        const deep = sized(kind.deep, x, z, 8)
        // Alone a house stands a little nearer or farther, and a little askew; in a row all fronts are one.
        const back = front + (kind.row === 1 ? 2.2 * (chance(x, z, 9) - 0.5) : 0)
        const at = (u: number, v: number) => [x + ux * u + nx * (back + v), z + uz * u + nz * (back + v)]
        const [l, r] = [-wide / 2, wide / 2]
        const winged = 10 * chance(x, z, 10) < kind.wing
        const w = wide * (0.42 + 0.14 * chance(x, z, 11))
        const reach = deep + 2.5 + 2.5 * chance(x, z, 12)
        const ring = (winged
          ? chance(x, z, 13) < 0.5 ? [at(l, 0), at(r, 0), at(r, deep), at(l + w, deep), at(l + w, reach), at(l, reach)] : [at(l, 0), at(r, 0), at(r, reach), at(r - w, reach), at(r - w, deep), at(l, deep)]
          : [at(l, 0), at(r, 0), at(r, deep), at(l, deep)]).flat().map((v) => Math.round(v * 100) / 100)
        if (!clear(ring)) continue
        made.push(ring)
        out.push({ rings: [ring], base: 0, height: sized(kind.high, sx, sz, 14) + 0.5 * chance(x, z, 15), color: -1, pitched: true })
      }
      // Those of this side do not stand in each other's way, and those that come later keep off them.
      made.splice(0).forEach(stand)
    }
  }
  return out
}

const lengthOf = (line: readonly number[]) => { let long = 0; for (let i = 0; i + 3 < line.length; i += 2) long += Math.hypot(line[i + 2]! - line[i]!, line[i + 3]! - line[i + 1]!); return long }
/** Where one is so far along a line, and which way it runs there. */
function placeOn(line: readonly number[], far: number): readonly [number, number, number, number] {
  let left = far
  for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
    const long = Math.hypot(bx - ax, bz - az)
    if (long && (left <= long || i + 5 >= line.length)) { const [ux, uz] = [(bx - ax) / long, (bz - az) / long]; return [ax + ux * left, az + uz * left, ux, uz] }
    left -= long
  }
  return [line[0]!, line[1]!, 1, 0]
}
/** Calls at every few metres of a line. */
function along(line: readonly number[], act: (x: number, z: number) => void) {
  for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = [line[i]!, line[i + 1]!, line[i + 2]!, line[i + 3]!]
    const parts = Math.max(1, Math.ceil(Math.hypot(bx - ax, bz - az) / EACH))
    for (let p = 0; p <= parts; p++) act(ax + ((bx - ax) * p) / parts, az + ((bz - az) * p) / parts)
  }
}
