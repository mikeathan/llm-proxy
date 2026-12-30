import { BoxGeometry, Mesh, MeshBasicMaterial, PerspectiveCamera, PlaneGeometry, Scene, SphereGeometry, Vector2 } from 'three'
import { describe, expect, it } from 'vitest'
import { depthAt } from '../../../lab/camera/zoom'

function made() {
  const camera = new PerspectiveCamera(45, 1, 0.05, 5000)
  camera.position.set(0, 0, 20)
  const scene = new Scene()
  const add = (shape: BoxGeometry | SphereGeometry | PlaneGeometry, more: object = {}) => {
    const mesh = new Mesh(shape, new MeshBasicMaterial(more))
    scene.add(mesh)
    return mesh
  }
  return { camera, scene, add }
}
const middle = new Vector2(0, 0)
const side = new Vector2(0.6, 0)

describe('what a zoom goes to', () => {
  it('is the thing under the pointer, at its depth in the picture, and nothing where there is none', () => {
    const { camera, scene, add } = made()
    add(new BoxGeometry(2, 2, 2))
    add(new BoxGeometry(2, 2, 2)).position.set(4.2, 0, 3)
    expect(depthAt(scene, camera, middle)).toBeCloseTo(19)
    expect(depthAt(scene, camera, side)).toBeCloseTo(16)
    expect(depthAt(scene, camera, new Vector2(-0.9, 0.9))).toBeNull()
  })

  it('may be a part of the setting, such as a city or a ground, but not a glow, a sky or what is hidden', () => {
    const { camera, scene, add } = made()
    add(new PlaneGeometry(50, 50)).userData.backdrop = true
    add(new SphereGeometry(5), { transparent: true, depthWrite: false })
    add(new BoxGeometry(9, 9, 9), { colorWrite: false, depthWrite: false })
    add(new BoxGeometry(8, 8, 8)).visible = false
    expect(depthAt(scene, camera, middle)).toBeCloseTo(20)
  })
})
