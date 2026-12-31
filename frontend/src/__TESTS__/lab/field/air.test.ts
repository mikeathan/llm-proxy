import { describe, expect, it } from 'vitest'
import { airless } from '../../../lab/field/air'

describe('where there is no air', () => {
  it('is a place said to have none, or worlds of space with nothing of a place among them', () => {
    expect(airless({})).toBe(false)
    expect(airless({ vacuum: true })).toBe(true)
    expect(airless({ orbit: true })).toBe(true)
    // A planet in the sky over a land, a sea, weather or a world with air is only a sky.
    for (const place of [{ land: {} }, { air: {} }, { city: {} }, { world: {} }, { sea: () => ({}) }, { rain: 0.5 }, { murk: 0.2 }]) expect(airless({ orbit: true, ...place } as never)).toBe(false)
  })
})
