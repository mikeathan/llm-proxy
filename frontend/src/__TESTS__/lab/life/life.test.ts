import { BoxGeometry, type InstancedMesh, Mesh, MeshStandardMaterial, Scene, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { folkOf } from '../../../lab/city/street/folk'
import { life } from '../../../lab/life/life'
import { BEINGS, bodyOf } from '../../../lab/life/bodies'
import { herdOf } from '../../../lab/life/herd'
import { fieldOf } from '../../../lab/field/field'
import type { LabSceneShares, LabStage, LabStep, LabWaterFelt } from '../../../types/lab'
import type { LabLifeOptions } from '../../../types/lab/life'

function herd(options: LabLifeOptions, shares: Partial<LabSceneShares> = {}) {
  const steps: LabStep[] = []
  const again: (() => void)[] = []
  const scene = new Scene()
  Object.assign(scene.userData, shares)
  const stage = { scene, onFrame: (s: LabStep) => { steps.push(s) }, onRestart: (r: () => void) => { again.push(r) } } as unknown as LabStage
  const made = life(stage, { seed: 3, ...options })
  let time = 0
  const run = (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) { time += 0.05; for (const s of steps) s(0.05, time) } }
  return { ...made, run, restart: () => { time = 0; again.forEach((r) => r()) }, scene }
}
const where = (h: { members: { x: number; z: number }[] }) => h.members.map((m) => [m.x, m.z])

describe('the bodies of people and animals', () => {
  it.each(BEINGS)('%s stands on the ground, faces along x and has few points', (kind) => {
    const g = bodyOf(kind)
    g.computeBoundingBox()
    if (kind !== 'bird') { expect(g.boundingBox!.min.y).toBeGreaterThan(-0.05); expect(g.boundingBox!.min.y).toBeLessThan(0.1) }
    expect(g.boundingBox!.max.y).toBeLessThan(6)
    expect(g.attributes.position!.count / 3).toBeLessThan(1700)
    expect([...g.attributes.position!.array].every(Number.isFinite)).toBe(true)
  })
})

describe('how four legs walk', () => {
  it.each(['cow', 'horse', 'sheep', 'elephant', 'camel'] as const)('%s puts down one foot after the other, not two at a time', (kind) => {
    const joint = bodyOf(kind).attributes.joint!
    const phases = new Set<number>()
    for (let i = 0; i < joint.count; i++) if (joint.getZ(i) > 0.3) phases.add(Math.round(joint.getW(i) * 100))
    expect(phases.size).toBe(4)
  })
})

describe('who runs from a fire that is on more than one side', () => {
  it('keeps going one way, and does not run to and fro between the flames', () => {
    let time = 0
    // The nearest flame of the moment is now on one side, now on the other, as in a ring that closes.
    const alarm = (x: number) => ({ x: x + (Math.floor(time * 2) % 2 ? 6 : -6), z: 8, gone: false })
    const h = herd({ count: 1, spread: 0.1 }, { field: { alarm, shaking: () => false, scorched: () => false } } as unknown as Partial<LabSceneShares>)
    h.run(0.05)
    const from = { ...h.members[0]! }
    for (; time < 6; time += 0.05) h.run(0.05)
    expect(Math.hypot(h.members[0]!.x - from.x, h.members[0]!.z - from.z)).toBeGreaterThan(20)
  })
  it('still turns from a danger that comes to stand in its way', () => {
    let ahead = -10
    const h = herd({ count: 1, spread: 0.1 }, { field: { alarm: (x: number, z: number) => ({ x: x + ahead, z, gone: false }), shaking: () => false, scorched: () => false } } as unknown as Partial<LabSceneShares>)
    h.run(3)
    const far = h.members[0]!.x
    ahead = 10
    h.run(4)
    expect(h.members[0]!.x).toBeLessThan(far - 5)
  })
})

describe('knees', () => {
  it.each(BEINGS.filter((k) => k !== 'bird'))('%s folds each of its legs once, half way up, in step with its hip', (kind) => {
    const { joint, knee, position } = bodyOf(kind).attributes
    const legs = new Map<number, Set<number>>()
    for (let i = 0; i < knee!.count; i++) {
      if (!knee!.getZ(i)) continue
      expect(position!.getY(i)).toBeLessThan(knee!.getY(i) + 0.3 * joint!.getY(i))
      expect(knee!.getY(i) / joint!.getY(i)).toBeCloseTo(0.52, 1)
      legs.set(joint!.getW(i), (legs.get(joint!.getW(i)) ?? new Set()).add(Math.sign(knee!.getZ(i))))
    }
    expect(legs.size).toBe(kind === 'person' ? 2 : 4)
    for (const ways of legs.values()) expect(ways.size).toBe(1)
  })
  it('lies along the slope it stands on, whichever way it looks', () => {
    const h = herd({ kind: 'cow', count: 6, spread: 20, ground: (x, z) => 0.3 * x - 0.1 * z })
    h.run(12)
    for (const m of h.members) {
      expect(m.rises).toBeCloseTo(0.3 * Math.cos(m.turn) + 0.1 * Math.sin(m.turn), 1)
      expect(m.leans).toBeCloseTo(0.3 * Math.sin(m.turn) - 0.1 * Math.cos(m.turn), 1)
    }
  })
})

describe('a herd', () => {
  const middle = (h: ReturnType<typeof herd>) => [0, 1].map((k) => where(h).reduce((sum, at) => sum + at[k]!, 0) / h.members.length) as [number, number]
  const far = (h: ReturnType<typeof herd>) => { const [x, z] = middle(h); return h.members.reduce((sum, m) => sum + Math.hypot(m.x - x, m.z - z), 0) / h.members.length }
  it('grazes together, and goes on together to another place within its own', () => {
    const h = herd({ kind: 'deer', count: 12, spread: 80 })
    h.run(1)
    const first = middle(h)
    let went = 0
    for (let t = 0; t < 60; t++) {
      h.run(5)
      const at = middle(h)
      went = Math.max(went, Math.hypot(at[0] - first[0], at[1] - first[1]))
      expect(far(h)).toBeLessThan(30)
      for (const m of h.members) expect(Math.hypot(m.x, m.z)).toBeLessThan(90)
    }
    expect(went).toBeGreaterThan(20)
  })
  it('takes fright together', () => {
    const h = herd({ kind: 'sheep', count: 12, spread: 60 })
    h.run(1)
    const { x, z } = h.members[0]!
    const before = where(h)
    h.flee(x, z, 0.01)
    h.run(3)
    expect(h.members.filter((m, i) => Math.hypot(m.x - before[i]![0]!, m.z - before[i]![1]!) > 4).length).toBeGreaterThan(9)
  })
})

describe('fx.life', () => {
  it('goes about its place, on the ground, and not far from it', () => {
    const h = herd({ kind: 'person', count: 20, at: [10, 5], spread: 8, ground: (x) => x * 0.1 })
    h.run(0.1)
    const first = where(h)
    h.run(20)
    expect(where(h)).not.toEqual(first)
    for (const m of h.members) { expect(Math.hypot(m.x - 10, m.z - 5)).toBeLessThan(11); expect(m.y).toBeCloseTo(m.x * 0.1) }
  })
  it('begins in the same places at each start', () => {
    const h = herd({ kind: 'sheep', count: 8 })
    h.run(0.05)
    const first = where(h)
    h.run(9)
    h.restart()
    h.run(0.05)
    expect(where(h)).toEqual(first)
  })
  it('keeps along its way and turns at the end of it', () => {
    const h = herd({ kind: 'person', count: 4, path: [[0, 0], [6, 0], [6, 6]] })
    for (let i = 0; i < 40; i++) { h.run(1); for (const m of h.members) { expect(m.x).toBeGreaterThan(-3); expect(m.x).toBeLessThan(9.5); expect(m.z).toBeLessThan(9.5) } }
  })
  it('does not walk into water, up a cliff or through what the page has set up', () => {
    const sea = (x: number, _z: number): LabWaterFelt => ({ top: 0, land: -2, depth: x > 3 ? 2 : 0, runX: 0, runZ: 0, flood: false })
    const h = herd({ kind: 'cow', count: 12, spread: 10, ground: (x) => (x < -4 ? 20 : 0) }, { sea, land: { size: 40, level: null, metre: 1, dug: 0, heightAt: () => 0, stands: (_x, z, room) => z > 5 - room } })
    h.run(40)
    const low = h.members.filter((m) => m.y < 10)
    expect(low.length).toBeGreaterThan(3)
    for (const m of low) { expect(m.x).toBeLessThanOrEqual(3); expect(m.z).toBeLessThanOrEqual(5.01) }
  })
  it('runs from what it fears, and is gone where it is taken away until the next start', () => {
    const h = herd({ kind: 'deer', count: 10, spread: 6 })
    h.run(1)
    const off = () => h.members.reduce((sum, m) => sum + Math.hypot(m.x, m.z), 0) / 10
    const before = off()
    h.flee(0, 0)
    h.run(4)
    expect(off()).toBeGreaterThan(before + 10)
    expect(h.remove(0, 0, 1e4)).toBe(10)
    h.run(0.1)
    expect(h.mesh.visible).toBe(false)
    h.reset()
    h.run(0.1)
    expect(h.members.some((m) => m.gone)).toBe(false)
  })
  it('stays where it stands when it is told to, and flies as a bird', () => {
    const still = herd({ kind: 'horse', count: 3, walks: false })
    still.run(0.1)
    const first = where(still)
    still.run(5)
    expect(where(still)).toEqual(first)
    const birds = herd({ kind: 'bird', count: 5, at: [3, 3] })
    birds.run(2)
    for (const m of birds.members) expect(m.y).toBeGreaterThan(8)
  })
  it('is as large as the scene says, and bears what a model writes', () => {
    const h = herd({ count: 1 }, { metre: 0.1 })
    h.run(0.1)
    expect((h.mesh as InstancedMesh).instanceMatrix.array[5]).toBeCloseTo(0.1, 1)
    for (const odd of [null, { kind: 'dragon', count: -3, at: 'here', path: [[1], 'x'], spread: NaN }, { kind: 'constructor', count: 1e9, ground: () => NaN }]) expect(() => herd(odd as unknown as LabLifeOptions).run(0.5)).not.toThrow()
  })
})

describe('the people of a city', () => {
  const plan = { half: 300, parts: [], water: [], green: [], roads: [{ width: 10, line: [-300, 0, 0, 0, 300, 0] }, { width: 12, line: [0, -300, 0, 300] }] }
  const dry = { waterAt: () => null, topAt: () => 0 }
  const harm = () => fieldOf({ scene: new Scene() } as unknown as LabStage)
  const people = () => folkOf(herdOf('person', 30, 1, 1), plan, () => { let k = 0; return () => ((k += 0.618034) % 1) })
  const here = (f: ReturnType<typeof people>) => f.herd.members.filter((m) => !m.gone)
  it('are on the pavements near what is looked at, and nowhere when that is far below', () => {
    const f = people()
    f.step(0.05, new Vector3(0, 20, 60), new Vector3(0, 0, 0), dry)
    expect(here(f).length).toBeGreaterThan(20)
    for (const m of here(f)) { expect(Math.min(Math.abs(Math.abs(m.z) - 5), Math.abs(Math.abs(m.x) - 6))).toBeLessThan(2.6); expect(Math.hypot(m.x, m.z)).toBeLessThan(420) }
    f.step(0.05, new Vector3(0, 900, 60), new Vector3(0, 0, 0), dry)
    expect(here(f)).toHaveLength(0)
  })
  it('are gone where it is hit, run near there, and come back with the next start', () => {
    const f = people()
    const [eye, aim] = [new Vector3(0, 20, 60), new Vector3()]
    const field = harm()
    const around = { ...dry, alarm: field.alarm }
    f.step(0.05, eye, aim, around)
    field.frighten(0, 0, 70)
    for (let i = 0; i < 20; i++) f.step(0.05, eye, aim, around)
    for (const m of here(f)) expect(Math.hypot(m.x, m.z)).toBeGreaterThan(59)
    field.clear()
    f.reset()
    f.step(0.05, eye, aim, dry)
    expect(here(f).some((m) => Math.hypot(m.x, m.z) < 60)).toBe(true)
  })
  it('are the same at each start', () => {
    const f = people()
    const begin = () => { f.step(0.05, new Vector3(0, 20, 60), new Vector3(), dry); return f.herd.members.map((m) => [m.x, m.z]) }
    const first = begin()
    begin()
    f.reset()
    expect(begin()).toEqual(first)
  })
  it('are swept away by deep water', () => {
    const f = people()
    f.step(0.05, new Vector3(0, 20, 60), new Vector3(), dry)
    const wet = { top: 2, land: 0, depth: 2, runX: 1, runZ: 0, flood: true }
    f.step(0.05, new Vector3(0, 20, 60), new Vector3(), { waterAt: () => wet, topAt: () => 0 })
    expect(here(f)).toHaveLength(0)
  })
  it('bear a city without streets', () => {
    const f = folkOf(herdOf('person', 3, 1, 1), { ...plan, roads: [] }, () => Math.random)
    expect(() => f.step(0.05, new Vector3(0, 5, 5), new Vector3(), dry)).not.toThrow()
  })
})

describe('those who go about among things', () => {
  const box = (scene: Scene, x: number, z: number, wide: number, deep: number, tall = 3) => {
    const mesh = new Mesh(new BoxGeometry(wide, tall, deep), new MeshStandardMaterial())
    mesh.position.set(x, tall / 2, z)
    scene.add(mesh)
    return { x, z, wide, deep }
  }
  type Wall = ReturnType<typeof box>
  /** How far into a wall one is, by the way they stand: from the boxes themselves, not by the engine's own answer. */
  const into = (m: { x: number; z: number }, w: Wall, room: number) => room - Math.hypot(Math.max(0, Math.abs(m.x - w.x) - w.wide / 2), Math.max(0, Math.abs(m.z - w.z) - w.deep / 2))
  const nearest = (all: readonly { x: number; z: number; gone: boolean }[]) => {
    let least = Infinity
    all.forEach((a, i) => all.forEach((b, j) => { if (j > i && !a.gone && !b.gone) least = Math.min(least, Math.hypot(a.x - b.x, a.z - b.z)) }))
    return least
  }
  it.each(['person', 'cow', 'dog', 'elephant'] as const)('%s goes through no house and no one else, and still goes about', (kind) => {
    const h = herd({ kind, count: 12, spread: 16 })
    const walls = [box(h.scene, 5, 5, 6, 4), box(h.scene, -6, 2, 1, 9), box(h.scene, 2, -7, 8, 1), box(h.scene, -3, -3, 0.4, 0.4)]
    const { boundingBox: b } = bodyOf(kind)
    const room = Math.max(b?.max.x ?? 0, 0.25)
    h.run(0.1)
    const first = where(h)
    for (let t = 0; t < 60; t++) {
      h.run(0.5)
      for (const m of h.members) for (const w of walls) if (!m.gone) expect(into(m, w, room)).toBeLessThan(0.02)
      expect(nearest(h.members)).toBeGreaterThan(room)
    }
    expect(h.members.filter((m, i) => Math.hypot(m.x - first[i]![0]!, m.z - first[i]![1]!) > 2).length).toBeGreaterThan(6)
  })
  it('finds the way round what stands across its path, and gets to the end of it', () => {
    const h = herd({ kind: 'person', count: 3, path: [[-15, 0], [15, 0]] })
    const wall = box(h.scene, 0, 0, 1, 8)
    const ends = [false, false]
    for (let t = 0; t < 160; t++) {
      h.run(0.5)
      for (const m of h.members) {
        expect(into(m, wall, 0.25)).toBeLessThan(0.02)
        if (m.x < -13) ends[0] = true
        if (m.x > 13) ends[1] = true
      }
    }
    expect(ends).toEqual([true, true])
  })
  it('walks neither into lava nor into a lake that is painted on the land', () => {
    const lava = (x: number, _z: number) => (x > 3 ? { top: 1, floor: 0, depth: 1, runX: 0, runZ: 0, heat: 1, dense: 2600 } : null)
    const h = herd({ kind: 'person', count: 12, spread: 12 }, { liquids: [lava], land: { size: 60, level: null, metre: 1, dug: 0, heightAt: () => 0, lake: (x) => x < -4 } })
    for (let t = 0; t < 40; t++) { h.run(0.5); for (const m of h.members) { expect(m.x).toBeLessThanOrEqual(3); expect(m.x).toBeGreaterThanOrEqual(-4) } }
  })
  it('walks up on what the page has laid down', () => {
    const h = herd({ kind: 'person', count: 6, spread: 5 })
    box(h.scene, 0, 0, 30, 30, 0.3)
    h.run(6)
    for (const m of h.members) expect(m.y).toBeCloseTo(0.3)
  })
  it('is thrown down by what the page drives into it, and gets up again', () => {
    const h = herd({ kind: 'person', count: 1, spread: 0.01, walks: false })
    const cart = new Mesh(new BoxGeometry(2, 1.6, 2), new MeshStandardMaterial())
    cart.position.set(-15, 0.8, 0)
    h.scene.add(cart)
    h.run(0.5)
    let down = 0
    for (let t = 0; t < 100; t++) { cart.position.x += 0.3; h.run(0.05); down = Math.max(down, h.members[0]!.down ?? 0) }
    expect(down).toBe(1)
    h.run(6)
    expect(h.members[0]!.down).toBe(0)
  })
  it('stands beside what is put on the place asked for, not in it', () => {
    const h = herd({ kind: 'horse', count: 3, at: [0, 0], spread: 2, walks: false })
    const house = box(h.scene, 0, 0, 5, 5)
    h.run(0.1)
    for (const m of h.members) { expect(m.gone).toBe(false); expect(into(m, house, 1)).toBeLessThan(0.02) }
    expect(nearest(h.members)).toBeGreaterThan(1)
  })
})
