import { describe, expect, it } from 'vitest'
import { treesOf } from '../../../lab/city/moving'
import { randomOf } from '../../../lab/city/invent'
import type { CityPlan } from '../../../types/lab/city'

// Two wide streets that cross in the middle, one east to west and one north to south.
const WIDE = 14
const plan = { half: 200, water: [], green: [], roads: [{ width: WIDE, line: [-200, 0, 200, 0] }, { width: WIDE, line: [0, -200, 0, 200] }] } as unknown as CityPlan

describe('the trees of a street', () => {
  it('stand beside it, and never on the street that crosses it', () => {
    const stand = treesOf(plan, () => false, randomOf(3)).stands.all[0]!
    expect(stand.count).toBeGreaterThan(20)
    for (let i = 0; i < stand.count; i++) {
      const [x, z] = [stand.matrices[i * 16 + 12]!, stand.matrices[i * 16 + 14]!]
      expect(Math.min(Math.abs(x), Math.abs(z)), `a tree at ${x}, ${z}`).toBeGreaterThan(WIDE / 2)
    }
  })
})
