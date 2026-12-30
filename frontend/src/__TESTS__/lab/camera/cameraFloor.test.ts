import { BoxGeometry, CircleGeometry, Mesh, MeshStandardMaterial, PerspectiveCamera, PlaneGeometry, RingGeometry, Scene, SphereGeometry, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { floorOf } from '../../../lab/camera/cameraFloor'
import type { LabSceneShares, LabWaterFelt } from '../../../types/lab'

const felt = (top: number, depth = 5): LabWaterFelt => ({ top, depth, land: top - depth, runX: 0, runZ: 0, flood: false })
function eye(at: [number, number, number], target: [number, number, number] = [0, 0, 0]) {
  const scene = new Scene()
  const camera = new PerspectiveCamera(45, 16 / 9, 0.05, 5000)
  camera.position.set(...at)
  const controls = { target: new Vector3(...target) }
  camera.lookAt(controls.target)
  const floor = floorOf({ scene, camera, controls })
  return { scene, shares: scene.userData as LabSceneShares, camera, controls, floor }
}
const flat = (size: number) => new Mesh(new PlaneGeometry(size, size).rotateX(-Math.PI / 2), new MeshStandardMaterial())
const box = (size: number, y: number) => { const m = new Mesh(new BoxGeometry(size, size, size), new MeshStandardMaterial()); m.position.y = y; return m }

describe('the floor of the camera', () => {
  it('lifts a camera out of the land and out of the sea, whichever is higher, and keeps looking at the same thing', () => {
    const e = eye([20, -4, 0], [0, 1, 0])
    e.shares.land = { size: 40, level: null, metre: 1, dug: 0, heightAt: (x) => x / 10 }
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(2)
    expect(e.camera.position.y).toBeLessThan(3)
    expect(e.controls.target.toArray()).toEqual([0, 1, 0])
    const looks = e.camera.getWorldDirection(new Vector3())
    expect(looks.angleTo(new Vector3(0, 1, 0).sub(e.camera.position))).toBeLessThan(1e-3)
    e.shares.sea = () => felt(6)
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(6)
  })
  it('climbs over a ridge that stands before what it opens on, and nowhere else', () => {
    const e = eye([100, 20, 0], [0, 2, 0])
    // The floor under what is looked at lies over it, and a ridge of 40 stands halfway.
    e.shares.land = { size: 400, level: null, metre: 1, dug: 0, heightAt: (x) => (x > 40 && x < 60 ? 40 : 5) }
    e.floor.seeOver()
    const at = e.camera.position
    for (let x = 45; x < 60; x += 2.5) expect(5 + (at.y - 5) * (x / 100)).toBeGreaterThanOrEqual(40)
    expect(at.y).toBeLessThan(120)
    expect([at.x, at.z]).toEqual([100, 0])
    expect(e.controls.target.toArray()).toEqual([0, 2, 0])
    const clear = eye([100, 20, 0], [0, 0, 0])
    clear.shares.land = { size: 400, level: null, metre: 1, dug: 0, heightAt: () => 0 }
    clear.floor.seeOver()
    expect(clear.camera.position.y).toBe(20)
    clear.floor.setFree(true)
    clear.shares.land.heightAt = () => 500
    clear.floor.seeOver()
    expect(clear.camera.position.y).toBe(20)
  })
  it('rides over a wave, also while nothing moves the camera', () => {
    const e = eye([10, 1, 0])
    let top = 0
    e.shares.water = () => felt(top)
    e.floor.keep()
    expect(e.camera.position.y).toBe(1)
    top = 3
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(3)
  })
  it('stays out of a steep slope beside it, and off the ground by more than its near plane reaches', () => {
    const e = eye([0, 0.001, 30])
    e.shares.land = { size: 40, level: null, metre: 1, dug: 0, heightAt: (x) => (x > 0.1 ? 4 : 0) }
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(4)
    const off = e.camera.position.length()
    expect(e.floor.height()).toBeGreaterThan(off / 2000 * 2)
  })
  it('leaves a camera that is above alone, to the last figure', () => {
    const e = eye([12, 7, 3])
    e.shares.land = { size: 40, level: 0, metre: 1, dug: 0, heightAt: () => 0 }
    const before = e.camera.position.clone()
    e.floor.keep()
    expect(e.camera.position.equals(before)).toBe(true)
    expect(e.floor.height()).toBe(7)
  })
  it('brings a camera that was set free up again with a view, and leaves one that is above where it is', () => {
    const e = eye([12, 7, 3], [0, -2, 0])
    e.shares.land = { size: 40, level: 0, metre: 1, dug: 0, heightAt: () => 0 }
    e.floor.setFree(true)
    e.floor.keep()
    e.floor.setFree(false)
    expect(e.camera.position.toArray()).toEqual([12, 7, 3])
    e.floor.setFree(true)
    e.camera.position.set(1, -6, 0)
    e.floor.keep()
    expect(e.camera.position.y).toBe(-6)
    e.floor.setFree(false)
    expect(e.camera.position.y).toBe(6)
    expect(e.controls.target.y).toBe(0)
  })
  it('takes the ground a page made itself for one: what is wide and level, with the scene on it', () => {
    const e = eye([8, 5, 8])
    e.scene.add(flat(20), box(2, 1))
    e.floor.keep()
    e.camera.position.set(8, -3, 8)
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(0)
    // Beside its edge as well, from where one would look under it.
    e.camera.position.set(40, -3, 0)
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(0)
  })
  it('finds a round ground beside its corners too', () => {
    const e = eye([8, 5, 8])
    e.scene.add(new Mesh(new CircleGeometry(10, 32).rotateX(-Math.PI / 2), new MeshStandardMaterial()), box(2, 1))
    e.floor.keep()
    e.camera.position.set(9.8, -3, 9.8)
    e.floor.keep()
    expect(e.camera.position.y).toBeGreaterThan(0)
  })
  it('lets one look at things that have no ground from below: a planet, its rings, a crystal, a surface alone', () => {
    const things: [string, Mesh[]][] = [
      ['planet', [new Mesh(new SphereGeometry(5), new MeshStandardMaterial())]],
      ['rings', [new Mesh(new SphereGeometry(5), new MeshStandardMaterial()), new Mesh(new RingGeometry(7, 12, 48).rotateX(-Math.PI / 2), new MeshStandardMaterial())]],
      ['crystal', [box(1, 0), box(1, 3), box(1, -3)]],
      ['surface', [flat(10)]],
    ]
    for (const [name, meshes] of things) {
      const e = eye([10, 6, 10])
      e.scene.add(...meshes)
      e.floor.keep()
      e.camera.position.set(6, -9, 6)
      e.floor.keep()
      expect(e.camera.position.y, name).toBe(-9)
    }
  })
  it('takes no ground that the picture opens under, and none at all where the page says so', () => {
    const e = eye([8, -5, 8])
    e.scene.add(flat(20), box(2, 1))
    e.floor.keep()
    expect(e.camera.position.y).toBe(-5)
    const scene = new Scene()
    ;(scene.userData as LabSceneShares).sea = () => felt(0)
    const camera = new PerspectiveCamera()
    camera.position.set(0, -8, 3)
    floorOf({ scene, camera, controls: { target: new Vector3() } }, true).keep()
    expect(camera.position.y).toBe(-8)
  })
  it('lets the camera go where it likes while it is set free, and holds it again after', () => {
    const e = eye([8, -5, 8])
    e.shares.land = { size: 40, level: null, metre: 1, dug: 0, heightAt: () => 0 }
    e.floor.free = true
    expect(e.floor.keep()).toBe(false)
    expect(e.camera.position.y).toBe(-5)
    e.floor.free = false
    expect(e.floor.keep()).toBe(true)
    expect(e.camera.position.y).toBeGreaterThan(0)
  })
  it('is not led astray by a height that is no number', () => {
    const e = eye([8, 5, 8])
    e.shares.land = { size: 40, level: null, metre: 1, dug: 0, heightAt: () => NaN }
    e.floor.keep()
    expect(e.camera.position.toArray()).toEqual([8, 5, 8])
    expect(e.floor.height()).toBe(5)
  })
})
