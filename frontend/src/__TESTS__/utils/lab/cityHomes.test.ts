import { describe, expect, it } from 'vitest'
import { homesOf } from '../../../utils/lab/cityHomes'
import type { CityPart } from '../../../types/lab/city'

const box = (x: number, z: number, w: number, d = w) => [x, z, x + w, z, x + w, z + d, x, z + d]
const house = (x: number, z: number): CityPart => ({ rings: [box(x, z, 9)], base: 0, height: 7, color: -1 })
const nothing = { parts: [], water: [], green: [] }
const streets = [{ width: 8, line: [-300, 0, 300, 0] }, { width: 8, line: [0, 0, 0, 260] }, { width: 8, line: [-300, 120, 300, 140] }]
const lived = [[box(-250, -100, 500, 400)]]
const middle = ({ rings: [r] }: CityPart) => [0, 1].map((k) => { const v = r!.filter((_v, i) => i % 2 === k); return (Math.min(...v) + Math.max(...v)) / 2 }) as [number, number]

describe('the houses a map leaves out', () => {
  const homes = homesOf({ ...nothing, roads: streets }, lived)
  it('stand along its streets where people live, the same each time', () => {
    expect(homes.length).toBeGreaterThan(60)
    expect(homesOf({ ...nothing, roads: streets }, lived)).toEqual(homes)
    for (const p of homes) for (let i = 0; i < p.rings[0]!.length; i += 2) {
      const [x, z] = [p.rings[0]![i]!, p.rings[0]![i + 1]!]
      expect(Math.abs(x) <= 250 && z >= -100).toBe(true)
      // On no street and not far from all of them.
      const off = [Math.abs(z), z > 0 ? Math.abs(x) : 99, Math.abs(z - 130 - x / 30)]
      expect(Math.min(...off)).toBeGreaterThan(7.5)
      expect(Math.min(...off)).toBeLessThan(40)
    }
  })
  it('do not stand in each other', () => {
    const all = homes.map(middle)
    all.forEach(([x, z], i) => all.forEach(([a, b], j) => { if (i < j) expect(Math.hypot(x - a, z - b)).toBeGreaterThan(4) }))
  })
  it('are not all alike', () => {
    expect(new Set(homes.map((p) => p.rings[0]!.length)).size).toBe(2)
    const wide = homes.map(({ rings: [r] }) => Math.hypot(r![2]! - r![0]!, r![3]! - r![1]!))
    expect(Math.max(...wide) - Math.min(...wide)).toBeGreaterThan(1)
  })
  it('are left out where the map has its houses, where nobody lives, and in a park', () => {
    expect(homesOf({ ...nothing, roads: streets }, [])).toEqual([])
    const known = Array.from({ length: 24 }, (_v, i) => house(-240 + i * 20, 12))
    const some = homesOf({ ...nothing, parts: known, roads: streets.slice(0, 1) }, lived)
    expect(some.every((p) => Math.abs(middle(p)[0]) > 200)).toBe(true)
    expect(homesOf({ ...nothing, roads: streets.slice(0, 1), green: [[box(-300, -300, 600)]] }, lived)).toEqual([])
  })
})
