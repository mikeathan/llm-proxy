import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Group, Mesh, MeshStandardMaterial } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
import { land } from '../../../lab/land/land'
import { life } from '../../../lab/life/life'
import { weather } from '../../../lab/sky/weather'
import { worldOf } from '../../../lab/physics/world'
import { labStage } from '../../helpers/labStage'

// The same laws in any scene (ADR-0215): at another scale, away from the middle, with parts of the scene missing, after a restart, and one cause after another.

let engine: Promise<typeof RAPIER>
let city: (stage: object, options?: object) => Record<string, any>
beforeAll(async () => {
  engine = RAPIER.init().then(() => RAPIER)
  Object.assign(globalThis, { fx: {} })
  await import('../../../lab/city')
  city = (globalThis as unknown as { fx: { city: typeof city } }).fx.city
  await engine
})

type Parts = { land?: boolean; town?: boolean; loose?: boolean }

/** A page house, people and, as asked, land, a city and a loose crate, all `m` units to the metre. */
async function scene(m: number, parts: Parts) {
  const again: (() => void)[] = []
  const { stage, run } = labStage({ onRestart: (back: () => void) => { again.push(back) } })
  Object.assign(stage.scene.userData, { metre: m })
  const ground = parts.land ? land(stage, vi.fn(), { seed: 5, size: 400 * m, treeHeight: 14 * m, clear: (x, z) => Math.hypot(x, z) < 90 * m }) : null
  const heightAt = ground?.heightAt ?? (() => 0)
  const town = parts.town ? city(stage, { seed: 7, size: 150 * m, width: 150, ground: false }) : null
  const page = new Group()
  for (const [w, h, d, y] of [[6, 3, 4, 1.5], [6, 0.2, 2.5, 3.2], [6, 0.2, 2.5, 3.4], [0.5, 2, 0.5, 4]] as const) {
    const part = new Mesh(new BoxGeometry(w * m, h * m, d * m), new MeshStandardMaterial())
    part.position.set(0, y * m, 0)
    page.add(part)
  }
  page.position.set(0, heightAt(0, 110 * m), 110 * m)
  stage.scene.add(page)
  const folk = life(stage, { seed: 3, kind: 'person', count: 4, at: [0, 100 * m], spread: 3 * m, ground: heightAt })
  let crate: Mesh | null = null
  let world: ReturnType<typeof worldOf> | null = null
  if (parts.loose) {
    world = worldOf(engine, stage, {}, undefined, { reportError: vi.fn() })
    await engine
    await null
    crate = new Mesh(new BoxGeometry(m, m, m), new MeshStandardMaterial())
    crate.position.set(6 * m, heightAt(6 * m, 110 * m) + 0.5 * m, 110 * m)
    stage.scene.add(crate)
    world.add(crate, { material: 'wood' })
  }
  run(1)
  // As a page's own onRestart does: what the library keeps by itself, and each thing the page made.
  const restart = () => { for (const back of again) back(); town?.reset(); ground?.reset(); folk.reset(); world?.reset() }
  return { stage, run, restart, town, page, folk, crate, m, field: fieldOf(stage) }
}
type Scene = Awaited<ReturnType<typeof scene>>

const blast = (s: Scene) => { s.field.strike({ id: s.field.next(), x: 0, z: 45 * s.m, radius: 140 * s.m, force: (far) => (far > 140 * s.m ? 0 : 1 - far / (280 * s.m)), wave: true }); s.run(3) }
const flood = (s: Scene) => { for (let t = 0; t < 20; t++) { s.field.flood(() => ({ much: 9, runX: 3 * s.m, runZ: 0 }), 0.4); s.run(0.4) } }
const quake = (s: Scene) => { for (let t = 0; t < 300; t++) { s.field.shake(3, 1 / 60); s.run(1 / 60) } }
const fire = (s: Scene) => { s.field.ignite(0, 110 * s.m); s.run(40) }

const harmed = (s: Scene) => (s.town?.buildings.filter((b: { harm: number }) => b.harm > 0).length ?? 0)
/** What is as it was before anything happened. */
const state = (s: Scene) => ({ 'city houses harmed': harmed(s), 'page house stands': s.page.visible, 'people left': s.folk.members.filter((p) => !p.gone).length, 'crate shown': s.crate?.visible ?? true })

describe.each([0.1, 1, 8])('at %f units to the metre', (m) => {
  it.each([['a blast', blast], ['a flood', flood], ['a quake', quake], ['a fire', fire]] as const)('%s brings down the page house, and a restart puts all back', async (_name, cause) => {
    const s = await scene(m, { land: true, town: true, loose: true })
    const [before, at] = [state(s), s.crate!.position.clone()]
    cause(s)
    expect(s.page.visible).toBe(false)
    s.restart()
    s.run(1)
    expect(state(s)).toEqual(before)
    expect(s.crate!.position.distanceTo(at) / m).toBeLessThan(1)
    expect(s.field.alarm(0, 100 * m)).toBeNull()
  }, 60000)
})

describe.each([['no city', { land: true, loose: true }], ['no land', { town: true, loose: true }], ['no world', { land: true, town: true }], ['only a world', { loose: true }]] as [string, Parts][])('with %s', (_name, parts) => {
  it.each([['a blast', blast], ['a flood', flood], ['a quake', quake], ['a fire', fire]] as const)('%s still brings down the page house', async (_cause, cause) => {
    const s = await scene(1, parts)
    cause(s)
    expect(s.page.visible).toBe(false)
  }, 60000)
})

describe('one cause after another', () => {
  it.each([['fire then flood', fire, flood], ['flood then blast', flood, blast], ['quake then fire', quake, fire], ['blast then quake', blast, quake]] as const)('%s', async (_name, first, then) => {
    const s = await scene(1, { land: true, town: true, loose: true })
    first(s)
    const was = harmed(s)
    then(s)
    // What happened to a thing stays: nothing is made whole by what comes after.
    expect(harmed(s)).toBeGreaterThanOrEqual(was)
    expect(s.page.visible).toBe(false)
    s.restart()
    s.run(1)
    expect([harmed(s), s.page.visible]).toEqual([0, true])
  }, 60000)
})

describe('rebuilt while the flood still runs', () => {
  it('a city is flooded again', async () => {
    const s = await scene(1, { town: true })
    flood(s)
    const was = harmed(s)
    expect(was).toBeGreaterThan(0)
    s.town!.reset()
    flood(s)
    expect(harmed(s)).toBe(was)
  }, 60000)
})

/** As much of a renderer as the weather asks of one. */
const rendered = () => ({ getDrawingBufferSize: (v: { set: (x: number, y: number) => unknown }) => v.set(800, 600), render: vi.fn(), shadowMap: { autoUpdate: true }, toneMapping: 0, getRenderTarget: () => null, setRenderTarget: vi.fn(), clear: vi.fn() })

describe('a bolt of lightning', () => {
  it('takes nothing the size of a stove or a ring of stones for a house', async () => {
    const s = await scene(1, {})
    const stove = new Group()
    for (let i = 0; i < 5; i++) {
      const stone = new Mesh(new BoxGeometry(0.4, 0.4, 0.4), new MeshStandardMaterial())
      stone.position.set(Math.cos(i * 1.26), 0.2, Math.sin(i * 1.26))
      stove.add(stone)
    }
    stove.position.set(3, 0, 110)
    s.stage.scene.add(stove)
    Object.assign(s.stage, { renderer: rendered() })
    weather(s.stage).strike([0, 0, 110])
    s.run(40)
    expect(stove.visible).toBe(true)
  }, 60000)

  it('sets alight a house the page built, in a scene with nothing but the weather', async () => {
    const s = await scene(1, {})
    Object.assign(s.stage, { renderer: rendered() })
    weather(s.stage).strike([0, 0, 110])
    s.run(40)
    expect(s.page.visible).toBe(false)
  }, 60000)
})
