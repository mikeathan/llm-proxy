import { describe, expect, it } from 'vitest'
import { FORMS, formShape, shoreOf, summitOf } from '../../lab/land/forms'

const SIZE = 400
/** The share of a square that stands above the sea. */
function dry(height: (x: number, z: number) => number) {
  let [land, all] = [0, 0]
  for (let x = -SIZE / 2; x <= SIZE / 2; x += 5) for (let z = -SIZE / 2; z <= SIZE / 2; z += 5) {
    if (height(x, z) > 0) land++
    all++
  }
  return land / all
}

describe('the whole shapes of land by name', () => {
  it.each(FORMS.filter((f) => f !== 'atoll'))('%s fills much of its square', (form) => {
    expect(dry(formShape(form, SIZE, 0, 3).height)).toBeGreaterThan(0.15)
  })
  it('is the same for the same seed and another for another', () => {
    const at = (seed: number) => [0, 40, 90].map((x) => formShape('island', SIZE, 0, seed).height(x, x / 2))
    expect(at(3)).toEqual(at(3))
    expect(at(4)).not.toEqual(at(3))
  })
  it('is no round disc: its shore lies near on one side and far on another', () => {
    const { height } = formShape('island', SIZE, 0, 3)
    const out = Array.from({ length: 16 }, (_, i) => shoreOf(SIZE, 0, height, (i / 16) * Math.PI * 2)).map((p) => Math.hypot(p.x, p.z))
    expect(Math.max(...out) - Math.min(...out)).toBeGreaterThan(SIZE * 0.08)
  })
  it('has the sea all round it at the edge of its square, but for a coast, whose sea is towards -x', () => {
    for (const form of ['island', 'volcano', 'atoll'] as const) {
      const { height } = formShape(form, SIZE, 0, 3)
      for (let v = -200; v <= 200; v += 20) for (const [x, z] of [[-200, v], [200, v], [v, -200], [v, 200]] as const) expect(height(x, z)).toBeLessThan(0)
    }
    const coast = formShape('coast', SIZE, 0, 3)
    expect(coast.height(-190, 0)).toBeLessThan(0)
    expect(coast.height(190, 0)).toBeGreaterThan(0)
    expect(coast.endless).toBe(true)
  })
  it('has a crater at the top of a volcano, open towards +z', () => {
    const { height } = formShape('volcano', SIZE, 0, 3)
    const summit = summitOf('volcano', SIZE, height)
    expect(summit).toMatchObject({ x: 0, z: 0 })
    expect(height(0, -summit.radius * 1.2)).toBeGreaterThan(summit.y)
    expect(height(0, summit.radius)).toBeLessThan(height(0, -summit.radius))
  })
})
