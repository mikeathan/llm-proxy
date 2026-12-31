import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, type BufferGeometry, CylinderGeometry, DoubleSide, Group, LatheGeometry, Mesh, MeshBasicMaterial, MeshStandardMaterial, PlaneGeometry, SphereGeometry, TorusGeometry, Vector2 } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { land as landOn } from '../../../lab/land/land'
import { worldOf } from '../../../lab/physics/world'
import type { LabLandOptions, LabRoot } from '../../../types/lab/land'
import type { LabWorldOptions } from '../../../types/lab/physics'
import { labStage } from '../../helpers/labStage'

let engine: Promise<typeof RAPIER>
beforeAll(async () => { engine = RAPIER.init().then(() => RAPIER); await engine })

async function scene(options: LabWorldOptions = {}) {
  const made = labStage()
  const report = vi.fn()
  const start = async () => {
    const world = worldOf(engine, made.stage, options, undefined, { reportError: report })
    await engine
    await null
    return world
  }
  const put = (geometry: BufferGeometry, x: number, y: number, z: number, material = new MeshStandardMaterial({ side: DoubleSide })) => {
    const mesh = new Mesh(geometry, material)
    mesh.position.set(x, y, z)
    made.scene.add(mesh)
    return mesh
  }
  return { ...made, start, put, report }
}
const ball = (radius = 0.5) => new Mesh(new SphereGeometry(radius, 24, 16), new MeshStandardMaterial())
const at = (mesh: Mesh, x: number, y: number, z: number) => { mesh.position.set(x, y, z); return mesh }

describe('what a page drew and gave to nobody', () => {
  it('stops what flies against it, and not what is seen through or is only a mark', async () => {
    const { start, put, run } = await scene({ gravity: 'none', air: 0 })
    put(new BoxGeometry(0.3, 4, 4), 8, 0, 0)
    put(new BoxGeometry(0.3, 4, 4), 8, 0, 20, new MeshStandardMaterial({ transparent: true, opacity: 0.2 }))
    put(new BoxGeometry(0.3, 4, 4), 8, 0, 40, new MeshBasicMaterial() as unknown as MeshStandardMaterial)
    const world = await start()
    const balls = [0, 20, 40].map((z) => world.add(at(ball(), 0, 0, z), { speed: [6, 0, 0], material: 'rubber' }))
    run(3)
    expect(balls[0]!.position.x).toBeLessThan(7.4)
    expect(balls[1]!.position.x).toBeGreaterThan(15)
    expect(balls[2]!.position.x).toBeGreaterThan(15)
  })
  it('is stood on: a floor, a table and a bowl', async () => {
    const { start, put, run } = await scene()
    put(new BoxGeometry(40, 1, 40), 0, -0.5, 0)
    put(new BoxGeometry(3, 0.2, 3), 10, 2, 0)
    put(new LatheGeometry([new Vector2(0.01, 0), new Vector2(1, 0.2), new Vector2(1.6, 1), new Vector2(1.8, 2)], 24), -10, 0.05, 0)
    const world = await start()
    const [floor, table, bowl] = [[0, 3, 0], [10, 5, 0], [-9.5, 4, 0]].map(([x, y, z]) => world.add(at(ball(0.4), x!, y!, z!), { material: 'stone' }))
    run(4)
    expect(floor!.position.y).toBeCloseTo(0.4, 1)
    expect(table!.position.y).toBeCloseTo(2.5, 1)
    expect(Math.hypot(bowl!.position.x + 10, bowl!.position.z)).toBeLessThan(1)
    expect(bowl!.position.y).toBeGreaterThan(0.35)
  })
  it('is the ground where it is a landscape in one piece', async () => {
    const { start, put, run } = await scene()
    const hills = new PlaneGeometry(80, 80, 60, 60).rotateX(-Math.PI / 2)
    const p = hills.attributes.position!
    const heightAt = (x: number, z: number) => 3 * Math.cos(x / 9) * Math.cos(z / 9)
    for (let i = 0; i < p.count; i++) p.setY(i, heightAt(p.getX(i), p.getZ(i)))
    put(hills, 0, 0, 0)
    const world = await start()
    const things = [[0, 0], [12, 5], [-20, 14], [30, -30]].map(([x, z]) => world.add(at(ball(), x!, 9, z!), { material: 'stone' }))
    run(4)
    for (const t of things) expect(t.position.y - heightAt(t.position.x, t.position.z)).toBeGreaterThan(0.3)
  })
  it('does not hold a thing it is the looks of, nor what the page carries along with one', async () => {
    const { start, put, scene: root, run } = await scene()
    const looks = new Group()
    const wheels = [-1, 1].map((x) => at(new Mesh(new CylinderGeometry(0.3, 0.3, 0.2), new MeshStandardMaterial()), x * 0.55, -0.3, 0))
    looks.add(new Mesh(new BoxGeometry(1.1, 1.1, 1.1), new MeshStandardMaterial()), ...wheels)
    root.add(looks)
    looks.position.set(0, 6, 0)
    const ring = put(new TorusGeometry(1.2, 0.1, 8, 24), 10, 6, 0)
    const world = await start()
    const car = world.add(at(new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial()), 0, 6, 0), { material: 'metal' })
    const other = world.add(at(ball(), 10, 6, 0), { material: 'stone' })
    for (let i = 0; i < 60; i++) {
      run(1 / 60)
      looks.position.copy(car.position)
      ring.position.copy(other.position)
    }
    expect(car.position.y).toBeLessThan(1.8)
    expect(other.position.y).toBeLessThan(1.8)
  })
  it('pushes along what it is moved against', async () => {
    const { start, put, run } = await scene()
    put(new BoxGeometry(60, 1, 60), 0, -0.5, 0)
    const train = put(new BoxGeometry(2, 2, 2), -8, 1.05, 0)
    const world = await start()
    const crate = world.add(at(new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial()), 0, 0.5, 0), { material: 'wood' })
    for (let i = 0; i < 240; i++) { train.position.x += 3 / 60; run(1 / 60) }
    expect(crate.position.x - train.position.x).toBeGreaterThan(1.4)
  })
  it('comes down when something heavy runs into it, and not for a ball', async () => {
    const { start, put, run } = await scene({ gravity: 'none', air: 0 })
    const walls = [0, 30].map((z) => put(new BoxGeometry(0.3, 4, 6), 8, 0, z))
    const world = await start()
    world.add(at(ball(0.1), 0, 0, 0), { speed: [15, 0, 0], material: 'rubber' })
    world.add(at(ball(1), 0, 0, 30), { speed: [15, 0, 0], material: 'metal' })
    run(2)
    expect(walls.map((w) => w.visible)).toEqual([true, false])
  })
  it('stops what is fast also where there are hundreds of loose things', async () => {
    const { start, put, run } = await scene({ gravity: 'none', air: 0 })
    put(new BoxGeometry(0.2, 8, 8), 20, 0, 0)
    const world = await start()
    for (let i = 0; i < 200; i++) world.add(at(ball(0.2), (i % 20) * 2, 40 + Math.floor(i / 20) * 2, 0))
    const bullet = world.add(at(ball(0.3), 0, 0, 0), { speed: [70, 0, 0], weight: 0.5 })
    run(1)
    expect(bullet.position.x).toBeLessThan(20)
  })
  it('stops nothing any more once it is gone', async () => {
    const { start, put, run } = await scene({ gravity: 'none', air: 0 })
    const wall = put(new BoxGeometry(0.3, 4, 4), 4, 0, 0)
    const world = await start()
    const thing = world.add(at(ball(), 0, 0, 0), { speed: [2, 0, 0], material: 'rubber' })
    run(1)
    wall.removeFromParent()
    run(3)
    expect(thing.position.x).toBeGreaterThan(6)
  })
})

/** A land as its first picture has it: planted. */
function planted({ stage }: ReturnType<typeof labStage>, options: LabLandOptions) {
  const made = landOn(stage, vi.fn(), { seed: 5, treeHeight: 10, trees: 1, ...options })
  stage.camera.position.set(0, 30, 60)
  stage.camera.updateMatrixWorld()
  stage.scene.updateMatrixWorld()
  stage.scene.onBeforeRender({} as never, stage.scene, stage.camera, null as never, null as never, null as never)
  return made
}

describe('the land of the library', () => {
  it('is met just where it is drawn, however wide it is, and its trees and rocks are solid', async () => {
    const all = await scene({ metre: 1 })
    const { start, shares, run } = all
    const land = planted(all, { size: 900, rocks: 1, height: (x, z) => 12 * Math.sin(x / 40) * Math.cos(z / 33) })
    const world = await start()
    run(1 / 60)
    const spots = Array.from({ length: 24 }, (_v, i) => [((i * 97) % 700) - 350, ((i * 211) % 700) - 350] as const)
    const things = spots.map(([x, z]) => world.add(at(new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial()), x, land.heightAt(x, z) + 2, z), { material: 'stone' }))
    run(4)
    for (const { position: p } of things) {
      // Not sunk into the drawn ground, and not above it unless it came to lie on a stone or against a trunk.
      expect(p.y - land.heightAt(p.x, p.z)).toBeGreaterThan(0.3)
      let near = false
      shares.land!.roots!(p.x, p.z, 1.5, () => { near = true })
      if (!near) expect(p.y - land.heightAt(p.x, p.z)).toBeLessThan(1.1)
    }
  })
  it('has trees that stop a ball and are broken by a boulder', async () => {
    const all = await scene({ metre: 1 })
    const { start, shares, run } = all
    planted(all, { size: 300 })
    const world = await start()
    run(1 / 60)
    const trees: LabRoot[] = []
    shares.land!.roots!(0, 0, 400, (r) => { if (r.what === 'tree') trees.push(r) })
    // Ones that stand alone, so that nothing else is in the way.
    const alone = trees.filter((t) => { let n = 0; shares.land!.roots!(t.x - 3, t.z, 5, () => { n++ }); return n === 1 })
    expect(alone.length).toBeGreaterThan(1)
    const [light, heavy] = alone as [LabRoot, LabRoot]
    const throwAt = (t: LabRoot, radius: number, material: 'rubber' | 'stone') => world.add(at(ball(radius), t.x - 5, t.y + radius + 1, t.z), { speed: [20, 1, 0], material })
    const [small] = [throwAt(light, 0.2, 'rubber'), throwAt(heavy, 1.2, 'stone')]
    run(0.6)
    expect(small.position.x).toBeLessThan(light.x)
    expect([light.state, heavy.state]).toEqual([0, 4])
  })
})
