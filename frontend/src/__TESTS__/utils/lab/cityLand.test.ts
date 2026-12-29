import { describe, expect, it } from 'vitest'
import { fill, heightSquares, LAND, LAND_HALF, landOfMap, landSquares, riseOfMap } from '../../../utils/lab/cityLand'

const BATH = { lat: 51.38, lon: -2.36 }

describe('the country round a real city', () => {
  it('fills an area with its holes left out, and nothing past the grid', () => {
    const grid = new Uint8Array(100)
    fill(grid, 10, [[[-3, 1], [9, 1], [9, 9], [-3, 9]], [[3, 3], [6, 3], [6, 6], [3, 6]]], LAND.wood)
    expect(grid[2 * 10 + 0]).toBe(LAND.wood)
    expect(grid[4 * 10 + 4]).toBe(LAND.open)
    expect(grid[0]).toBe(LAND.open)
    expect(grid[2 * 10 + 9]).toBe(LAND.open)
  })
  it('asks for few squares, far enough round a British place', () => {
    for (const squares of [landSquares(BATH), heightSquares(BATH)]) {
      expect(squares.length).toBeGreaterThan(0)
      expect(squares.length).toBeLessThanOrEqual(16)
    }
  })
  it('is open country where the map has nothing', () => {
    const land = landOfMap(BATH, [], null)
    expect(land.half).toBe(LAND_HALF)
    expect(land.kinds).toHaveLength(land.n * land.n)
    expect(land.kinds.some((k) => k !== LAND.open)).toBe(false)
  })
  it('counts its heights from the place itself, and says nothing without them', () => {
    expect(riseOfMap(BATH, [])).toBeNull()
    const tiles = heightSquares(BATH).map((square) => ({ square, side: 4, metres: new Float32Array(16).fill(120) }))
    const rise = riseOfMap(BATH, tiles)!
    expect(rise.every((v) => v === 0)).toBe(true)
  })
})
