import { describe, expect, it } from 'vitest'
import { depressions, drainage } from '../../../lab/sky/hollows'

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

describe('where rain runs on its way off a land', () => {
  it('gathers down a fold into a stream that goes downhill', () => {
    // A slope towards +x with a fold along its middle row.
    const n = 17
    const { flow, ways } = drainage(n, grid(n, (x, z) => (n - x) + Math.abs(z - 8)))
    const at = (x: number, z: number) => z * n + x
    expect(flow[at(14, 8)]!).toBeGreaterThan(flow[at(4, 8)]!)
    expect(flow[at(14, 8)]!).toBeGreaterThan(5 * flow[at(14, 2)]!)
    expect(ways[2 * at(8, 8)]).toBeCloseTo(1)
    // Beside the fold it runs into it.
    expect(ways[2 * at(8, 4) + 1]!).toBeGreaterThan(0)
  })
  it('leaves a hollow by its lowest rim', () => {
    const { flow } = drainage(9, grid(9, (x, z) => (z === 4 && x === 7 ? 1 : Math.min(3, Math.max(Math.abs(x - 4), Math.abs(z - 4))))))
    expect(flow[4 * 9 + 7]!).toBeGreaterThan(20)
  })
})
