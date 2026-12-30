import { describe, expect, it, vi } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
import { floodedCity, floodedLand, washOf } from '../../../lab/water/washaway'
import type { LabSceneShares, LabStage, LabWaterFelt } from '../../../types/lab'

/** A city of one low house and one tall one, land, and water running east at the speed and depth told. */
function scene(depth: number, speed: number, more: Partial<LabWaterFelt> = {}) {
  const hit = vi.fn()
  const wash = vi.fn()
  const house = { x: 0, z: 0, width: 8, depth: 8, height: 7, turn: 0 }
  const shares = {
    metre: 1,
    water: () => ({ top: depth, depth, land: 0, runX: speed, runZ: 0, flood: true, ...more }),
    bed: { size: 40, cells: 41, land: new Float32Array(41 * 41) },
  } as unknown as LabSceneShares
  const stage = { scene: { userData: shares } } as unknown as LabStage
  const city = { wash: hit, standing: [house, { ...house, x: 20, height: 150 }] as { x: number; z: number; width: number; depth: number; height: number; turn: number }[] }
  const field = fieldOf(stage)
  field.add(floodedCity({ get standing() { return city.standing }, wash: hit } as unknown as Parameters<typeof floodedCity>[0], () => shares.metre ?? 1))
  field.add(floodedLand(shares, { wash, metre: 1 }))
  const water = washOf(stage)
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.1) water.step(0.1) }
  return { hit, wash, water, run, shares, stage, city, field }
}

/** What the same flood does to the same house in a scene whose unit is a metre. */
function scenePower() {
  const { hit, run } = scene(3, 3)
  run(1)
  return hit.mock.calls[0]![3] as number
}

describe('what a flood does', () => {
  it('sends the living away from it', () => {
    const feared = (depth: number, speed: number, more: Partial<LabWaterFelt> = {}) => {
      const s = scene(depth, speed, more)
      s.run(1)
      return fieldOf(s.stage).alarm(0, 0)
    }
    expect(feared(2, 4)).toBeTruthy()
    expect(feared(2, 0)).toBeNull()
    expect(feared(2, 4, { flood: false })).toBeNull()
  })
  it('leaves all standing where the water only stands, or is shallow, or is the sea', () => {
    for (const { hit, wash, run } of [scene(6, 0.1), scene(0.3, 2), scene(6, 4, { flood: false })]) {
      run(2)
      expect(hit).not.toHaveBeenCalled()
      expect(wash).not.toHaveBeenCalled()
    }
  })
  it('is as hard in a scene of small units, with a world or without one', () => {
    // 3 m deep and 3 m a second at a metre of 0.04 units: with a world its water runs at that metre's pace, without one at 9.8 units, which is 5 times faster.
    const power = (speed: number, gravity?: number) => {
      const { hit, run, shares, city } = scene(0.12, speed)
      Object.assign(shares, { metre: 0.04, gravity })
      city.standing = [{ x: 0, z: 0, width: 0.3, depth: 0.3, height: 0.28, turn: 0 }]
      run(1)
      return hit.mock.calls[0]?.[3] as number
    }
    expect(power(0.12, 0.392)).toBeCloseTo(scenePower(), 5)
    expect(power(0.6)).toBeCloseTo(scenePower(), 5)
  })

  it('brings a low house down and harms a tall one far less, once', () => {
    const { hit, run } = scene(3, 3)
    run(2)
    expect(hit).toHaveBeenCalledTimes(2)
    const [low, tall] = hit.mock.calls.map((c) => c[3] as number)
    expect(hit.mock.calls.map((c) => c[0])).toEqual([0, 1])
    expect(low).toBeGreaterThan(0.8)
    expect(tall).toBeLessThan(low! / 3)
  })
  it('has what it brings down float off as wreckage, and nothing where nothing stood', () => {
    const spill = vi.fn()
    const { stage, wash, city, field } = scene(3, 3)
    city.standing = []
    const run = () => { field.dry(); const water = washOf(stage, spill); for (let t = 0; t < 1; t += 0.1) water.step(0.1) }
    run()
    expect(spill).not.toHaveBeenCalled()
    wash.mockReturnValue(2)
    run()
    expect(spill.mock.calls[0]![2]).toBeGreaterThan(0)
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
