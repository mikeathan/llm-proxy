import { describe, expect, it } from 'vitest'
import { LINE_UNITS, defaultLineUnit, formatBase, unitKind } from '../../domain/units'

describe('units', () => {
  it('knows what a field unit measures', () => {
    expect(unitKind('ticks')).toBe('duration')
    expect(unitKind(' GB ')).toBe('size')
    expect(unitKind('W')).toBeUndefined()
    expect(unitKind(undefined)).toBeUndefined()
  })
  it('converts a typed line with the stack factors (1000-based sizes)', () => {
    expect(2 * LINE_UNITS.size.find((u) => u.label === 'GB')!.factor).toBe(2e9)
    expect(1.5 * LINE_UNITS.duration.find((u) => u.label === 'hours')!.factor).toBe(5400)
    expect(defaultLineUnit('size').label).toBe('GB')
    expect(defaultLineUnit('duration').label).toBe('hours')
  })
  it('writes a base number as the card does', () => {
    expect(formatBase(5340, 'duration')).toBe('1h 29m')
    expect(formatBase(1794, 'duration')).toBe('29m 54s')
    expect(formatBase(45, 'duration')).toBe('45s')
    expect(formatBase(4.7e9, 'size')).toBe('4.7 GB')
    expect(formatBase(512, 'size')).toBe('512 B')
  })
})
