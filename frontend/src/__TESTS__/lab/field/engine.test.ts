import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Group, Mesh, MeshStandardMaterial } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
import { land } from '../../../lab/land/land'
import { life } from '../../../lab/life/life'
import { worldOf } from '../../../lab/physics/world'
import type { LabCause } from '../../../types/lab/field'
import type { LabWaterForce } from '../../../types/lab'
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
  const ground = land(stage, vi.fn(), { seed: 5, size: 400, treeHeight: 14, level: null, clear: (x, z) => Math.hypot(x, z) < 90 })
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
  const world = worldOf(engine, stage, {}, undefined, { reportError: vi.fn() })
  await engine
  await null
  const crate = new Mesh(new BoxGeometry(1, 1, 1), new MeshStandardMaterial())
  crate.position.set(6, ground.heightAt(6, 110) + 0.5, 110)
  stage.scene.add(crate)
  world.add(crate, { material: 'wood' })
  run(1)
  return { stage, run, town, page, folk, crate, field: fieldOf(stage) }
}
const harmed = (town: Record<string, any>) => town.buildings.filter((b: { harm: number }) => b.harm > 0).length
const spread = (folk: { members: { x: number; z: number }[] }) => folk.members.map((m) => Math.hypot(m.x, m.z - 100))

describe('one scene with every kind of thing', () => {
  it('a blast reaches the city, the page house, what lies loose and the people', async () => {
    const s = await everything()
    const at = s.crate.position.clone()
    const blast: LabCause = { id: s.field.next(), x: 0, z: 90, radius: 120, force: (far) => (far > 120 ? 0 : 1 - far / 240), wave: true }
    s.field.strike(blast)
    s.run(3)
    expect(harmed(s.town)).toBeGreaterThan(0)
    expect(s.page.visible).toBe(false)
    // Wood so near a blast may be in pieces rather than elsewhere.
    expect(!s.crate.visible || !s.crate.parent || s.crate.position.distanceTo(at) > 0.5).toBe(true)
    // Within reach of so hard a blast nobody is left standing.
    expect(s.folk.members.every((m) => m.gone)).toBe(true)
  }, 60000)
  it('fire catches what stands where it is lit, and the people leave it', async () => {
    const s = await everything()
    s.field.ignite(0, 110)
    s.run(8)
    expect(s.field.burning()).toBe(true)
    expect(s.field.fire(0, 110, 4)).toBeTruthy()
    expect(Math.min(...s.folk.members.map((m) => Math.hypot(m.x, m.z - 110)))).toBeGreaterThan(8)
  }, 60000)
  it('a flood wears down the city and the page house', async () => {
    const s = await everything()
    const force: LabWaterForce = () => ({ much: 9, runX: 3, runZ: 0 })
    for (let t = 0; t < 20; t++) { s.field.flood(force, 0.4); s.run(0.4) }
    expect(harmed(s.town)).toBeGreaterThan(0)
    expect(s.page.visible).toBe(false)
    s.field.dry()
    expect(s.page.visible).toBe(true)
  }, 60000)
  it('a quake is felt by the people and shifts what lies loose', async () => {
    const s = await everything()
    const at = s.crate.position.clone()
    for (let t = 0; t < 60; t++) { s.field.shake(1, 1 / 60); s.run(1 / 60) }
    expect(s.field.shaking()).toBe(true)
    s.run(0.2)
    expect(s.crate.position.distanceTo(at)).toBeGreaterThan(0.05)
    expect(Math.max(...spread(s.folk))).toBeGreaterThan(3.5)
  }, 60000)
})
