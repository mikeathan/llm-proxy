import { describe, expect, it } from 'vitest'
import { depressions } from '../../../lab/sky/hollows'

const grid = (n: number, h: (x: number, z: number) => number) => Float32Array.from({ length: n * n }, (_v, i) => h(i % n, Math.floor(i / n)))

describe('where rain stands on a land', () => {
  it('fills a hollow to its rim and leaves a slope and a flat dry', () => {
    const bowl = depressions(9, grid(9, (x, z) => Math.min(3, Math.max(Math.abs(x - 4), Math.abs(z - 4)))))
    expect(bowl[4 * 9 + 4]).toBeCloseTo(3)
    expect(bowl[0]).toBe(0)
    for (const h of [(x: number) => x, () => 2]) expect(Math.max(...depressions(9, grid(9, h)))).toBe(0)
  })
  it('lets a hollow that is open on one side run out', () => {
    const open = depressions(9, grid(9, (x, z) => (z === 4 && x >= 4 ? 0 : Math.min(3, Math.max(Math.abs(x - 4), Math.abs(z - 4))))))
    expect(open[4 * 9 + 4]).toBe(0)
  })
})
