import { describe, expect, it } from 'vitest'
import { breakingAt } from '../../../lab/water/frontSpray'

const field = (over: Partial<{ foam: number; depth: number; speed: number; still: number; ahead: number }> = {}) => {
  const n = 8
  const { foam = 0.6, depth = 2, speed = 5, still = 1, ahead = depth } = over
  return { n, cell: 1, rest: new Float32Array(n * n).fill(still), gravity: 9.8, film: 0.1, foam: new Float32Array(n * n).fill(foam), depth: new Float32Array(n * n).map((_v, i) => (i % n > 4 ? ahead : depth)), runs: new Float32Array(n * n * 2).map((_v, i) => (i % 2 ? 0 : speed)) }
}

describe('where water throws spray', () => {
  it('does so where it is white, deep and fast', () => {
    expect(breakingAt(field(), 27)).toBeGreaterThan(0)
  })
  it('does not where it is calm, a thin film or slow', () => {
    for (const calm of [{ foam: 0 }, { depth: 0.1 }, { speed: 0.1 }]) expect(breakingAt(field(calm), 27)).toBe(0)
  })
  it('is over land the front of a flood alone, and not all of it that runs', () => {
    expect(breakingAt(field({ still: 0 }), 27)).toBe(0)
    expect(breakingAt(field({ still: 0, ahead: 0 }), 27)).toBeGreaterThan(0)
  })
})
