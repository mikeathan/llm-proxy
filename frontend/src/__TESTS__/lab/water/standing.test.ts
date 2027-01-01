import { BoxGeometry, Mesh, MeshStandardMaterial, Scene } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { standingIn } from '../../../lab/water/standing'
import type { LabSceneShares } from '../../../types/lab'

function pool() {
  const scene = new Scene()
  const cells = 41
  Object.assign(scene.userData, { metre: 1, bed: { size: 40, cells, land: new Float32Array(cells * cells).fill(-2) } } satisfies Partial<LabSceneShares>)
  const removed: number[] = []
  const block = vi.fn((x: number, ..._more: unknown[]) => ({ remove: () => { removed.push(x) } }))
  const put = (size: [number, number, number], x: number, y: number, z = 0) => {
    const mesh = new Mesh(new BoxGeometry(...size), new MeshStandardMaterial())
    mesh.position.set(x, y, z)
    scene.add(mesh)
    return mesh
  }
  const standing = standingIn(scene, block)
  let time = 0
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.1) standing.step(0.1, (time += 0.1)) }
  return { put, block, removed, run, shares: scene.userData as LabSceneShares }
}

describe('what a page stands in the water', () => {
  it('holds it back when it stands on the bed and out of it, turned as it is', () => {
    const { put, block, run } = pool()
    put([4, 6, 3], -10, 1).rotation.y = 0.5
    put([10, 0.4, 10], 10, -2)
    put([4, 2, 4], 0, 6, 10)
    put([0.1, 6, 0.1], 0, 1, -10)
    run(1)
    expect(block).toHaveBeenCalledTimes(1)
    const [x, , width, deep, turn, top, thin] = block.mock.calls[0] as unknown as number[]
    expect([x, width, deep, top]).toEqual([-10, 4, 3, 4])
    expect(turn).toBeCloseTo(0.5)
    expect(thin).toBe(false)
  })
  it('lets it through when it is taken away, and leaves to the world what is in the world', () => {
    const { put, block, removed, run } = pool()
    const house = put([4, 6, 3], 5, 1)
    put([4, 6, 3], -5, 1).userData.inWorld = true
    run(1)
    run(3)
    expect(block).toHaveBeenCalledTimes(1)
    house.visible = false
    run(1)
    expect(removed).toEqual([5])
  })
  it('goes round the houses of a city until each is down, and round it again when it is whole', () => {
    const { block, removed, run, shares } = pool()
    const house = (x: number, width: number) => ({ x, z: 0, width, depth: 6, turn: 0, height: 8 })
    const standing = [house(-10, 6), house(10, 6), house(0, 1)]
    Object.assign(shares, { city: { standing } })
    run(1)
    // The one that is narrower than the cells of the water is left out.
    expect(block.mock.calls.map((c) => [c[0], c[5]])).toEqual([[-10, 6], [10, 6]])
    standing[0]!.height = 1
    run(1)
    expect(removed).toEqual([-10])
    expect(block).toHaveBeenCalledTimes(2)
    standing[0]!.height = 8
    run(1)
    expect(block).toHaveBeenCalledTimes(3)
  })
})
