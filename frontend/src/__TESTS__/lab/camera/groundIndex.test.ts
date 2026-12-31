import { Mesh, MeshBasicMaterial, PlaneGeometry, Raycaster, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { topsOf } from '../../../lab/camera/groundIndex'

const hills = () => {
  const geometry = new PlaneGeometry(100, 80, 60, 60).rotateX(-Math.PI / 2)
  const at = geometry.attributes.position!
  for (let i = 0; i < at.count; i++) at.setY(i, 3 * Math.sin(at.getX(i) / 7) + 2 * Math.cos(at.getZ(i) / 5))
  const mesh = new Mesh(geometry, new MeshBasicMaterial())
  mesh.position.set(3, 1, -2)
  mesh.rotation.y = 0.3
  mesh.updateMatrixWorld()
  return mesh
}
const byRay = (mesh: Mesh, x: number, z: number) => new Raycaster(new Vector3(x, 100, z), new Vector3(0, -1, 0)).intersectObject(mesh, false)[0]?.point.y ?? null

describe("the top of a page's own ground", () => {
  it('is what a ray from above finds, without going through every triangle', () => {
    const mesh = hills(), tops = topsOf()
    tops(mesh, 0, 0)
    tops(mesh, 0, 0)
    const rayed = vi.spyOn(mesh, 'raycast')
    for (let i = 0; i < 40; i++) {
      const [x, z] = [(i * 37) % 80 - 40, (i * 23) % 60 - 30]
      const got = tops(mesh, x, z)
      expect(rayed).not.toHaveBeenCalled()
      expect(got).toBeCloseTo(byRay(mesh, x, z)!, 4)
      rayed.mockClear()
    }
    expect(tops(mesh, 500, 0)).toBeNull()
  })
  it('follows a ground the page changes or moves', () => {
    const mesh = hills(), tops = topsOf()
    for (let i = 0; i < 3; i++) tops(mesh, 4, 4)
    const at = mesh.geometry.attributes.position!
    for (let i = 0; i < at.count; i++) at.setY(i, 9)
    at.needsUpdate = true
    mesh.geometry.computeBoundingSphere()
    for (let i = 0; i < 3; i++) expect(tops(mesh, 4, 4)).toBeCloseTo(10, 4)
    mesh.position.y = 5
    mesh.updateMatrixWorld()
    for (let i = 0; i < 3; i++) expect(tops(mesh, 4, 4)).toBeCloseTo(14, 4)
  })
})
