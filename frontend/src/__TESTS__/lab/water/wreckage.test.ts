import { BoxGeometry, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, Scene, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { wreckageOn } from '../../../lab/water/wreckage'
import type { LabSceneShares } from '../../../types/lab'

const flowing = () => {
  const scene = new Scene()
  Object.assign(scene.userData as LabSceneShares, { metre: 1, water: () => ({ top: 3, depth: 2, land: 1, runX: 5, runZ: 0, flood: true }) })
  return scene
}
const placeOf = (mesh: InstancedMesh, i: number) => {
  const m = new Matrix4()
  mesh.getMatrixAt(i, m)
  return new Vector3().setFromMatrixPosition(m)
}

describe('what a flood carries off', () => {
  it('is ready before the flood: made with nothing in it, or the picture stops while it is made', () => {
    const scene = flowing()
    wreckageOn(scene)
    expect((scene.children[0] as InstancedMesh).count).toBe(0)
  })
  it('floats at the surface and goes where the water goes', () => {
    const scene = flowing()
    const wreckage = wreckageOn(scene)
    wreckage.spill(0, 0, 6)
    const mesh = scene.children[0] as InstancedMesh
    const first = placeOf(mesh, 0)
    wreckage.step(1)
    const later = placeOf(mesh, 0)
    expect(later.x - first.x).toBeGreaterThan(2)
    expect(Math.abs(later.y - 3)).toBeLessThan(1)
    expect(mesh.count).toBe(6)
  })
  it('goes through no wall the page has built', () => {
    const scene = flowing()
    const wreckage = wreckageOn(scene)
    const wall = new Mesh(new BoxGeometry(2, 12, 80), new MeshStandardMaterial())
    wall.position.set(12, 6, 0)
    scene.add(wall)
    wreckage.spill(0, 0, 20)
    for (let t = 0; t < 200; t++) wreckage.step(0.05)
    for (let i = 0; i < 20; i++) { const { x } = placeOf(scene.children[0] as InstancedMesh, i); expect(x).toBeGreaterThan(9); expect(x).toBeLessThanOrEqual(11) }
  })
  it('is gone again after a reset, and never more than the most there is room for', () => {
    const scene = flowing()
    const wreckage = wreckageOn(scene)
    wreckage.spill(0, 0, 100_000)
    const mesh = scene.children[0] as InstancedMesh
    expect(mesh.count).toBeLessThanOrEqual(600)
    wreckage.reset()
    expect(mesh.count).toBe(0)
  })
})
