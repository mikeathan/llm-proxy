import { describe, expect, it, vi } from 'vitest'
import { shallowWater } from '../../../lab/water/water'

vi.setConfig({ testTimeout: 30_000 })

const [SIZE, CELLS] = [40, 48]
type Water = ReturnType<typeof shallowWater>
const run = (water: Water, seconds: number) => { for (let t = 0; t < seconds; t += 1 / 60) water.advance(1 / 60) }
const depthAt = (water: Water, x: number, z: number) => water.depth[water.indexOf(x, z)]!

describe('a lake that a page fills', () => {
  // A round hollow, its rim at 3, on land that stays above it.
  const bowl = (x: number, z: number) => Math.min(3, Math.hypot(x, z) / 3)

  it('takes up its whole hollow, not only the rectangle named, and lies still', () => {
    const water = shallowWater(SIZE, CELLS, -5, bowl)
    water.fill(0, 0, 8, 8, 2)
    run(water, 0.1)
    for (const x of [0, 4.6]) expect(water.land[water.indexOf(x, 0)]! + depthAt(water, x, 0)).toBeCloseTo(2, 1)
    expect(depthAt(water, 10, 0)).toBe(0)
    const before = Float32Array.from(water.depth)
    run(water, 3)
    for (let i = 0; i < before.length; i++) expect(Math.abs(water.depth[i]! - before[i]!)).toBeLessThan(0.05)
  })

  // A long valley that falls towards +x, shut by a wall that is only put there after the lake was asked for, as a dam of the world is.
  const valley = (x: number, z: number) => Math.abs(z) / 2 - x * 0.02

  it('stops at a wall put up after it was asked for', () => {
    const water = shallowWater(SIZE, CELLS, -5, valley)
    water.fill(-12, 0, 12, 8, 2)
    water.advance(1 / 60)
    water.block(-4, 0, 2, 16)
    run(water, 0.2)
    expect(depthAt(water, -18, 0)).toBeGreaterThan(1)
    expect(depthAt(water, 6, 0)).toBe(0)
  })

  it('is held under the top of its walls, however high it was asked for', () => {
    const water = shallowWater(SIZE, CELLS, -5, valley)
    water.fill(-12, 0, 12, 8, 9)
    water.advance(1 / 60)
    water.block(-4, 0, 2, 40, 0, 3)
    run(water, 0.2)
    expect(water.land[water.indexOf(-8, 0)]! + depthAt(water, -8, 0)).toBeLessThan(3)
    expect(depthAt(water, -8, 0)).toBeGreaterThan(1.5)
    expect(depthAt(water, 6, 0)).toBe(0)
  })

  it('is left as asked where nothing holds it, to run off', () => {
    const water = shallowWater(SIZE, CELLS, -5, valley)
    water.fill(-12, 0, 6, 6, 2)
    water.advance(1 / 60)
    water.advance(1 / 60)
    expect(depthAt(water, 12, 0)).toBe(0)
  })

  it('gives up what it took when the rectangle is filled lower', () => {
    const water = shallowWater(SIZE, CELLS, -5, bowl)
    water.fill(0, 0, 8, 8, 2)
    run(water, 0.1)
    water.reset()
    water.fill(0, 0, 8, 8, 1)
    run(water, 0.1)
    expect(depthAt(water, 4.6, 0)).toBe(0)
    water.reset()
    expect(depthAt(water, 4.6, 0)).toBe(0)
  })

  it('is not drained by a rock that stands in it under its level', () => {
    const water = shallowWater(SIZE, CELLS, -5, bowl)
    water.fill(0, 0, 8, 8, 2)
    water.advance(1 / 60)
    water.block(2, 0, 3, 3, 0, 1)
    water.advance(1 / 60)
    expect(water.land[water.indexOf(-3, 0)]! + depthAt(water, -3, 0)).toBeCloseTo(2, 1)
  })

  it('says it has its hollow to find until it has, and finds it at once where walls already stand', () => {
    const water = shallowWater(SIZE, CELLS, -5, valley)
    water.fill(-12, 0, 12, 8, 9)
    water.advance(1 / 60)
    expect(water.unsettled).toBe(true)
    water.block(-4, 0, 2, 40, 0, 3)
    water.advance(1 / 60)
    expect(water.unsettled).toBe(false)
    water.reset()
    water.fill(-12, 0, 12, 8, 9)
    expect(water.unsettled).toBe(false)
    expect(water.land[water.indexOf(-8, 0)]! + depthAt(water, -8, 0)).toBeLessThan(3)
  })
})
