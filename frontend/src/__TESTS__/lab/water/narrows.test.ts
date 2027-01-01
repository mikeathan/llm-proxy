import { describe, expect, it, vi } from 'vitest'
import { Scene } from 'three'
import { narrowsOf } from '../../../lab/water/narrows'
import { standingIn } from '../../../lab/water/standing'
import { shallowWater } from '../../../lab/water/water'

const N = 41
const CELL = 7
const SIZE = CELL * (N - 1)

/** Dry flat land with a heap of water at its left, which runs out over it. */
function flood(build: (water: ReturnType<typeof shallowWater>) => void = () => {}) {
  const water = shallowWater(SIZE, N, -5, () => 0)
  build(water)
  for (let i = 0; i < N * N; i++) if (water.xOf(i) < -90) water.depth[i] = 5
  return water
}
const run = (water: ReturnType<typeof shallowWater>, seconds: number) => { for (let t = 0; t < seconds; t += 1 / 30) water.advance(1 / 30) }
const at = (water: ReturnType<typeof shallowWater>, x: number, z: number) => water.depth[water.indexOf(x, z)]!
const all = (water: ReturnType<typeof shallowWater>) => water.depth.reduce((sum, d) => sum + d, 0)
/** A row of houses 9 metres deep across the land, each narrower than two cells, with a street of 14 metres through the middle. */
const row = (water: ReturnType<typeof shallowWater>) => {
  const walls: { remove(): void }[] = []
  for (let z = 12; z < SIZE / 2 + 10; z += 10) for (const side of [-1, 1]) walls.push(water.narrow(0, side * z, 9, 10, 0, 8))
  return walls
}

describe('houses smaller than the squares of the water', () => {
  it('close the share of a side that they stand across, and open it again', () => {
    const narrows = narrowsOf(N, CELL, SIZE)
    const i = ((N - 1) / 2) * N + (N - 1) / 2
    expect(narrows.passes(0, i, 2, 2)).toBe(2)
    // Half of the side from the middle cell to the next along x.
    const house = narrows.add(CELL / 2, CELL / 2, 4, CELL, 0, 6)
    expect(narrows.passes(0, i, 2, 2)).toBeCloseTo(1)
    // What stands higher than its roof goes over it.
    expect(narrows.passes(0, i, 8, 8)).toBeCloseTo(4 + 1)
    const twin = narrows.add(CELL / 2, CELL / 2, 4, CELL, 0, 6)
    house.remove()
    expect(narrows.passes(0, i, 2, 2)).toBeCloseTo(1)
    twin.remove()
    expect(narrows.passes(0, i, 2, 2)).toBe(2)
  })
  it('let a flood through their street first, and hold it back behind them', () => {
    const [open, town] = [flood(), flood(row)]
    run(open, 16)
    run(town, 16)
    expect(at(open, 21, 70)).toBeGreaterThan(0.3)
    expect(at(town, 21, 0)).toBeGreaterThan(0.3)
    expect(at(town, 21, 70)).toBeLessThan(0.1 * at(town, 21, 0))
    // It is dammed up before the houses.
    expect(at(town, -14, 70)).toBeGreaterThan(at(open, -14, 70))
  })
  it('make and lose no water', () => {
    // Away from the edges, over which a flood runs on.
    const town = shallowWater(SIZE, N, -5, () => 0)
    row(town)
    for (let i = 0; i < N * N; i++) if (Math.abs(town.xOf(i) + 45) < 25 && Math.abs(town.zOf(i)) < 60) town.depth[i] = 5
    const before = all(town)
    run(town, 3.5)
    expect(at(town, 7, 0)).toBeGreaterThan(0.3)
    expect(all(town) / before).toBeCloseTo(1, 2)
  })
  it('let it run over where they stood once they are down', () => {
    let walls: { remove(): void }[] = []
    const town = flood((water) => { walls = row(water) })
    run(town, 5)
    for (const wall of walls) wall.remove()
    run(town, 11)
    expect(at(town, 21, 70)).toBeGreaterThan(0.3)
  })
  it('are told of by every house of a city that is too small to be gone round, until it is down', () => {
    const scene = new Scene()
    const house = { x: 0, z: 0, width: 8, depth: 8, turn: 0.3, height: 7 }
    Object.assign(scene.userData, { metre: 1, bed: { size: SIZE, cells: N, land: new Float32Array(N * N) }, city: { standing: [house] } })
    const [block, remove] = [vi.fn(), vi.fn()]
    const narrow = vi.fn((..._where: (number | undefined)[]) => ({ remove }))
    const standing = standingIn(scene, block, () => {}, narrow)
    standing.step(1, 1)
    expect(block).not.toHaveBeenCalled()
    expect(narrow.mock.calls).toEqual([[0, 0, 8, 8, 0.3, 7]])
    house.height = 1
    standing.step(1, 2)
    expect(remove).toHaveBeenCalledTimes(1)
  })
})
