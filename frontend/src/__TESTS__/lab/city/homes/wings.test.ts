import { describe, expect, it } from 'vitest'
import { wingsOf } from '../../../../lab/city/homes/wings'
import { KIND, shapeOf, solidsOf } from '../../../../lab/city/shapes'

const turned = (ring: number[], by: number) => Array.from({ length: ring.length }, (_v, i) => { const [x, z] = [ring[i - (i % 2)]!, ring[i - (i % 2) + 1]!]; return i % 2 ? x * Math.sin(by) + z * Math.cos(by) : x * Math.cos(by) - z * Math.sin(by) })
const L = [0, 0, 14, 0, 14, 7, 6, 7, 6, 16, 0, 16]

describe('the wings of a house', () => {
  it.each([0, 0.4, 2])('are two long boxes that run through each other for an L, turned by %s', (by) => {
    const wings = wingsOf(turned(L, by))
    expect(wings.map((w) => [Math.round(w.long), Math.round(w.across)])).toEqual([[14, 7], [16, 6]])
    for (const { corners: [a, b, c] } of wings) expect(Math.hypot(b![0] - a![0], b![1] - a![1])).toBeGreaterThan(Math.hypot(c![0] - b![0], c![1] - b![1]))
  })
  it('are one for a box whose corners are a little off, and none for what is round or askew', () => {
    expect(wingsOf([0, 0, 10, 0.3, 10.2, 7, 0, 7.1])).toHaveLength(1)
    expect(wingsOf([0, 0, 10, 0, 14, 8, 0, 8])).toHaveLength(0)
    expect(wingsOf(Array.from({ length: 24 }, (_v, i) => 6 * (i % 2 ? Math.sin : Math.cos)((Math.floor(i / 2) / 12) * Math.PI * 2)))).toHaveLength(0)
  })
  it('each have their own ridge, and together cover the house', () => {
    const g = shapeOf(solidsOf([{ rings: [L], base: 0, height: 9, color: -1, pitched: true }]))
    const [p, look, normal] = [g.attributes.position!, g.attributes.look!, g.attributes.normal!]
    const tiles = Array.from({ length: p.count }, (_v, i) => i).filter((i) => look.getY(i) === KIND.roof && normal.getY(i) < 0.99)
    expect(tiles.length).toBe(16)
    expect(tiles.every((i) => normal.getY(i) > 0.5)).toBe(true)
    expect(Math.max(...tiles.map((i) => p.getY(i)))).toBeCloseTo(9, 5)
    const ridges = new Set(tiles.map((i) => Math.round(p.getY(i) * 10)))
    // The eaves, and a lower ridge over the narrower wing.
    expect(ridges.size).toBe(3)
  })
})
