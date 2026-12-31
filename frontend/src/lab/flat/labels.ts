import type { LabSpot } from '../../types/lab/flat'

// Where the words beside a place go so that they cover no others: the nearest of some places round it that is free and in the picture.

const GAP = 7
const ROUNDS = 6
const WAYS = [[1, 0], [1, -1], [1, 1], [-1, 0], [-1, -1], [-1, 1], [0, -1], [0, 1]] as const

export const meets = (a: LabSpot, b: LabSpot) => a.x < b.x + b.width && b.x < a.x + a.width && a.y < b.y + b.height && b.y < a.y + a.height

/** The upper left corner for words of this size at a place; the least bad one where nothing is free. */
export function spotFor(at: { x: number; y: number }, size: { width: number; height: number }, taken: readonly LabSpot[], within: LabSpot): LabSpot & { far: boolean } {
  let best: (LabSpot & { far: boolean }) | null = null
  let least = Infinity
  for (let round = 0; round < ROUNDS; round++) {
    const off = GAP + round * size.height
    for (const [a, b] of WAYS) {
      const x = at.x + a * off - (a < 0 ? size.width : a ? 0 : size.width / 2)
      const y = at.y + b * off - (b < 0 ? size.height : b ? 0 : size.height / 2)
      const spot = { x: Math.max(within.x, Math.min(within.x + within.width - size.width, x)), y: Math.max(within.y, Math.min(within.y + within.height - size.height, y)), ...size, far: round > 0 }
      const pushed = Math.hypot(spot.x - x, spot.y - y)
      const bad = taken.filter((t) => meets(spot, t)).length * 1000 + pushed + round
      if (bad >= least) continue
      least = bad
      best = spot
    }
    if (least < 1000) break
  }
  return best!
}
