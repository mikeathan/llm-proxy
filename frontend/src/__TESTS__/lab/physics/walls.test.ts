import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, type BufferGeometry, Mesh, MeshStandardMaterial, Quaternion, SphereGeometry, Vector3 } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { chanceOf } from '../../../lab/physics/materials'
import { piecesOf } from '../../../lab/physics/pieces'
import { wallOf } from '../../../lab/physics/walls'
import { worldOf } from '../../../lab/physics/world'
import type { LabSceneShares } from '../../../types/lab'
import type { LabMaterial, LabThing, LabWorldOptions } from '../../../types/lab/physics'
import { labStage } from '../../helpers/labStage'

let engine: Promise<typeof RAPIER>
beforeAll(async () => { engine = RAPIER.init().then(() => RAPIER); await engine })

async function scene(options: LabWorldOptions = {}) {
  const made = labStage()
  const world = worldOf(engine, made.stage, options, undefined, { reportError: vi.fn() })
  await engine
  await null
  const put = (geometry: BufferGeometry, [x, y, z]: number[], more: object) => {
    const mesh = new Mesh(geometry, new MeshStandardMaterial())
    mesh.position.set(x!, y!, z!)
    return world.add(mesh, more)
  }
  const wall = (size = [8, 3, 0.3], at = [0, 1.5, 0], material: LabMaterial = 'brick') => put(new BoxGeometry(...size), at, { material, fixed: true })
  const ball = (at: number[], speed: number[], radius = 0.3) => put(new SphereGeometry(radius), at, { material: 'metal', speed })
  const standing = () => world.things.filter((t) => t.fixed)
  return { ...made, world, wall, ball, standing }
}
const weight = (things: readonly LabThing[]) => things.reduce((sum, t) => sum + t.weight, 0)

describe('a fixed wall that is hit in one place', () => {
  it('has a hole there and stands on beside it, whatever the metre of the scene', async () => {
    for (const metre of [1, 0.1]) {
      const { world, wall, ball, standing, run } = await scene({ metre })
      world.floor(0)
      const whole = wall([8 * metre, 3 * metre, 0.3 * metre], [0, 1.5 * metre, 0])
      run(0.05)
      const all = whole.weight
      ball([2 * metre, 1.5 * metre, 3 * metre], [0, 0, -25 * metre], 0.3 * metre)
      run(1)
      expect(whole.broken).toBe(true)
      expect(weight(standing()) / all).toBeGreaterThan(0.6)
      expect(weight(standing()) / all).toBeLessThan(0.99)
      for (const t of standing()) expect(t.position.distanceTo(new Vector3(2, 1.5, 0).multiplyScalar(metre))).toBeGreaterThan(0.25 * metre)
      // The ball went through.
      expect(world.things.find((t) => t.material === 'metal')!.position.z).toBeLessThan(0)
    }
  })
  it('lets fall what is left hanging in the air, and nothing floats', async () => {
    const { world, wall, standing, run } = await scene()
    world.floor(0)
    wall([0.5, 6, 0.5], [0, 3, 0], 'concrete')
    run(0.05)
    world.blast([0.8, 1, 0], { reach: 3, power: 3, fire: false })
    run(4)
    // Cut through near its foot, all over it came down.
    expect(world.things.filter((t) => t.position.y > 2.2)).toHaveLength(0)
    for (const t of standing()) expect(t.position.y).toBeLessThan(1.5)
  })
  it('breaks on in what is left, and again after a reset as it did', async () => {
    const { world, wall, ball, standing, run } = await scene()
    world.floor(0)
    const whole = wall()
    run(0.05)
    const left: number[] = []
    const shots = () => {
      for (const x of [-2.5, 0, 2.5]) { ball([x, 1.2, 3], [0, 0, -25]); run(0.8); left.push(Math.round(weight(standing()))) }
    }
    shots()
    expect(left[1]).toBeLessThan(left[0]!)
    expect(left[2]).toBeLessThan(left[1]!)
    world.reset()
    run(0.05)
    expect([whole.broken, standing().length]).toEqual([false, 1])
    shots()
    expect(left.slice(3)).toEqual(left.slice(0, 3))
  })
  it('has two holes where two things hit it in the same moment', async () => {
    const { world, wall, ball, standing, run } = await scene()
    world.floor(0)
    wall([10, 4, 0.4], [0, 2, 0])
    run(0.05)
    const two = [-3, 3].map((x) => ball([x, 1.6, 3], [0, 0, -30]))
    run(0.6)
    for (const b of two) expect(b.position.z).toBeLessThan(-0.3)
    for (const x of [-3, 3]) for (const t of standing()) expect(t.position.distanceTo(new Vector3(x, 1.6, 0))).toBeGreaterThan(0.25)
  })
  it('is a bridge held at both ends: a hole in its middle brings down no end, and a pane goes as a whole', async () => {
    const { wall, ball, standing, run } = await scene()
    wall([12, 0.4, 2], [0, 5, 0], 'concrete')
    const pane = wall([4, 0.05, 4], [0, 5, 20], 'glass')
    run(0.05)
    ball([0, 7, 0], [0, -30, 0], 0.5)
    ball([1.5, 7, 21.5], [0, -20, 0])
    run(1)
    const ends = standing().map((t) => t.position.x)
    expect([Math.min(...ends) < -3, Math.max(...ends) > 3]).toEqual([true, true])
    expect(pane.broken).toBe(true)
    expect(standing().every((t) => t.position.z < 10)).toBe(true)
  })
  it('breaks where a finger is on it, and all of it when the page says so', async () => {
    const { stage, wall, standing, run } = await scene()
    const [first, second] = [wall(), wall([8, 3, 0.3], [0, 1.5, 10])]
    run(0.05)
    expect((stage.scene.userData as LabSceneShares).world!.smash!(first, new Vector3(3, 2, 0.15))).toBe(true)
    second.break()
    run(0.1)
    expect(standing().length).toBeGreaterThan(3)
    expect(standing().every((t) => t.position.z < 5)).toBe(true)
  })
})

describe('what of a cut wall touches what', () => {
  it('joins all pieces into one, each with a neighbour, and finds those on the ground though the wall was turned over', () => {
    const points = new BoxGeometry(3, 8, 0.3).toNonIndexed().attributes.position!.array as Float32Array
    const cuts = piecesOf(points, 'chunks', 26, chanceOf(3), { at: new Vector3(1, 1, 0), reach: 0.6 })
    expect(cuts.length).toBeGreaterThan(20)
    expect(cuts.reduce((sum, c) => sum + c.volume, 0)).toBeCloseTo(7.2, 3)
    // It lies on its long side: its own x is up.
    const wall = wallOf(cuts, new Quaternion().setFromAxisAngle(new Vector3(0, 0, 1), Math.PI / 2))
    const reached = new Set([0])
    for (const i of reached) for (const k of wall[i]!.beside) reached.add(k)
    expect(reached.size).toBe(cuts.length)
    cuts.forEach((c, i) => { if (wall[i]!.founded) expect(c.at.x).toBeLessThan(0.5) })
    expect(wall.some((w) => w.founded)).toBe(true)
    expect(wall.every((w) => w.founded)).toBe(false)
  })
})
