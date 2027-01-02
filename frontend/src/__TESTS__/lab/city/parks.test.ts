import { describe, expect, it } from 'vitest'
import { pathsOf } from '../../../lab/city/parks'
import { invent, randomOf } from '../../../lab/city/invent'
import { insideRing } from '../../../lab/city/shapes'
import { treesOf } from '../../../lab/city/trees'

const park = (x: number, z: number, wide: number, deep: number) => [[x, z, x + wide, z, x + wide, z + deep, x, z + deep]]
const many = Array.from({ length: 40 }, (_v, i) => park(i * 137, i * 71, 90, 70))

describe('the ways through a park', () => {
  it('never run from corner to corner', () => {
    for (const green of many) for (const { line } of pathsOf([green])) {
      const ring = green[0]!
      for (const k of [0, line.length - 2]) for (let c = 0; c < 8; c += 2) expect(Math.hypot(line[k]! - ring[c]!, line[k + 1]! - ring[c + 1]!)).toBeGreaterThan(5)
    }
  })
  it('are not the same in every park, and are each time the same in one', () => {
    expect(new Set(many.map((green) => pathsOf([green]).length)).size).toBeGreaterThan(2)
    expect(pathsOf(many)).toEqual(pathsOf(many))
  })
  it('stay in it', () => {
    for (const green of many) for (const { line } of pathsOf([green])) for (let i = 0; i < line.length; i += 2) {
      const [x, z] = [line[i]!, line[i + 1]!]
      const [cx, cz] = [green[0]![0]! + 45, green[0]![1]! + 35]
      expect(insideRing(green[0]!, cx + (x - cx) * 0.99, cz + (z - cz) * 0.99)).toBe(true)
    }
  })
  it('are none in a small one, one in a narrow one, and none in one with other corners', () => {
    expect(pathsOf([park(0, 0, 60, 15)])).toEqual([])
    expect(pathsOf([park(0, 0, 60, 30)])).toHaveLength(1)
    expect(pathsOf([[[0, 0, 90, 0, 90, 90]]])).toEqual([])
  })
})

describe('the yards of an old town', () => {
  const plan = invent({ style: 'old', seed: 5, park: 0.07, river: false, width: 600 })
  it('are green behind its houses, with trees and no ways', () => {
    expect(plan.yards!.length).toBeGreaterThan(10)
    const only = { half: 300, parts: [], roads: [], water: [], green: [], yards: plan.yards! }
    expect(treesOf(only, () => false, randomOf(3)).stands.all[0]!.count).toBeGreaterThan(20)
  })
  it('have no house in their middle', () => {
    for (const [ring] of plan.yards!) {
      const [x, z] = [0, 1].map((k) => ring!.filter((_v, i) => i % 2 === k).reduce((a, b) => a + b, 0) / 4) as [number, number]
      expect(plan.parts.some((p) => insideRing(p.rings[0]!, x, z))).toBe(false)
    }
  })
})
