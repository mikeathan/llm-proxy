import { describe, expect, it } from 'vitest'
import { squaresOf, turnsOf } from '../../../lab/water/flow/turns'

describe('the turns of the water on a phone', () => {
  const dt = 1 / 60
  const over = (shares: boolean, by = dt) => {
    const turns = turnsOf(shares)
    return Array.from({ length: 10 }, () => turns.next(by))
  }
  const both = (of: ReturnType<typeof over>) => of.filter(({ flow, look }) => flow > 0 && look !== null).length
  it.each([dt, 0.1])('shares the work over two pictures and loses no time by it, also where a picture takes %s s', (by) => {
    const all = over(true, by)
    expect(both(all)).toBe(0)
    expect(all.reduce((sum, { flow }) => sum + flow, 0)).toBeCloseTo(9 * by)
    expect(all.reduce((sum, { look }) => sum + (look ?? 0), 0)).toBeCloseTo(10 * by)
  })
  it('does all of it in each where it is not shared', () => { expect(both(over(false))).toBe(10) })
  it('draws what stands still, as where a page is paused', () => { expect(turnsOf(true).next(0).look).toBe(0) })
})

describe('how finely water is worked out', () => {
  const given = (size: number, ground?: () => number, level = 0, gravity?: number) => [false, true].map((small) => squaresOf(small, size, level, ground, gravity).cells)
  it('a wide sea has finer squares, whatever the scale it is drawn at', () => {
    expect(given(8000, () => -586)).toEqual([192, 144])
    expect(given(2400, () => -586 * 0.3, 0, 9.8 * 0.3)).toEqual([192, 144])
    // Its world is made after it, and its gravity is not known.
    expect(given(2400, () => -586 * 0.3)).toEqual([192, 144])
  })
  it('a pool, a harbour, a reservoir on dry land and a sea without a bed have those they had, and cost no more', () => {
    expect(given(20, () => -2)).toEqual([128, 96])
    expect(given(300, () => -20)).toEqual([128, 96])
    expect(given(8000, () => 5)).toEqual([128, 96])
    expect(given(8000)).toEqual([128, 96])
  })
  it('a phone takes turns over a wide sea alone: water let out over dry land is quick, however little lies there', () => {
    expect(squaresOf(true, 8000, 0, () => -586).wide).toBe(true)
    expect(squaresOf(true, 400, 0, () => 0).wide).toBe(false)
    expect(squaresOf(true, 300, 0, () => -20).wide).toBe(false)
  })
})
