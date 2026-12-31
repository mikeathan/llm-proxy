import { describe, expect, it } from 'vitest'
import { bombSize, meteorSize } from '../../../lab/events/blastSize'

// The figures of Collins, Melosh and Marcus (2005), "Earth Impact Effects Program": craters (equations 21, 22, 27), the fireball (32), the air blast
// (table 4) and the fire it starts (table 1).
describe('how large a blast is', () => {
  it('a stone of 100 m at 20 km/s is thousands of Hiroshima bombs', () => {
    const m = meteorSize({ diameter: 100 })
    expect(m.kilotons / 1000).toBeCloseTo(75, 0)
    expect(m.hiroshimas).toBeGreaterThan(4500)
    expect(m.crater * 2).toBeGreaterThan(2200)
    expect(m.crater * 2).toBeLessThan(2500)
    expect(m.fireball).toBeCloseTo(1360, -2)
    expect(m.flattened).toBeGreaterThan(20_000)
    expect(m.windows).toBeGreaterThan(46_000)
    expect(m.fire).toBeGreaterThan(12_000)
  })
  it('grows with size and speed, and a large one digs a wider, shallower crater', () => {
    const [small, large] = [meteorSize({ diameter: 100 }), meteorSize({ diameter: 1000 })]
    expect(large.kilotons / small.kilotons).toBeCloseTo(1000, -1)
    expect(large.flattened / small.flattened).toBeCloseTo(10, 1)
    expect(large.crater).toBeGreaterThan(small.crater * 6)
    expect(meteorSize({ diameter: 100, speed: 40 }).kilotons).toBeCloseTo(small.kilotons * 4, -1)
  })
  it('a small stone bursts in the air and digs nothing', () => {
    expect(meteorSize({ diameter: 30 }).crater).toBe(0)
    expect(meteorSize({ diameter: 30, kind: 'iron' }).crater).toBeGreaterThan(0)
  })
  it('a bomb of 15 kilotons flattens houses to about a kilometre and a quarter', () => {
    const b = bombSize(15)
    expect(b.hiroshimas).toBeCloseTo(1, 5)
    expect(b.flattened).toBeCloseTo(502 * 15 ** (1 / 3), 0)
    expect(b.windows).toBeCloseTo(1160 * 15 ** (1 / 3), 0)
    expect(b.fire).toBeGreaterThan(2000)
    expect(b.crater).toBeLessThan(60)
  })
  it('takes what a model may hand it', () => {
    for (const bad of [NaN, -5, undefined]) expect(meteorSize({ diameter: bad as number }).kilotons).toBeGreaterThan(0)
    expect(bombSize(1e12).kilotons).toBeLessThanOrEqual(1e8)
  })
})

describe('a bomb that goes off in the air', () => {
  it('destroys as far as Hiroshima was destroyed, and digs no crater', () => {
    const b = bombSize(15, true)
    expect(b.flattened).toBeCloseTo(1800, -2)
    expect(b.windows).toBeCloseTo(4800, -2)
    expect([b.crater, b.airburst]).toEqual([0, true])
    expect(b.flattened).toBeGreaterThan(bombSize(15).flattened)
  })
})
