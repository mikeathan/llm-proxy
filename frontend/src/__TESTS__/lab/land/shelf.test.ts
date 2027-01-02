import { describe, expect, it } from 'vitest'
import { FORMS, formShape } from '../../../lab/land/forms'
import { filmOf, shallowWater } from '../../../lab/water/water'
import type { LabLandForm, LabLandShaping } from '../../../types/lab/land'

// A shelf: shallow sea floor off the beaches, only where a scene asks for one, as wide and as deep as it says (ADR-0225).

const grid = (size: number, height: (x: number, z: number) => number, each = 41) => Array.from({ length: each * each }, (_v, i) => height(((i % each) / (each - 1) - 0.5) * size, (Math.floor(i / each) / (each - 1) - 0.5) * size))
const made = (form: LabLandForm, size: number, more: LabLandShaping = {}, seed = 7) => formShape(form, size, 0, seed, undefined, more).height
/** How wide the water no deeper than `deep` is off three coasts, straight out to sea at many places along them, sorted. */
function widths(size: number, deep: number, more: LabLandShaping) {
  const coasts = [3, 7, 11].map((seed) => made('coast', size, more, seed))
  const step = size / 2000
  return Array.from({ length: 81 }, (_v, k) => {
    const height = coasts[k % 3]!
    const z = (k / 80 - 0.5) * size
    let x = -size / 2
    while (height(x, z) < -deep) x += step
    const from = x
    while (height(x, z) < 0) x += step
    return x - from
  }).sort((a, b) => a - b)
}

describe('a shelf off the shore', () => {
  it.each(FORMS)('is none where none is asked for, and %s is the same to the last digit', (form) => {
    const plain = grid(400, made(form, 400))
    for (const shelf of [undefined, { width: 0, depth: 5 }, { width: 40, depth: 0 }, { width: Number.NaN, depth: 5 }, { width: -4, depth: 5 }, { width: 40 }, { depth: 5 }, 'wide', null]) expect(grid(400, made(form, 400, { shelf } as LabLandShaping))).toEqual(plain)
  })
  it.each([[2500, 200, 7], [6000, 600, 20], [60, 6, 0.2]])('is as wide and as deep as was asked off most of a coast of %d units, and narrow under its cliffs', (size, width, depth) => {
    const asked = widths(size, depth * 1.05, { shelf: { width, depth } })
    const plain = widths(size, depth * 1.05, {})
    const middle = asked[55]!
    expect(middle).toBeGreaterThan(0.95 * width)
    expect(middle).toBeLessThan(1.1 * width)
    expect(plain[55]!).toBeLessThan(0.5 * width)
    // Where a coast that may have no cliffs has no narrow places, it was they that made them.
    const even = widths(size, depth * 1.05, { shelf: { width, depth }, cliffs: 0 })
    expect(asked[4]!).toBeLessThan(0.2 * width)
    expect(even[4]!).toBeGreaterThan(0.95 * width)

  })
  it.each(FORMS)('only ever lifts the floor of the sea, and leaves the land alone: %s', (form) => {
    for (const shelf of [{ width: 40, depth: 4 }, { width: 1e9, depth: 4 }, { width: 40, depth: 1e9 }]) {
      const plain = grid(400, made(form, 400))
      grid(400, made(form, 400, { shelf })).forEach((h, i) => {
        expect(Number.isFinite(h)).toBe(true)
        if (plain[i]! >= 0) expect(h).toBe(plain[i])
        else { expect(h).toBeGreaterThanOrEqual(plain[i]! - 1e-9); expect(h).toBeLessThan(0) }
      })
    }
  })
  it('ends before the square of an island does, so that the deep sea goes on beyond it', () => {
    for (const form of ['island', 'great-island', 'volcano', 'archipelago'] as const) {
      const [plain, asked] = [made(form, 400), made(form, 400, { shelf: { width: 1e9, depth: 4 } })]
      for (let v = -200; v <= 200; v += 10) for (const [x, z] of [[-200, v], [200, v], [v, -200], [v, 200]] as const) expect(asked(x, z)).toBeCloseTo(plain(x, z), 6)
    }
  })
})

/** A wave comes in over a coast 6 km wide, and has come and gone within 100 seconds: the steepest its front gets off the beaches, and how high it stands there, 300 to 500 m out; `late` is how far the water
 * there still swings in the last half minute. No more squares and seconds than it takes: with coverage on a slow computer this runs many times as long. */
function struck(high: number, n: number, shelf?: LabLandShaping['shelf'], seconds = 100) {
  const size = 6000
  const ground = made('coast', size, shelf ? { shelf, cliffs: 0 } : { cliffs: 0 })
  const flow = shallowWater(size, n, 0, ground)
  Object.assign(flow, { metre: 1, film: filmOf(size, 1) })
  const { cell, rest, depth, land } = flow
  const off = Array.from(rest.keys()).filter((i) => rest[i]! > 2 && i % n > 8 && i % n < n - 1 && ground(flow.xOf(i) + 500, flow.zOf(i)) > 0 && ground(flow.xOf(i) + 300, flow.zOf(i)) < 0 && Math.abs(flow.zOf(i)) < 2000)
  const [low, top] = [new Map<number, number>(), new Map<number, number>()]
  let [steep, highest] = [0, 0]
  flow.wave('left', high, 1500)
  for (let k = 0; k < seconds * 15; k++) {
    flow.advance(1 / 15)
    for (const i of off) {
      const h = land[i]! + depth[i]!
      highest = Math.max(highest, h)
      // The front as it comes: it stands over the sea and runs towards the land.
      if (h > 0.3 * high && flow.runX(i) > 0) steep = Math.max(steep, (h - land[i + 1]! - depth[i + 1]!) / cell)
    }
    if (k > (seconds - 30) * 15) for (const i of off) { const h = land[i]! + depth[i]!; low.set(i, Math.min(low.get(i) ?? h, h)); top.set(i, Math.max(top.get(i) ?? h, h)) }
  }
  return { steep, highest, late: off.reduce((s, i) => s + top.get(i)! - low.get(i)!, 0) / off.length }
}
describe('a wave over a shelf', () => {
  // One of 100 m is five times as high as such a shelf is deep, breaks with it or without, and takes no notice of it.
  it.each([[15, 1.3], [30, 1.15], [100, 0.85]])('of %d m has a front as steep as its depth gives it', (high, steeper) => {
    const [plain, asked] = [struck(high, 96), struck(high, 96, { width: 600, depth: 20 })]
    expect(asked.steep).toBeGreaterThan(steeper * plain.steep)
    expect(asked.highest).toBeLessThan(1.15 * plain.highest)
  }, 120_000)
  it('comes to rest after it', () => {
    expect(struck(15, 64, { width: 600, depth: 20 }, 260).late).toBeLessThan(1.5)
  }, 120_000)
})
