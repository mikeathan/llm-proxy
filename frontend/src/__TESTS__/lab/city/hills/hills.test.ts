import RAPIER from '@dimforge/rapier3d-compat'
import { BoxGeometry, type BufferGeometry, type InstancedMesh, Mesh, type Object3D, Scene } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { decksOf } from '../../../../lab/city/hills/decks'
import { drape, drapeAreas } from '../../../../lab/city/hills/drape'
import { footOf } from '../../../../lab/city/hills/feet'
import { groundUnder } from '../../../../lab/city/hills/level'
import { ribbonsOf, solidsOf } from '../../../../lab/city/shapes'
import { streetsOf } from '../../../../lab/city/streets'
import { landOf as landOfScene } from '../../../../lab/land/land'
import { worldOf } from '../../../../lab/physics/world'
import type { LabStage, LabStep } from '../../../../types/lab'
import type { CityLand, CityPart, CityPlan } from '../../../../types/lab/city'
import type { LabNet } from '../../../../types/lab/hills'

vi.setConfig({ testTimeout: 30_000 })

const box = (x: number, z: number, w: number, d = w) => [x, z, x + w, z, x + w, z + d, x, z + d]
const house = (ring: number[], height = 8): CityPart => ({ rings: [ring], base: 0, height, color: -1 })
/** Heights of the map from a sum, 25 m apart out to 2 km. */
const landOf = (height: (x: number, z: number) => number): CityLand => {
  const [half, m, n] = [2000, 161, 80]
  const at = (i: number) => (i / (m - 1) - 0.5) * 2 * half
  return { half, n, kinds: new Uint8Array(n * n), m, rise: Float32Array.from({ length: m * m }, (_v, v) => height(at(v % m), at(Math.floor(v / m)))) }
}
/** A ground whose creases run every which way. */
const bumpy = (i: number, k: number) => 6 * Math.sin(i * 2.1 + k) + 5 * Math.cos(k * 1.7 - i)
const LINES = [-60, -40, -20, 0, 20, 40, 60]
const net: LabNet = {
  lines: LINES, cutAt: (i, k) => (i + k) % 2, y: bumpy, normal: (_i, _k, axis) => (axis === 1 ? 1 : 0),
  heightAt(x, z) {
    const [i, k] = [x, z].map((v) => Math.min(5, Math.max(0, Math.floor((v + 60) / 20)))) as [number, number]
    const [u, w] = [(x - LINES[i]!) / 20, (z - LINES[k]!) / 20]
    const [a, b, c, d] = [bumpy(i, k), bumpy(i + 1, k), bumpy(i, k + 1), bumpy(i + 1, k + 1)]
    if (this.cutAt(i, k)) return u + w <= 1 ? a + (b - a) * u + (c - a) * w : d + (c - d) * (1 - u) + (b - d) * (1 - w)
    return u >= w ? a + (b - a) * u + (d - b) * w : a + (d - c) * u + (c - a) * w
  },
}
/** The farthest that any place on the triangles is off from so much over the ground, and the area they cover. */
function over(g: BufferGeometry, much: number) {
  const [p, index] = [g.attributes.position!, g.index!]
  let [off, area] = [0, 0]
  for (let t = 0; t < index.count; t += 3) {
    const at = [0, 1, 2].map((k) => [p.getX(index.getX(t + k)), p.getY(index.getX(t + k)), p.getZ(index.getX(t + k))] as const)
    for (const [u, v] of [[0.1, 0.1], [0.33, 0.33], [0.8, 0.1], [0.1, 0.8]] as const) {
      const [x, y, z] = [0, 1, 2].map((c) => at[0]![c]! * (1 - u - v) + at[1]![c]! * u + at[2]![c]! * v) as [number, number, number]
      off = Math.max(off, Math.abs(y - net.heightAt(x, z) - much))
    }
    const up = (at[1]![2] - at[0]![2]) * (at[2]![0] - at[0]![0]) - (at[1]![0] - at[0]![0]) * (at[2]![2] - at[0]![2])
    // Each piece still faces up.
    expect(up).toBeGreaterThan(-1e-3)
    area += up / 2
  }
  return { off, area }
}

describe('what lies flat on a hill', () => {
  it('lies even with every triangle of the ground, and covers what it did', () => {
    const park = drapeAreas([[box(-50, -45, 90, 70), [-10, -10, -10, 5, 5, 5, 5, -10]]], 0.02, net, 0)
    const all = over(park, 0.02)
    expect(all.off).toBeLessThan(1e-4)
    expect(all.area).toBeCloseTo(90 * 70 - 15 * 15, 1)
    expect(over(drape(ribbonsOf([{ width: 7, line: [-55, -30, 10, 12, 50, -40] }], 0, 0.3), net, 0), 0.3).off).toBeLessThan(1e-4)
  })
  it('keeps what a street knows of itself at each place', () => {
    const street = drape(streetsOf([{ width: 8, line: [-50, 3, 50, 3] }], 0.3), net, 0)
    const [p, lane] = [street.attributes.position!, street.attributes.lane!]
    for (let i = 0; i < p.count; i++) expect(Math.abs(lane.getX(i))).toBeCloseTo(Math.abs(p.getZ(i) - 3), 3)
  })
})

describe('the ground of a real city', () => {
  // A valley along z, whose river is 30 m wide and lies askew on the heights of the map.
  const valley = landOf((x) => Math.abs(x - 11) * 0.2)
  const river = [[[-4, -900, 26, -900, 26, 900, -4, 900]]]
  const at = groundUnder(valley, 750, river, 10)
  it('has its water level from bank to bank, and its hills as they are', () => {
    for (let z = -700; z <= 700; z += 70) expect(Math.abs(at(-4, z) - at(26, z))).toBeLessThan(0.01)
    expect(at(-4, 0)).toBeLessThan(2.5)
    expect(at(400, 30)).toBeCloseTo(389 * 0.2, 1)
  })
  it('takes its streets over the water from bank to bank, in one piece also where the map has two', () => {
    const plan = { water: river, roads: [{ width: 8, line: [-200, 0, 11, 0] }, { width: 8, line: [200, 0, 11, 0] }, { width: 8, line: [-200, 300, -100, 300] }] }
    const decks = decksOf(plan, at)
    const [a, b] = [at(-13, 0), at(35, 0)]
    expect(decks.at(11, 0)).toBeGreaterThan(Math.min(a, b) - 0.6)
    expect(decks.at(11, 0)).toBeGreaterThan(at(11, 0) + 1)
    expect(decks.at(-150, 300)).toBe(-Infinity)
    expect(decks.at(11, 40)).toBe(-Infinity)
    expect(decks.shape(at)!.attributes.position!.count).toBeGreaterThan(0)
    expect(decksOf({ water: [], roads: plan.roads }, at).shape(at)).toBeNull()
  })
})

describe('a house on a slope', () => {
  const stands = (slope: number, height = 8) => footOf(solidsOf([house(box(0, 0, 10), height)])[0]!, (x) => x * slope)
  it('is dug in no deeper than a part of its height, and its walls reach the ground on the low side', () => {
    expect(stands(0)).toEqual({ lift: 0, skirt: expect.closeTo(0.6, 5) })
    expect(stands(0.1).lift).toBeCloseTo(0)
    const steep = stands(0.8)
    expect(8 - steep.lift).toBeLessThanOrEqual(8 * 0.3 + 1e-6)
    expect(steep.lift - steep.skirt).toBeLessThan(0)
  })
})

describe('fx.city in a place with hills', () => {
  let fx: { city: (stage: object, options?: object) => any }
  beforeAll(async () => {
    Object.assign(globalThis, { fx: { land: { of: landOfScene } } })
    await import('../../../../lab/city')
    fx = (globalThis as unknown as { fx: typeof fx }).fx
  })
  const slope = (x: number, z: number) => 0.1 * x + 0.05 * z
  const plan: CityPlan = { half: 750, parts: [house(box(300, 0, 20), 30), house(box(-300, 0, 20), 30)], roads: [{ width: 10, line: [-400, 50, 400, 50] }], water: [], green: [[box(0, 100, 200)]], land: landOf(slope) }
  function made(given: CityPlan) {
    Object.assign(globalThis, { labCity: given })
    const steps: LabStep[] = []
    const stage = { scene: new Scene(), sun: null, onFrame: (s: LabStep) => steps.push(s) }
    return { city: fx.city(stage, { seed: 7, place: 'Bath', size: 150, traffic: 1 }), stage, run: (s: number) => { for (let t = 0; t < s; t += 0.05) for (const step of steps) step(0.05, t) } }
  }
  const instances = (root: Object3D) => { const all: InstancedMesh[] = []; root.traverse((o) => { if ((o as InstancedMesh).isInstancedMesh && (o as Mesh).visible) all.push(o as InstancedMesh) }); return all }

  it('stands its houses, streets and cars on them', () => {
    const { city, run } = made(plan)
    expect(city.groundAt(30, 10)).toBeCloseTo(slope(300, 100) / 10, 2)
    expect(city.heightAt(31, 1)).toBeGreaterThan(5)
    expect(city.buildings.map((b: { y: number }) => Math.round(b.y))).toEqual([3, -3])
    const { from, to } = city.street(0)
    for (const [x, y, z] of [from, to]) expect(y).toBeCloseTo(slope(x * 10, z * 10) / 10, 2)
    run(1)
    const cars = instances(city.group).find((o) => o.count > 2 && o.count < 60)!
    for (let i = 0; i < cars.count; i++) {
      const e = cars.instanceMatrix.array.slice(i * 16, i * 16 + 16)
      expect(e[13]! - slope(e[12]!, e[14]!)).toBeCloseTo(0.2, 1)
      // Its nose points up the hill as its street does.
      expect(Math.abs(e[1]!)).toBeCloseTo(0.0995, 1)
    }
  })
  it('lets what falls come to rest on the slope, and not on a level floor of the page', async () => {
    const { stage, run, city } = made(plan)
    const engine = RAPIER.init().then(() => RAPIER)
    const world = worldOf(engine, stage as unknown as LabStage)
    world.floor(0)
    await engine
    await null
    const crate = (x: number, z: number) => { const m = new Mesh(new BoxGeometry(0.4, 0.4, 0.4)); m.position.set(x, city.groundAt(x, z) + 1, z); stage.scene.add(m); world.add(m, { material: 'wood', grip: 2 }); return m }
    const [high, low] = [crate(20, -20), crate(-20, -20)]
    run(6)
    for (const m of [high, low]) expect(m.position.y - city.groundAt(m.position.x, m.position.z)).toBeCloseTo(0.2, 1)
    expect(low.position.y).toBeLessThan(-2)
  })
  it('holes them with a crater, and puts them back', () => {
    const { city } = made(plan)
    expect(city.crater(0, 0, 4)).toBe(true)
    expect(city.groundAt(0, 0)).toBeLessThan(-1)
    city.reset()
    expect(city.groundAt(0, 0)).toBeCloseTo(0, 2)
  })
  it('stays level where the map came without heights', () => {
    const { city } = made({ ...plan, land: { ...plan.land!, rise: null } })
    expect(city.groundAt(30, 10)).toBe(0)
    expect(city.buildings.every((b: { y: number }) => b.y === 0)).toBe(true)
  })
})
