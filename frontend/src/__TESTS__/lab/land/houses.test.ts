import { describe, expect, it } from 'vitest'
import { houseOf } from '../../../lab/land/houses'

/** Whether anything of the front low down stands out from the wall so far. */
const stands = (g: ReturnType<typeof houseOf>['near'], beyond: number) => {
  const at = g.attributes.position!
  for (let i = 0; i < at.count; i++) if (at.getZ(i) > beyond && at.getY(i) > 0.5 && at.getY(i) < 2.5) return true
  return false
}

describe('a house of a village, seen from near', () => {
  it('has sills and shutters that stand out from its wall, which the far shape leaves out', () => {
    const { near, far } = houseOf('cottage')
    expect(stands(near, 3.6)).toBe(true)
    expect(stands(far, 3.6)).toBe(false)
  })
})
