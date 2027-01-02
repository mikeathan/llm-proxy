import { describe, expect, it } from 'vitest'
import { crowdOf, cutTo } from '../../../lab/city/perch'

const box = (x: number, z: number, s: number) => ({ rings: [[x, z, x + s, z, x + s, z + s, x, z + s]], base: 0, height: 8, color: -1 })

describe('streets that are cut', () => {
  const within = (x: number) => Math.abs(x) <= 100
  it('go on up to where they may be, and not only to their last bend before it', () => {
    const [road, ...more] = cutTo([{ width: 8, line: [-300, 0, 0, 0, 300, 0] }], within)
    expect(more).toEqual([])
    expect(road!.line[0]).toBeCloseTo(-100, 0)
    expect(road!.line[road!.line.length - 2]).toBeCloseTo(100, 0)
  })
  it('are whole where nothing is in their way, and none where all is', () => {
    const road = { width: 8, line: [-50, 0, 0, 5, 50, 0] }
    expect(cutTo([road], within)).toEqual([road])
    expect(cutTo([{ width: 8, line: [200, 0, 300, 0] }], within)).toEqual([])
  })
})

describe('how much of the ground is under houses', () => {
  it('is much among many, none far from any, and never more than all', () => {
    const parts = Array.from({ length: 64 }, (_v, i) => box((i % 8) * 20, Math.floor(i / 8) * 20, 14))
    const at = crowdOf({ half: 300, parts, roads: [], water: [], green: [] })
    expect(at(80, 80)).toBeCloseTo(0.49, 1)
    expect(at(-250, -250)).toBe(0)
    expect(crowdOf({ half: 300, parts: [box(0, 0, 200)], roads: [], water: [], green: [] })(100, 100)).toBeLessThanOrEqual(1)
  })
})
