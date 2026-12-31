import { fieldOf } from '../../lab/field/field'
import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, BufferGeometry, Color, CylinderGeometry, Group, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, PlaneGeometry, Scene, SphereGeometry, TorusKnotGeometry, Vector3, Object3D } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { chanceOf } from '../../lab/physics/materials'
import { piecesOf } from '../../lab/physics/pieces'
import { worldOf } from '../../lab/physics/world'
import type { LabSceneShares, LabStage, LabStep } from '../../types/lab'
import type { LabMaterial, LabThing, LabWorldOptions } from '../../types/lab/physics'
import { labStage } from '../helpers/labStage'

let engine: Promise<typeof RAPIER>
beforeAll(async () => { engine = RAPIER.init().then(() => RAPIER); await engine })

/** A scene whose time this test moves. */
async function scene(options: LabWorldOptions = {}, before: (shares: LabSceneShares) => void = () => {}) {
  const { stage, run } = labStage()
  before(stage.scene.userData as LabSceneShares)
  const report = vi.fn()
  const world = worldOf(engine, stage, options, undefined, { reportError: report })
  await engine
  await null
  return { world, stage, run, report, shares: stage.scene.userData as LabSceneShares }
}
const shape = (geometry: BufferGeometry, x = 0, y = 0, z = 0) => { const m = new Mesh(geometry, new MeshStandardMaterial()); m.position.set(x, y, z); return m }
const box = (side = 1, x = 0, y = 0, z = 0) => shape(new BoxGeometry(side, side, side), x, y, z)
const still = (depth: number, top = 0) => (shares: LabSceneShares) => { shares.water = () => ({ top, depth, land: top - depth, runX: 0, runZ: 0, flood: false }) }

describe('a world and what falls in it', () => {
  it.each([['moon', true], ['space', true], ['earth', false], ['mars', false]] as const)('tells the rest of a scene whether %s has no air', async (place, without) => {
    const { shares } = await scene({ place })
    expect(!!shares.vacuum).toBe(without)
  })
  it.each([['earth', 4.9], ['moon', 0.81], ['mars', 1.86], ['space', 0]] as const)('lets a stone fall for a second on %s by %f metres', async (place, by) => {
    const { world, run } = await scene({ place })
    const stone = world.add(box(0.2, 0, 10, 0), { material: 'stone' })
    run(1)
    expect(10 - stone.position.y).toBeCloseTo(by, by ? 0 : 5)
    expect(Math.abs(10 - stone.position.y - by)).toBeLessThan(0.05 * by + 1e-6)
  })
  it('falls by real metres whatever a unit is', async () => {
    const { world, run } = await scene({ metre: 0.1 })
    const stone = world.add(box(0.1, 0, 10, 0), { material: 'stone' })
    run(1)
    expect((10 - stone.position.y) / 0.1).toBeCloseTo(4.95, 1)
    expect(stone.weight).toBeCloseTo(2500, -1)
  })
  it('weighs by size and material, or as told', async () => {
    const { world, run } = await scene()
    const [wood, metal, told] = [world.add(box(1, 0, 3, 0), { material: 'wood' }), world.add(box(1, 3, 3, 0), { material: 'metal' }), world.add(box(1, 6, 3, 0), { weight: 12 })]
    run(0.05)
    expect([wood, metal, told].map((t) => Math.round(t.weight))).toEqual([600, 7800, 12])
  })
  it('does by its mesh what it does by the thing, for a page that kept the mesh, and leaves three.js its own', async () => {
    const { world, run } = await scene({ place: 'space' })
    const boat = box(1, 0, 0, 0)
    const own = vi.fn()
    Object.assign(boat, { hold: own })
    const thing = world.add(boat, { material: 'wood' })
    const page = boat as unknown as Pick<LabThing, 'force' | 'kick' | 'hold'>
    run(0.05)
    page.kick([2, 0, 0])
    expect(thing.speed.x).toBeCloseTo(2, 5)
    page.force([thing.weight, 0, 0])
    run(1)
    expect(thing.speed.x).toBeCloseTo(3, 1)
    page.force(null)
    run(1)
    expect(thing.speed.x).toBeCloseTo(3, 1)
    page.hold()
    expect(own).toHaveBeenCalledOnce()
    const child = box(0.1)
    boat.add(child)
    boat.remove(child)
    expect([child.parent, boat.parent !== null]).toEqual([null, true])
    expect(Object.keys(boat)).not.toContain('force')
  })
  it('stands on a floor that is a plane, in every way a page makes one, and on a floor of its own', async () => {
    const { world, run } = await scene()
    const turned = shape(new PlaneGeometry(10, 10))
    turned.rotation.x = -Math.PI / 2
    world.add(turned, { fixed: true })
    world.add(shape(new PlaneGeometry(10, 10).rotateX(-Math.PI / 2), 20, 0, 0), { fixed: true })
    world.add(shape(new BoxGeometry(10, 1, 10), 40, -0.5, 0), { fixed: true })
    const on = [0, 20, 40].map((x) => world.add(box(1, x, 1.5, 0), { material: 'wood' }))
    run(3)
    for (const t of on) { expect(t.position.y).toBeCloseTo(0.5, 1); expect(t.resting).toBe(true) }
    const own = await scene()
    own.world.floor(2)
    const ball = own.world.add(shape(new SphereGeometry(0.5), 0, 4, 0), { material: 'metal' })
    own.run(3)
    expect(ball.position.y).toBeCloseTo(2.5, 1)
  })
  it('bounces rubber and slides ice further than stone', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const ball = world.add(shape(new SphereGeometry(0.2), 0, 3, 0), { material: 'rubber' })
    const [ice, stone] = [world.add(box(0.5, 0, 0.25, 5), { material: 'ice', speed: [5, 0, 0] }), world.add(box(0.5, 0, 0.25, 9), { material: 'stone', speed: [5, 0, 0] })]
    let top = 0
    run(0.9)
    for (let i = 0; i < 40; i++) { run(1 / 60); top = Math.max(top, ball.position.y) }
    expect(top).toBeGreaterThan(1.2)
    expect(ice.position.x).toBeGreaterThan(3 * stone.position.x)
  })
  it('takes a mesh with hollows, a group and every copy of an instanced mesh', async () => {
    const { world, run, stage } = await scene()
    world.floor(0)
    const knot = world.add(shape(new TorusKnotGeometry(1, 0.3), 0, 4, 0), { material: 'metal' })
    const table = new Group()
    table.add(shape(new BoxGeometry(2, 0.1, 2), 0, 1, 0), shape(new BoxGeometry(0.1, 1, 0.1), 0.9, 0.5, 0.9), shape(new BoxGeometry(0.1, 1, 0.1), -0.9, 0.5, -0.9), shape(new BoxGeometry(0.1, 1, 0.1), 0.9, 0.5, -0.9), shape(new BoxGeometry(0.1, 1, 0.1), -0.9, 0.5, 0.9))
    table.position.set(8, 0.5, 0)
    const whole = world.add(table, { material: 'wood' })
    const many = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 20)
    for (let i = 0; i < 20; i++) many.setMatrixAt(i, new Matrix4().makeTranslation(-5 - (i % 5) * 1.5, 1 + Math.floor(i / 5) * 1.2, 0))
    const copies = world.add(many, { material: 'brick' })
    expect(copies).toHaveLength(20)
    expect(many.parent).toBe(stage.scene)
    run(4)
    expect(knot.position.y).toBeGreaterThan(0.2)
    expect(knot.position.y).toBeLessThan(2)
    expect(table.position.y).toBeCloseTo(0, 1)
    expect(whole.resting).toBe(true)
    const m = new Matrix4()
    many.getMatrixAt(3, m)
    expect(new Vector3().setFromMatrixPosition(m).y).toBeCloseTo(0.5, 1)
    many.getMatrixAt(8, m)
    expect(new Vector3().setFromMatrixPosition(m).y).toBeCloseTo(1.5, 1)
  })
})

describe('time and starting again', () => {
  const stack = async () => {
    const s = await scene()
    s.world.floor(0)
    const all = Array.from({ length: 30 }, (_v, i) => s.world.add(box(0.5, (i % 3) * 0.3, 1 + i * 0.6, (i % 2) * 0.2), { material: 'wood' }))
    return { ...s, all, ends: () => all.map((t) => t.position.toArray()) }
  }
  it('comes to the same end by steps of any length, and again after a reset', async () => {
    const [a, b] = [await stack(), await stack()]
    a.run(4)
    b.run(4, 1 / 240)
    const end = a.ends()
    b.ends().forEach((p, i) => p.forEach((v, k) => expect(v).toBeCloseTo(end[i]![k]!, 5)))
    a.world.reset()
    expect(a.all[5]!.position.y).toBeCloseTo(4, 5)
    a.run(4)
    a.ends().forEach((p, i) => p.forEach((v, k) => expect(v).toBeCloseTo(end[i]![k]!, 5)))
  })
  it('takes away what came in later, and lets the page place its things anew', async () => {
    const { world, run, stage } = await scene()
    world.floor(0)
    const [first, mesh] = [box(1, 0, 5, 0), box(1, 0, 8, 3)]
    world.add(first)
    run(0.5)
    world.add(mesh)
    run(0.5)
    expect(world.things).toHaveLength(2)
    world.reset()
    expect(world.things).toHaveLength(1)
    expect(mesh.parent).toBeNull()
    expect(first.position.y).toBe(5)
    first.position.y = 9
    run(0.02)
    expect(first.position.y).toBeCloseTo(9, 1)
    expect(world.add(first)).toBe(world.things[0])
    expect(stage.scene.children).toContain(first)
  })
  it('goes where the page puts it, and follows a fixed thing the page moves', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const [lift, load] = [shape(new BoxGeometry(2, 0.2, 2), 0, 1, 0), box(0.5, 0, 1.4, 0)]
    world.add(lift, { fixed: true })
    world.add(load, { material: 'wood' })
    run(0.5)
    for (let i = 0; i < 60; i++) { lift.position.y += 1 / 30; run(1 / 60) }
    expect(load.position.y).toBeCloseTo(3.35, 1)
    load.position.set(5, 3, 0)
    run(1 / 60)
    expect(load.position.x).toBeCloseTo(5, 5)
    run(2)
    expect(load.position.y).toBeCloseTo(0.25, 1)
  })
  it('says once that there is no room for more, and goes on', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const many = new InstancedMesh(new BoxGeometry(0.2, 0.2, 0.2), new MeshStandardMaterial(), 1100)
    for (let i = 0; i < 1100; i++) many.setMatrixAt(i, new Matrix4().makeTranslation((i % 40) * 0.3, 0.2 + Math.floor(i / 400) * 0.3, Math.floor((i % 400) / 40) * 0.3))
    world.add(many)
    expect(world.things).toHaveLength(1000)
    run(0.1)
  })
  it('tells of an engine that does not start, and leaves the scene as it is', async () => {
    const steps: LabStep[] = []
    const report = vi.fn()
    const world = worldOf(Promise.reject(new Error('no')), { scene: new Scene(), onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage, {}, undefined, { reportError: report })
    const thing = world.add(box(1, 0, 5, 0))
    await new Promise((done) => { setTimeout(done) })
    steps[0]!(1, 1)
    expect(report).toHaveBeenCalledOnce()
    expect(thing.position.y).toBe(5)
  })
})

describe('forces', () => {
  it('keeps a moon on a round path, and draws what stands still in', async () => {
    const { world, run } = await scene({ place: 'space' })
    const planet = world.add(shape(new SphereGeometry(1)), { fixed: true })
    const speed = Math.sqrt(90 / 10)
    const moon = world.add(shape(new SphereGeometry(0.3), 10, 0, 0), { material: 'stone', speed: [0, 0, speed] })
    const drop = world.add(shape(new SphereGeometry(0.3), 0, 6, 0), { material: 'stone' })
    world.pull(planet, 90)
    let [low, high] = [Infinity, 0]
    for (let i = 0; i < 65 * 6; i++) { run(1 / 6); const r = moon.position.length(); low = Math.min(low, r); high = Math.max(high, r) }
    expect(low).toBeGreaterThan(9.8)
    expect(high).toBeLessThan(10.2)
    expect(drop.position.length()).toBeCloseTo(1.3, 1)
  })
  it('wakes what sleeps when a pull is moved up to it', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const nail = world.add(box(0.5, 0, 1, 0), { material: 'metal' })
    const magnet = new Object3D()
    magnet.position.set(60, 0.25, 0)
    run(0.1)
    world.pull(magnet, 20)
    run(6)
    const rests = nail.position.x
    magnet.position.set(2, 0.25, 0)
    run(1)
    expect(nail.position.x - rests).toBeGreaterThan(0.5)
  })
  it('blows light things further than heavy ones, and none where there is no air', async () => {
    for (const place of ['earth', 'moon'] as const) {
      const { world, run } = await scene({ place, wind: [12, 0, 0], gravity: 'none' })
      const [foam, stone] = [world.add(box(0.5, 0, 5, 0), { material: 'foam' }), world.add(box(0.5, 0, 5, 5), { material: 'stone' })]
      run(2)
      if (place === 'moon') expect(foam.position.x).toBeCloseTo(0, 6)
      else {
        expect(foam.position.x).toBeGreaterThan(20 * stone.position.x)
        expect(foam.speed.x).toBeLessThan(12)
      }
    }
  })
  it('wakes what rests when a wind comes up', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const foam = world.add(box(0.5, 0, 0.25, 0), { material: 'foam' })
    run(3)
    expect(foam.resting).toBe(true)
    world.wind = new Vector3(20, 0, 0)
    run(2)
    expect(foam.position.x).toBeGreaterThan(1)
  })
  it.each([['wood', 0.6], ['ice', 0.917], ['foam', 0.05]] as const)('floats %s with as much under water as it weighs', async (material, share) => {
    const { world, run } = await scene({}, still(20))
    const thing = world.add(box(1, 0, 1, 0), { material })
    run(12)
    expect(thing.wet).toBeCloseTo(share, 1)
    expect(Math.abs(thing.speed.y)).toBeLessThan(0.2)
  })
  it('sinks stone, slower than it falls, and turns a raft the right way', async () => {
    const { world, run } = await scene({}, still(30))
    const stone = world.add(box(0.5, 0, -1, 0), { material: 'stone' })
    const mesh = shape(new BoxGeometry(3, 0.3, 3), 10, 0.5, 0)
    mesh.rotation.z = 1
    world.add(mesh, { material: 'wood' })
    run(1)
    expect(stone.position.y).toBeLessThan(-1.8)
    expect(stone.position.y).toBeGreaterThan(-5)
    run(12)
    expect(Math.abs(new Vector3(0, 1, 0).applyQuaternion(mesh.quaternion).y)).toBeGreaterThan(0.95)
  })
  it('asks the water for a splash once where something comes into it fast, and none for what is laid in it', async () => {
    const splash = vi.fn()
    const into = async (from: number) => {
      splash.mockClear()
      const { world, run } = await scene({}, (shares) => { still(5)(shares); shares.splash = splash })
      world.add(box(1, 0, from, 0), { material: 'stone' })
      run(2)
      return splash.mock.calls.map(([at]) => at as { speed: number })
    }
    const fallen = await into(8)
    expect(fallen).toHaveLength(1)
    expect(fallen[0]!.speed).toBeGreaterThan(8)
    expect(await into(0.55)).toHaveLength(0)
  })
  it('passes through air by its shape: a ball more easily than a box', async () => {
    const { world, run } = await scene()
    const ball = world.add(shape(new SphereGeometry(0.3), 0, 500, 0), { material: 'plastic', weight: 0.2 })
    const crate = world.add(box(0.6, 5, 500, 0), { material: 'plastic', weight: 0.2 })
    run(3)
    expect(ball.position.y).toBeLessThan(crate.position.y - 1)
  })
  it('carries what floats with a stream, and lets things rise under water', async () => {
    const { world, run } = await scene({}, (shares) => { shares.water = () => ({ top: 0, depth: 5, land: -5, runX: 2, runZ: 0, flood: true }) })
    const plank = world.add(shape(new BoxGeometry(2, 0.2, 0.5), 0, 0, 0), { material: 'wood' })
    run(6)
    expect(plank.speed.x).toBeCloseTo(2, 0)
    const under = await scene({ place: 'underwater' })
    const [cork, stone] = [under.world.add(box(0.3, 0, 0, 0), { material: 'foam' }), under.world.add(box(0.3, 5, 0, 0), { material: 'stone' })]
    under.run(2)
    expect(cork.position.y).toBeGreaterThan(1)
    expect(stone.position.y).toBeLessThan(-1)
  })
  it('pushes water aside where it lies, and lets it back when it is gone', async () => {
    const aside = vi.fn()
    const { world, run } = await scene({}, (shares) => { still(20)(shares); shares.displace = aside })
    const thing = world.add(box(1, 0, 0, 0), { material: 'wood' })
    run(8)
    const sum = () => aside.mock.calls.reduce((all, c) => all + (c[3] as number), 0)
    expect(sum()).toBeCloseTo(0.3, 1)
    thing.remove()
    run(0.1)
    expect(sum()).toBeCloseTo(0, 6)
  })
  it('holds with a force, lets go, and jumps by a kick', async () => {
    const { world, run } = await scene()
    const [held, kicked] = [world.add(box(1, 0, 5, 0), { weight: 1000 }), world.add(box(1, 5, 5, 0), { weight: 1000 })]
    held.force([0, 9800, 0])
    kicked.kick([0, 9.8, 0])
    run(1)
    expect(held.position.y).toBeCloseTo(5, 1)
    expect(kicked.position.y).toBeCloseTo(9.8, 0)
    held.force(null)
    run(1)
    expect(held.position.y).toBeLessThan(1)
    kicked.hold()
    const at = kicked.position.y
    run(1)
    expect(kicked.position.y).toBeCloseTo(at, 5)
    kicked.hold(false)
    run(1)
    expect(kicked.position.y).toBeLessThan(at - 4)
  })
})

describe('joins', () => {
  it('swings on a rope, a hinge and a spring, and stays together when fixed', async () => {
    const { world, run } = await scene()
    const bob = world.add(box(0.3, 2, 5, 0), { material: 'metal' })
    world.join(bob, null, { kind: 'rope', at: [0, 5, 0], length: 2 })
    const door = world.add(shape(new BoxGeometry(1, 2, 0.1), 10.5, 5, 0), { material: 'wood', speed: [0, 0, 2] })
    world.join(door, null, { kind: 'hinge', at: [10, 5, 0], axis: [0, 1, 0] })
    const weight = world.add(box(0.3, 20, 5, 0), { material: 'metal' })
    world.join(weight, null, { kind: 'spring', at: [20, 6, 0], length: 1 })
    const [a, b] = [world.add(box(0.5, 30, 5, 0)), world.add(box(0.5, 31, 5, 0))]
    world.join(a, b)
    run(0.62)
    expect(bob.position.distanceTo(new Vector3(0, 5, 0))).toBeCloseTo(2, 1)
    expect(bob.position.y).toBeLessThan(3.8)
    run(2)
    expect(Math.hypot(door.position.x - 10, door.position.z)).toBeCloseTo(0.5, 1)
    expect(door.position.y).toBeCloseTo(5, 1)
    expect(weight.position.y).toBeGreaterThan(3.5)
    expect(weight.position.y).toBeLessThan(5.1)
    expect(a.position.distanceTo(b.position)).toBeCloseTo(1, 1)
  })
})

describe('hits, breaking, blasts and fire', () => {
  const dropped = async (material: LabMaterial, height: number, options = {}) => {
    const s = await scene()
    s.world.floor(0)
    const thing = s.world.add(box(0.5, 0, height, 0), { material, ...options })
    const [hits, breaks]: [number[], LabThing[][]] = [[], []]
    s.world.onHit((h) => { hits.push(h.speed) })
    s.world.onBreak((_t, pieces) => { breaks.push(pieces) })
    s.run(4)
    return { ...s, thing, hits, breaks }
  }
  it('tells how fast a hit was, once, and nothing of what rests', async () => {
    const { hits, run } = await dropped('metal', 5.25)
    expect(hits[0]).toBeGreaterThan(9)
    expect(hits[0]).toBeLessThan(10.5)
    const told = hits.length
    expect(told).toBeLessThan(6)
    run(3)
    expect(hits.length).toBe(told)
  })
  it.each([['glass', 2, true], ['glass', 0.5, false], ['wood', 3, false], ['stone', 20, true], ['metal', 30, false], ['rubber', 30, false]] as const)('drops %s from %f metres: broken is %s', async (material, height, breaks) => {
    const { thing } = await dropped(material, height)
    expect(thing.broken).toBe(breaks)
  })
  it('breaks into pieces that fill what was there, and is whole after a reset', async () => {
    const { world, breaks, thing, stage, run } = await dropped('glass', 3)
    expect(breaks[0]!.length).toBeGreaterThan(7)
    expect(breaks[0]!.reduce((sum, p) => sum + p.weight, 0)).toBeCloseTo(0.125 * 2500, -1)
    expect(thing.mesh!.visible).toBe(false)
    world.reset()
    expect(thing.broken).toBe(false)
    expect(thing.mesh!.visible).toBe(true)
    expect(stage.scene.children).toHaveLength(1)
    run(1 / 60)
    expect(world.things).toHaveLength(1)
  })
  it('breaks a fixed pane by a ball, and no wall by a pebble', async () => {
    const { world, run } = await scene({ gravity: 'none' })
    const [pane, wall] = [world.add(shape(new BoxGeometry(2, 2, 0.02)), { material: 'glass', fixed: true }), world.add(shape(new BoxGeometry(2, 2, 0.4), 10, 0, 0), { material: 'brick', fixed: true })]
    world.add(shape(new SphereGeometry(0.06), 0, 0, 3), { material: 'stone', speed: [0, 0, -20] })
    world.add(shape(new SphereGeometry(0.03), 10, 0, 3), { material: 'stone', speed: [0, 0, -20] })
    run(0.5)
    expect(pane.broken).toBe(true)
    expect(wall.broken).toBe(false)
  })
  it('throws, breaks and lights by a blast, less behind a wall and beyond its reach', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const at = (material: LabMaterial, x: number, z = 0) => world.add(box(0.5, x, 0.25, z), { material })
    const [wood, metal, glass, far, behind] = [at('wood', 2), at('metal', 0, 2), at('glass', -2), at('foam', 30), at('foam', 0, -4)]
    world.add(shape(new BoxGeometry(4, 4, 0.3), 0, 2, -2.5), { fixed: true })
    run(0.2)
    const struck = world.blast([0, 0.3, 0], { reach: 8 })
    run(1 / 60)
    expect(struck).toContain(wood)
    expect(struck).not.toContain(far)
    expect(glass.broken).toBe(true)
    expect(wood.burning || wood.broken).toBe(true)
    expect(metal.burning).toBe(false)
    expect(metal.speed.length()).toBeGreaterThan(0.2)
    expect(behind.speed.length()).toBeLessThan(25)
    expect(far.resting || far.speed.length() < 0.1).toBe(true)
  })
  it('sets the land alight from a house that burns, and not from a campfire', async () => {
    const ignite = vi.fn()
    let held!: LabSceneShares
    const { world, run } = await scene({}, (shares) => { held = shares; shares.land = { heightAt: () => 0 } as unknown as LabSceneShares['land'] })
    // Stands for the land, which hears of it through the field (lab/land/land.ts).
    fieldOf({ scene: { userData: held } } as unknown as LabStage).add({ ignite })
    const chance = vi.spyOn(Math, 'random').mockReturnValue(0)
    const fire = world.add(box(0.6, 0, 0.3, 0), { material: 'wood', fixed: true })
    fire.burn()
    run(1)
    expect(ignite).not.toHaveBeenCalled()
    world.add(box(4, 30, 2, 0), { material: 'wood', fixed: true }).burn()
    run(1)
    expect(ignite).toHaveBeenCalledWith(30, 0)
    chance.mockRestore()
  })
  it('spreads fire to what is near and burns, until water or the end of it', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const row = Array.from({ length: 4 }, (_v, i) => world.add(box(0.5, i * 0.7, 0.25, 0), { material: 'wood' }))
    const [stone, far] = [world.add(box(0.5, 0, 0.25, 0.7), { material: 'stone' }), world.add(box(0.5, 9, 0.25, 0), { material: 'wood' })]
    run(0.1)
    row[0]!.burn()
    run(6)
    expect(row[1]!.burning).toBe(true)
    expect(stone.burning || far.burning).toBe(false)
    run(60)
    expect(row.every((t) => t.broken)).toBe(true)
    const moon = await scene({ place: 'moon' })
    const wood = moon.world.add(box())
    moon.run(0.1)
    wood.burn()
    expect(wood.burning).toBe(false)
  })
  it('cuts any solid into pieces of the same whole', () => {
    for (const g of [new BoxGeometry(1, 2, 3), new CylinderGeometry(1, 1, 2, 20), new SphereGeometry(1, 16, 12)]) for (const into of ['chunks', 'splinters', 'shards'] as const) {
      const points = new Float32Array(g.attributes.position!.array)
      const pieces = piecesOf(points, into, 14, chanceOf(3))
      expect(pieces.length).toBeGreaterThan(5)
      const all = pieces.reduce((sum, p) => sum + p.volume, 0)
      const whole = piecesOf(points, into, 1, chanceOf(3))[0]!.volume
      expect(all).toBeCloseTo(whole, 4)
    }
  })
})

describe('soft things', () => {
  it('hangs a cloth by its top, blows it, and lays one over a ball', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const flag = shape(new PlaneGeometry(2, 2, 12, 12), 0, 4, 0)
    const hung = world.add(flag, { material: 'cloth', pinned: 'top' })
    const sheet = shape(new PlaneGeometry(3, 3, 16, 16).rotateX(-Math.PI / 2), 10, 2.5, 0)
    world.add(sheet, { material: 'cloth' })
    world.add(shape(new SphereGeometry(0.8), 10, 0.8, 0), { fixed: true })
    run(2)
    const y = (m: Mesh, i: number) => m.localToWorld(new Vector3().fromBufferAttribute(m.geometry.attributes.position as never, i)).y
    expect(y(flag, 0)).toBeCloseTo(5, 2)
    expect(y(flag, 13 * 12)).toBeCloseTo(3, 0)
    const middle = 8 * 17 + 8
    expect(y(sheet, middle)).toBeGreaterThan(1.5)
    expect(y(sheet, 0)).toBeLessThan(1.2)
    world.wind = new Vector3(0, 0, 15)
    run(2)
    expect(hung.position.z).toBeGreaterThan(0.2)
    world.reset()
    expect(y(flag, 13 * 12)).toBeCloseTo(3, 5)
  })
  it('lets a jelly fall, give way and find its shape again', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const mesh = box(1, 0, 2, 0)
    world.add(mesh, { material: 'jelly' })
    const high = () => { mesh.geometry.computeBoundingBox(); return mesh.geometry.boundingBox!.max.y - mesh.geometry.boundingBox!.min.y }
    let least = 9
    for (let i = 0; i < 90; i++) { run(1 / 60); least = Math.min(least, high()) }
    run(4)
    expect(least).toBeLessThan(0.97)
    expect(high()).toBeGreaterThan(0.85)
    mesh.geometry.computeBoundingBox()
    expect(mesh.localToWorld(mesh.geometry.boundingBox!.min.clone()).y).toBeGreaterThan(-0.05)
  })
})

describe('every effect on every kind of thing', () => {
  type Scene1 = Awaited<ReturnType<typeof scene>>
  const kinds: Record<string, (s: Scene1) => LabThing> = {
    solid: (s) => s.world.add(box(0.5, 0, 3, 0), { material: 'wood' }),
    resting: (s) => { const t = s.world.add(box(0.5, 0, 0.25, 0), { material: 'wood' }); s.run(3); return t },
    cloth: (s) => s.world.add(shape(new PlaneGeometry(1, 1, 8, 8), 0, 3, 0), { material: 'cloth' }),
    jelly: (s) => s.world.add(box(0.6, 0, 3, 0), { material: 'jelly' }),
    fixed: (s) => s.world.add(box(0.5, 0, 3, 0), { material: 'metal', fixed: true }),
    group: (s) => { const g = new Group(); g.add(box(0.4), box(0.4, 0.4)); g.position.y = 3; return s.world.add(g, { material: 'plastic' }) },
  }
  const effects: Record<string, (s: Scene1, t: LabThing) => void> = {
    wind: (s) => { s.world.wind = new Vector3(60, 0, 0) },
    water: (s) => { s.shares.water = () => ({ top: 6, depth: 6, land: 0, runX: 3, runZ: 0, flood: true }) },
    blast: (s, t) => { s.world.blast([-2, t.position.y, 0], { reach: 9 }) },
    pull: (s) => { s.world.pull([30, 0, 0], 20000) },
    kick: (_s, t) => { t.kick([4, 0, 0]) },
    force: (_s, t) => { t.force([20 * Math.max(1, t.weight), 0, 0]) },
    speed: (_s, t) => { t.speed = new Vector3(4, 0, 0) },
    move: (_s, t) => { t.move([5, 4, 0]) },
  }
  it.each(Object.keys(effects).flatMap((e) => Object.keys(kinds).map((k) => [e, k] as const)))('%s on what is %s', async (effect, kind) => {
    const s = await scene()
    s.world.floor(0)
    const thing = kinds[kind]!(s)
    s.run(0.05)
    const before = thing.position
    effects[effect]!(s, thing)
    s.run(1)
    expect(s.report).not.toHaveBeenCalled()
    const all = thing.broken ? s.world.things : [thing]
    const far = Math.max(...all.map((t) => t.position.x)) - before.x
    expect(all.every((t) => t.position.toArray().every(Number.isFinite))).toBe(true)
    if (kind === 'fixed' && effect !== 'move') expect(far).toBeCloseTo(0, 5)
    else expect(far).toBeGreaterThan(0.2)
  })
  it.each(['cloth', 'jelly', 'solid', 'group'])('burns what is %s, or leaves it, and none of it is left half way', async (kind) => {
    const s = await scene()
    s.world.floor(0)
    const thing = kinds[kind]!(s)
    s.run(0.05)
    thing.burn()
    expect(thing.burning).toBe(kind !== 'jelly')
    s.run(kind === 'jelly' ? 2 : 40)
    expect(thing.burning).toBe(false)
    expect(s.report).not.toHaveBeenCalled()
    s.world.reset()
    s.run(0.05)
    expect(s.world.things).toHaveLength(1)
    expect(thing.mesh!.visible).toBe(true)
  })
  it('puts back what the page took out of its scene', async () => {
    const s = await scene()
    const mesh = box(1, 0, 3, 0)
    s.world.add(mesh)
    s.run(0.1)
    mesh.removeFromParent()
    s.run(0.1)
    expect(s.world.things).toHaveLength(0)
    s.world.reset()
    s.run(0.1)
    expect(mesh.parent).toBe(s.stage.scene)
    expect(s.world.things).toHaveLength(1)
  })
})

describe('what a page does before the opening, and Start again', () => {
  it('holds, forces, lights and blasts again what the page did before the first picture', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const [held, rocket, torch, near] = [box(1, 0, 5, 0), box(1, 5, 5, 0), box(1, 20, 0.5, 0), box(0.4, 40, 0.2, 0)].map((m) => world.add(m, { material: 'wood', breaks: false })) as [LabThing, LabThing, LabThing, LabThing]
    held.hold()
    rocket.force([0, 12000, 0])
    torch.burn()
    world.blast([39, 0, 0], { fire: false })
    const seen = () => { run(1); return [held.position.y, rocket.position.y > 6, torch.burning, near.position.x > 40.5] }
    expect(seen()).toEqual([5, true, true, true])
    world.reset()
    expect(seen()).toEqual([5, true, true, true])
  })
  it('puts back a fixed thing that was let go, and one of any shape falls and hits', async () => {
    const { world, run } = await scene()
    world.floor(0)
    const mesh = shape(new TorusKnotGeometry(0.4, 0.15, 32, 8), 0, 5, 0)
    const knot = world.add(mesh, { material: 'metal', fixed: true })
    run(0.2)
    expect(mesh.position.y).toBe(5)
    knot.hold(false)
    run(3)
    expect(mesh.position.y).toBeLessThan(1)
    expect(mesh.position.y).toBeGreaterThan(0.1)
    world.reset()
    expect(mesh.position.y).toBe(5)
    run(0.5)
    expect(mesh.position.y).toBe(5)
  })
  it('keeps no floor or pull that came later, and no thing that went before the opening', async () => {
    const { world, run } = await scene({ place: 'space' })
    const [thing, never] = [world.add(box(1, 0, 5, 0)), world.add(box(1, 9, 5, 0))]
    never.remove()
    run(0.1)
    world.pull([0, 50, 0], 5000)
    world.floor(20)
    run(1)
    expect(thing.position.y).toBeGreaterThan(5.5)
    world.reset()
    run(1)
    expect(thing.position.y).toBeCloseTo(5, 5)
    expect(world.things).toHaveLength(1)
  })
  it('may be put back from within what it tells of', async () => {
    const { world, run, report } = await scene()
    world.floor(0)
    const pane = world.add(box(0.5, 0, 1, 0), { material: 'glass', breaks: 2 })
    let times = 0
    world.onHit(() => { if (!times++) world.reset() })
    run(0.6, 1 / 20)
    expect(times).toBeGreaterThan(0)
    expect(report).not.toHaveBeenCalled()
    expect(pane.broken).toBe(false)
  })
  it('leaves nothing in the scene of pieces that burnt away', async () => {
    const { world, run, stage } = await scene()
    world.floor(0)
    const paper = world.add(box(0.5, 0, 0.25, 0), { material: 'wood' })
    run(0.1)
    paper.break()
    const pieces = world.things.length
    expect(pieces).toBeGreaterThan(2)
    for (const t of [...world.things]) t.remove()
    run(0.1)
    expect(stage.scene.children).toEqual([paper.mesh])
  })
})

describe('meshes as pages make them', () => {
  it('gives each of two cloths with one shape its own', async () => {
    const { world, run } = await scene()
    const flag = new PlaneGeometry(1, 1, 8, 8)
    const [a, b] = [shape(flag, 0, 3, 0), shape(flag, 5, 3, 0)]
    world.add(a, { material: 'cloth', pinned: 'top' })
    world.add(b, { material: 'cloth', pinned: 'top' })
    run(0.5)
    expect(a.geometry).not.toBe(b.geometry)
    world.reset()
    run(0.5)
    const middle = (m: Mesh) => { m.geometry.computeBoundingBox(); return m.localToWorld(m.geometry.boundingBox!.getCenter(new Vector3())).x }
    expect(middle(a)).toBeCloseTo(0, 1)
    expect(middle(b)).toBeCloseTo(5, 1)
  })
  it('breaks a pane that is only a plane', async () => {
    const { world, run } = await scene({ gravity: 'none' })
    const pane = world.add(shape(new PlaneGeometry(2, 2)), { material: 'glass', fixed: true })
    world.add(shape(new SphereGeometry(0.1), 0, 0, 2), { material: 'stone', speed: [0, 0, -15] })
    run(0.5)
    expect(pane.broken).toBe(true)
    expect(world.things.length).toBeGreaterThan(5)
  })
  it('breaks a copy of an instanced mesh into pieces of its own colour', async () => {
    const { world, run } = await scene()
    const bricks = new InstancedMesh(new BoxGeometry(0.5, 0.5, 0.5), new MeshStandardMaterial(), 2)
    for (let i = 0; i < 2; i++) { bricks.setMatrixAt(i, new Matrix4().makeTranslation(i * 2, 1, 0)); bricks.setColorAt(i, new Color(i ? '#ff0000' : '#00ff00')) }
    const [, red] = world.add(bricks, { material: 'brick' })
    run(0.05)
    red!.break()
    const piece = world.things[world.things.length - 1]!.mesh as Mesh
    expect((piece.material as MeshStandardMaterial).color.getHexString()).toBe('ff0000')
  })
})

describe('a hot thing', () => {
  const glow = (mesh: Mesh) => (mesh.material as MeshStandardMaterial).emissive.r
  it('glows, cools, and is hot again after a reset, and leaves the material of the page alone', async () => {
    const { world, run } = await scene({ place: 'space' })
    const mesh = box()
    const first = mesh.material as MeshStandardMaterial
    world.add(mesh, { material: 'stone', hot: 2 })
    const start = glow(mesh)
    expect(start).toBeGreaterThan(1)
    expect((mesh.material as MeshStandardMaterial).color.r).toBeLessThan(0.2)
    run(1)
    expect(glow(mesh)).toBeLessThan(start)
    run(1.2)
    expect(glow(mesh)).toBe(0)
    expect((mesh.material as MeshStandardMaterial).color.r).toBe(first.color.r)
    world.reset()
    expect(glow(mesh)).toBeCloseTo(start)
    expect(first.emissive.r).toBe(0)
  })
  it('has pieces that go on cooling, and is quenched by water', async () => {
    const { world, run } = await scene({ place: 'space' })
    const thing = world.add(box(), { material: 'stone', hot: 2 })
    let pieces: LabThing[] = []
    world.onBreak((_t, all) => { pieces = all })
    run(0.1)
    thing.break()
    run(0.1)
    const mesh = pieces[0]!.mesh as Mesh
    expect(glow(mesh)).toBeGreaterThan(1)
    run(2)
    expect(glow(mesh)).toBe(0)
    const sea = await scene({}, still(10))
    const wet = box(1, 0, -5, 0)
    sea.world.add(wet, { material: 'stone', hot: 2 })
    sea.run(0.5)
    expect(glow(wet)).toBe(0)
  })
})

describe('a thick liquid and what lies in it', () => {
  const thick = (dense: number, heat = 0, runX = 1) => (shares: LabSceneShares) => { shares.liquids = [(x) => (Math.abs(x) < 50 ? { top: 1, floor: 0, depth: 1, runX, runZ: 0, heat, dense } : null)] }
  it('carries things along, floats the light ones and lets the heavy ones sink', async () => {
    const { world, run } = await scene({}, thick(1700))
    world.floor(0)
    const [wood, metal] = [world.add(box(0.5, 0, 1.5, 0), { material: 'wood' }), world.add(box(0.5, 0, 1.5, 5), { material: 'metal' })]
    run(6)
    expect(wood.position.x).toBeGreaterThan(3)
    expect(wood.position.x).toBeLessThan(6.5)
    expect(wood.position.y).toBeGreaterThan(0.6)
    expect(metal.position.y).toBeLessThan(0.35)
  })
  it('takes along what lay at rest when it came', async () => {
    let comes = false
    const { world, run } = await scene({}, (shares) => { shares.liquids = [() => (comes ? { top: 1, floor: 0, depth: 1, runX: 1, runZ: 0, heat: 0, dense: 1700 } : null)] })
    world.floor(0)
    const wood = world.add(box(0.5, 0, 0.3, 0), { material: 'wood' })
    run(3)
    expect(wood.resting).toBe(true)
    comes = true
    run(3)
    expect(wood.position.x).toBeGreaterThan(1)
  })
  it('lights what burns when it is hot, and only then', async () => {
    const lit = await Promise.all([0, 1].map(async (heat) => {
      const { world, run } = await scene({}, thick(2600, heat, 0))
      world.floor(0)
      const wood = world.add(box(0.5, 0, 0.5, 0), { material: 'wood' })
      run(1)
      return wood.burning
    }))
    expect(lit).toEqual([false, true])
  })
})

describe('water held back by what is fixed', () => {
  const flat = () => {
    const walls: { at: number[]; up: boolean }[] = []
    const before = (shares: LabSceneShares) => {
      shares.bed = { size: 40, cells: 41, land: new Float32Array(41 * 41) }
      shares.barrier = (x, z, width, deep, turn) => {
        const wall = { at: [x, z, width, deep, turn], up: true }
        walls.push(wall)
        return { remove: () => { wall.up = false } }
      }
    }
    return { walls, before, standing: () => walls.filter((w) => w.up) }
  }
  const block = (w: number, h: number, d: number, x = 0, y = h / 2, z = 0) => shape(new BoxGeometry(w, h, d), x, y, z)

  it('is what stands on the land and out of it, and is not a floor, a bridge or the ground', async () => {
    const { walls, before, standing } = flat()
    const { world, run } = await scene({}, before)
    world.add(block(1, 3, 8, 2), { fixed: true, material: 'concrete' })
    world.add(block(9, 0.1, 9, -8, 0.05), { fixed: true })
    world.add(block(10, 1, 2, 0, 5, 10), { fixed: true })
    world.add(block(30, 4, 30, 0, -2), { fixed: true })
    world.add(block(1, 3, 1, 8, 8), { material: 'stone' })
    run(0.1)
    expect(walls).toHaveLength(1)
    expect(standing()[0]!.at).toEqual([2, 0, 1, 8, 0].map((v) => expect.closeTo(v, 3)))
  })

  it('takes a group part by part: a pier lets the water under its deck, and a tank is open in the middle', async () => {
    const { before, standing } = flat()
    const { world, run } = await scene({}, before)
    const pier = new Group()
    pier.add(block(10, 0.4, 2, 0, 3, 0), ...[-4, 4].map((x) => block(0.4, 3, 0.4, x)))
    world.add(pier, { fixed: true, material: 'wood' })
    run(0.1)
    expect(standing().map((w) => Math.round(w.at[0]!)).sort((a, b) => a - b)).toEqual([-4, 4])
    const tank = new Group()
    tank.add(block(6, 2, 0.4, 0, 1, -13), block(6, 2, 0.4, 0, 1, -7), block(0.4, 2, 6, -3, 1, -10), block(0.4, 2, 6, 3, 1, -10))
    world.add(tank, { fixed: true, material: 'concrete' })
    run(0.1)
    expect(standing()).toHaveLength(6)
    expect(standing().slice(2).every((w) => Math.min(w.at[2]!, w.at[3]!) < 1)).toBe(true)
  })

  it('lets the water go when it breaks or comes loose, and holds again when all starts again', async () => {
    const { before, standing } = flat()
    const { world, run } = await scene({}, before)
    const dam = world.add(block(1, 3, 8), { fixed: true, material: 'concrete' }) as LabThing
    run(0.1)
    expect(standing()).toHaveLength(1)
    dam.hold(false)
    run(0.1)
    expect(standing()).toHaveLength(0)
    world.reset()
    run(0.1)
    expect(standing()).toHaveLength(1)
    dam.remove()
    run(0.1)
    expect(standing()).toHaveLength(0)
  })
})

describe('the land a world stands on', () => {
  it('is solid well beyond the square, as far as a thing rolls or is thrown', async () => {
    const land = (shares: LabSceneShares) => { shares.land = { size: 100, level: null, metre: 1, dug: 0, heightAt: () => 2 } }
    const { world, run } = await scene({}, land)
    const ball = world.add(box(1, 120, 6, -130), { material: 'wood' })
    run(3)
    expect(ball.position.y).toBeCloseTo(2.5, 1)
  })
})
