import { describe, expect, it } from 'vitest'
import { reliefOf } from '../../../lab/land/relief'

const SIZE = 60
const bare = reliefOf({ size: SIZE, level: null, around: 'hills', seed: 7 })
const sand = reliefOf({ size: SIZE, level: null, around: 'hills', seed: 7, dunes: 0.018 })
/** What the dunes add along a line out from the middle, the way the wind goes. */
const added = (from: number, to: number) => Array.from({ length: 400 }, (_v, i) => {
  const x = (from + ((to - from) * i) / 399) * SIZE
  return sand(x, x * 0.4) - bare(x, x * 0.4)
})

describe('the dunes of a desert', () => {
  it('leave the square a page works in as it was, for what it stands there', () => {
    for (let x = -30; x <= 30; x += 2) for (let z = -30; z <= 30; z += 2) expect(sand(x, z)).toBeCloseTo(bare(x, z), 6)
  })

  it('rise in crest after crest further out, and go on beyond the square', () => {
    for (const [from, to] of [[0.6, 1.2], [1.2, 2]] as const) {
      const up = added(from, to)
      expect(Math.max(...up) - Math.min(...up)).toBeGreaterThan(0.008 * SIZE)
      const turns = up.filter((v, i) => i > 0 && i < up.length - 1 && v > up[i - 1]! && v >= up[i + 1]!).length
      expect(turns).toBeGreaterThan(0)
    }
  })

  it('are steeper on one side than the other, as the wind leaves them', () => {
    const up = added(0.8, 3)
    const steps = up.slice(1).map((v, i) => v - up[i]!)
    const [climb, fall] = [Math.max(...steps), -Math.min(...steps)]
    expect(Math.max(climb, fall) / Math.min(climb, fall)).toBeGreaterThan(1.8)
  })
})
