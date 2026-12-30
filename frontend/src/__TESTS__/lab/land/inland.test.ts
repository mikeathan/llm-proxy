import { describe, expect, it } from 'vitest'
import { formShape, shoreOf } from '../../../lab/land/forms'

const SIZE = 400
const grid = Array.from({ length: 41 }, (_v, i) => (i - 20) * 10)
const all = (height: (x: number, z: number) => number) => grid.flatMap((x) => grid.map((z) => height(x, z)))

describe('the shapes of land away from the sea', () => {
  it.each(['mountains', 'valley', 'hills'] as const)('%s are dry land with no sea', (form) => {
    const shape = formShape(form, SIZE, 0, 3)
    expect(shape.dry).toBe(true)
    expect(Math.min(...all(shape.height))).toBeGreaterThan(0)
  })
  it('has mountains much higher than hills, and a valley low along its middle', () => {
    const top = (form: 'mountains' | 'hills') => Math.max(...all(formShape(form, SIZE, 0, 3).height))
    expect(top('mountains')).toBeGreaterThan(top('hills') * 2)
    const { height } = formShape('valley', SIZE, 0, 3)
    for (const x of [-100, 0, 100]) expect(height(x, -170) + height(x, 170)).toBeGreaterThan(6 * height(x, 0))
  })
  it('holds a lake in the middle with land all round it', () => {
    const { height, dry } = formShape('lake', SIZE, 0, 3)
    expect(dry).toBeFalsy()
    expect(height(0, 0)).toBeLessThan(-4)
    for (const v of grid) for (const [x, z] of [[-200, v], [200, v], [v, -200], [v, 200]] as const) expect(height(x, z)).toBeGreaterThan(0)
  })
  it('has a river from one side to the other, with a bank on each', () => {
    const { height } = formShape('river', SIZE, 0, 3)
    for (const x of grid) {
      expect(Math.min(...grid.map((z) => height(x, z)))).toBeLessThan(0)
      expect(height(x, -200)).toBeGreaterThan(0)
      expect(height(x, 200)).toBeGreaterThan(0)
    }
  })
  it('finds the shore of a lake from the water outwards', () => {
    const shape = formShape('lake', SIZE, 0, 3)
    const at = shoreOf(SIZE, 0, shape.height, 0, shape.inner)
    expect(at.x).toBeGreaterThan(40)
    expect(at.x).toBeLessThan(180)
  })
})

describe('the settings of a shape', () => {
  const sample = (settings: object) => all(formShape('island', SIZE, 0, 3, undefined, settings).height)
  it('are the plain shape where none is said', () => {
    expect(sample({ rough: 0.5, cliffs: 0.5, beach: 0.5, islets: 3 })).toEqual(sample({}))
  })
  it.each(['rough', 'cliffs', 'beach'])('%s changes the land', (name) => {
    expect(sample({ [name]: 1 })).not.toEqual(sample({ [name]: 0 }))
  })
  it('counts the islets off the shore, up to eight', () => {
    expect(sample({ islets: 0 })).not.toEqual(sample({ islets: 8 }))
    expect(sample({ islets: 50 })).toEqual(sample({ islets: 8 }))
  })
  it('keeps the sea at the edge however rough and with however many islets', () => {
    for (let seed = 0; seed < 12; seed++) {
      const { height } = formShape('island', SIZE, 0, seed, undefined, { rough: 1, islets: 8, beach: 1 })
      for (const v of grid) for (const [x, z] of [[-200, v], [200, v], [v, -200], [v, 200]] as const) expect(height(x, z), `seed ${seed} at ${x},${z}`).toBeLessThan(0)
    }
  })
})

describe('what lies beyond the square of a form inland', () => {
  it.each(['mountains', 'valley', 'hills'] as const)('goes on as %s, with no edge drawn out into bars', (form) => {
    const shape = formShape(form, SIZE, 0, 3)
    expect(shape.endless).toBe(true)
    // It is another height further out, and not that of the edge.
    expect(new Set([200, 260, 320, 380].map((x) => Math.round(shape.height(x, 90)))).size).toBeGreaterThan(1)
  })
  it('keeps the middle of the mountains lower than what stands round it, for what a page puts there', () => {
    const { height } = formShape('mountains', SIZE, 0, 3)
    const top = (from: number, to: number) => Math.max(...grid.flatMap((x) => grid.map((z) => (Math.hypot(x, z) >= from && Math.hypot(x, z) < to ? height(x, z) : 0))))
    expect(top(0, 60)).toBeLessThan(top(120, 220) * 0.6)
  })
})
