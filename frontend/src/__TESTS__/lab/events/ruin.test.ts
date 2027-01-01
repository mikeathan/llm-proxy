import { BoxGeometry, Color, Group, InstancedMesh, Matrix4, Mesh, MeshStandardMaterial, PointLight, Scene, Vector3 } from 'three'
import { describe, expect, it, vi } from 'vitest'
import { ruinsOf } from '../../../lab/events/ruin'
import { fieldOf } from '../../../lab/field/field'
import type { LabSceneShares, LabStage, LabStep, LabWaterForce } from '../../../types/lab'

const part = (w: number, h: number, d: number, y: number, x = 0) => {
  const mesh = new Mesh(new BoxGeometry(w, h, d), new MeshStandardMaterial())
  mesh.position.set(x, y, 0)
  return mesh
}
/** A scene of real size with a house of five parts and a lamp, a rock, a tower and a boat that floats. */
function scene() {
  const steps: LabStep[] = []
  const stage = { scene: new Scene(), onFrame: (s: LabStep) => { steps.push(s) } } as unknown as LabStage
  const shares = stage.scene.userData as LabSceneShares
  shares.metre = 1
  const house = new Group()
  house.add(part(6, 3, 4, 1.5), part(6, 0.2, 2.5, 3.2), part(6, 0.2, 2.5, 3.4), part(0.5, 2, 0.5, 4), part(1, 2, 0.2, 1), new PointLight())
  const rock = part(5, 4, 5, 2, 20)
  const tower = new Group()
  for (let i = 0; i < 5; i++) tower.add(part(5, 6, 5, 3 + 6 * i))
  tower.position.x = 40
  const boat = house.clone()
  boat.position.x = 60
  boat.userData.afloat = true
  stage.scene.add(house, rock, tower, boat)
  const ruins = ruinsOf(stage)
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) for (const s of steps) s(0.05, t) }
  const flood = (much: number, seconds: number) => {
    const force: LabWaterForce = () => ({ much, runX: 3, runZ: 0 })
    for (let t = 0; t < seconds; t += 0.4) ruins.flood(force, 0.4)
  }
  const rubble = () => stage.scene.children.find((o) => o.userData.backdrop)!.children.length
  return { stage, ruins, run, flood, house, rock, tower, boat, rubble, shares }
}

describe('what breaks a house that a page built', () => {
  it('brings it apart into its parts, a wall into blocks, and leaves rocks, towers and boats', () => {
    const s = scene()
    s.flood(5, 4)
    expect(s.house.visible).toBe(false)
    expect(s.rubble()).toBeGreaterThan(5)
    expect([s.rock.visible, s.tower.visible, s.boat.visible]).toEqual([true, true, true])
  })
  it('raises dust round its foot as it comes down on dry ground, and none in water or without air', () => {
    const emit = vi.fn()
    vi.stubGlobal('fx', { particles: () => ({ emit, clear: vi.fn() }) })
    const dusts = (make: (shares: LabSceneShares) => void) => {
      const s = scene()
      make(s.shares)
      emit.mockClear()
      s.ruins.blast(0, 0, 10)
      expect(s.house.visible).toBe(false)
      s.run(4)
      return emit.mock.calls.map(([puff]) => puff.position as number[])
    }
    const dry = dusts(() => {})
    expect(dry.length).toBeGreaterThan(3)
    for (const [x, y, z] of dry) expect([Math.hypot(x!, z!) < 12, y! < 3]).toEqual([true, true])
    expect(dusts((shares) => { shares.water = () => ({ top: 2, depth: 2, land: 0, runX: 0, runZ: 0, flood: true }) })).toEqual([])
    expect(dusts((shares) => { shares.vacuum = true })).toEqual([])
    vi.unstubAllGlobals()
  })
  it('wears it down by water that comes again and again, and not by a shallow stream', () => {
    const s = scene()
    s.flood(0.8, 60)
    expect(s.house.visible).toBe(true)
    s.flood(2.5, 2)
    expect(s.house.visible).toBe(true)
    s.flood(2.5, 6)
    expect(s.house.visible).toBe(false)
  })
  it('drops the parts to the ground, and stands the house again on Start again', () => {
    const s = scene()
    s.flood(9, 2)
    s.run(8)
    const rubble = s.stage.scene.children.find((o) => o.userData.backdrop)!
    // In a heap that is lower than the house was, and most of it on the ground.
    const heights = rubble.children.map((p) => p.position.y)
    expect(Math.max(...heights)).toBeLessThan(3)
    expect(heights.reduce((a, b) => a + b, 0) / heights.length).toBeLessThan(1.5)
    s.ruins.reset()
    expect(s.house.visible).toBe(true)
    expect(s.house.children.find((o) => o instanceof PointLight)!.visible).toBe(true)
    expect(s.rubble()).toBe(0)
  })
  it('throws it down with a blast that reaches it', () => {
    const s = scene()
    s.ruins.blast(-30, 0, 45)
    expect(s.house.visible).toBe(false)
    expect(s.tower.visible).toBe(true)
  })
  it('breaks what stands fixed in the world, by the world itself', () => {
    const s = scene()
    let broke = 0
    s.shares.sturdy = () => [{ id: 1, x: 100, z: 0, width: 6, depth: 4, height: 4, break: () => { broke++ } }]
    s.flood(9, 1.2)
    expect(broke).toBeGreaterThan(0)
  })
  it('throws down what stands fixed in the world with a blast that reaches it, and nothing farther off', () => {
    const s = scene()
    const broke: number[] = []
    const fixed = (id: number, x: number) => ({ id, x, z: 0, width: 6, depth: 4, height: 4, break: () => { broke.push(id) } })
    const root = s.house.clone()
    root.position.x = 110
    root.userData.inWorld = true
    s.stage.scene.add(root)
    let taken = false
    s.shares.sturdy = () => [fixed(1, 100), fixed(2, 400), { ...fixed(3, 110), root, take: () => { taken = true } }]
    s.ruins.blast(90, 0, 45)
    expect(broke).toEqual([1])
    expect([taken, root.visible]).toEqual([true, false])
  })
  it('leaves rubble of every house on a phone, however many there are', () => {
    vi.stubGlobal('innerWidth', 400)
    const s = scene()
    const more = Array.from({ length: 8 }, (_, i) => {
      const house = s.house.clone()
      house.position.z = 12 * (i + 1)
      s.stage.scene.add(house)
      return house
    })
    const rubble = () => s.stage.scene.children.find((o) => o.userData.backdrop && o !== more[0])!.children
    s.flood(9, 4)
    for (const house of [s.house, ...more]) {
      expect(house.visible).toBe(false)
      expect(rubble().filter((p) => Math.abs(p.position.z - house.position.z) < 4).length).toBeGreaterThan(5)
    }
    expect(rubble().length).toBeLessThanOrEqual(180)
    vi.unstubAllGlobals()
  })
  it('finds the houses a page put together in one group', () => {
    const s = scene()
    const village = new Group()
    const [near, far] = [s.house.clone(), s.house.clone()]
    near.position.z = 30
    far.position.z = 80
    village.add(near, far)
    s.stage.scene.add(village)
    s.flood(9, 4)
    expect([village.visible, near.visible, far.visible]).toEqual([true, false, false])
  })
  it('leaves its heavy parts where it stood when the sea takes the rest', () => {
    const s = scene()
    s.shares.water = () => ({ top: 2, depth: 2, land: 0, runX: 8, runZ: 0, flood: true })
    s.flood(9, 2)
    s.run(20)
    const at = s.stage.scene.children.find((o) => o.userData.backdrop)!.children.map((p) => Math.abs(p.position.x))
    expect(at.filter((x) => x < 25).length).toBeGreaterThan(at.length / 5)
    expect(at.filter((x) => x > 60).length).toBeGreaterThan(at.length / 5)
  })
  it('is one for a scene, however many ask', () => {
    const s = scene()
    expect(ruinsOf(s.stage)).toBe(s.ruins)
  })
})

describe('a house that a page built, and fire', () => {
  it('burns where it is lit, is feared, comes down after a while and stands again', () => {
    const s = scene()
    const field = fieldOf(s.stage)
    field.ignite(0, 0)
    s.run(2)
    expect(field.burning()).toBe(true)
    expect(field.fire(5, 0, 10)).toMatchObject({ x: 0 })
    expect(field.alarm(5, 0)).toBeTruthy()
    expect(s.house.visible).toBe(true)
    s.run(40)
    expect(s.house.visible).toBe(false)
    expect(field.fire(5, 0, 10)).toBeNull()
    expect(field.burning()).toBe(false)
    field.dry()
    expect(s.house.visible).toBe(true)
  })
  it('catches from a fire that burns beside it, and not from one far off', () => {
    const s = scene()
    let at = { x: 30, z: 0 }
    fieldOf(s.stage).add({ burning: () => true, fire: (x, z, within) => (Math.hypot(at.x - x, at.z - z) < within ? at : null) })
    s.run(10)
    expect(fieldOf(s.stage).fire(0, 0, 3)).toBeNull()
    at = { x: 5, z: 0 }
    s.run(10)
    expect(fieldOf(s.stage).fire(0, 0, 3)).toBeTruthy()
  })
  it('catches from a flow of lava, which looks only so far as it is asked', () => {
    const s = scene()
    const field = fieldOf(s.stage)
    // As the liquid samples: at places so far off, and no further.
    field.add({ burning: () => true, fire: (x, z, within) => (Math.abs(x + within - 7) < 0.5 && Math.abs(z) < 1 ? { x: 7, z } : null) })
    s.run(10)
    expect(field.fire(0, 0, 3)).toBeTruthy()
  })
  it('stands again when the scene is started again, whatever lit it', () => {
    const restarts: (() => void)[] = []
    const stage = { scene: new Scene(), onFrame: () => {}, onRestart: (f: () => void) => { restarts.push(f) } } as unknown as LabStage
    const ruins = ruinsOf(stage)
    const house = new Group()
    house.add(part(6, 3, 4, 1.5), part(6, 0.2, 2.5, 3.2), part(6, 0.2, 2.5, 3.4), part(0.5, 2, 0.5, 4))
    stage.scene.add(house)
    ruins.blast(0, 0, 10)
    expect(house.visible).toBe(false)
    for (const f of restarts) f()
    expect(house.visible).toBe(true)
  })
  it('does not burn in rain or without air', () => {
    const wet = scene()
    wet.shares.rain = 1
    fieldOf(wet.stage).ignite(0, 0)
    expect(fieldOf(wet.stage).fire(0, 0, 10)).toBeNull()
    const bare = scene()
    bare.shares.vacuum = true
    fieldOf(bare.stage).ignite(0, 0)
    expect(fieldOf(bare.stage).fire(0, 0, 10)).toBeNull()
  })
})

describe('water that has broken out, and the living', () => {
  it('is run from as it comes near, and water at rest is not', () => {
    const s = scene()
    const field = fieldOf(s.stage)
    expect(field.alarm(0, 0)).toBeNull()
    field.add({ surge: (x, z, within) => (within >= 10 ? { x: x - 10, z } : null) })
    expect(field.alarm(0, 0)).toEqual({ x: -10, z: 0, gone: false })
  })
})

describe('what a broken house looks like', () => {
  it('comes apart from the top down and not all in one picture', () => {
    const s = scene()
    s.ruins.blast(-30, 0, 45)
    const rubble = s.stage.scene.children.find((o) => o.userData.backdrop)!
    const heights = () => rubble.children.map((p) => p.position.y)
    const began = heights()
    const [low, high] = [began.indexOf(Math.min(...began)), began.indexOf(Math.max(...began))]
    s.run(0.4)
    expect(heights()[low]).toBe(began[low])
    expect(heights()[high]).not.toBe(began[high])
  })
  it('keeps the colour of each copy of a shape drawn many times over', () => {
    const s = scene()
    const walls = new InstancedMesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial(), 5)
    for (let i = 0; i < 5; i++) { walls.setMatrixAt(i, new Matrix4().makeTranslation(i, 0.5, 0)); walls.setColorAt(i, new Color('#aa3322')) }
    const group = new Group()
    group.add(walls)
    s.stage.scene.add(group)
    expect(s.ruins.knock(group, new Vector3(1, 0, 0))).toBe(true)
    const rubble = s.stage.scene.children.find((o) => o.userData.backdrop)!
    for (const p of rubble.children) expect(((p as Mesh).material as MeshStandardMaterial).color.getHexString()).toBe('aa3322')
  })
})
