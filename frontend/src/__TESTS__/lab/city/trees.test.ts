import { describe, expect, it } from 'vitest'
import { treesOf } from '../../../lab/city/moving'
import { shapesOf } from '../../../lab/land/shapes'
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
  it('have room for their crowns beside the walls, and leave the ways of a park clear', () => {
    // A wall runs along one street, two metres and a half from its edge; the other way there is nothing.
    const wall = (_x: number, z: number) => z > WIDE / 2 + 2.5
    const path = { width: 2.6, line: [40, -90, 180, -90] }
    const park = { ...plan, green: [[[30, -160, 190, -160, 190, -20, 30, -20]]] }
    const stand = treesOf(park, wall, randomOf(3), [path]).stands.all[0]!
    const wide = shapesOf('broadleaf').far
    wide.computeBoundingBox()
    const { min, max } = wide.boundingBox!
    let [beside, planted] = [0, 0]
    for (let i = 0; i < stand.count; i++) {
      const [x, z, high] = [stand.matrices[i * 16 + 12]!, stand.matrices[i * 16 + 14]!, stand.matrices[i * 16 + 5]!]
      if (z > 0 && Math.abs(x) > 20) { beside++; expect(z + Math.min(max.x, -min.x) * high * 0.8).toBeLessThan(WIDE / 2 + 2.5 + 1.2) }
      if (x > 40 && x < 180 && z < -20) { planted++; expect(Math.abs(z + 90)).toBeGreaterThan(1.3) }
    }
    expect(beside).toBeGreaterThan(5)
    expect(planted).toBeGreaterThan(20)
  })
})
