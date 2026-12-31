import type { Vector3 } from 'three'

// How much of the sun gets through a cloud of puffs to each of them. Lit each by itself, a cloud had no bright side and no dark one: a column of ash was one flat
// dark shape. As games do it, what lies in the cloud is counted in slices across the way of the light, from the sun inwards, and a puff has what the slices before
// its own let through. It goes by the size of the cloud, so that a campfire and a volcano are shaded alike.

/** The slices and the squares of each: a cloud is seldom more than a few hundred puffs, and finer than this they would be single ones. */
const [ACROSS, SLICES] = [24, 16]
/** How much light a slice full of thick puffs takes away. */
const TAKES = 0.8
/** Light is thrown on from grain to grain: so much of it goes so much farther in than what comes straight. */
const [SCATTERED, FARTHER] = [0.45, 0.12]
/** A puff takes on what it is given over a few looks: it goes from square to square, and would flicker. */
const SETTLES = 0.35

/** `at` and `wide` are the places and widths of the puffs, `dense` how thick each is, 0 to 1, and `order` those that are there. `light` is written for each. */
export function selfShade(most: number) {
  const taken = new Float32Array(ACROSS * ACROSS * SLICES)
  const cell = new Int32Array(most)
  return (order: readonly number[], at: Float32Array, wide: (i: number) => number, dense: (i: number) => number, sun: Vector3, light: Float32Array) => {
    if (!order.length) return
    const long = Math.hypot(sun.x, sun.y, sun.z) || 1
    const [lx, ly, lz] = [sun.x / long, sun.y / long, sun.z / long]
    // Two ways across the light.
    const flat = Math.hypot(lx, lz)
    const [ux, uz] = flat > 1e-3 ? [-lz / flat, lx / flat] : [1, 0]
    const [vx, vy, vz] = [ly * uz, lz * ux - lx * uz, -ly * ux]
    let [u0, u1, v0, v1, w0, w1, sum] = [Infinity, -Infinity, Infinity, -Infinity, Infinity, -Infinity, 0]
    for (const i of order) {
      const [x, y, z] = [at[3 * i]!, at[3 * i + 1]!, at[3 * i + 2]!]
      const [u, v, w] = [x * ux + z * uz, x * vx + y * vy + z * vz, x * lx + y * ly + z * lz]
      if (u < u0) u0 = u
      if (u > u1) u1 = u
      if (v < v0) v0 = v
      if (v > v1) v1 = v
      if (w < w0) w0 = w
      if (w > w1) w1 = w
      sum += wide(i)
    }
    // No finer than half a puff.
    const least = Math.max(1e-6, (sum / order.length) * 0.5)
    const square = Math.max(least, (u1 - u0) / (ACROSS - 1), (v1 - v0) / (ACROSS - 1))
    const thick = Math.max(least, (w1 - w0) / (SLICES - 1))
    taken.fill(0)
    for (const i of order) {
      const [x, y, z] = [at[3 * i]!, at[3 * i + 1]!, at[3 * i + 2]!]
      const [a, b] = [Math.round((x * ux + z * uz - u0) / square), Math.round((x * vx + y * vy + z * vz - v0) / square)]
      const s = Math.round((w1 - (x * lx + y * ly + z * lz)) / thick)
      const c = (cell[i] = (s * ACROSS + b) * ACROSS + a)
      const covers = Math.min(1, (0.6 * wide(i) ** 2) / square ** 2)
      taken[c]! += TAKES * covers * dense(i)
    }
    // What the slices before have taken is added up from the sun inwards.
    const layer = ACROSS * ACROSS
    for (let c = layer; c < taken.length; c++) taken[c]! += taken[c - layer]!
    for (const i of order) {
      const c = cell[i]!
      const before = c < layer ? 0 : taken[c - layer]!
      const through = (1 - SCATTERED) * Math.exp(-before) + SCATTERED * Math.exp(-before * FARTHER)
      // Not a number: it has just been made.
      light[i] = light[i]! >= 0 ? light[i]! + (through - light[i]!) * SETTLES : through
    }
  }
}
