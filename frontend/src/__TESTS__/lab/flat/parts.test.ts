import { describe, expect, it } from 'vitest'
import { meets, spotFor } from '../../../lab/flat/labels'
import { levelOf, numberOf, tableOf, ticksOf } from '../../../lab/flat/scale'
import { rangeOf, viewOf } from '../../../lab/flat/view'

describe('the view of a flat picture', () => {
  it('has all of what was asked for in it, with units as long up as across, and y goes up', () => {
    const v = viewOf({ x: [0, 10], y: [0, 5] }, false)
    v.place(0, 0, 1000, 1000)
    expect(v.view.x).toEqual([0, 10])
    expect(v.view.y).toEqual([-2.5, 7.5])
    expect(v.view.py(7.5)).toBe(0)
    expect(v.view.at(500, 500)).toEqual([5, 2.5])
  })
  it('is stretched only when it is to be', () => {
    const v = viewOf({ x: [0, 10], y: [0, 5] }, true)
    v.place(40, 10, 1000, 1000)
    expect(v.view.y).toEqual([0, 5])
    expect(v.view.px(0)).toBe(40)
  })
  it('zooms to what is under the pointer, shifts with it, and goes home', () => {
    const v = viewOf({ x: [0, 10], y: [0, 10] }, false)
    v.place(0, 0, 100, 100)
    const before = v.view.at(20, 30)
    v.zoomAt(4, 20, 30)
    expect(v.view.at(20, 30)[0]).toBeCloseTo(before[0])
    expect(v.view.at(20, 30)[1]).toBeCloseTo(before[1])
    v.pan(10, -5)
    expect(v.view.at(30, 25)[0]).toBeCloseTo(before[0])
    expect(v.view.zoomed).toBe(true)
    v.home()
    expect([v.view.zoomed, v.view.x]).toEqual([false, [0, 10]])
  })
  it('takes a range the wrong way round, and the usual one for none', () => {
    expect([rangeOf([5, 1], [0, 1]), rangeOf([1, 1], [0, 1]), rangeOf('x', [0, 1])]).toEqual([[1, 5], [0, 1], [0, 1]])
  })
})

describe('scales', () => {
  it('have round numbers', () => {
    expect(ticksOf([0, 10], 5)).toEqual([0, 2, 4, 6, 8, 10])
    expect(ticksOf([-0.3, 0.3], 6)).toEqual([-0.3, -0.2, -0.1, 0, 0.1, 0.2, 0.3])
    expect(ticksOf([3, 3], 5)).toEqual([])
  })
  it('say a number shortly', () => {
    expect([numberOf(0), numberOf(0.30000000000000004, 0.1), numberOf(2500000), numberOf(7.5, 2.5), numberOf(20, 20), numberOf(0.00002)]).toEqual(['0', '0.3', '2.5e6', '7.5', '20', '2e-5'])
  })
  it('are set by what nine in ten values stay under, and not by one source', () => {
    const field = Array.from({ length: 1000 }, (_v, i) => (i === 7 ? 100 : Math.sin(i)))
    const [low, high] = levelOf(field, true)
    expect(high).toBeLessThan(1.5)
    expect(low).toBe(-high)
    expect(levelOf([0, 0, 0], true)).toEqual([-1, 1])
    expect(levelOf([0, 0, 0, 0, 8], false)[1]).toBeGreaterThan(0)
  })
  it('have a dark middle for waves', () => {
    const t = tableOf('waves')
    expect(t[127 * 4]! + t[127 * 4 + 1]! + t[127 * 4 + 2]!).toBeLessThan(90)
    expect(tableOf('nonsense')).toBe(tableOf('heat'))
  })
})

describe('labels', () => {
  it('cover no others and stay in the picture', () => {
    const within = { x: 0, y: 0, width: 300, height: 200 }
    const taken: ReturnType<typeof spotFor>[] = []
    for (let i = 0; i < 8; i++) taken.push(spotFor({ x: 290, y: 100 + i }, { width: 60, height: 16 }, taken, within))
    taken.forEach((a, i) => taken.slice(i + 1).forEach((b) => expect(meets(a, b)).toBe(false)))
    expect(taken.every((t) => t.x >= 0 && t.x + t.width <= 300 && t.y >= 0 && t.y + t.height <= 200)).toBe(true)
  })
})
