import { BoxGeometry, type BufferGeometry, BackSide, ConeGeometry, CylinderGeometry, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, PlaneGeometry, Scene, SphereGeometry } from 'three'
import { describe, expect, it } from 'vitest'
import { footingOf } from '../../../lab/field/footing'
import { solidsOf } from '../../../lab/field/solids'
import type { LabSceneShares } from '../../../types/lab'

const thing = (scene: Scene, geometry: BufferGeometry, x: number, y: number, z: number, look = {}) => {
  const mesh = new Mesh(geometry, new MeshStandardMaterial(look))
  mesh.position.set(x, y, z)
  scene.add(mesh)
  return mesh
}
const [ROOM, TALL] = [0.3, 1.8]

describe('the ground of a scene', () => {
  it('is what the page drew, at each place as high as it is there', () => {
    const scene = new Scene()
    const hill = new PlaneGeometry(60, 60, 40, 40).rotateX(-Math.PI / 2)
    const at = hill.attributes.position!
    for (let i = 0; i < at.count; i++) at.setY(i, at.getX(i) * 0.1)
    thing(scene, hill, 0, 0, 0)
    thing(scene, new BoxGeometry(4, 9, 4), 8, 4.5, 0)
    const footing = footingOf(scene)
    expect(footing(10, 3)).toBeCloseTo(1)
    expect(footing(-20, 3)).toBeCloseTo(-2)
    expect(footingOf(scene)).toBe(footing)
  })
  it('is that of the land before any other, and 0 where nothing is', () => {
    const scene = new Scene()
    expect(footingOf(scene)(3, 3)).toBe(0)
    Object.assign(scene.userData, { land: { heightAt: () => 7 } } as unknown as LabSceneShares)
    expect(footingOf(scene)(3, 3)).toBe(7)
  })
})

describe('what stands in a scene', () => {
  const scene = () => { const s = new Scene(); thing(s, new BoxGeometry(80, 1, 80), 0, -0.5, 0); return s }
  it('is each thing the page has put there, turned as it is, and not the ground nor the sky', () => {
    const s = scene()
    thing(s, new SphereGeometry(200), 0, 0, 0, { side: BackSide })
    thing(s, new BoxGeometry(10, 3, 1), 0, 1.5, 0).rotation.y = Math.PI / 4
    const solids = solidsOf(s)
    // It lies from the near left to the far right.
    expect(solids.at(3, -3, ROOM, 0, TALL)).toBe(true)
    expect(solids.at(3, 3, ROOM, 0, TALL)).toBe(false)
    expect(solids.at(0, 0.9, ROOM, 0, TALL)).toBe(true)
    expect(solids.at(20, 20, ROOM, 0, TALL)).toBe(false)
  })
  it('leaves a gate open, and is not what one steps over or goes through', () => {
    const s = scene()
    thing(s, new BoxGeometry(1, 4, 1), -2.5, 2, 0)
    thing(s, new BoxGeometry(1, 4, 1), 2.5, 2, 0)
    thing(s, new BoxGeometry(6, 1, 1), 0, 4.5, 0)
    thing(s, new BoxGeometry(3, 0.2, 3), 10, 0.1, 0)
    thing(s, new PlaneGeometry(0.1, 0.8), 15, 0.4, 0)
    thing(s, new BoxGeometry(3, 3, 3), 20, 1.5, 0, { transparent: true, opacity: 0.1 })
    const solids = solidsOf(s)
    expect([0, 10, 15, 20].map((x) => solids.at(x, 0, ROOM, 0, TALL))).toEqual([false, false, false, false])
    expect(solids.at(2.5, 0, ROOM, 0, TALL)).toBe(true)
    expect(solids.at(0, 0, ROOM, 0, 6)).toBe(true)
  })
  it('is each copy of a shape drawn many times', () => {
    const s = scene()
    const posts = new InstancedMesh(new CylinderGeometry(0.5, 0.5, 3), new MeshStandardMaterial(), 5)
    for (let i = 0; i < 5; i++) posts.setMatrixAt(i, new Matrix4().makeTranslation(i * 6, 1.5, 4))
    s.add(posts)
    const solids = solidsOf(s)
    for (let i = 0; i < 5; i++) expect([solids.at(i * 6, 4, ROOM, 0, TALL), solids.at(i * 6 + 3, 4, ROOM, 0, TALL)]).toEqual([true, false])
  })
  it('bears one who steps up on it, one step after the other', () => {
    const s = scene()
    for (let i = 0; i < 4; i++) thing(s, new BoxGeometry(1, 0.3 * (i + 1), 2), i, 0.15 * (i + 1), 0)
    const solids = solidsOf(s)
    let foot = 0
    for (let i = 0; i < 4; i++) { foot = solids.rise(i, 0, 0, foot); expect(foot).toBeCloseTo(0.3 * (i + 1)) }
    expect(solids.rise(3, 0, 0, 0)).toBe(0)
    expect(solids.at(3, 0, ROOM, 0, TALL)).toBe(true)
  })
  it('follows what moves, says how fast it comes, and lets it stand again', () => {
    const s = scene()
    const cart = thing(s, new BoxGeometry(2, 2, 2), 0, 1, 0)
    const solids = solidsOf(s)
    let time = 0
    const run = (seconds: number, speed: number) => { for (let t = 0; t < seconds; t += 0.05) { time += 0.05; cart.position.x += speed * 0.05; solids.fresh(time) } }
    run(1, 0)
    expect(solids.comes(0, 0, ROOM, 0, TALL)).toBeNull()
    run(2, 5)
    const { x } = cart.position
    expect(solids.at(x, 0, ROOM, 0, TALL)).toBe(true)
    expect(solids.at(x - 2, 0, ROOM, 0, TALL)).toBe(false)
    expect(solids.comes(x, 0, ROOM, 0, TALL)!.runX).toBeCloseTo(5)
    run(3, 0)
    expect(solids.comes(x, 0, ROOM, 0, TALL)).toBeNull()
    expect(solids.at(x, 0, ROOM, 0, TALL)).toBe(true)
    s.remove(cart)
    run(1, 0)
    expect(solids.at(x, 0, ROOM, 0, TALL)).toBe(false)
  })
  it('says what one lands on: a flat roof, the side of a cone, a floor below a roof', () => {
    const s = scene()
    thing(s, new BoxGeometry(6, 0.4, 6), 0, 5, 0)
    thing(s, new BoxGeometry(6, 0.4, 6), 0, 2, 0)
    thing(s, new ConeGeometry(5, 5, 64), 20, 2.5, 0)
    const solids = solidsOf(s)
    expect([solids.topAt(0, 0), solids.topAt(0, 0, 4), solids.topAt(0, 0, 1), solids.topAt(9, 0)].map((y) => +y.toFixed(2))).toEqual([5.2, 2.2, 0, 0])
    for (let k = 0; k < 3; k++) expect(solids.topAt(22, 0)).toBeCloseTo(3, 1)
    expect([solids.within(20, 1, 0), solids.within(24, 3, 0), solids.within(0, 2, 0), solids.within(0, 3, 0)]).toEqual([true, false, true, false])
  })
  it('knows of those who go about where they are now', () => {
    const solids = solidsOf(scene())
    const folk = [{ x: 0, z: 0 }, { x: 5, z: 0 }]
    solids.join({ count: 2, room: 0.5, at: (i) => (i ? folk[1]! : folk[0]!) })
    const by = (x: number) => { const all: number[] = []; solids.near(x, 0, 1, (_x, _z, _room, _of, i) => all.push(i)); return all }
    solids.fresh(1)
    expect([by(0), by(5.9), by(3)]).toEqual([[0], [1], []])
    folk[1]!.x = 3
    solids.fresh(2)
    expect([by(5.9), by(3)]).toEqual([[], [1]])
  })
})
