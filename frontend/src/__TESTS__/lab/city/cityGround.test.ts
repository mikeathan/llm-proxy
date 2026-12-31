import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, Mesh, Scene } from 'three'
import { beforeAll, describe, expect, it } from 'vitest'
import { groundOf } from '../../../lab/city/ground'
import { worldOf } from '../../../lab/physics/world'
import type { LabPuff, LabStage, LabStep } from '../../../types/lab'

describe('the ground of a city', () => {
  it('is burnt where it is hit and stays so, less the farther off, until it is put back', () => {
    const soil = groundOf(750)
    soil.burn(100, 0, 200, (x, z) => 1 - Math.hypot(x - 100, z) / 200)
    expect(soil.burntAt(100, 0)).toBeGreaterThan(0.9)
    expect(soil.burntAt(200, 0)).toBeGreaterThan(0.3)
    expect(soil.burntAt(200, 0)).toBeLessThan(0.7)
    expect(soil.burntAt(-300, 0)).toBe(0)
    soil.burn(100, 0, 200, () => 0.1)
    expect(soil.burntAt(100, 0)).toBeGreaterThan(0.9)
    soil.reset()
    expect(soil.burntAt(100, 0)).toBe(0)
  })
  it('keeps the whole built town buried under a blast far wider than it', () => {
    const soil = groundOf(750)
    soil.burn(0, 0, 40_000, () => 0.8)
    expect(soil.burntAt(1200, 0)).toBeCloseTo(0.8, 1)
  })
  it('has craters that are holes with a rim, and level ground beyond', () => {
    const soil = groundOf(750)
    expect(soil.dig(0, 0, 100, 30)).toBe(true)
    expect(soil.heightAt(0, 0)).toBeLessThan(-22)
    expect(soil.heightAt(105, 0)).toBeGreaterThan(2)
    expect(soil.heightAt(300, 0)).toBe(0)
    for (let i = 1; i < 8; i++) soil.dig(i * 10, 0, 5, 2)
    expect(soil.dig(0, 0, 5, 2)).toBe(false)
    soil.reset()
    expect([soil.dug, soil.group.children.length]).toEqual([0, 0])
  })
})

describe('fx.city after something hit it', () => {
  let fx: { city: (stage: object, options?: object) => any; particles?: unknown }
  const puffs: LabPuff[] = []
  beforeAll(async () => {
    Object.assign(globalThis, { fx: { particles: () => ({ emit: (p: LabPuff) => puffs.push(p), clear: () => { puffs.length = 0 } }) } })
    await import('../../../lab/city')
    fx = (globalThis as unknown as { fx: typeof fx }).fx
  })
  function town(more: object = {}) {
    const steps: LabStep[] = []
    const stage = { scene: new Scene(), sun: null, onFrame: (s: LabStep) => steps.push(s) }
    const city = fx.city(stage, { style: 'old', size: 150, traffic: 0.3, seed: 17, ...more })
    return { city, stage, run: (seconds: number) => { for (let t = 0; t < seconds; t += 0.05) for (const s of steps) s(0.05, t) } }
  }

  it('is not harmed by a hit without a place or a size', () => {
    const { city } = town()
    expect([city.hit(NaN, 0, 20), city.hit(0, 0), city.hit(0, 0, 20, NaN)]).toEqual([[], [], []])
    expect(city.buildings.every((b: { harm: number }) => b.harm === 0)).toBe(true)
  })
  it('leaves stumps of the houses that were hit hardest, and says once that they have come down', () => {
    const { city, stage, run } = town()
    const { changed } = stage.scene.userData.city
    changed.clear()
    const hit = city.hit(0, 0, 20, 3)
    expect(hit.length).toBeGreaterThan(20)
    run(0.5)
    expect(changed.size).toBe(0)
    run(3)
    expect(changed.size).toBe(hit.length)
    for (const b of hit) expect(b.stands / city.metre).toBeGreaterThanOrEqual(Math.min(1.4, (0.03 * b.height) / city.metre))
  })
  it('has nothing standing in a crater, and all of it again after a reset', () => {
    const { city, run } = town()
    expect(city.crater(0, 0, 12)).toBe(true)
    run(1)
    const inside = city.buildings.filter((b: { x: number; z: number }) => Math.hypot(b.x, b.z) < 12)
    expect(inside.length).toBeGreaterThan(3)
    expect(inside.every((b: { stands: number }) => b.stands === 0)).toBe(true)
    expect(city.heightAt(0, 0)).toBeLessThan(-2)
    city.reset()
    expect(inside.every((b: { stands: number; height: number }) => b.stands === b.height)).toBe(true)
    expect(town({ ground: false }).city.crater(0, 0, 12)).toBe(false)
    expect(city.crater(0, 0, NaN)).toBe(false)
  })
  it('brought down by a profile of force, stands higher the farther off, with some shells left in the worst of it and stones over the footprints', () => {
    const { city, run } = town()
    city.hit(0, 0, 75, (d: number) => Math.max(0, 1.2 - d / 75))
    run(8)
    const left = (from: number, to: number) => { const some = city.buildings.filter((b: { x: number; z: number }) => { const d = Math.hypot(b.x, b.z); return d >= from && d < to }); return some.reduce((n: number, b: { stands: number; height: number }) => n + b.stands / b.height, 0) / some.length }
    expect(left(0, 20)).toBeLessThan(left(30, 45))
    expect(left(30, 45)).toBeLessThan(left(55, 75))
    const inner = city.buildings.filter((b: { x: number; z: number }) => Math.hypot(b.x, b.z) < 25)
    const shells = inner.filter((b: { stands: number; height: number }) => b.stands > b.height * 0.45).length
    expect(shells).toBeGreaterThan(0)
    expect(shells).toBeLessThan(inner.length * 0.3)
  })
  it('is harmed beyond its square as well, without telling the page of houses it was not given', () => {
    const { city, run } = town()
    const far = () => { let n = 0; for (let x = 76; x < 100; x++) for (let z = -60; z < 60; z += 2) if (city.heightAt(x, z) * 10 > 5) n++; return n }
    const before = far()
    const hit = city.hit(0, 0, 200, 9)
    run(5)
    expect(before).toBeGreaterThan(20)
    expect(far()).toBeLessThan(before / 3)
    expect(hit.length).toBe(city.buildings.length)
    city.reset()
    expect(far()).toBe(before)
  })
  it('has houses that burn for as long as they are told to', () => {
    const { city, run } = town()
    puffs.length = 0
    city.burn(city.hit(0, 0, 20, 1), 5)
    run(3)
    expect(puffs.length).toBeGreaterThan(50)
    run(6)
    puffs.length = 0
    run(1)
    expect(puffs).toHaveLength(0)
    city.burn('nothing')
    city.burn([null, {}])
  })
  it('lets things fall into a crater, also with a floor of the page at the same height', async () => {
    const { city, stage, run } = town()
    const engine = RAPIER.init().then(() => RAPIER)
    const world = worldOf(engine, stage as unknown as LabStage)
    world.floor(0)
    await engine
    await null
    const drop = (x: number) => { const m = new Mesh(new BoxGeometry(0.4, 0.4, 0.4)); m.position.set(x, 3, 0); return world.add(m, { material: 'stone', breaks: false }) }
    run(0.1)
    city.crater(0, 0, 15)
    const [deep, flat] = [drop(0), drop(74)]
    run(4)
    expect(deep.position.y).toBeLessThan(-2)
    expect(flat.position.y).toBeGreaterThan(0)
    world.reset()
    city.reset()
    const again = drop(0)
    run(4)
    expect(again.position.y).toBeGreaterThan(-0.1)
  }, 30_000) // eight simulated seconds: 1 s on a developer machine, 4 to 6 s on a CI runner, where the default is 5
})
