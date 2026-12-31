import { BoxGeometry, Mesh, Object3D } from 'three'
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

  /** A scene with one slab across the line from the middle, 40 m out, from `low` to `high`. */
  const slab = (low: number, high: number) => {
    const scene = new Object3D()
    const wall = new Mesh(new BoxGeometry(2, high - low, 100))
    wall.position.set(40, (low + high) / 2, 0)
    scene.add(wall)
    scene.updateMatrixWorld()
    return scene
  }

  it('answers apart for what stands on the ground and what stands high up at the same place', () => {
    const hidden = shelterOf(slab(0, 10), 1, 0, 0)(100)
    expect(hidden(80, 0, 0, 4)).toBe(true)
    expect(hidden(80, 0, 50, 4)).toBe(false)
  })

  it('is not hidden by what hangs in the air over the way there', () => {
    expect(shelterOf(slab(20, 25), 1, 0, 0)(100)(80, 0, 0, 4)).toBe(false)
  })

  it('is hidden by a high wall from a blast a little above the ground, and not by a low one from one far up', () => {
    expect(shelterOf(slab(0, 50), 1, 0, 0, 5)(100)(80, 0, 0, 4)).toBe(true)
    expect(shelterOf(slab(0, 30), 1, 0, 0, 300)(100)(80, 0, 0, 4)).toBe(false)
  })

  it('stands on the floor of what it hides where there is no land, however high that floor', () => {
    expect(shelterOf(slab(100, 110), 1, 0, 0)(100)(80, 0, 100, 4)).toBe(true)
  })

  it('finds a narrow ridge far out', () => {
    const hidden = shelterOf(new Object3D(), 1, 0, 0, 0, (x) => (x > 640 && x < 680 ? 120 : 0))(1000)
    expect(hidden(1500, 0)).toBe(true)
  })
})
