import { Mesh, MeshStandardMaterial, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { blocksOf } from '../../lab/city/blocks'
import { solidsOf } from '../../lab/city/shapes'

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
})
