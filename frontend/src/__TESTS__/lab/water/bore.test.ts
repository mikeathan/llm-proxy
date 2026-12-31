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
    churn({ ...flood(), tops, foam }, 2)
    expect(foam[at(7)]).toBeGreaterThan(0.3)
    expect(Math.abs(tops[at(7)]! - 1)).toBeGreaterThan(0.05)
    const still = new Float32Array(n * n).fill(1)
    churn({ ...flood({ speed: 0 }), tops: still, foam }, 2)
    expect(still.every((top) => top === 1)).toBe(true)
  })
})
