import { describe, expect, it } from 'vitest'
import { thickFlow } from '../../../lab/liquid/flow'
import { KINDS } from '../../../lab/liquid/kinds'

const SIZE = 40
const slope = (x: number) => 8 - x * 0.4
const make = (kind: keyof typeof KINDS, ground: (x: number, z: number) => number = slope) => thickFlow({ size: SIZE, cells: 80, ground, ...KINDS[kind] })
type Flow = ReturnType<typeof make>
const run = (flow: Flow, seconds: number) => { for (let t = 0; t < seconds; t += 1 / 60) flow.advance(1 / 60) }
const sum = (a: Float32Array) => a.reduce((s, v) => s + v, 0)
/** How far down the slope (+x) it has come. */
const front = (flow: Flow) => {
  let most = -Infinity
  for (let i = 0; i < flow.depth.length; i++) if (flow.depth[i]! + flow.rock[i]! > flow.usual * 0.2) most = Math.max(most, flow.xOf(i))
  return most
}

describe('a thick liquid', () => {
  it('keeps what was poured, wherever it goes', () => {
    const flow = make('honey', (x, z) => (x * x + z * z) / 60)
    flow.pour(6, 0, 3, 1)
    const poured = sum(flow.depth)
    expect(poured).toBeGreaterThan(0)
    run(flow, 10)
    expect(sum(flow.depth)).toBeCloseTo(poured, 1)
  })

  it('runs down as a stream that is longer than it is wide', () => {
    const flow = make('lava')
    flow.source(-14, 0, { radius: 1.5 })
    run(flow, 12)
    let wide = 0
    for (let i = 0; i < flow.depth.length; i++) if (flow.depth[i]! + flow.rock[i]! > flow.usual * 0.2) wide = Math.max(wide, Math.abs(flow.zOf(i)))
    expect(front(flow)).toBeGreaterThan(-6)
    expect(front(flow) + 14).toBeGreaterThan(wide * 1.3)
  })

  it('goes the same way at any scale of the scene', () => {
    const far = [1, 50].map((by) => {
      const flow = thickFlow({ size: SIZE * by, cells: 80, ground: (x) => slope(x / by) * by, ...KINDS.mud })
      flow.source(-14 * by, 0, { radius: 1.5 * by })
      run(flow, 6)
      return front(flow) / by
    })
    expect(far[1]).toBeCloseTo(far[0]!, 1)
  })

  it('cools to rock that later flows go over or round, and only where it is hot', () => {
    const lava = make('lava')
    lava.pour(-10, 0, 2, 0.6)
    run(lava, 90)
    expect(sum(lava.rock)).toBeGreaterThan(0)
    expect(sum(lava.depth)).toBeLessThan(sum(lava.rock) * 0.01)
    const mud = make('mud')
    mud.pour(-10, 0, 2, 0.6)
    run(mud, 20)
    expect(sum(mud.rock)).toBe(0)
  })

  it('is hottest where it comes out', () => {
    const flow = make('lava')
    flow.source(-14, 0, { radius: 1.5 })
    run(flow, 15)
    const [source, end] = [flow.indexOf(-14, 0), flow.indexOf(front(flow) - 0.5, 0)]
    expect(flow.heat[source]).toBeGreaterThan(0.9)
    expect(flow.heat[end]).toBeLessThan(flow.heat[source]!)
  })

  it('hardens at once where there is water', () => {
    const cooled = [false, true].map((wet) => {
      const flow = make('lava')
      flow.wet = wet ? () => true : null
      flow.pour(-10, 0, 2, 0.6)
      run(flow, 5)
      return sum(flow.rock)
    })
    expect(cooled[1]).toBeGreaterThan(cooled[0]! * 2)
  })

  it('stops when its source is shut, and starts again from nothing with the sources it has', () => {
    const flow = make('oil')
    const source = flow.source(-14, 0, { radius: 1.5 })
    run(flow, 1)
    const first = sum(flow.depth)
    source.rate = 0
    run(flow, 1)
    expect(sum(flow.depth)).toBeCloseTo(first, 1)
    flow.reset()
    expect(sum(flow.depth)).toBe(0)
    source.rate = 1
    run(flow, 1)
    expect(sum(flow.depth)).toBeCloseTo(first, 1)
  })

  it('is not spoilt by a number a page left out', () => {
    const flow = make('lava', (x) => (x > 5 ? NaN : -x))
    flow.pour(NaN, 0, 1, 1)
    flow.pour(0, 0, 2, NaN)
    flow.pour(0, 0, 0, 1)
    flow.source(0, 0, { radius: 2, rate: NaN })
    flow.source(0, 0).x = NaN
    run(flow, 1)
    for (const a of [flow.depth, flow.heat, flow.rock]) expect(a.every(Number.isFinite)).toBe(true)
  })
})
