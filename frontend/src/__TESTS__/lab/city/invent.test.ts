import { describe, expect, it } from 'vitest'
import { invent } from '../../../lab/city/invent'
import type { CityStyle } from '../../../types/lab/city'

/** How far a place is inside the nearest street, in metres; below 0 beside all of them. */
function inStreet(roads: ReturnType<typeof invent>['roads'], x: number, z: number): number {
  let most = -Infinity
  for (const { width, line } of roads) for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const [dx, dz] = [bx - ax, bz - az]
    const t = Math.max(0, Math.min(1, ((x - ax) * dx + (z - az) * dz) / (dx * dx + dz * dz || 1)))
    most = Math.max(most, width / 2 - Math.hypot(x - ax - dx * t, z - az - dz * t))
  }
  return most
}

describe('a city nobody built', () => {
  it.each<[CityStyle, number]>([['modern', 1], ['old', 1], ['old', 2], ['old', 3], ['low', 1]])('has no house of a %s town in a street, however its streets lean and bend (seed %i)', (style, seed) => {
    const plan = invent({ style, seed, park: 0.07, river: false, width: 300 })
    let worst = -Infinity
    for (const { rings: [ring], base } of plan.parts) {
      if (base > 0) continue
      for (let i = 0; i < 8; i += 2) for (const t of [0, 0.5]) worst = Math.max(worst, inStreet(plan.roads, ring![i]! + (ring![(i + 2) % 8]! - ring![i]!) * t, ring![i + 1]! + (ring![(i + 3) % 8]! - ring![i + 1]!) * t))
    }
    expect(plan.parts.length).toBeGreaterThan(80)
    // The pavement is three metres wide.
    expect(worst).toBeLessThan(-2.5)
  })
})
