import { describe, expect, it } from 'vitest'
import { collapseOf } from '../../../lab/city/collapse'
import type { LabCityBuilding } from '../../../types/lab/city'

const house = (index: number, height = 10) => ({ index, x: 0, z: 0, width: 8, depth: 8, turn: 0, height, stands: height, harm: 1 }) as LabCityBuilding

function made() {
  const worn = new Map<number, [number, number]>()
  const dusty: number[] = []
  const collapse = collapseOf({ show: () => {}, wear: (who, held, char) => worn.set(who, [held, char]), dust: (b) => dusty.push(b.index), metre: 1, crowd: 46 })
  const run = (seconds: number) => { for (let i = 0; i < seconds * 20; i++) collapse.step(0.05) }
  return { collapse, run, worn, dusty }
}

describe('how a house comes down', () => {
  it('waits for its own moment, then goes slowly at first and fast at last, raising dust', () => {
    const { collapse, run, worn, dusty } = made()
    const b = house(3)
    collapse.bring(b, { to: 1, leanX: 0, leanZ: 0 })
    expect(worn.get(3)![0]).toBe(1)
    run(0.1)
    expect(b.stands).toBe(10)
    expect(dusty).toEqual([])
    run(1.2)
    expect(b.stands).toBeLessThan(10)
    expect(b.stands).toBeGreaterThan(1)
    run(4)
    expect([b.stands, worn.get(3)![0], collapse.has(b)]).toEqual([1, 0, false])
    expect(dusty.length).toBeGreaterThan(3)
  })

  it('does not bring all houses down at the same moment', () => {
    const { collapse, run } = made()
    const some = [0, 1, 2, 3, 4, 5].map((i) => house(i))
    for (const b of some) collapse.bring(b, { to: 1, leanX: 0, leanZ: 0 })
    run(0.8)
    expect(new Set(some.map((b) => b.stands.toFixed(2))).size).toBeGreaterThan(2)
  })

  it('blackens a house only where there is heat, and only as time goes on', () => {
    const { collapse, run, worn } = made()
    const [cold, hot] = [house(0), house(1)]
    collapse.bring(cold, { to: 1, leanX: 0, leanZ: 0 })
    collapse.bring(hot, { to: 1, leanX: 0, leanZ: 0 })
    collapse.heat(hot, 1)
    run(1)
    expect(worn.get(1)![1]).toBeGreaterThan(0)
    expect(worn.get(1)![1]).toBeLessThan(0.3)
    run(20)
    expect(worn.get(1)![1]).toBeCloseTo(1)
    expect(worn.get(0)![1]).toBe(0)
  })

  it('goes on falling when it is hit again, and farther if so told: never back up', () => {
    const { collapse, run, worn } = made()
    const b = house(3)
    collapse.bring(b, { to: 4, leanX: 0.1, leanZ: 0 })
    run(1.6)
    const [stood, held] = [b.stands, worn.get(3)![0]]
    expect(stood).toBeLessThan(10)
    collapse.bring(b, { to: 1, leanX: 0.1, leanZ: 0 })
    expect([b.stands, worn.get(3)![0]]).toEqual([stood, held])
    run(0.1)
    expect(b.stands).toBeLessThanOrEqual(stood)
    expect(worn.get(3)![0]).toBeLessThanOrEqual(held)
    run(5)
    expect(b.stands).toBeCloseTo(1)
    collapse.bring(b, { to: 0.5, leanX: 0, leanZ: 0 })
    expect(worn.get(3)![0]).toBe(0)
  })

  it('forgets all of it', () => {
    const { collapse, run } = made()
    const b = house(0)
    collapse.bring(b, { to: 1, leanX: 0, leanZ: 0 })
    collapse.heat(b, 1)
    collapse.clear()
    run(5)
    expect(b.stands).toBe(10)
  })
})

describe('a house made whole again', () => {
  it('is neither black nor broken, and waits its turn anew before it falls', () => {
    const { collapse, run, worn } = made()
    const b = house(3)
    collapse.heat(b, 1)
    collapse.bring(b, { to: 1, leanX: 0, leanZ: 0 })
    run(12)
    expect(worn.get(3)![1]).toBeGreaterThan(0.9)
    collapse.mend(b)
    b.stands = 10
    expect(worn.get(3)).toEqual([0, 0])
    collapse.bring(b, { to: 1, leanX: 0, leanZ: 0 })
    run(0.1)
    expect([b.stands, worn.get(3)![0]]).toEqual([10, 1])
  })
})

describe('the dust of a whole city that comes down', () => {
  const down = (houses: number, crowd: number) => {
    const puffs: { who: number; step: number; many: number }[] = []
    let step = 0
    const collapse = collapseOf({ show: () => {}, wear: () => {}, dust: (b, _t, many) => puffs.push({ who: b.index, step, many }), metre: 1, crowd })
    for (let i = 0; i < houses; i++) collapse.bring(house(i), { to: 1, leanX: 0, leanZ: 0 })
    for (; step < 200; step++) collapse.step(1 / 30)
    return puffs
  }
  it('is no more than the picture has puffs for, and comes from all over it', () => {
    const puffs = down(3000, 46)
    const each = new Map<number, number>()
    for (const p of puffs) each.set(p.step, (each.get(p.step) ?? 0) + 1)
    expect(Math.max(...each.values())).toBeLessThan(40)
    expect(puffs.length).toBeGreaterThan(300)
    for (let part = 0; part < 6; part++) expect(puffs.filter((p) => Math.floor(p.who / 500) === part).length).toBeGreaterThan(30)
    expect(Math.max(...puffs.map((p) => p.many))).toBeGreaterThan(10)
  })
  it('is what it was for a street of houses', () => {
    const puffs = down(20, 46)
    expect(puffs.length).toBeGreaterThan(20 * 6)
    expect(puffs.every((p) => p.many === 1)).toBe(true)
  })
})
