import { Vector2 } from 'three'
import { describe, expect, it } from 'vitest'
import { shakeOf } from '../../../lab/city/shake'

function made(metre = 1) {
  const moved = new Vector2()
  const shake = shakeOf(moved, metre)
  /** Where it was at each of so many steps of 0.05 s, with `call` before each. */
  const run = (seconds: number, call?: () => void) => Array.from({ length: Math.round(seconds / 0.05) }, () => {
    call?.()
    shake.step(0.05)
    return moved.x
  })
  return { shake, moved, run }
}

describe('a quake in a city', () => {
  it('swings what is high to both sides, though the page always says the same', () => {
    const { shake, run } = made()
    const seen = run(2, () => shake.set(3, 0))
    expect(Math.max(...seen)).toBeGreaterThan(1)
    expect(Math.min(...seen)).toBeLessThan(-1)
  })

  it('never bends a house over, however much is asked for', () => {
    const { shake, run } = made(0.1)
    // 2.5 and -7 units of a city whose metre is a tenth: 25 and 70 metres at 100 metres of height.
    const seen = run(2, () => shake.set(2.5, -7))
    expect(Math.max(...seen.map(Math.abs))).toBeLessThanOrEqual(6)
  })

  it('stands all upright again soon after the page stops asking', () => {
    const { shake, moved, run } = made()
    run(1, () => shake.set(3, 2))
    run(2)
    expect(moved.length()).toBeLessThan(0.05)
  })

  it('is over at once at a Start again, and bears what is no number', () => {
    const { shake, moved, run } = made()
    run(0.3, () => shake.set(3, 0))
    shake.reset()
    expect(moved.length()).toBe(0)
    shake.set('x', NaN)
    run(0.3)
    expect(moved.length()).toBe(0)
  })
})
