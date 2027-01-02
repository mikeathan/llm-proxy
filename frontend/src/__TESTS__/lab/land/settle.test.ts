import { describe, expect, it } from 'vitest'
import { reliefOf } from '../../../lab/land/relief'
import { settleOf } from '../../../lab/land/settle'
import { crossingsOf, streetsOf } from '../../../lab/city/streets'
import type { LabLandPlan } from '../../../types/lab/land'

const level = { heightAt: () => 0, slopeAt: () => 0 }
const plan = (more: Partial<LabLandPlan> = {}) => ({ size: 1500, height: () => 0, level: null, seed: 7, metre: 1, villages: 0, ...more }) as LabLandPlan
const town = { half: 750, mapped: false, flats: true }

describe('where people live on the land', () => {
  it('knows the way back from its net of streets', () => {
    const { onNet, fromNet } = settleOf(plan({ suburbs: town }))
    for (const [x, z] of [[0, 0], [1300, -900], [-3100, 420]] as const) {
      const [bx, bz] = fromNet(...onNet(x, z))
      expect(Math.hypot(bx - x, bz - z)).toBeLessThan(0.5)
    }
  })
  it('lets a town thin out into its suburbs, and stops at no line', () => {
    const { houses, builtAt } = settleOf(plan({ suburbs: town }))
    const all = houses(1e6, level, () => true)
    const ring = (a: number, b: number) => all.filter((h) => { const r = Math.hypot(h.x, h.z) / 750; return r >= a && r < b }).length / (b * b - a * a)
    expect(ring(1.8, 2.4)).toBeGreaterThan(ring(3, 3.6) * 1.2)
    expect(ring(3, 3.6)).toBeGreaterThan(0)
    expect(builtAt(9000, 0)).toBe(0)
  })
  it('keeps to the most there may be, leaving out those that stand thin', () => {
    const { houses } = settleOf(plan({ suburbs: town }))
    const some = houses(1500, level, () => true)
    expect(some.length).toBeGreaterThan(900)
    expect(some.length).toBeLessThan(1700)
  })
  it('has villages with one church each, beyond the square of the page, dry, with roads between them', () => {
    const height = reliefOf({ size: 80, height: undefined, level: null, around: 'hills', seed: 5 })
    const settled = settleOf(plan({ size: 80, height, villages: 1, seed: 5 }))
    expect(settled.villages.length).toBeGreaterThan(3)
    for (const v of settled.villages) expect(Math.hypot(v.x, v.z)).toBeGreaterThan(40 + v.r)
    const all = settled.houses(5000, level, () => true)
    expect(all.length).toBeGreaterThan(60)
    expect(all.filter((h) => h.church).length).toBeGreaterThan(2)
    expect(settled.roads(level, () => false, [])!.geometry.attributes.position!.count).toBeGreaterThan(40)
    expect(settled.busy(all[0]!.x, all[0]!.z)).toBe(true)
  })
  it('has nobody on a land that asks for no villages, and none in the sea', () => {
    expect(settleOf(plan()).any).toBe(false)
    expect(settleOf(plan({ villages: 1, level: 5 })).villages).toHaveLength(0)
  })
})

describe('the roads round a real city', () => {
  it('end at its own streets, and none is made up inside it', () => {
    const plan = { size: 1500, metre: 1, seed: 4, villages: 1, level: null, town: 750, height: () => 0, suburbs: { seed: 4, half: 750, mapped: true }, crowded: () => 0 } as unknown as LabLandPlan
    // One street ends in the middle of the fields, and the next village lies beyond them.
    const ends = [[420, 40, 1, 0]] as const
    // The map says that nobody lives on the land in and round it.
    const fields = { builtOn: (x: number, z: number) => (Math.hypot(x, z) < 2000 ? 0 : null), wetAt: () => false, parkAt: () => false, seed: 4 }
    const flat = { heightAt: () => 0, slopeAt: () => 0 }
    const at = settleOf(plan, fields as never).roads(flat as never, () => false, ends.map((e) => [...e] as never))!.geometry.attributes.position!
    expect(at.count).toBeGreaterThan(40)
    for (let i = 0; i < at.count; i++) expect(Math.max(Math.abs(at.getX(i)), Math.abs(at.getZ(i)))).toBeGreaterThan(850)
  })
})

describe('the streets of a city', () => {
  const roads = [{ width: 12, line: [-100, 0, 0, 0, 100, 0] }, { width: 16, line: [20, -80, 20, 80] }, { width: 12, line: [100, 0, 200, 4] }]
  it('know where others cross them, and not where they only go on', () => {
    const [a, b, c] = crossingsOf(roads)
    expect(a).toEqual([{ at: 120, half: 8 }])
    expect(b![0]!.at).toBeCloseTo(80)
    expect(c).toEqual([])
  })
  it('say at each point how far the next crossing is', () => {
    const { lane } = streetsOf(roads, 0.3).attributes
    const own = Array.from({ length: lane!.count }, (_v, i) => [lane!.getY(i), lane!.getW(i), lane!.getZ(i)] as const).filter((p) => p[2] === 16)
    expect(own.find((p) => Math.abs(p[0] - 80) < 0.01)![1]).toBeLessThan(0)
    expect(own.find((p) => Math.abs(p[0]) < 0.01)![1]).toBeCloseTo(80 - 6 - 2.5)
  })
  it('end both parts of a bend on one line, so that no edge of it is broken', () => {
    const at = streetsOf([{ width: 10, line: [0, 0, 40, 0, 70, 30] }], 0.3).attributes.position!
    const near = Array.from({ length: at.count }, (_v, i) => [at.getX(i), at.getZ(i)] as const).filter(([x, z]) => Math.hypot(x - 40, z) < 8)
    expect(near).toHaveLength(4)
    for (const [x, z] of near) expect(near.filter(([a, b]) => Math.hypot(a - x, b - z) < 1e-3)).toHaveLength(2)
  })
})
