import { BoxGeometry, type InstancedMesh, Group, Mesh, MeshStandardMaterial, Scene, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { cityFires } from '../../../lab/city/fires'
import { carsOf } from '../../../lab/city/street/cars'
import { folkOf } from '../../../lab/city/street/folk'
import { ruinsOf } from '../../../lab/events/ruin'
import { fieldOf } from '../../../lab/field/field'
import { life } from '../../../lab/life/life'
import { herdOf } from '../../../lab/life/herd'
import { wildfireOf } from '../../../lab/land/wildfire'
import { shallowWater } from '../../../lab/water/water'
import type { CityPlan } from '../../../types/lab/city'
import type { LabSceneShares, LabStage, LabStep } from '../../../types/lab'
import type { LabCause } from '../../../types/lab/field'
import type { LabMember } from '../../../types/lab/life'

// The laws of the one engine (docs/PLANS/cross-cutting/lab-one-engine.md) on small made-up set-ups: a cause is written into the field and no kind of thing is
// called. A law that is known not to hold is marked `it.fails`, so that it says so here and has to be unmarked once it does.

function scene(metre = 1) {
  const steps: LabStep[] = []
  const again: (() => void)[] = []
  const stage = { scene: new Scene(), onFrame: (s: LabStep) => { steps.push(s) }, onRestart: (r: () => void) => { again.push(r) } } as unknown as LabStage
  const shares = stage.scene.userData as LabSceneShares
  shares.metre = metre
  const field = fieldOf(stage)
  let time = 0
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) { time += 0.05; for (const s of steps) s(0.05, time) } }
  return { stage, shares, field, run, restart: () => { for (const r of again) r() } }
}
/** A blast that is as hard everywhere it reaches. */
const blast = (more: Partial<LabCause> = {}): LabCause => ({ id: 1, x: 0, z: 0, radius: 30, force: () => 1, ...more })
const far = (m: { x: number; z: number }) => Math.hypot(m.x, m.z)

/** A house of five parts, as a page builds one. */
function house(x: number) {
  const group = new Group()
  for (let i = 0; i < 5; i++) {
    const part = new Mesh(new BoxGeometry(6, 0.8, 4), new MeshStandardMaterial())
    part.position.y = 0.4 + 0.8 * i
    group.add(part)
  }
  group.position.x = x
  return group
}

const plan = { half: 300, parts: [], water: [], green: [], roads: [{ width: 12, line: [-300, 0, 0, 0, 300, 0] }] } as unknown as CityPlan
const steady = () => { let k = 0; return () => ((k += 0.618034) % 1) }
const dry = { waterAt: () => null, topAt: () => 0 }

describe('a blast meets every kind of thing', () => {
  it('brings down what a page built, though nothing names it', () => {
    const s = scene()
    const near = house(10)
    const off = house(100)
    s.stage.scene.add(near, off)
    ruinsOf(s.stage)
    s.field.strike(blast())
    expect([near.visible, off.visible]).toEqual([false, true])
  })

  it('leaves no animal that is calm within its reach, however long after', () => {
    const s = scene()
    const herd = life(s.stage, { kind: 'sheep', count: 30, spread: 60, seed: 2 })
    s.run(1)
    s.field.strike(blast())
    s.run(60)
    for (const m of herd.members.filter((m) => !m.gone)) expect(far(m)).toBeGreaterThan(30 * 0.85)
    // Those within its sight have made off and none has come back.
    s.run(60)
    for (const m of herd.members.filter((m) => !m.gone)) expect(far(m)).toBeGreaterThan(30 * 0.85)
  })

  it('has no one come out strolling where it was, and puts the calm back only with the scene', () => {
    const s = scene()
    const folk = folkOf(herdOf('person', 30, 1, 1), plan, steady)
    const around = { ...dry, alarm: s.field.alarm }
    const [eye, aim] = [new Vector3(0, 20, 60), new Vector3()]
    const here = () => folk.herd.members.filter((m) => !m.gone)
    const walk = (seconds: number) => { for (let t = 0; t < seconds; t += 0.1) folk.step(0.1, eye, aim, around) }
    walk(1)
    s.field.strike(blast({ radius: 60 }))
    walk(40)
    for (const m of here()) expect(far(m)).toBeGreaterThan(60 * 0.85)
    s.restart()
    folk.reset()
    walk(1)
    expect(here().some((m) => far(m) < 50)).toBe(true)
  })

  it('stops the traffic where it was, and nowhere else', () => {
    const s = scene()
    const cars = carsOf(plan, 1, steady())
    const around = { ...dry, alarm: s.field.alarm }
    const body = cars.meshes[0] as InstancedMesh
    const where = () => Array.from({ length: body.count }, (_v, i) => body.instanceMatrix.array[i * 16 + 12]!)
    cars.drive(0.1, around)
    s.field.strike(blast({ radius: 40 }))
    const before = where()
    cars.drive(1, around)
    const moved = where().map((x, i) => [before[i]!, x !== before[i]] as const)
    expect(moved.filter(([x]) => Math.abs(x) < 70).every(([, on]) => !on)).toBe(true)
    expect(moved.filter(([x]) => Math.abs(x) > 100).some(([, on]) => on)).toBe(true)
  })

  it('has no wave without air: only what it strikes is thrown', () => {
    const s = scene()
    s.shares.vacuum = true
    const reached: number[] = []
    s.field.add({ react: (c) => { reached.push(c.radius) } })
    s.field.strike(blast({ wave: true, crater: 4 }))
    s.field.strike(blast({ wave: true, id: 2 }))
    expect(reached).toEqual([4])
  })

  it('is heard by what is registered, once, whatever caused it', () => {
    const s = scene()
    const heard: string[] = []
    const own = { react: () => { heard.push('own') } }
    s.field.add(own)
    s.field.add({ react: () => { heard.push('other') } })
    s.field.without(own, () => s.field.strike(blast()))
    s.field.strike(blast())
    expect(heard).toEqual(['other', 'own', 'other'])
  })

  it('keeps a reader quiet though another is quieted while it is', () => {
    const s = scene()
    const heard: string[] = []
    const [world, city] = [{ react: () => { heard.push('world') } }, { react: () => { heard.push('city') } }]
    s.field.add(world)
    s.field.add(city)
    s.field.without(world, () => s.field.without(city, () => s.field.strike(blast())))
    expect(heard).toEqual([])
  })

  it('lets the living flee where only windows break, and leaves none where houses fall', () => {
    const s = scene()
    s.field.strike(blast({ radius: 100, force: (far) => (far < 40 ? 1 : 0.2) }))
    expect(s.field.alarm(20, 0)?.gone).toBe(true)
    expect(s.field.alarm(60, 0)?.gone).toBe(false)
  })

  it('has no bird circling on over it', () => {
    const s = scene()
    const birds = life(s.stage, { kind: 'bird', count: 12, spread: 10, seed: 3 })
    s.run(1)
    s.field.strike(blast({ radius: 100, force: () => 0.2 }))
    s.run(1)
    expect(birds.members.every((m) => m.gone)).toBe(true)
  })

  it('digs the ground that was there first', () => {
    const s = scene()
    const dug: string[] = []
    s.field.add({ dig: () => { dug.push('land'); return true } })
    s.field.add({ dig: () => { dug.push('city'); return false } }, true)
    s.field.dig(0, 0, 5)
    expect(dug).toEqual(['city', 'land'])
  })

  it('takes no number that is none, and no blast that reaches nowhere', () => {
    const s = scene()
    let told = 0
    s.field.add({ react: () => { told++ } })
    s.field.strike(blast({ x: NaN }))
    s.field.strike(blast({ radius: 0 }))
    expect(told).toBe(0)
    expect(s.field.alarm(0, 0)).toBeNull()
  })
})

/** A flat wood of real size, lit by the field as land.ts lights it. */
function wood() {
  const s = scene()
  const fire = wildfireOf(s.stage, {
    size: 200, treeHeight: 8, level: null, bare: false, heightAt: () => 0, scorch: () => {}, char: () => {},
    eachTree: (tree) => { for (let x = -95; x < 100; x += 6) for (let z = -95; z < 100; z += 6) tree(x, z) },
  })
  s.field.add({ ignite: (x, z) => { fire.ignite(x, z) }, fire: fire.near, scorched: fire.scorched })
  return { ...s, fire }
}

describe('fire', () => {
  it('has the living make off from what burns, and not walk onto what it left black', () => {
    const s = wood()
    s.field.ignite(0, 0)
    expect(s.field.alarm(8, 0)?.gone).toBe(false)
    expect(s.field.alarm(90, 90)).toBeNull()
    s.shares.rain = 1
    s.run(8)
    expect(s.fire.burning).toBe(0)
    expect(s.field.alarm(8, 0)).toBeNull()
    expect(s.field.scorched(0, 0)).toBe(true)
    s.fire.reset()
    expect(s.field.scorched(0, 0)).toBe(false)
  })

  it('sets nothing alight where there is no air', () => {
    const s = wood()
    s.shares.vacuum = true
    s.field.ignite(0, 0)
    expect(s.fire.burning).toBe(0)
  })

  it('sets a house of a city alight, which rain or water puts out', () => {
    const s = scene()
    const fires = cityFires(s.stage, 1)
    const at = { x: 0, z: 0, width: 8, depth: 8, height: 9, stands: 9, index: 1, turn: 0, harm: 0, y: 0 }
    fires.light([at], 90)
    expect(fires.near(5, 0, 12)).not.toBeNull()
    fires.step(0.1, () => true)
    expect(fires.burning).toBe(0)
    s.shares.rain = 1
    fires.light([at], 90)
    fires.step(10, () => false)
    expect(fires.burning).toBe(0)
  })
})

describe('water', () => {
  it('fills from the ground up where a page asks for a level under all of it', () => {
    const flow = shallowWater(40, 41, 0, () => 5)
    flow.fill(0, 0, 10, 10, 3)
    expect(flow.depth[flow.indexOf(0, 0)]).toBeCloseTo(3, 5)
    flow.reset()
    flow.fill(0, 0, 10, 10, 7)
    expect(flow.depth[flow.indexOf(0, 0)]).toBeCloseTo(2, 5)
  })

  it('reaches every kind of thing that stands in it, by one reading', () => {
    const s = scene()
    const near = house(0)
    s.stage.scene.add(near)
    ruinsOf(s.stage)
    s.field.flood(() => ({ much: 20, runX: 3, runZ: 0 }), 1)
    expect(near.visible).toBe(false)
    s.field.dry()
    expect(near.visible).toBe(true)
  })
})

describe('shaking', () => {
  it('brings down what a page built when it is strong and goes on, and leaves it when it is slight', () => {
    const s = scene()
    const built = house(0)
    s.stage.scene.add(built)
    ruinsOf(s.stage)
    for (let i = 0; i < 100; i++) s.field.shake(0.5, 0.05)
    expect(built.visible).toBe(true)
    for (let i = 0; i < 400; i++) s.field.shake(5, 0.05)
    expect(built.visible).toBe(false)
  })

  it('is felt while it goes on and not after', () => {
    const s = scene()
    s.field.shake(2, 0.05)
    expect(s.field.shaking()).toBe(true)
    s.run(1)
    expect(s.field.shaking()).toBe(false)
  })
})

describe('what stands behind something solid', () => {
  const set = (more: (s: ReturnType<typeof scene>) => void) => {
    const s = scene()
    const behind = house(16)
    s.stage.scene.add(behind)
    more(s)
    ruinsOf(s.stage)
    s.field.strike(blast())
    return behind.visible
  }
  const wall = (x: number, high: number) => (s: ReturnType<typeof scene>) => {
    const mesh = new Mesh(new BoxGeometry(1, high, 40), new MeshStandardMaterial())
    mesh.position.set(x, high / 2, 0)
    s.stage.scene.add(mesh)
  }
  it('is shielded from a blast by a wall or a hill as high as it', () => {
    expect(set(wall(8, 20))).toBe(true)
    expect(set((s) => { s.shares.land = { size: 100, level: null, metre: 1, dug: 0, heightAt: (x) => (x > 6 && x < 10 ? 12 : 0) } })).toBe(true)
  })
  it('is not by a low wall, by one beyond it, or close in', () => {
    expect(set(() => {})).toBe(false)
    expect(set(wall(8, 2))).toBe(false)
    expect(set(wall(24, 20))).toBe(false)
    const s = scene()
    const near = house(8)
    s.stage.scene.add(near)
    wall(3, 20)(s)
    ruinsOf(s.stage)
    s.field.strike(blast())
    expect(near.visible).toBe(false)
  })
  it('is not hidden from a blast on a hill above it by the slope it stands below', () => {
    expect(set((s) => { s.shares.land = { size: 100, level: null, metre: 1, dug: 0, heightAt: (x) => Math.max(0, 20 - Math.max(0, x) * 1.25) } })).toBe(false)
  })
  it('is met like the rest where the page built it after the first blast', () => {
    const s = scene()
    ruinsOf(s.stage)
    s.field.strike(blast())
    const later = house(8)
    s.stage.scene.add(later)
    s.field.strike(blast())
    expect(later.visible).toBe(false)
  })
  it('is not met any more once the page has taken it away', () => {
    const s = scene()
    const gone = house(8)
    s.stage.scene.add(gone)
    ruinsOf(s.stage)
    s.field.flood(() => ({ much: 0, runX: 0, runZ: 0 }), 1)
    s.stage.scene.remove(gone)
    s.field.strike(blast())
    expect(gone.visible).toBe(true)
  })
})

describe('an air burst over what stands behind something', () => {
  const stands = (up: number, more: (s: ReturnType<typeof scene>) => void) => {
    const s = scene()
    const behind = house(16)
    s.stage.scene.add(behind)
    more(s)
    ruinsOf(s.stage)
    s.field.strike(blast({ up }))
    return behind.visible
  }
  it('is not stopped by a hill or a wall', () => {
    const hill = (s: ReturnType<typeof scene>) => { s.shares.land = { size: 100, level: null, metre: 1, dug: 0, heightAt: (x) => (x > 6 && x < 10 ? 12 : 0) } }
    const wall = (s: ReturnType<typeof scene>) => {
      const mesh = new Mesh(new BoxGeometry(1, 20, 40), new MeshStandardMaterial())
      mesh.position.set(8, 10, 0)
      s.stage.scene.add(mesh)
    }
    expect([stands(200, hill), stands(200, wall)]).toEqual([false, false])
  })
})

describe('a hill between a blast and what lives', () => {
  const ridge = () => {
    const s = scene()
    s.shares.land = { size: 200, level: null, metre: 1, dug: 0, heightAt: (x) => (x > 20 && x < 30 ? 30 : 0) }
    return s
  }
  it('leaves them to flee where it hides them, and takes those in the open', () => {
    const s = ridge()
    s.field.strike(blast({ radius: 60 }))
    expect([s.field.alarm(40, 0)?.gone, s.field.alarm(-40, 0)?.gone]).toEqual([false, true])
  })
  it('hides nothing from a blast high over it', () => {
    const s = ridge()
    s.field.strike(blast({ radius: 60, up: 200 }))
    expect(s.field.alarm(40, 0)?.gone).toBe(true)
  })
  it('takes nobody who walks out from behind it once the blast is past', () => {
    const s = ridge()
    s.field.strike(blast({ radius: 60 }))
    s.run(30)
    expect(s.field.alarm(-40, 0)?.gone).toBe(false)
  })
})

describe('the wave of a blast on what lives', () => {
  const struck = () => {
    const s = scene()
    s.field.strike(blast({ radius: 300, force: (far) => (far < 100 ? 1 : 0.3), wave: true, heat: 200 }))
    return s
  }
  it('takes whom it brings down, burns as far as its flash, and throws down the rest', () => {
    const { field } = struck()
    expect(field.alarm(50, 0)).toMatchObject({ gone: true })
    expect(field.alarm(150, 0)).toMatchObject({ gone: false, felled: 'hurt' })
    expect(field.alarm(250, 0)).toMatchObject({ gone: false, felled: 'down' })
    expect(field.alarm(500, 0)?.felled).toBeUndefined()
  })
  it('lays one down who then gets up, and leaves a burnt one lying, until the start again', () => {
    const { stage, field, run, restart } = struck()
    const people = life(stage, { count: 2, at: [500, 0], spread: 1 })
    run(0.05)
    const [burnt, felled] = people.members as [LabMember, LabMember]
    Object.assign(burnt, { x: 150, z: 0 })
    Object.assign(felled, { x: 250, z: 0 })
    run(1)
    expect([burnt.down, felled.down]).toEqual([1, 1])
    run(8)
    expect([burnt.down, felled.down]).toEqual([1, 0])
    expect(field.alarm(150, 0)?.gone).toBe(false)
    restart()
    run(0.05)
    expect(burnt.down).toBe(0)
  })
})

describe('one blast after another at a place', () => {
  const great = (id: number) => blast({ id, radius: 3000, force: (far) => (far < 1000 ? 1 : 0.3), wave: true, heat: 2000 })
  const small = (id: number) => blast({ id, radius: 100, force: (far) => (far < 40 ? 1 : 0.3), wave: true, heat: 60 })

  it('does what it does itself, and not again what the one before it did', () => {
    const { field, run } = scene()
    field.strike(great(1))
    run(12)
    field.strike(small(2))
    expect(field.alarm(800, 0)).toMatchObject({ gone: false })
    expect(field.alarm(1500, 0)?.felled).toBeUndefined()
    expect(field.alarm(30, 0)?.gone).toBe(true)
    // What a great one did is still remembered, and nobody goes back into it at ease.
    expect(field.alarm(2500, 0)).not.toBeNull()
  })
  it('does all it does after a smaller one', () => {
    const { field } = scene()
    field.strike(small(1))
    field.strike(great(2))
    expect(field.alarm(800, 0)?.gone).toBe(true)
  })
  it('is one harm however often its front is told of', () => {
    const { field } = scene()
    for (let r = 100; r <= 3000; r += 100) field.strike({ ...great(1), radius: r })
    expect(field.alarm(800, 0)?.gone).toBe(true)
    expect(field.alarm(2500, 0)).toMatchObject({ felled: 'down', by: 1 })
  })
  it('throws down again one who has got up, or is only getting up', () => {
    const { stage, field, run } = scene()
    const people = life(stage, { count: 1, at: [5000, 0], spread: 1 })
    run(0.05)
    const one = people.members[0] as LabMember
    Object.assign(one, { x: 2500, z: 0 })
    field.strike(great(1))
    run(3)
    const rising = one.down!
    expect(rising).toBeLessThan(1)
    Object.assign(one, { x: 2500, z: 0 })
    field.strike(great(2))
    run(1)
    expect(one.down).toBe(1)
  })
  it('is never the one forgotten, however many went before it', () => {
    const { field, run } = scene()
    for (let id = 1; id <= 60; id++) field.strike({ ...great(id), x: id * 5000 })
    run(12)
    field.strike(small(99))
    expect(field.alarm(30, 0)?.gone).toBe(true)
  })
})
