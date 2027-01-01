import { describe, expect, it, vi } from 'vitest'
import { carriedBy } from '../../../lab/water/surf'
import { channelsIn } from '../../../lab/water/flow/channels'
import { filmOf, shallowWater } from '../../../lab/water/water'

// A river that a flood has gone over is a part of the flood, and not an open sea that swallows it (ADR-0223). In the owner's dam scene the last squares before the edge drew the
// river down to its own level: a trench stood open there between two walls of water, and a stripe of white ran over the flood wherever the river lay under it.

vi.setConfig({ testTimeout: 120_000 })
/** A valley 1600 m long with a river `wide` metres across in it, whose lake at the head is let go; in units of which a metre has so many. Its foam is worked out only
 * where it is asked for: that is half of the work, and with coverage on a slow computer all of this runs many times as long. */
function valley(metre: number, n: number, { seconds = 90, lake = 100, rises = 0, foams = false } = {}) {
  const wide = 50
  const size = 1600 * metre
  const ground = (x: number, z: number) => {
    const [a, b] = [x / metre, z / metre]
    const side = Math.max(0, Math.abs(b) - 400)
    return metre * (rises * Math.max(0, a - 700) + 5 - 14 * Math.exp(-(((b - 200) / (wide / 2)) ** 2)) + 0.4 * side + (a < -500 ? 25 + 2 * Math.max(0, -700 - a) : 25 * Math.max(0, 1 - (a + 500) / 100)))
  }
  const flow = shallowWater(size, n, 0, ground)
  Object.assign(flow, { metre, film: filmOf(size, metre), gravity: 9.8 * metre })
  flow.fill(-600 * metre, 0, 200 * metre, 900 * metre, lake * metre)
  const tops = new Float32Array(n * n)
  const carried = carriedBy(flow, n, tops, () => true)
  /** The foam of each cell, summed up over the time. */
  const whites = new Float32Array(n * n)
  const lay = () => { for (let i = 0; i < tops.length; i++) tops[i] = flow.floor[i]! + flow.depth[i]! }
  for (let k = 0; k < seconds * 30; k++) {
    flow.advance(1 / 30)
    if (!foams) continue
    lay()
    carried.update(1 / 30)
    for (let i = 0; i < whites.length; i++) whites[i]! += carried.foam[i]! / (seconds * 30)
  }
  lay()
  /** How high the water stands at a place, in metres, and how white it is. */
  const top = (a: number, b: number) => tops[flow.indexOf(a * metre, b * metre)]! / metre
  const deep = (a: number, b: number) => flow.depth[flow.indexOf(a * metre, b * metre)]! / metre
  const white = (a: number, b: number) => whites[flow.indexOf(a * metre, b * metre)]!
  return { top, deep, white }
}
const across = [-300, -200, -100, 0, 50, 100, 140, 160, 180, 200, 220, 240, 260, 300, 350]

describe.each([[1, 96], [0.1, 64], [5, 64]])('a flood over a river, at %d units a metre in %d squares', (metre, n) => {
  it('goes out over the edge as it came, with no trench along the river and no heap before the edge', () => {
    const { top, deep } = valley(metre, n)
    const line = (a: number) => across.map((b) => +top(a, b).toFixed(1))
    const [inside, edge] = [line(600), line(795)]
    expect(deep(600, 0)).toBeGreaterThan(2)
    expect(Math.max(...edge) - Math.min(...edge)).toBeLessThan(Math.max(...inside) - Math.min(...inside) + 1.5)
    for (const b of across) expect(deep(795, b)).toBeLessThan(1.25 * deep(600, b) + 0.5)
  })
})

describe('the edge of the square', () => {
  it.each([0.002, 0.01])('is no wall to a flood where the land rises to it by %f: it runs on over that', (rises) => {
    const { deep } = valley(0.1, 64, { rises })
    for (const b of across) expect(deep(795, b)).toBeLessThan(1.35 * deep(600, b) + 0.5)
    // Held back there, it filled the whole valley, 21 m deep.
    expect(deep(600, 0)).toBeLessThan(8)
  })
  it('holds what stands in a hollow before it, where the land rises beyond its reach', () => {
    const flow = shallowWater(960, 96, 0, (x) => 5 + 0.1 * Math.max(0, x - 300))
    Object.assign(flow, { metre: 1, film: filmOf(960, 1) })
    // Two metres deep at the edge, and as deep as it lies all the way there.
    for (let i = 0; i < flow.depth.length; i++) flow.depth[i] = Math.max(0, 25 - flow.land[i]!)
    for (let k = 0; k < 20; k++) flow.advance(1 / 30)
    expect(flow.depth[flow.indexOf(480, 0)]!).toBeGreaterThan(1.9)
  })
})

describe('a river under a flood', () => {
  it('is no whiter than the flood beside it', () => {
    const { white } = valley(0.1, 96, { seconds: 60, lake: 160, foams: true })
    const mean = (b: number) => [-200, -100, 0, 100, 200, 300, 400].reduce((s, a) => s + white(a, b) / 7, 0)
    expect(mean(0)).toBeGreaterThan(0.02)
    expect(mean(200)).toBeLessThan(Math.max(mean(100), mean(300)) + 0.05)
  })
})

describe('still water', () => {
  const n = 96
  /** How drowned each cell is where water 2 deep lies as `wet` says and a flood has lifted it by so much. */
  function under(wet: (x: number, z: number) => boolean, lifted: number) {
    const still = Float32Array.from({ length: n * n }, (_v, i) => (wet(i % n, Math.floor(i / n)) ? 2 : 0))
    const { drowned } = channelsIn(n, still, still.map((d) => d + lifted))
    return (x: number, z: number) => drowned(z * n + x)
  }
  it('is a river from bank to bank, whichever way it runs, and drowned only under a flood', () => {
    const [along, aslant] = [(_x: number, z: number) => Math.abs(z - 40) < 3, (x: number, z: number) => Math.abs(x - z) < 4]
    expect(under(along, 2)(50, 40)).toBe(1)
    expect(under(along, 2)(n - 1, 40)).toBe(1)
    expect(under(aslant, 2)(50, 50)).toBe(1)
    expect(under(along, 0)(50, 40)).toBe(0)
    expect(under(along, 0.2)(50, 40)).toBeCloseTo(0.2)
  })
  it('is a sea where it is wide, or goes on beyond the edge, however high a wave stands over it', () => {
    expect(under(() => true, 9)(50, 50)).toBe(0)
    expect(under((x) => x < 40, 9)(3, 50)).toBe(0)
    expect(under((x) => x < 4, 9)(2, 50)).toBe(0)
    // A bay is a part of the sea before it, and a river is one again some way up from its mouth.
    const [bay, mouth] = [(x: number, z: number) => x < 40 || (x < 44 && Math.abs(z - 40) < 3), (x: number, z: number) => x < 40 || Math.abs(z - 40) < 3]
    expect(under(bay, 9)(42, 40)).toBeLessThan(0.25)
    expect(under(mouth, 9)(42, 40)).toBeLessThan(0.25)
    expect(under(mouth, 9)(70, 40)).toBe(1)
    // All round an island.
    expect(under((x, z) => Math.hypot(x - 48, z - 48) > 30, 9)(48, 10)).toBe(0)
    expect(under((_x, z) => Math.abs(z - 40) < 12, 9)(50, 40)).toBe(0)
  })
})

describe('an open sea at the edge of its square', () => {
  it('comes in again at full speed where it has drawn back', () => {
    const n = 48
    const water = shallowWater(480, n, 0, () => -10)
    water.push(0, 0, 1, 0.001)
    water.depth.fill(7)
    for (let k = 0; k < 10; k++) water.advance(1 / 30)
    // Held to what runs out alone, as a river under a flood is, the edge came to 9.13.
    expect(water.depth[water.indexOf(-240, 0)]).toBeGreaterThan(9.3)
  })
})
