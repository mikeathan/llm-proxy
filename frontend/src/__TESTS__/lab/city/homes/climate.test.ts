import { describe, expect, it } from 'vitest'
import { dressedFor, growingIn } from '../../../../lab/city/homes/climate'
import { paintOf, solidsOf } from '../../../../lab/city/shapes'
import { treesOf } from '../../../../lab/city/trees'
import { randomOf } from '../../../../lab/city/invent'
import type { CityPart, CityPlan } from '../../../../types/lab/city'

const house = (x: number, color = -1, height = 7): CityPart => ({ rings: [[x, 0, x + 9, 0, x + 9, 9, x, 9]], base: 0, height, color, pitched: true })
const solids = solidsOf([...Array.from({ length: 20 }, (_v, i) => house(i * 30)), house(700, 0x123456), house(800, -1, 80)])

describe('a city in its climate', () => {
  it('is as it was where it is temperate', () => { expect(dressedFor(solids, 'meadow')).toBe(solids) })
  it('has the walls and roofs of its country, but for what the map knows and for its towers', () => {
    const south = dressedFor(solids, 'mediterranean')
    expect(new Set(south.slice(0, 20).map((s) => paintOf(s).wall)).size).toBeGreaterThan(2)
    expect(south.slice(0, 20).every((s) => s.parts[0]!.color > 0 && s.parts[0]!.pitched && paintOf(s).roof === s.parts[0]!.roof)).toBe(true)
    expect(south[20]!.parts[0]!.color).toBe(0x123456)
    expect(south[21]).toBe(solids[21])
  })
  it('has flat roofs where those are usual', () => {
    expect(dressedFor(solids, 'mediterranean', true)[0]!.parts[0]!.pitched).toBe(false)
    expect(dressedFor(solids, 'desert')[0]!.parts[0]!.pitched).toBe(false)
  })
  it('plants what grows there', () => {
    const plan: CityPlan = { half: 300, parts: [], roads: [], water: [], green: [[[-200, -200, 200, -200, 200, 200, -200, 200]]] }
    const kinds = (climate: CityPlan['climate']) => treesOf({ ...plan, climate }, () => false, randomOf(3)).stands.all.length
    const one = kinds('meadow')
    expect(kinds('mediterranean')).toBe(one * 2)
    expect(growingIn('desert', []).map(([kind]) => kind)).toEqual(['palm', 'broadleaf'])
  })
})
