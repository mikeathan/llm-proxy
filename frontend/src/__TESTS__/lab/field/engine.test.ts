import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Color, Group, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, Vector3 } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
import { land } from '../../../lab/land/land'
import { life } from '../../../lab/life/life'
import { worldOf } from '../../../lab/physics/world'
import { labStage } from '../../helpers/labStage'

// One scene with every kind of thing in it (ADR-0215): what a cause does to each is tested with that kind; here, that none of them is left out where all
// are built together.

let engine: Promise<typeof RAPIER>
let city: (stage: object, options?: object) => Record<string, any>
beforeAll(async () => {
  engine = RAPIER.init().then(() => RAPIER)
  Object.assign(globalThis, { fx: {} })
  await import('../../../lab/city')
  city = (globalThis as unknown as { fx: { city: typeof city } }).fx.city
  await engine
})

async function everything() {
  const { stage, run } = labStage()
  Object.assign(stage.scene.userData, { metre: 1 })
  const ground = land(stage, vi.fn(), { seed: 5, size: 400, treeHeight: 14, clear: (x, z) => Math.hypot(x, z) < 90 })
  const town = city(stage, { seed: 7, size: 150, width: 150, ground: false })
  const page = new Group()
  for (const [w, h, d, y] of [[6, 3, 4, 1.5], [6, 0.2, 2.5, 3.2], [6, 0.2, 2.5, 3.4], [0.5, 2, 0.5, 4]] as const) {
    const part = new Mesh(new BoxGeometry(w, h, d), new MeshStandardMaterial())
    part.position.set(0, y, 0)
    page.add(part)
  }
  page.position.set(0, ground.heightAt(0, 110), 110)
  stage.scene.add(page)
  const folk = life(stage, { seed: 3, kind: 'person', count: 4, at: [0, 100], spread: 3, ground: ground.heightAt })
  const deer = life(stage, { seed: 5, kind: 'deer', count: 3, at: [12, 112], spread: 3, ground: ground.heightAt })
  const world = worldOf(engine, stage, {}, undefined, { reportError: vi.fn() })
  await engine
  await null
  const crate = new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial())
  crate.position.set(6, ground.heightAt(6, 110) + 0.5, 110)
  stage.scene.add(crate)
  world.add(crate, { material: 'wood' })
  run(1)
  return { stage, run, town, page, folk, deer, crate, field: fieldOf(stage) }
}
const harmed = (town: Record<string, any>) => town.buildings.filter((b: { harm: number }) => b.harm > 0).length

/** What each cause does to each kind (ADR-0215): true where it must act on it, false where it must leave it, asked once the cause has had its time.
 *  Null is not asked here: water and fire reach that kind through what is really there (washaway.test.ts, field.test.ts). */
type Kind = 'city house' | 'page house' | 'loose thing' | 'person' | 'animal'
const CAUSES: [string, (s: Awaited<ReturnType<typeof everything>>) => void, Record<Kind, boolean | null>][] = [
  ['nothing', (s) => { s.run(8) }, { 'city house': false, 'page house': false, 'loose thing': false, person: false, animal: false }],
  ['a blast', (s) => { s.field.strike({ id: s.field.next(), x: 0, z: 45, radius: 140, force: (far) => (far > 140 ? 0 : 1 - far / 280), wave: true }); s.run(3) },
    { 'city house': true, 'page house': true, 'loose thing': true, person: true, animal: true }],
  ['a flood', (s) => { for (let t = 0; t < 20; t++) { s.field.flood(() => ({ much: 9, runX: 3, runZ: 0 }), 0.4); s.run(0.4) } },
    { 'city house': true, 'page house': true, 'loose thing': null, person: null, animal: null }],
  ['a quake', (s) => { for (let t = 0; t < 300; t++) { s.field.shake(3, 1 / 60); s.run(1 / 60) } },
    { 'city house': false, 'page house': true, 'loose thing': true, person: true, animal: true }],
  ['fire lit by the page house', (s) => { s.field.ignite(0, 110); s.run(8) },
    { 'city house': false, 'page house': null, 'loose thing': null, person: true, animal: true }],
]

describe('one scene with every kind of thing', () => {
  it.each(CAUSES)('%s does to each kind what the laws say', async (_name, cause, expected) => {
    const s = await everything()
    const at = s.crate.position.clone()
    const stood = [s.folk, s.deer].map((h) => h.members.map((m) => ({ x: m.x, z: m.z })))
    cause(s)
    // Someone is gone, or has made off farther than any stroll of so short a time.
    const [person, animal] = [s.folk, s.deer].map((h, k) => h.members.some((m, i) => m.gone || Math.hypot(m.x - stood[k]![i]!.x, m.z - stood[k]![i]!.z) > 8))
    const found: Record<Kind, boolean> = {
      'city house': harmed(s.town) > 0,
      'page house': !s.page.visible,
      'loose thing': !s.crate.visible || !s.crate.parent || s.crate.position.distanceTo(at) > 0.05,
      person: person!,
      animal: animal!,
    }
    expect(found).toEqual(Object.fromEntries(Object.entries(expected).map(([kind, is]) => [kind, is ?? found[kind as Kind]])))
  }, 60000)
})

// What is behind something is shielded, whatever kind of thing it is (ADR-0215): the same things, 80 m from a blast that brings down all within 120 m, with
// nothing before them, a ridge, or a wall of the page; and the same again with the blast high in the air.

const BURNT_CAR = new Color('#171513')
type Screen = 'nothing' | 'a hill' | 'a wall'

async function behind(screen: Screen) {
  const { stage, run } = labStage()
  const heightAt = (x: number) => (screen === 'a hill' && x > 40 && x < 50 ? 40 : 0)
  Object.assign(stage.scene.userData, { metre: 1, land: { metre: 1, size: 600, heightAt } })
  if (screen === 'a wall') {
    const wall = new Mesh(new BoxGeometry(2, 300, 600), new MeshStandardMaterial())
    wall.position.set(45, 150, 0)
    stage.scene.add(wall)
  }
  const town = city(stage, { seed: 7, size: 300, width: 300, ground: false })
  const page = new Group()
  for (const [w, h, d, y] of [[6, 3, 4, 1.5], [6, 0.2, 2.5, 3.2], [6, 0.2, 2.5, 3.4], [0.5, 2, 0.5, 4]] as const) {
    const part = new Mesh(new BoxGeometry(w, h, d), new MeshStandardMaterial())
    part.position.set(0, y, 0)
    page.add(part)
  }
  page.position.set(80, 0, 0)
  stage.scene.add(page)
  const folk = life(stage, { seed: 3, kind: 'person', count: 4, at: [80, 12], spread: 2, ground: heightAt })
  const deer = life(stage, { seed: 5, kind: 'deer', count: 3, at: [80, -25], spread: 2, ground: heightAt })
  const world = worldOf(engine, stage, {}, undefined, { reportError: vi.fn() })
  await engine
  await null
  const crate = new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial())
  crate.position.set(80, 0.5, -12)
  stage.scene.add(crate)
  world.add(crate, { material: 'wood' })
  run(1)
  return { stage, run, town, page, folk, deer, crate, field: fieldOf(stage) }
}

/** How many of the city's cars that are beyond the screen are burnt out. */
function burntCars(town: Record<string, any>): number {
  let burnt = 0
  const [m, at, paint] = [new Matrix4(), new Vector3(), new Color()]
  town.group.traverse((o: InstancedMesh) => {
    if (!o.isInstancedMesh || !o.instanceColor) return
    for (let i = 0; i < o.count; i++) {
      o.getMatrixAt(i, m)
      o.getColorAt(i, paint)
      at.setFromMatrixPosition(m)
      if (at.x > 55 && Math.hypot(at.x, at.z) < 120 && Math.abs(paint.r - BURNT_CAR.r) + Math.abs(paint.g - BURNT_CAR.g) < 1e-4) burnt++
    }
  })
  return burnt
}

/** How many of the city's trees that are beyond the screen are burnt: they are drawn almost black. Trees are drawn only once a picture has been asked for. */
function burntTrees(stage: ReturnType<typeof labStage>['stage'], town: Record<string, any>): number {
  stage.camera.position.set(0, 600, 1)
  stage.camera.lookAt(0, 0, 0)
  stage.camera.updateMatrixWorld()
  stage.scene.onBeforeRender(null as never, stage.scene, stage.camera, null as never, null as never, null as never)
  let burnt = 0
  const [m, at, paint] = [new Matrix4(), new Vector3(), new Color()]
  town.group.traverse((o: InstancedMesh) => {
    if (!o.userData.grows) return
    for (let i = 0; i < o.count; i++) {
      o.getMatrixAt(i, m)
      o.getColorAt(i, paint)
      at.setFromMatrixPosition(m)
      if (at.x > 55 && Math.hypot(at.x, at.z) < 110 && paint.r + paint.g + paint.b < 0.1) burnt++
    }
  })
  return burnt
}

/** Whether the city's ground beyond the screen is harmed anywhere, by the picture its shaders are given. */
function harmedGround(town: Record<string, any>): boolean {
  let data: Uint8Array | undefined
  town.group.traverse((o: Mesh) => {
    const uniforms: { harmed?: { value: { image: { data: Uint8Array } } } } = {}
    // Only what is painted by the ground alone builds from empty shaders; streets ask for more, after they have been given the picture too.
    try { if (o.isMesh) (o.material as MeshStandardMaterial).onBeforeCompile?.({ uniforms, vertexShader: '', fragmentShader: '' } as never, null as never) } catch { /* a street */ }
    data ??= uniforms.harmed?.value.image.data
  })
  // A square of 256 points over twice the city, from its middle out (city/ground.ts).
  const [side, span] = [Math.sqrt(data!.length), 600]
  return data!.some((hurt, i) => {
    const [x, z] = [i % side, Math.floor(i / side)].map((k) => ((k + 0.5) / side) * span - span / 2) as [number, number]
    return hurt > 0 && x > 55 && Math.hypot(x, z) < 110
  })
}

describe('what is behind something from a blast', () => {
  it.each([
    ['nothing', 0, true], ['a hill', 0, false], ['a wall', 0, false], ['a wall', 3000, true], ['a hill', 300, true], ['a wall', 5, false],
  ] as [Screen, number, boolean][])('with %s before it, and the blast %i m up, is reached: %s', async (screen, up, reached) => {
    const s = await behind(screen)
    const at = s.crate.position.clone()
    s.field.strike({ id: s.field.next(), x: 0, z: 0, up, radius: 120, force: (far) => (far > 120 ? 0 : 1) })
    // Asked at once: a car that is set free is thrown, and no longer where it was met.
    const cars = burntCars(s.town) > 0
    const [trees, ground] = [burntTrees(s.stage, s.town) > 0, harmedGround(s.town)]
    s.run(2)
    // A tower looks over a hill of 40 m, and is met over it.
    const houses = s.town.buildings.filter((b: { x: number; z: number; height: number }) => b.x > 55 && Math.hypot(b.x, b.z) < 110 && b.height < 40)
    expect(houses.length).toBeGreaterThan(0)
    expect({
      'city house': houses.some((b: { harm: number }) => b.harm > 0),
      car: cars,
      tree: trees,
      ground,
      'page house': !s.page.visible,
      'loose thing': !s.crate.visible || !s.crate.parent || s.crate.position.distanceTo(at) > 0.05,
      person: s.folk.members.every((m) => m.gone),
      animal: s.deer.members.every((m) => m.gone),
    }).toEqual({ 'city house': reached, car: reached, tree: reached, ground: reached, 'page house': reached, 'loose thing': reached, person: reached, animal: reached })
  }, 60000)
})

describe('the ground of a land behind a hill of it', () => {
  it('is scorched by the heat of a blast before the hill and not behind it', () => {
    const { stage } = labStage()
    Object.assign(stage.scene.userData, { metre: 1 })
    land(stage, vi.fn(), { size: 400, trees: 0, rocks: 0, grass: 0, height: (x) => (x > 40 && x < 60 ? 40 : 1) })
    fieldOf(stage).strike({ id: 1, x: 0, z: 0, radius: 160, heat: 160, force: (far) => (far > 160 ? 0 : 1) })
    const soil: Mesh[] = []
    stage.scene.traverse((o) => { if ((o as Mesh).geometry?.attributes.state) soil.push(o as Mesh) })
    const { position, state } = soil[0]!.geometry.attributes
    const burnt = (from: number, to: number) => {
      let most = 0
      for (let i = 0; i < position!.count; i++) if (position!.getX(i) > from && position!.getX(i) < to && Math.abs(position!.getZ(i)) < 10) most = Math.max(most, state!.getX(i))
      return most
    }
    expect(burnt(10, 35)).toBeGreaterThan(0.3)
    expect(burnt(80, 120)).toBe(0)
  })
})

// A page's own front is told of at every step (city.hit): it is one blast, or what lies loose is thrown again at each.
describe('a front that a page sends out with city.hit', () => {
  it('is one cause while it grows, and another after it has stopped, or elsewhere', async () => {
    const { stage, run } = labStage()
    Object.assign(stage.scene.userData, { metre: 1 })
    const town = city(stage, { seed: 7, size: 150, width: 150, ground: false })
    const ids: number[] = []
    fieldOf(stage).add({ react: (cause) => { ids.push(cause.id) } })
    const last = () => ids[ids.length - 1]!
    for (let r = 10; r <= 60; r += 10) { town.hit(0, 0, r); town.hit(70, 70, r); run(1 / 60) }
    expect(new Set(ids).size).toBe(2)
    const first = new Set(ids)
    run(2)
    town.hit(0, 0, 70)
    expect(first.has(last())).toBe(false)
    const second = last()
    town.hit(0, 0, 20)
    expect(last()).not.toBe(second)
  })
})
