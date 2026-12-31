import { Object3D } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { shelterOf } from '../../../lab/field/shelter'

describe('what a blast is hidden by', () => {
  it('asks the ground nothing about a place it has answered for, over more places than the ground of a city has', () => {
    const ground = vi.fn((x: number) => (x > 40 && x < 50 ? 40 : 0))
    const hidden = shelterOf(new Object3D(), 1, 0, 0, 0, ground)(100)
    const places = Array.from({ length: 70_000 }, (_v, i) => [60 + (i % 700), Math.floor(i / 700) * 3] as const)
    const first = places.map(([x, z]) => hidden(x, z))
    expect(first[0]).toBe(true)
    ground.mockClear()
    expect(places.map(([x, z]) => hidden(x, z))).toEqual(first)
    expect(ground).not.toHaveBeenCalled()
  })

  it('answers apart for what is low and what stands high at the same place', () => {
    const hidden = shelterOf(new Object3D(), 1, 0, 0, 0, (x) => (x > 40 && x < 50 ? 20 : 0))(100)
    expect(hidden(80, 0, 0, 2)).toBe(true)
    expect(hidden(80, 0, 0, 200)).toBe(false)
  })
})
