import { describe, expect, it, vi } from 'vitest'
import { coverOf } from '../../../lab/water/cover'
import { filmOf, ROUGH, shallowWater } from '../../../lab/water/water'
import type { LabSceneShares } from '../../../types/lab'

// How water spreads over the ground, held against what is known of it: it knows nothing of the squares it is worked out in, and takes its way by what it runs over.

vi.setConfig({ testTimeout: 60_000 })

const made = (size: number, cells: number, ground: (x: number, z: number) => number) => {
  const water = shallowWater(size, cells, -50, ground)
  water.film = filmOf(size, 1)
  return water
}
const run = (water: ReturnType<typeof made>, seconds: number, also = () => {}) => { for (let k = 0; k < seconds * 30; k++) { also(); water.advance(1 / 30) } }
/** How far out water stands deeper than `deep`, this way. */
const reach = (water: ReturnType<typeof made>, way: number, most: number, deep = 0.1) => {
  let far = 0
  for (let r = 0; r < most; r += 0.5) if (water.depth[water.indexOf(Math.cos(way) * r, Math.sin(way) * r)]! > deep) far = r
  return far
}
const turned = (degrees: number) => (degrees * Math.PI) / 180

describe('water let go on a plain', () => {
  it.each([96, 128])('spreads in a circle, as far and as deep as it does, on a grid of %s', (cells) => {
    const water = made(400, cells, () => 0)
    for (let i = 0; i < water.depth.length; i++) if (Math.hypot(water.xOf(i), water.zOf(i)) < 40) water.depth[i] = 5
    run(water, 10)
    const ways = [0, 22.5, 45, 67.5, 90, 135, 180, 225, 270, 315].map((d) => reach(water, turned(d), 198))
    expect(Math.max(...ways) - Math.min(...ways)).toBeLessThan(0.08 * Math.max(...ways))
    // A heap 5 m high and 80 m wide, worked out along its radius alone on a grid of an eighth of a metre: 99.8 m out after ten seconds, and so deep on the way.
    for (const far of ways) expect(Math.abs(far - 99.8)).toBeLessThan(7)
    for (const way of [0, 45]) for (const [r, deep] of [[20, 1.1], [40, 1.11], [60, 0.89], [80, 0.72]] as const) {
      const here = water.depth[water.indexOf(Math.cos(turned(way)) * r, Math.sin(turned(way)) * r)]!
      expect(Math.abs(here - deep)).toBeLessThan(0.2)
    }
  })
  it.each([0, 30, 45])('runs straight down a slope that lies at %s degrees, at the speed the ground lets it have', (way) => {
    const [c, s] = [Math.cos(turned(way)), Math.sin(turned(way))]
    const water = made(300, 96, (x, z) => 100 - 0.3 * (x * c + z * s))
    water.depth.fill(0.5)
    run(water, 8)
    const i = water.indexOf(0, 0)
    const [x, z] = [water.runX(i), water.runZ(i)]
    expect(Math.abs(Math.atan2(z, x) - turned(way))).toBeLessThan(turned(1.5))
    const speed = (0.5 ** (2 / 3) * Math.sqrt(0.3)) / Math.sqrt(ROUGH)
    expect(Math.abs(Math.hypot(x, z) - speed)).toBeLessThan(0.07 * speed)
  })
  it('runs as far to the left as to the right', () => {
    const water = made(200, 97, () => 0)
    for (let i = 0; i < water.depth.length; i++) if (Math.abs(water.xOf(i)) < 20) water.depth[i] = 3
    run(water, 4)
    for (const r of [10, 30, 50, 70]) expect(water.depth[water.indexOf(r, 0)]!).toBeCloseTo(water.depth[water.indexOf(-r, 0)]!, 3)
  })
})

describe('what it runs over', () => {
  const over = (shares: object) => {
    const water = made(300, 96, () => 0)
    coverOf(water, 300, 96, shares as LabSceneShares)
    for (let i = 0; i < water.depth.length; i++) if (Math.hypot(water.xOf(i), water.zOf(i)) < 30) water.depth[i] = 2
    run(water, 25)
    return { far: reach(water, 0, 148, 0.05), left: water.depth.reduce((a, b) => a + b, 0) }
  }
  const land = (cover: string, trees = 0) => ({ land: { metre: 1, cover: () => cover, roots: (_x: number, _z: number, _far: number, to: (r: object) => void) => { for (let k = 0; k < trees; k++) to({ what: 'tree', x: ((k * 0.618) % 1) * 300 - 150, z: ((k * 0.7549) % 1) * 300 - 150 }) } } })
  /** How fast a flood half a metre deep comes to run down a street, a field or a wood that falls a little. */
  const pace = (shares: object) => {
    const water = made(600, 96, (x) => 100 - 0.05 * x)
    coverOf(water, 600, 96, shares as LabSceneShares)
    water.depth.fill(0.5)
    run(water, 12)
    return water.runX(water.indexOf(0, 0))
  }
  it('a street lets it race, a field holds it, and a wood holds it far more', () => {
    const [paved, grass, wood] = [pace(land('paved')), pace(land('grass')), pace(land('grass', 9000))]
    expect(paved).toBeGreaterThan(grass * 1.25)
    expect(grass).toBeGreaterThan(wood * 2)
  })
  it('sand drinks it, and a street does not', () => {
    expect(over(land('sand')).left).toBeLessThan(0.97 * over(land('paved')).left)
  })
})

describe('a hole dug under it', () => {
  it('fills from what lies round it, and the sea is whole again at a new start', () => {
    let deep = 0
    const water = made(100, 64, (x, z) => (Math.hypot(x, z) < 10 ? -deep : 0))
    water.depth.fill(1)
    water.start.fill(1)
    water.advance(1 / 30)
    deep = 4
    water.redig()
    const hole = () => { const i = water.indexOf(0, 0); return water.floor[i]! + water.depth[i]! }
    expect(hole()).toBeCloseTo(-3, 1)
    run(water, 12)
    expect(hole()).toBeGreaterThan(0.3)
    deep = 0
    water.reset()
    water.redig()
    expect(hole()).toBeCloseTo(1, 3)
  })
})
