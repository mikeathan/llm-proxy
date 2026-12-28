import { describe, expect, it, vi } from 'vitest'
import { washOf } from '../../lab/washaway'
import type { LabSceneShares, LabWaterFelt } from '../../types/lab'

/** A city of one low house and one tall one, land, and water running east at the speed and depth told. */
function scene(depth: number, speed: number, more: Partial<LabWaterFelt> = {}) {
  const hit = vi.fn()
  const wash = vi.fn()
  const house = { x: 0, z: 0, width: 8, depth: 8, height: 7, turn: 0 }
  const shares = {
    metre: 1,
    water: () => ({ top: depth, depth, land: 0, runX: speed, runZ: 0, flood: true, ...more }),
    bed: { size: 40, cells: 41, land: new Float32Array(41 * 41) },
    city: { hit, standing: [house, { ...house, x: 20, height: 150 }] },
    land: { wash },
  } as unknown as LabSceneShares
  const water = washOf(shares)
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.1) water.step(0.1) }
  return { hit, wash, water, run }
}

describe('what a flood does', () => {
  it('leaves all standing where the water only stands, or is shallow, or is the sea', () => {
    for (const { hit, wash, run } of [scene(6, 0.1), scene(0.3, 2), scene(6, 4, { flood: false })]) {
      run(2)
      expect(hit).not.toHaveBeenCalled()
      expect(wash).not.toHaveBeenCalled()
    }
  })
  it('brings a low house down and harms a tall one far less, once', () => {
    const { hit, run } = scene(3, 3)
    run(2)
    expect(hit).toHaveBeenCalledTimes(2)
    const [low, tall] = hit.mock.calls.map((c) => c[3] as number)
    expect(hit.mock.calls.every((c) => c[5] === true)).toBe(true)
    expect(low).toBeGreaterThan(0.8)
    expect(tall).toBeLessThan(low! / 3)
  })
  it('knocks the trees of the land over the way it runs, and its houses when it is strong, each place once', () => {
    const weak = scene(2, 2)
    weak.run(2)
    const calls = weak.wash.mock.calls
    expect(calls.length).toBe(100)
    expect(calls[0]!.slice(3)).toEqual([2, 0, false])
    weak.water.reset()
    weak.run(0.5)
    expect(weak.wash.mock.calls.length).toBe(200)
    const strong = scene(3, 3)
    strong.run(0.5)
    expect(strong.wash.mock.calls[0]![5]).toBe(true)
  })
})
