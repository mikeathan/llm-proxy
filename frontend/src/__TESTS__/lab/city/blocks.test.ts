import { Mesh, MeshStandardMaterial, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { blocksOf } from '../../../lab/city/blocks'
import { solidsOf } from '../../../lab/city/shapes'

const house = (x: number) => ({ rings: [[x, 0, x + 20, 0, x + 20, 20, x, 20]], base: 0, height: 40, color: -1 })

describe('a city in squares', () => {
  const material = new MeshStandardMaterial()
  const make = () => blocksOf(solidsOf([house(0), house(2000)]), { walls: material, shadow: material, low: () => {} }, 750)
  const shown = (blocks: ReturnType<typeof make>) => blocks.group.children.filter((o) => (o as Mesh).visible).map((o) => (o as Mesh).geometry.attributes.position!.count)

  it('draws a box for what is far, and the full building for what is near, in the same picture', () => {
    const blocks = make()
    blocks.sort(new Vector3(0, 100, 0))
    const [a, b] = shown(blocks)
    expect(shown(blocks)).toHaveLength(2)
    expect(Math.max(a!, b!)).toBeGreaterThan(Math.min(a!, b!))
    blocks.sort(new Vector3(9000, 100, 0))
    expect(shown(blocks)).toEqual([Math.min(a!, b!), Math.min(a!, b!)])
  })

  it('makes only a few squares\' full walls in one picture while the view moves, the nearest first, and all of them once it stands', () => {
    const blocks = blocksOf(solidsOf(Array.from({ length: 6 }, (_v, i) => house(i * 400))), { walls: material, shadow: material, low: () => {} }, 9000)
    const full = () => blocks.group.children.length - 6
    blocks.sort(new Vector3(0, 100, 0))
    expect(full()).toBe(6)
    const moving = blocksOf(solidsOf(Array.from({ length: 6 }, (_v, i) => house(i * 400))), { walls: material, shadow: material, low: () => {} }, 700)
    const made = () => moving.group.children.length - 6
    moving.sort(new Vector3(-5000, 100, 0))
    expect(made()).toBe(0)
    moving.sort(new Vector3(1000, 100, 0))
    expect(made()).toBe(2)
    moving.sort(new Vector3(1000, 100, 0))
    expect(made()).toBeGreaterThan(2)
  })
})
