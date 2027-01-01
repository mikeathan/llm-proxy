import { type InstancedMesh, type Mesh, PerspectiveCamera, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { land } from '../../../lab/land/land'
import { FOUNDATION } from '../../../lab/land/sites'
import { houseOf } from '../../../lab/land/houses'
import type { LabStage } from '../../../types/lab'
import type { LabHouse, LabLandOptions } from '../../../types/lab/land'

// A computer that runs all tests at once and counts what they cover takes several times as long.
vi.setConfig({ testTimeout: 30_000 })

const KINDS: readonly LabHouse[] = ['cottage', 'house', 'church']

/** The four corners of each house that stands on a land, and how high its floor is. */
function village(options: LabLandOptions) {
  const scene = new Scene()
  scene.userData.setting = { light: 'studio', plain: true }
  const camera = new PerspectiveCamera(60, 1, 0.1, 1e5)
  // From far over it all of them are drawn, each with its far shape.
  camera.position.set(0, 9000, 0)
  camera.up.set(0, 0, -1)
  camera.lookAt(0, 0, 0)
  camera.updateMatrixWorld()
  const stage = { scene, camera, sun: null, controls: { target: new Vector3() }, onFrame: () => {} } as unknown as LabStage
  const made = land(stage, () => {}, options)
  scene.updateMatrixWorld()
  scene.onBeforeRender({} as never, scene, camera, null as never, null as never, null as never)
  const meshes = made.group.children.flatMap((o) => o.children) as InstancedMesh[]
  const road = made.group.children.filter((o) => (o as Mesh).isMesh)[1] as Mesh
  const houses = KINDS.flatMap((kind) => {
    const { min, max } = boxOf(kind)
    const own = meshes.filter((m) => m.isInstancedMesh && sameShape(m, kind))
    return own.flatMap((mesh) => Array.from({ length: mesh.count }, (_v, i) => {
      const a = mesh.instanceMatrix.array.slice(i * 16, i * 16 + 16)
      const at = (u: number, v: number) => [a[0]! * u + a[8]! * v + a[12]!, a[2]! * u + a[10]! * v + a[14]!] as const
      return { corners: [at(min.x, min.z), at(max.x, min.z), at(max.x, max.z), at(min.x, max.z)], floor: a[13]!, scale: a[5]! }
    }))
  })
  return { made, houses, road }
}
const boxOf = (kind: LabHouse) => { const { far } = houseOf(kind); far.computeBoundingBox(); return far.boundingBox! }
const sameShape = (mesh: InstancedMesh, kind: LabHouse) => mesh.geometry.attributes.position!.count === houseOf(kind).far.attributes.position!.count

describe('the houses of a land', () => {
  it.each<[string, LabLandOptions]>([['hills', { size: 600, villages: 0.8, seed: 5 }], ['an island', { size: 900, form: 'island', villages: 0.8, seed: 5 }], ['mountains', { size: 600, around: 'mountains', villages: 0.8, seed: 1 }]])('stand on the ground of %s with every corner, neither over it nor sunk in it, and on no road', (_name, options) => {
    const { made, houses, road } = village(options)
    expect(houses.length).toBeGreaterThan(60)
    const paved = road.geometry.attributes.position!
    const tint = road.geometry.attributes.color!
    let [hangs, sinks, near] = [-Infinity, -Infinity, Infinity]
    for (const { corners, floor, scale } of houses) for (const [x, z] of corners) {
      const y = made.heightAt(x, z)
      hangs = Math.max(hangs, (floor - y) / scale - FOUNDATION)
      sinks = Math.max(sinks, (y - floor) / scale)
      // The bank of a raised road may end at a wall.
      for (let i = 0; i < paved.count; i += 5) if (tint.getX(i) < 0.2) near = Math.min(near, Math.hypot(paved.getX(i) - x, paved.getZ(i) - z) / scale)
    }
    expect(hangs).toBeLessThan(0)
    expect(sinks).toBeLessThanOrEqual(0)
    expect(near).toBeGreaterThan(0.5)
  })
})
