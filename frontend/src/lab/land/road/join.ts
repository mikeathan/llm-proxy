import type { LabRoadPoint as Point } from '../../../types/lab/land'

// Where roads meet or run so close that one lies over the other, they are one road there and have one height (ADR-0195). Each was built on the ground under itself, and on
// a slope two of them a few metres apart stood metres over each other: the lower was buried, or ended at a wall.

/** What is lifted comes down again along its way over at least so many places, and no steeper than this, in metres a metre. */
const [EASES, GRADE] = [10, 0.1]
/** No road is lifted by more than this, in metres: of three on a slope each lifted the next, and the highest stood on a wall as tall as a tower. */
const LIFTS = 4
/** Lifting one may put it over the next: it is gone over so often at most, and a difference smaller than this is left, in metres. */
const [ROUNDS, LEAST] = [12, 0.02]
/** Places of one road that are fewer steps apart than this times the width of a road are its own way and no second road. */
const OWN_WAY = 2.5

/** Brings places of roads that lie over each other to the height of the highest. `wide` is how wide a road is. */
export function join(roads: readonly Point[][], wide: number, metre: number) {
  const squares = new Map<string, [road: number, at: number][]>()
  const squareOf = (v: number) => Math.floor(v / wide)
  roads.forEach((points, r) => points.forEach((p, i) => {
    if (p.on !== 'land') return
    const key = `${squareOf(p.x)}/${squareOf(p.z)}`
    const own = squares.get(key)
    if (own) own.push([r, i])
    else squares.set(key, [[r, i]])
  }))
  // How long the way is up to each place, by which a road that comes back to itself is told from one that only goes on.
  const ways = roads.map((points) => { let sum = 0; return points.map((p, i) => (sum += i ? Math.hypot(p.x - points[i - 1]!.x, p.z - points[i - 1]!.z) : 0)) })
  const first = roads.map((points) => points.map((p) => p.y))
  const need = roads.map((points) => new Float64Array(points.length))

  /** The places of roads that lie over this one, each with the part of its height there that comes of its leaning to the side. */
  function over(r: number, i: number): (readonly [Point, number])[] {
    const p = roads[r]![i]!
    const out: (readonly [Point, number])[] = []
    for (let a = -1; a <= 1; a++) for (let b = -1; b <= 1; b++) {
      for (const [r2, j] of squares.get(`${squareOf(p.x) + a}/${squareOf(p.z) + b}`) ?? []) {
        if (r2 === r && Math.abs(ways[r]![i]! - ways[r]![j]!) < OWN_WAY * wide) continue
        const q = roads[r2]![j]!
        const [dx, dz] = [p.x - q.x, p.z - q.z]
        if (dx * dx + dz * dz >= wide * wide) continue
        const [from, to] = [roads[r2]![Math.max(0, j - 1)]!, roads[r2]![Math.min(roads[r2]!.length - 1, j + 1)]!]
        const long = Math.hypot(to.x - from.x, to.z - from.z) || 1
        const [along, side] = [(dx * (to.x - from.x) + dz * (to.z - from.z)) / long, (-dx * (to.z - from.z) + dz * (to.x - from.x)) / long]
        // Of each road only the place right beside this one counts, or every road would climb as the other one does.
        if (Math.abs(along) <= wide / 4) out.push([q, q.leans * side])
      }
    }
    return out
  }
  const meets = roads.flatMap((points, r) => points.flatMap((p, i) => {
    const others = p.on === 'land' ? over(r, i) : []
    return others.length ? [[r, i, others] as const] : []
  }))
  for (let round = 0; round < ROUNDS; round++) {
    const lifted = new Set<number>()
    for (const [r, i, others] of meets) {
      const goal = Math.min(first[r]![i]! + LIFTS * metre, Math.max(...others.map(([q, leans]) => q.y + leans)))
      if (goal <= roads[r]![i]!.y + LEAST * metre) continue
      need[r]![i] = goal - first[r]![i]!
      lifted.add(r)
    }
    if (!lifted.size) return
    for (const r of lifted) ease(roads[r]!, first[r]!, need[r]!, ways[r]!, metre)
  }
}

/** Lifts a road by what its places need, and the places around them by less and less. */
function ease(points: Point[], first: readonly number[], need: Float64Array, ways: readonly number[], metre: number) {
  const step = ways[ways.length - 1]! / Math.max(1, ways.length - 1)
  need.forEach((by, i) => {
    if (!by) return
    const reach = Math.max(EASES * step, by / GRADE, metre)
    for (const way of [1, -1]) for (let k = way === 1 ? i : i - 1; points[k]; k += way) {
      const left = 1 - Math.abs(ways[k]! - ways[i]!) / reach
      if (left <= 0) break
      const p = points[k]!
      if (p.on === 'land') p.y = Math.max(p.y, first[k]! + by * left)
    }
  })
}
