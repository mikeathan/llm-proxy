import { BoxGeometry, Mesh, Scene as ThreeScene } from 'three'
import { describe, expect, it } from 'vitest'
import { frameOf } from '../../../utils/canvas/sceneRender'

// frameOf needs no WebGL: it reads positions and sizes, so it is tested with plain three.js meshes.
function world(positions: [number, number, number][]): ThreeScene {
  const w = new ThreeScene()
  for (const p of positions) {
    const m = new Mesh(new BoxGeometry(1, 1, 1))
    m.position.set(...p)
    w.add(m)
  }
  return w
}

describe('frameOf', () => {
  it('frames an evenly spread scene whole, however many solids', () => {
    const grid: [number, number, number][] = []
    for (let x = 0; x < 5; x++) for (let z = 0; z < 4; z++) grid.push([x * 3, 0, z * 3])
    const f = frameOf(world(grid))
    expect(f.cropped).toBe(0)
    expect(f.radius).toBeGreaterThan(5)
  })
  it('crops far-off specks and counts them, so a backdrop does not shrink the scene', () => {
    const near: [number, number, number][] = Array.from({ length: 14 }, (_, i) => [i - 7, 0, (i % 3) - 1])
    const stars: [number, number, number][] = [[200, 50, 0], [-180, 40, 90], [0, 220, -150]]
    const f = frameOf(world([...near, ...stars]))
    expect(f.cropped).toBe(3)
    expect(f.radius).toBeLessThan(20)
  })
  it('frames a small scene whole, far solid included', () => {
    const f = frameOf(world([[0, 0, 0], [100, 0, 0]]))
    expect(f.cropped).toBe(0)
    expect(f.radius).toBeGreaterThan(49)
  })
})
