import { describe, expect, it } from 'vitest'
import { shallowWater } from '../../lab/water'

const SIZE = 40
const CELLS = 48
const run = (water: ReturnType<typeof shallowWater>, seconds: number) => { for (let t = 0; t < seconds; t += 1 / 60) water.advance(1 / 60) }

describe('water that flows', () => {
  it('stays level while nothing moves it, round land too', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 3 - Math.hypot(x, z) / 3)
    run(water, 2)
    for (let i = 0; i < water.depth.length; i++) if (water.depth[i]! > 0) expect(Math.abs(water.land[i]! + water.depth[i]!)).toBeLessThan(1e-3)
  })

  it('sends a wave across at about the speed of its depth, and away from its side', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -4)
    water.wave('left', 0.4, 2)
    const crest = () => {
      let best = 0
      for (let x = -SIZE / 2; x < SIZE / 2; x += 0.5) if (water.depth[water.indexOf(x, 0)]! > water.depth[water.indexOf(best, 0)]!) best = x
      return best
    }
    run(water, 1)
    const from = crest()
    run(water, 2)
    const speed = (crest() - from) / 2
    expect(speed).toBeGreaterThan(0.75 * Math.sqrt(9.8 * 4))
    expect(speed).toBeLessThan(1.3 * Math.sqrt(9.8 * 4))
  })

  it('floods land that was dry, drains, and never breaks', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x) => (x > 5 ? (x - 5) * 0.15 : -3))
    const beach = water.indexOf(9, 0)
    expect(water.depth[beach]).toBe(0)
    water.wave('left', 2.5, 3)
    let most = 0
    for (let k = 0; k < 600; k++) {
      water.advance(1 / 60)
      most = Math.max(most, water.depth[beach]!)
    }
    expect(most).toBeGreaterThan(0.2)
    run(water, 15)
    expect(water.depth[beach]).toBeLessThan(most / 2)
    expect(water.depth.every((d) => Number.isFinite(d) && d >= 0 && d < 20)).toBe(true)
  })

  it('brings a wave of any width in over its side, never on top of an island', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 3 - Math.hypot(x, z) / 2)
    const middle = water.indexOf(0, 0)
    const all = () => water.depth.reduce((sum, d) => sum + d, 0)
    const before = all()
    const far = water.indexOf(12, 0)
    const still = water.depth[far]!
    water.wave('left', 2, SIZE / 4)
    run(water, 0.5)
    expect(water.depth[middle]).toBe(0)
    expect(water.depth[far]).toBeCloseTo(still, 2)
    run(water, 1.5)
    expect(all()).toBeGreaterThan(before * 1.03)
  })

  it('takes a floor drawn at the very level of the sea for its bed', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => Math.max(0, 3 - Math.hypot(x, z)))
    expect(water.depth[water.indexOf(15, 15)]).toBeGreaterThan(0.5)
    expect(water.depth[water.indexOf(0, 0)]).toBe(0)
  })

  it('leaves no film on land that a wave has washed over', () => {
    const water = shallowWater(SIZE, CELLS, 0, (x, z) => 2 - Math.hypot(x, z) / 3)
    water.wave('left', 3, 5)
    let most = 0
    for (let k = 0; k < 600; k++) {
      water.advance(1 / 60)
      most = Math.max(most, water.depth[water.indexOf(0, 0)]!)
    }
    expect(most).toBeGreaterThan(0.1)
    run(water, 15)
    expect(water.depth[water.indexOf(0, 0)]).toBeLessThan(0.01)
  })

  it('adds up two waves over one side, and lets one draw the water down without breaking', () => {
    const highest = (waves: number[]) => {
      const water = shallowWater(SIZE, CELLS, 0, () => -3)
      for (const height of waves) water.wave('left', height, 4)
      let most = 0
      for (let k = 0; k < 180; k++) {
        water.advance(1 / 60)
        for (const d of water.depth) most = Math.max(most, d - 3)
      }
      expect(water.depth.every((d) => Number.isFinite(d) && d >= 0)).toBe(true)
      return most
    }
    expect(highest([0.4, 0.4])).toBeGreaterThan(1.5 * highest([0.4]))
    highest([-5])
  })

  it('goes back to rest', () => {
    const water = shallowWater(SIZE, CELLS, 0, () => -2)
    water.push(0, 0, 3, 2)
    run(water, 0.5)
    water.reset()
    expect([...water.depth].every((d) => d === 2)).toBe(true)
  })
})
