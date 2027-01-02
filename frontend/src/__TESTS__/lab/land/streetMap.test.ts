import { describe, expect, it } from 'vitest'
import { offStreet, streetMapOf } from '../../../lab/land/road/field'
import { plotsOf } from '../../../lab/land/road/plots'

const lines = [{ width: 8, line: [-1000, 0, 0, 0, 800, 600] }, { width: 20, line: [-500, -900, -500, 900] }]
const map = streetMapOf(lines)

describe('the streets round a town as one picture', () => {
  it('says how far a place is from the edge of the nearest street', () => {
    // Between its points, 4 m apart, the middle of a narrow street is a little flatter than it is.
    expect(offStreet(map, -800, 0)!).toBeLessThan(-1.5)
    expect(offStreet(map, -800, 15)!).toBeCloseTo(11, 0)
    expect(offStreet(map, -500, 400)!).toBeLessThan(-7.5)
    expect(offStreet(map, 2000, -2000)!).toBeGreaterThan(29)
    expect(offStreet(map, 9000, 0)).toBeNull()
  })
  const plots = plotsOf(map, () => 1)
  it('has houses along its streets and none on them, the same each time', () => {
    expect(plots.length).toBeGreaterThan(80)
    expect(plotsOf(map, () => 1)).toEqual(plots)
    const first = plots.filter((p) => p.x < -20)
    expect(first.every((p) => Math.abs(p.z) > 9 && Math.abs(p.z) < 30)).toBe(true)
    // No main road has doors on it.
    expect(plots.every((p) => offStreet(map, p.x, p.z)! > -11)).toBe(true)
  })
  it('varies its plots, leaves nobody where nobody lives, and builds a great city closer and behind', () => {
    expect(new Set(plots.map((p) => p.wide.toFixed(2))).size).toBeGreaterThan(10)
    expect(plotsOf(map, () => 0)).toEqual([])
    expect(plotsOf(map, () => 1, 1, (x, z) => offStreet(map, x, z)!).length).toBeGreaterThan(plots.length * 1.5)
  })
})
