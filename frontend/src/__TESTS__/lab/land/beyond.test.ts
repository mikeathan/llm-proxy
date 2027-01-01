import { describe, expect, it, vi } from 'vitest'
import { FORMS, formShape } from '../../../lab/land/forms'
import { reliefOf } from '../../../lab/land/relief'

vi.setConfig({ testTimeout: 60_000 })

// Beyond the square of a page the land goes on. Its edge may not be drawn out into bars that run straight to the horizon.

/** How uneven a line of heights is from place to place, whatever it does on the whole. */
const fine = (y: readonly number[]) => Math.sqrt(y.slice(2, -2).reduce((sum, _v, i) => sum + (y[i + 2]! - (y[i]! + y[i + 1]! + y[i + 2]! + y[i + 3]! + y[i + 4]!) / 5) ** 2, 0) / (y.length - 4))
/** How alike two lines are in that: 1 for the same line farther out. */
function alike(a: readonly number[], b: readonly number[]) {
  const bare = (y: readonly number[]) => y.slice(2, -2).map((_v, i) => y[i + 2]! - (y[i]! + y[i + 1]! + y[i + 2]! + y[i + 3]! + y[i + 4]!) / 5)
  const [p, q] = [bare(a), bare(b)]
  const dot = (m: readonly number[], n: readonly number[]) => m.reduce((sum, v, i) => sum + v * n[i]!, 0)
  return dot(p, q) / Math.sqrt(dot(p, p) * dot(q, q) || 1)
}
const line = (height: (x: number, z: number) => number, x: number, size: number) => Array.from({ length: 121 }, (_v, i) => height(x * size, ((i - 60) / 130) * size))

describe('the land beyond the square', () => {
  it.each(FORMS)('of the form %s has no bars', (form) => {
    for (const seed of [3, 11, 42]) for (const size of [60, 900]) {
      const shape = formShape(form, size, 0, seed)
      const height = reliefOf({ size, height: shape.height, level: shape.dry ? null : 0, around: shape.around, seed, beyond: shape.beyond, endless: shape.endless })
      for (const way of [1, -1]) {
        const [edge, near, far] = [0.5, 0.9, 1.4].map((x) => line(height, way * x, size))
        if (fine(edge!) < 1e-4 * size) continue
        expect(alike(near!, far!) * Math.min(1, fine(far!) / fine(edge!)), `${form} ${seed} ${size} ${way}`).toBeLessThan(0.3)
      }
    }
  })
  it('of a height the page wrote itself has none, begins just as the edge ends, and is a coast where the edge is one', () => {
    const size = 200
    const bumps = (x: number, z: number) => 6 * Math.sin(z / 5) + 4 * Math.cos(x / 7)
    for (const level of [null, 0]) {
      const height = reliefOf({ size, height: (x, z) => bumps(x, z) + 20, level, around: 'plain', seed: 4 })
      for (let i = -60; i <= 60; i++) expect(Math.abs(height(100.001, i * 1.6) - bumps(100, i * 1.6) - 20)).toBeLessThan(0.05)
      expect(fine(line(height, 1.3, size))).toBeLessThan(0.1 * fine(line(height, 0.5, size)))
    }
    // Land to one side, sea to the other, and small islets before the shore.
    const shore = reliefOf({ size, height: (x, z) => bumps(x, z) * 0.5 + z * 0.3, level: 0, around: 'plain', seed: 4 })
    const far = line(shore, 1.3, size)
    expect(Math.max(...far.slice(0, 35))).toBeLessThan(0)
    expect(Math.min(...far.slice(-35))).toBeGreaterThan(0)
    expect(far.filter((y, i) => i > 0 && y > 0 !== far[i - 1]! > 0)).toHaveLength(1)
    expect(Math.max(...far.map((y, i) => (i ? Math.abs(y - far[i - 1]!) : 0)))).toBeLessThan(0.05 * size)
  })
})

describe('the shore of an island', () => {
  it.each(['island', 'great-island', 'volcano', 'archipelago'] as const)('of the form %s is nowhere cut off straight by the square, and lies in it', (form) => {
    const cut: string[] = []
    for (let seed = 1; seed <= 30; seed++) {
      const { height } = formShape(form, 1, 0, seed)
      for (const side of [0, 1, 2, 3]) {
        const at = (off: number, along: number) => (side === 0 ? height(off, along) : side === 1 ? height(-off, along) : side === 2 ? height(along, off) : height(along, -off))
        let [run, longest, began] = [0, 0, NaN]
        for (let along = -0.49; along <= 0.49; along += 0.01) {
          expect(at(0.5, along)).toBeLessThan(0)
          let off = 0.499
          while (off > 0.4 && at(off, along) <= 0) off -= 0.002
          // As far out as it began, to a hair. A round island of the whole square is so for 13 steps, a shore cut off by it for 20 and more.
          if (off > 0.4 && Math.abs(off - began) < 0.005) run++
          else [run, began] = [0, off]
          longest = Math.max(longest, run)
        }
        if (longest > 16) cut.push(`${seed}/${side}: ${longest}`)
      }
    }
    expect(cut).toEqual([])
  })
})
