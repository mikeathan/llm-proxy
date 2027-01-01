import { between, churnedIn } from './surf'

// The front of a flood (ADR-0210). The shallow water rules give a soft ramp there, a few cells long, and a flood that runs over land looks a flat sheet. Real
// water breaks at its front into a heap that tumbles: so where deep water runs onto much shallower ground the surface is heaped, broken and made white.

/** How much shallower, as a share of its own depth, the water this many cells ahead has to be for a front to begin, and to be a whole one. */
const [AHEAD, BEGINS, WHOLE] = [3, 0.3, 0.8]
/** A front runs at least at this share of the speed of its own waves, and is a whole one at this: a ratio, for it to be the same on every grid and scale. */
const [SLOW, FAST] = [0.15, 0.7]
/** How many films deep water has to be to have a front to speak of. */
const DEEP = 8
/** How high the heap stands, as a share of what stands above the still water and at most of two cells: by the whole depth, a wave at a steep shore was heaped up by the sea under it. */
const HEAP = 0.45
/** How white a whole front is. */
const WHITE = 0.85

interface Flood { n: number; cell: number; film: number; depth: Float32Array; rest: Float32Array; runs: Float32Array; gravity: number }

/** How much of a breaking front stands at a cell, 0 to 1. */
export function boreAt({ n, film, depth, rest, runs, gravity }: Flood, i: number): number {
  const d = depth[i]!
  if (d < DEEP * film) return 0
  const [u, v] = [runs[2 * i]!, runs[2 * i + 1]!]
  const speed = Math.sqrt(u * u + v * v)
  const pace = speed / Math.sqrt(gravity * d)
  if (pace < SLOW) return 0
  const x = (i % n) + (u / speed) * AHEAD
  const z = Math.floor(i / n) + (v / speed) * AHEAD
  if (x < 0 || z < 0 || x > n - 1 || z > n - 1) return 0
  // By what stands above the still water: a floor that only falls away is no front. Between the cells, or the heap jumps as the flow turns a little.
  const drop = (d - rest[i]! - (between(depth, n, x, z) - between(rest, n, x, z))) / d
  const step = Math.max(0, Math.min(1, (drop - BEGINS) / (WHOLE - BEGINS)))
  return step * Math.min(1, pace / FAST)
}

/** Heaps the surface of a flood at its front and makes it white: `tops` is that surface, made anew each picture, and `foam` what it carries, which goes
 * as much of the way to white as it can in the `dt` of this picture; `made` is how white it is being made. The heap goes with the front
 * and has no movement of its own: lumps that rose and sank by the clock made all the water on land bob up and down by metres, where the flow itself only ran. How
 * rough running water is, is drawn in its light alone, which goes along with it (effects.ts). */
export function churn(water: Flood & { tops: Float32Array; foam: Float32Array; made?: Float32Array; dt?: number }) {
  const { cell, film, depth, rest, tops, foam, made, gravity, dt = Infinity } = water
  for (let i = 0; i < depth.length; i++) {
    const d = depth[i]!
    if (d < DEEP * film) continue
    const front = boreAt(water, i)
    if (!front) continue
    tops[i]! += Math.max(0, Math.min(d - rest[i]!, cell * 2)) * front * HEAP
    const white = WHITE * front
    foam[i]! += Math.max(0, white - foam[i]!) * churnedIn(dt, cell, Math.sqrt(gravity * d))
    if (made) made[i] = Math.max(made[i]!, white)
  }
}
