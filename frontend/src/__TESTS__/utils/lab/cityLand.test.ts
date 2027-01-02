import { describe, expect, it } from 'vitest'
import { tileOf } from '../../support/mapTile'
import { offStreet } from '../../../lab/land/road/field'
import { fill, heightSquares, highOf, LAND, LAND_HALF, landOfMap, landSquares, riseOfMap } from '../../../utils/lab/cityLand'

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
  it('goes over evenly between the heights of the map, also from one of its squares to the next', () => {
    const side = 512
    const tiles = heightSquares(BATH).map((square) => ({ square, side, metres: Float32Array.from({ length: side * side }, (_v, i) => (square.x - heightSquares(BATH)[0]!.x) * side + (i % side)) }))
    const rise = riseOfMap(BATH, tiles)!
    const n = Math.sqrt(rise.length)
    const row = Array.from(rise.slice(((n - 1) / 2) * n, ((n - 1) / 2) * n + n))
    const steps = row.slice(2, -1).map((y, i) => y - row[i + 1]!)
    // A slope without a step in it, as fine as the map has it.
    expect(Math.max(...steps) - Math.min(...steps)).toBeLessThan(0.01)
    expect((2 * LAND_HALF) / (n - 1)).toBeLessThanOrEqual(25)
  })
  it('has the real streets round the place, one by one, and bare rock as what it is', () => {
    const street = { type: 2 as const, rings: [[[0, 2048], [4096, 2048]]] as [number, number][][], tags: { class: 'minor' } }
    const body = tileOf({ transportation: [street, { ...street, tags: { class: 'minor', brunnel: 'tunnel' } }], landcover: [{ type: 3, rings: [[[0, 0], [900, 0], [900, 900], [0, 900]]], tags: { class: 'rock' } }] })
    const { streets, kinds } = landOfMap(BATH, landSquares(BATH).map((square) => ({ square, body })), null)
    // One through the middle of each square it is asked in, straight across it: none where there is a tunnel.
    expect(streets!.lines.length).toBeGreaterThan(0)
    expect(streets!.lines.length).toBeLessThanOrEqual(landSquares(BATH).length)
    expect(streets!.lines.some(({ line: [, z] }) => Math.abs(z!) < 3900 && offStreet(streets!, 0, z!)! < 0)).toBe(true)
    expect(kinds.includes(LAND.rock)).toBe(true)
  })
  it('has the runways near by among its streets, as wide as they are, since no band of cells is laid there', () => {
    const body = tileOf({ aeroway: [{ type: 2, rings: [[[0, 2048], [4096, 2048]]], tags: { class: 'runway' } }] })
    const { lines } = landOfMap(BATH, landSquares(BATH).map((square) => ({ square, body })), null).streets!
    expect(lines.length).toBeGreaterThan(0)
    expect(lines.every((l) => l.width > 40)).toBe(true)
  })
  it('knows how high the place itself lies', () => {
    expect(highOf(BATH, [])).toBe(0)
    expect(highOf(BATH, heightSquares(BATH).map((square) => ({ square, side: 4, metres: new Float32Array(16).fill(2400) })))).toBe(2400)
  })
})
