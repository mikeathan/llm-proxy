import { Color } from 'three'
import { describe, expect, it } from 'vitest'
import { shareOfDay } from '../../../lab/sky/daylight'

describe('the light on what hangs in the air', () => {
  it('is whole by day, little by night, and less under a low red sun than under a white one', () => {
    const at = (intensity: number, color = '#ffffff') => shareOfDay({ intensity, color: new Color(color) } as never)
    expect(at(2.2)).toBeCloseTo(1)
    expect(at(0.2)).toBeLessThan(0.25)
    expect(at(1.5, '#ff9b4d')).toBeLessThan(at(1.5))
    expect(shareOfDay(null)).toBe(1)
  })
})
