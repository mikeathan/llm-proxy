import type { CityWing } from '../../../types/lab/city'

// The wings of a house (ADR-0230). Most houses of the map are no plain boxes but L, T or U shapes, and were given flat roofs, for only a box had a pitched one.
// A house with square corners is a few long boxes that run into each other, and so is its roof: each wing has its own ridge, and where two meet the valley between
// them comes by itself.

/** Corners this near to one line, in metres, are on it; a house whose sides are off the square by more than this share is none of these; so many corners at most. */
const [NEAR, OFF, MOST] = [0.9, 0.2, 14]
/** A wing narrower than this, in metres, is a porch or a chimney. */
const SLIM = 2

/** The lines on which the corners lie, near ones taken together. */
function linesOf(values: readonly number[]): number[] {
  const out: number[][] = []
  for (const v of [...values].sort((a, b) => a - b)) {
    const last = out[out.length - 1]
    if (last && v - last[0]! < NEAR) last.push(v)
    else out.push([v])
  }
  return out.map((group) => group.reduce((a, b) => a + b, 0) / group.length)
}

/** The wings of an outline, the largest first; none where its corners are not square. */
export function wingsOf(ring: readonly number[]): CityWing[] {
  const n = ring.length / 2
  if (n < 4 || n > MOST) return []
  let [long, turn] = [0, 0]
  const sides = Array.from({ length: n }, (_v, i) => {
    const [dx, dz] = [ring[(2 * i + 2) % ring.length]! - ring[2 * i]!, ring[(2 * i + 3) % ring.length]! - ring[2 * i + 1]!]
    const far = Math.hypot(dx, dz)
    if (far > long) [long, turn] = [far, Math.atan2(dz, dx)]
    return [dx, dz, far] as const
  })
  const [c, s] = [Math.cos(turn), Math.sin(turn)]
  // A short side that is askew is a bay or a mistake of the map, and is made square.
  if (sides.some(([dx, dz, far]) => far > 2 * NEAR && Math.min(Math.abs(dx * c + dz * s), Math.abs(dz * c - dx * s)) > OFF * far)) return []
  const at = Array.from({ length: n }, (_v, i) => [ring[2 * i]! * c + ring[2 * i + 1]! * s, ring[2 * i + 1]! * c - ring[2 * i]! * s] as const)
  const [us, vs] = [linesOf(at.map((p) => p[0])), linesOf(at.map((p) => p[1]))]
  const inside = (u: number, v: number) => {
    let yes = false
    for (let i = 0, j = n - 1; i < n; j = i++) { const [a, b] = [at[i]!, at[j]!]; if (a[1] > v !== b[1] > v && u < ((b[0] - a[0]) * (v - a[1])) / (b[1] - a[1]) + a[0]) yes = !yes }
    return yes
  }
  const [cols, rows] = [us.length - 1, vs.length - 1]
  const full = Array.from({ length: cols * rows }, (_v, k) => inside((us[k % cols]! + us[(k % cols) + 1]!) / 2, (vs[Math.floor(k / cols)]! + vs[Math.floor(k / cols) + 1]!) / 2))
  const left = new Set(full.flatMap((yes, k) => (yes ? [k] : [])))
  const wings: CityWing[] = []
  while (left.size && wings.length < 6) {
    let best: { a: number; b: number; e: number; f: number; own: number } | null = null
    for (let b = 0; b < rows; b++) for (let a = 0; a < cols; a++) for (let f = b; f < rows; f++) for (let e = a; e < cols; e++) {
      let [whole, own] = [true, 0]
      for (let k = b; k <= f && whole; k++) for (let i = a; i <= e && whole; i++) {
        whole = full[k * cols + i]!
        if (left.has(k * cols + i)) own += 1e6 * (us[i + 1]! - us[i]!) * (vs[k + 1]! - vs[k]!)
      }
      // That which covers most of what has no roof yet, and of those the largest: a wing runs on through the house.
      own += (us[e + 1]! - us[a]!) * (vs[f + 1]! - vs[b]!)
      if (whole && own > (best?.own ?? 1e6)) best = { a, b, e, f, own }
    }
    if (!best) break
    const { a, b, e, f } = best
    for (let k = b; k <= f; k++) for (let i = a; i <= e; i++) left.delete(k * cols + i)
    const [u0, u1, v0, v1] = [us[a]!, us[e + 1]!, vs[b]!, vs[f + 1]!]
    if (Math.min(u1 - u0, v1 - v0) < SLIM) continue
    const square: [number, number][] = [[u0, v0], [u1, v0], [u1, v1], [u0, v1]]
    // Its ridge runs the long way.
    if (v1 - v0 > u1 - u0) square.push(square.shift()!)
    wings.push({ corners: square.map(([u, v]) => [u * c - v * s, u * s + v * c]), long: Math.max(u1 - u0, v1 - v0), across: Math.min(u1 - u0, v1 - v0) })
  }
  return wings
}
