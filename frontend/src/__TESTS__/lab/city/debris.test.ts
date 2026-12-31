import { Color } from 'three'
import { describe, expect, it } from 'vitest'
import { pieceColour } from '../../../lab/city/debris'

describe('the pieces of a house that came down', () => {
  const paint = { wall: 0xa9634a, roof: 0x5a5c62 }
  const hue = (n: number, of?: typeof paint) => pieceColour(new Color(), of, n).getHSL({ h: 0, s: 0, l: 0 })
  it('are of its own walls and roof under the dust, and not one grey', () => {
    expect(hue(0, paint).s).toBeGreaterThan(0.2)
    expect(hue(0, paint).h).toBeCloseTo(new Color(paint.wall).getHSL({ h: 0, s: 0, l: 0 }).h, 1)
    expect(hue(3, paint).s).toBeLessThan(hue(0, paint).s)
  })
  it('are stone and brick where nothing is known of the house', () => {
    expect(pieceColour(new Color(), undefined, 0).getHexString()).toBe('8d8278')
  })
})
