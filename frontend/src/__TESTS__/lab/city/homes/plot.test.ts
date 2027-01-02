import { describe, expect, it } from 'vitest'
import { invent } from '../../../../lab/city/invent'
import { wingsOf } from '../../../../lab/city/homes/wings'
import { luck, plotOf } from '../../../../lab/city/homes/plot'

describe('the plots of a made-up suburb', () => {
  it('keep house, garage and drive on their own ground', () => {
    for (let n = 0; n < 200; n++) {
      const wide = 14 + (n % 8)
      const { house, garage, drive } = plotOf(wide, 9, (k) => luck(n, 3, k))
      for (const [u, v] of [...house, ...(garage ?? [])]) { expect(u).toBeGreaterThan(0.5); expect(u).toBeLessThan(wide - 0.5); expect(v).toBeGreaterThan(4) }
      if (garage) expect(garage[0]![0]).toBeGreaterThan(Math.max(...house.map(([u]) => u)))
      expect(drive[1]![1]).toBeGreaterThan(4)
    }
  })
  const plan = invent({ style: 'low', park: 0.07, river: false, seed: 5, tallest: undefined })
  it('are no two alike, with wings and garages', () => {
    expect(new Set(plan.parts.map((p) => p.rings[0]!.length))).toEqual(new Set([8, 12]))
    expect(plan.parts.some((p) => !p.pitched)).toBe(true)
    // Each wing has its roof.
    expect(plan.parts.filter((p) => p.pitched && !wingsOf(p.rings[0]!).length)).toEqual([])
    expect(plan.bare!.walks.length).toBeGreaterThan(300)
  })
  it('lie along streets of which some end, where an old town is a whole net', () => {
    const long = plan.roads.map(({ line }) => line.length / 2)
    expect(long.filter((n) => n < 12).length).toBeGreaterThan(10)
    expect(invent({ style: 'old', park: 0.07, river: false, seed: 5, tallest: undefined }).bare).toBeUndefined()
  })
})
