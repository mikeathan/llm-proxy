import { describe, expect, it } from 'vitest'
import { FORMS, formShape, shoreOf, summitOf } from '../../../lab/land/forms'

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
  it('is a volcano as wide as its square allows, with ridges, small cones on its flanks and a coast that reaches far out here and there', () => {
    for (const seed of [3, 11, 42]) {
      const { height } = formShape('volcano', SIZE, 0, seed)
      expect(dry(height)).toBeGreaterThan(0.52)
      const at = (angle: number, off: number) => height(Math.cos(angle) * off * SIZE, Math.sin(angle) * off * SIZE)
      const round = (off: number) => Array.from({ length: 72 }, (_, i) => at((i / 72) * Math.PI * 2, off))
      expect(Math.max(...round(0.24))).toBeGreaterThan(Math.min(...round(0.24)) * 1.8)
      const out = Array.from({ length: 36 }, (_, i) => shoreOf(SIZE, 0, height, (i / 36) * Math.PI * 2)).map((p) => Math.hypot(p.x, p.z) / SIZE)
      expect(Math.max(...out) - Math.min(...out)).toBeGreaterThan(0.1)
      // A small cone stands clear of the slope round it: a peak above all that lies three steps off. The land is asked once at each place.
      const step = 0.01
      const grid = Array.from({ length: 77 }, (_, i) => Array.from({ length: 77 }, (_, k) => height((i - 38) * step * SIZE, (k - 38) * step * SIZE)))
      let cones = 0
      for (let i = 3; i < 74; i++) for (let k = 3; k < 74; k++) {
        if (Math.hypot(i - 38, k - 38) * step < 0.12) continue
        const y = grid[i]![k]!
        if ([[3, 0], [2, 2], [0, 3], [-2, 2], [-3, 0], [-2, -2], [0, -3], [2, -2]].every(([x, z]) => y > grid[i + x!]![k + z!]! + SIZE * 0.004)) cones++
      }
      expect(cones).toBeGreaterThan(0)
    }
  })
  it('lets what flows out of the crater of a volcano run down to the sea towards +z, with no ridge in its way', () => {
    for (const seed of [3, 11, 42]) {
      const { height } = formShape('volcano', SIZE, 0, seed)
      for (let z = 0.15; z < 0.36; z += 0.05) expect(height(0, z * SIZE)).toBeLessThan(height(0, (z - 0.05) * SIZE))
    }
  })
})
