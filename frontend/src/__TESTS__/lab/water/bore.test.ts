import { describe, expect, it } from 'vitest'
import { boreAt, churn } from '../../../lab/water/bore'

const n = 16
/** Water that runs along x, `deep` behind the column `front` and `ahead` beyond it, on a floor that is dry at rest. */
const flood = ({ front = 8, deep = 1.5, ahead = 0, speed = 4 } = {}) => {
  const depth = new Float32Array(n * n).map((_v, i) => (i % n < front ? deep : ahead))
  const runs = new Float32Array(n * n * 2).map((_v, i) => (i % 2 ? 0 : speed))
  return { n, cell: 1, gravity: 9.8, film: 0.02, depth, rest: new Float32Array(n * n), runs }
}
const at = (x: number) => 8 * n + x

describe('the front of a flood', () => {
  it('is where deep water runs onto much shallower ground', () => {
    expect(boreAt(flood(), at(7))).toBeGreaterThan(0.3)
  })
  it('is not the body of the flood behind it, nor the dry ground before it', () => {
    expect(boreAt(flood(), at(2))).toBe(0)
    expect(boreAt(flood(), at(9))).toBe(0)
  })
  it('is not water that stands, a low ripple, or water that runs away from the step', () => {
    for (const calm of [{ speed: 0 }, { ahead: 1.4 }, { speed: -4 }]) expect(boreAt(flood(calm), at(7))).toBe(0)
  })
  it('heaps and breaks the surface there, and leaves calm water as it was', () => {
    const tops = new Float32Array(n * n).fill(1)
    const foam = new Float32Array(n * n)
    churn({ ...flood(), tops, foam })
    expect(foam[at(7)]).toBeGreaterThan(0.3)
    expect(Math.abs(tops[at(7)]! - 1)).toBeGreaterThan(0.05)
    const still = new Float32Array(n * n).fill(1)
    churn({ ...flood({ speed: 0 }), tops: still, foam })
    expect(still.every((top) => top === 1)).toBe(true)
  })
  it('leaves the flood behind its front as level as it is: nothing stands there and bobs', () => {
    const tops = new Float32Array(n * n).fill(1)
    churn({ ...flood(), tops, foam: new Float32Array(n * n) })
    for (const x of [1, 2, 3]) expect(tops[at(x)]).toBe(1)
  })
  it('swells and sinks once as a front goes by, and does not jump from cell to cell', () => {
    // The step moves over the grid a tenth of a cell at a time, spread over two cells as the rules of the water give it.
    const heights = Array.from({ length: 80 }, (_v, k) => {
      const front = 3 + k / 10
      const water = flood()
      water.depth.forEach((_d, i) => { water.depth[i] = 1.5 * Math.max(0, Math.min(1, (front + 1 - (i % n)) / 2)) })
      const tops = new Float32Array(n * n)
      churn({ ...water, tops, foam: new Float32Array(n * n) })
      return tops[at(7)]!
    })
    const steps = heights.slice(1).map((h, k) => h - heights[k]!)
    expect(Math.max(...heights)).toBeGreaterThan(0.1)
    expect(Math.max(...steps.map(Math.abs))).toBeLessThan(0.25 * Math.max(...heights))
    const turns = steps.filter((s) => Math.abs(s) > 1e-3).map(Math.sign).filter((s, k, all) => k > 0 && s !== all[k - 1])
    expect(turns.length).toBeLessThanOrEqual(1)
  })
})
