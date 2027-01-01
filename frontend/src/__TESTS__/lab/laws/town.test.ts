import type { Mesh } from 'three'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import { named, sweepScene } from '../../helpers/labScenes'

type SweepScene = Parameters<typeof sweepScene>[0]

// The laws of the engine (docs/PLANS/cross-cutting/lab-one-engine.md) over many scenes made up from what a page may ask for, and not over the one scene somebody
// happened to look at. A fault that is reported becomes a law here, or another thing that varies, before it is mended. A failing case names its scene.

vi.setConfig({ testTimeout: 120_000 })
beforeAll(async () => {
  await import('../../../lab/effects')
  await import('../../../lab/city')
}, 60_000)

const FORMS = ['coast', 'island', 'great-island', 'archipelago', 'atoll', 'valley', 'river', 'lake']
/** Every form with several seeds; the other choices take turns, so that each value of each meets every form. */
const SCENES: SweepScene[] = FORMS.flatMap((form, f) => [1, 2, 3, 4].map((seed) => {
  const k = f + seed
  return { form, seed: seed * 37 + f, size: [400, 1600, 900][k % 3]!, water: [0.6, 1, 1.3][(k + 1) % 3]!, cells: 48, town: [0.1, 0.2, 0.3][(k + 2) % 3]!, width: [300, 585, 1000][k % 3]!, order: 'water first' as const }
}))

const laid = (scene: SweepScene) => {
  const { city, land, level, water } = sweepScene(scene)
  const wet = city.buildings.filter((b: { x: number; z: number }) => water.depthAt(b.x, b.z) > 0.02 * city.metre && land.heightAt(b.x, b.z) <= level).length
  const off = city.buildings.reduce((most: number, b: { x: number; z: number }) => Math.max(most, Math.abs(land.heightAt(b.x, b.z) - city.group.position.y)), 0) / city.metre
  // What of its paved ground is seen where no land bears it, in points of its grid.
  let hangs = 0
  city.group.traverse((o: Mesh) => {
    const [at, colour] = [o.geometry?.attributes.position, o.geometry?.attributes.color]
    if (!at || colour?.itemSize !== 4) return
    for (let v = 0; v < at.count; v++) {
      if (colour.getW(v) > 0 && Math.abs(land.heightAt(at.getX(v) * city.metre, at.getZ(v) * city.metre) - city.group.position.y) > city.metre) hangs++
    }
  })
  return { hangs, houses: city.buildings.length as number, wet, off, lift: city.group.position.y as number, rest: (x: number, z: number) => water.depthAt(x, z) as number, half: city.size / 2 }
}

describe('a town in any scene', () => {
  it.each(SCENES.map((s) => [named(s), s] as const))('stands on dry ground of its own height: %s', (_name, scene) => {
    const town = laid(scene)
    expect(town.houses).toBeGreaterThan(20)
    expect(town.wet).toBe(0)
    expect(town.hangs).toBe(0)
    expect(town.off).toBeLessThanOrEqual(1)
  })
  it.each(SCENES.filter((_s, i) => i % 3 === 0).map((s) => [named(s), s] as const))('is the same whether it or the water was made first: %s', (_name, scene) => {
    const [a, b] = [laid(scene), laid({ ...scene, order: 'town first' })]
    expect(b.houses).toBe(a.houses)
    expect(b.lift).toBeCloseTo(a.lift, 5)
    for (let x = -1; x <= 1; x += 0.25) for (let z = -1; z <= 1; z += 0.25) expect(b.rest(x * a.half, z * a.half)).toBeCloseTo(a.rest(x * a.half, z * a.half), 4)
  })
})
