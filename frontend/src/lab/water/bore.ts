// The front of a flood (ADR-0210). The shallow water rules give a soft ramp there, a few cells long, and a flood that runs over land looks a flat sheet. Real
// water breaks at its front into a heap that tumbles: so where deep water runs onto much shallower ground the surface is heaped, broken and made white.

/** How much shallower, as a share of its own depth, the water this many cells ahead has to be for a front to begin, and to be a whole one. */
const [AHEAD, BEGINS, WHOLE] = [3, 0.3, 0.8]
/** A front runs at least at this share of the speed of its own waves, and is a whole one at this: a ratio, for it to be the same on every grid and scale. */
const [SLOW, FAST] = [0.15, 0.7]
/** How many films deep water has to be to have a front to speak of. */
const DEEP = 8
/** How high the heap stands, as a share of its depth and at most of a cell; and how much flooding water is broken all over. */
const [HEAP, CHURN] = [0.45, 0.16]

interface Flood { n: number; cell: number; film: number; depth: Float32Array; rest: Float32Array; runs: Float32Array; gravity: number }

/** How much of a breaking front stands at a cell, 0 to 1. */
export function boreAt({ n, film, depth, rest, runs, gravity }: Flood, i: number): number {
  const d = depth[i]!
  if (d < DEEP * film) return 0
  const [u, v] = [runs[2 * i]!, runs[2 * i + 1]!]
  const speed = Math.sqrt(u * u + v * v)
  const pace = speed / Math.sqrt(gravity * d)
  if (pace < SLOW) return 0
  const x = Math.round((i % n) + (u / speed) * AHEAD)
  const z = Math.round(Math.floor(i / n) + (v / speed) * AHEAD)
  if (x < 0 || z < 0 || x >= n || z >= n) return 0
  const j = z * n + x
  // By what stands above the still water: a floor that only falls away is no front.
  const drop = (d - rest[i]! - (depth[j]! - rest[j]!)) / d
  const step = Math.max(0, Math.min(1, (drop - BEGINS) / (WHOLE - BEGINS)))
  return step * Math.min(1, pace / FAST)
}

/** Heaps and breaks the surface of a flood: `tops` is that surface, made anew each picture, and `foam` what it carries. */
export function churn(water: Flood & { tops: Float32Array; foam: Float32Array }, time: number) {
  const { n, cell, film, depth, rest, runs, gravity, tops, foam } = water
  for (let i = 0; i < depth.length; i++) {
    const d = depth[i]!
    if (d < DEEP * film) continue
    const front = boreAt(water, i)
    // Over ground that is dry at rest, all that runs hard is broken water.
    const flooding = rest[i]! > 0 ? 0 : Math.min(1, Math.sqrt((runs[2 * i]! ** 2 + runs[2 * i + 1]! ** 2) / (gravity * d)) / FAST)
    if (!front && !flooding) continue
    const [x, z] = [i % n, (i - (i % n)) / n]
    // Heaps that tumble: two sets that cross, so no rows are seen.
    const lumps = Math.sin(x * 1.9 + z * 0.7 + time * 9) * Math.sin(z * 2.3 - x * 0.9 - time * 7)
    const size = Math.min(d, cell * 2)
    tops[i]! += size * (front * HEAP * (1 + 0.6 * lumps) + flooding * CHURN * lumps)
    if (front) foam[i] = Math.max(foam[i]!, 0.85 * front)
  }
}
