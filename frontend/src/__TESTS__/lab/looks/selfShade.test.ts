import { Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { selfShade } from '../../../lab/looks/selfShade'

/** A ball of puffs, and the light each gets, with how far it lies towards the sun, -1 to 1. */
function ball(count: number, radius: number, sun = new Vector3(1, 0, 0), dense = 0.8) {
  let s = 5
  const chance = () => { s = (s * 16807) % 2147483647; return s / 2147483647 }
  const at = new Float32Array(count * 3)
  const order: number[] = []
  while (order.length < count) {
    const p = [chance() * 2 - 1, chance() * 2 - 1, chance() * 2 - 1]
    if (Math.hypot(...p) > 1) continue
    at.set(p.map((v) => v * radius), order.length * 3)
    order.push(order.length)
  }
  const light = new Float32Array(count).fill(NaN)
  selfShade(count)(order, at, () => radius * 0.35, () => dense, sun, light)
  const way = sun.clone().normalize()
  const towards = order.map((i) => new Vector3().fromArray(at, i * 3).dot(way) / radius)
  const mean = (test: (t: number) => boolean) => { const l = order.filter((i) => test(towards[i]!)); return l.reduce((a, i) => a + light[i]!, 0) / l.length }
  return { light, bright: mean((t) => t > 0.6), dark: mean((t) => t < -0.5) }
}

describe('the light within a cloud', () => {
  it.each([[1, 0, 0], [0, 1, 0], [-0.4, 0.5, 0.6]])('is on the side of the sun, wherever that stands: %s %s %s', (x, y, z) => {
    const { bright, dark } = ball(400, 10, new Vector3(x, y, z))
    expect(bright).toBeGreaterThan(0.6)
    expect(dark).toBeLessThan(bright * 0.6)
    expect(dark).toBeGreaterThan(0.15)
  })
  it('is the same for a campfire and a volcano', () => {
    const [small, large] = [ball(300, 0.5), ball(300, 500)]
    small.light.forEach((l, i) => expect(l).toBeCloseTo(large.light[i]!, 3))
  })
  it('gets through a thin haze, and is whole for a puff by itself', () => {
    expect(ball(60, 10, undefined, 0.05).dark).toBeGreaterThan(0.8)
    expect(ball(1, 10).light[0]).toBe(1)
  })
})
