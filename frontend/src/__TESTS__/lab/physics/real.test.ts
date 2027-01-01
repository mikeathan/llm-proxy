import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, type BufferGeometry, Mesh, MeshStandardMaterial, SphereGeometry } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { worldOf } from '../../../lab/physics/world'
import type { LabThing, LabThingOptions } from '../../../types/lab/physics'
import { labStage } from '../../helpers/labStage'

// What the world does next to what the sums of a schoolbook say, in scenes of any metre.

let engine: Promise<typeof RAPIER>
beforeAll(async () => { engine = RAPIER.init().then(() => RAPIER); await engine })

async function scene(metre: number, water = false) {
  const made = labStage()
  const world = worldOf(engine, made.stage, { metre }, undefined, { reportError: vi.fn() })
  await engine
  await null
  if (water) Object.assign(made.shares, { water: () => ({ top: 0, depth: 30 * metre, runX: 0, runZ: 0 }) })
  const put = (shape: BufferGeometry, [x, y, z]: readonly number[], more: LabThingOptions, turn = 0) => {
    const mesh = new Mesh(shape, new MeshStandardMaterial())
    mesh.scale.setScalar(metre)
    mesh.position.set(x!, y!, z!).multiplyScalar(metre)
    mesh.rotation.z = turn
    return world.add(mesh, more) as LabThing
  }
  return { ...made, world, put }
}

describe.each([1, 0.1])('things in a scene with a metre of %f', (metre) => {
  it.each([['foam', 0.05], ['wood', 0.6], ['ice', 0.917], ['plastic', 0.95]] as const)('floats %s with so much of it under water, and it comes to rest', async (material, share) => {
    const { put, run } = await scene(metre, true)
    // Wide and low, so that it lies as it is laid.
    const raft = put(new BoxGeometry(2, 0.5, 2), [0, -0.6, 0], { material })
    run(25)
    expect((0.25 - raft.position.y / metre) / 0.5).toBeGreaterThan(share - 0.12)
    expect((0.25 - raft.position.y / metre) / 0.5).toBeLessThan(share + 0.12)
    expect(raft.speed.length() / metre).toBeLessThan(0.03)
  })
  it.each([20, 100, 400])('lets nothing fly through a loose wall at %f metres a second, nor two fast things through each other', async (speed) => {
    // They all fall alike on the way.
    const { put, run } = await scene(metre)
    const wall = put(new BoxGeometry(0.1, 2, 2), [10, 0, 0], { material: 'metal', breaks: false })
    const ball = put(new SphereGeometry(0.15), [0, 0, 0], { material: 'metal', breaks: false, speed: [speed * metre, 0, 0] })
    const [left, right] = [-1, 1].map((way) => put(new SphereGeometry(0.15), [10 * way, 0, 30], { material: 'metal', breaks: false, speed: [-way * speed * metre, 0, 0] })) as [LabThing, LabThing]
    run(1)
    expect(ball.position.x).toBeLessThan(wall.position.x)
    expect(wall.speed.x).toBeGreaterThan(0)
    expect(left.position.x).toBeLessThan(right.position.x)
  })
  it('hangs nothing in the middle of the water: what is a little heavier goes on down', async () => {
    const { put, run } = await scene(metre, true)
    const ball = put(new SphereGeometry(0.3), [0, -1, 0], { material: 'plastic', weight: 1.03 * 1000 * (4 / 3) * Math.PI * 0.3 ** 3 })
    run(6)
    const at = ball.position.y
    run(6)
    expect((at - ball.position.y) / metre).toBeGreaterThan(0.5)
  })
  it('lets go on sliding what slides, however slowly it sets off, and holds what holds', async () => {
    const slides = async (steeper: number) => {
      const { put, run } = await scene(metre)
      const turn = Math.atan(0.05) * steeper
      put(new BoxGeometry(40, 1, 5), [0, 0, 0], { fixed: true }, turn)
      const block = put(new BoxGeometry(1, 0.5, 1), [-Math.sin(turn) * 0.751, Math.cos(turn) * 0.751, 0], { material: 'ice' }, turn)
      run(4)
      return Math.abs(block.position.x / metre + Math.sin(turn) * 0.751)
    }
    expect(await slides(1.2)).toBeGreaterThan(0.5)
    expect(await slides(0.8)).toBeLessThan(0.02)
  })
  it('lets a ball roll far, but not for ever', async () => {
    const { world, put, run } = await scene(metre)
    world.floor(0)
    const ball = put(new SphereGeometry(0.5), [0, 0.5, 0], { material: 'wood', speed: [5 * metre, 0, 0] })
    run(3)
    expect(ball.position.x / metre).toBeGreaterThan(8)
    run(35)
    expect(ball.resting).toBe(true)
  })
  it('holds still in the air what is pushed up by its own weight', async () => {
    const { put, run } = await scene(metre)
    const held = put(new BoxGeometry(1, 1, 1), [0, 5, 0], { weight: 1000 })
    held.force([0, 9800, 0])
    run(10)
    expect(held.position.y / metre).toBeCloseTo(5, 2)
  })
  it('breaks a thing of a given weight into pieces that weigh as much together', async () => {
    const { world, put, run } = await scene(metre)
    world.floor(0)
    const crate = put(new BoxGeometry(1, 1, 1), [0, 0.5, 0], { material: 'wood', weight: 20 })
    run(0.1)
    crate.break()
    run(0.1)
    expect(world.things.length).toBeGreaterThan(3)
    expect(world.things.reduce((sum, t) => sum + t.weight, 0)).toBeCloseTo(20, 1)
  })
})
