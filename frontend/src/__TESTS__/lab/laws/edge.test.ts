import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { Mesh } from 'three'
import { named, sweepScene } from '../../helpers/labScenes'

type SweepScene = Parameters<typeof sweepScene>[0]

// The water is worked out in a square, and the land seldom ends with it. Whatever the two sizes are, nobody may see where the square ends: the owner did, as a wall
// of water with the dry beach behind it.

vi.setConfig({ testTimeout: 120_000 })
beforeAll(async () => {
  await import('../../../lab/effects')
  await import('../../../lab/city')
}, 60_000)

const SCENES: SweepScene[] = ['coast', 'great-island', 'archipelago', 'island'].flatMap((form, f) => [0.4, 0.62, 0.8].map((water, w) => (
  { form, seed: 11 + 7 * f + w, size: [1600, 500, 2400][(f + w) % 3]!, water, cells: 64, town: 0.1, width: 300, order: 'water first' as const })))

/** The worst step between the surface at the edge of the square and the first line beyond it, where either is seen over the land, in cells. */
function stepAt(made: ReturnType<typeof sweepScene>, size: number, cells: number) {
  const { scene, land, water } = made
  const inside = water.mesh as Mesh
  const outside = scene.children.find((o) => o !== inside && (o as Mesh).material === inside.material) as Mesh
  const [a, b] = [inside.geometry.attributes.position!, outside.geometry.attributes.position!]
  const cell = size / (cells - 1)
  const tops = new Map<string, number>()
  const key = (x: number, z: number) => `${Math.round((x + size / 2) / cell)} ${Math.round((z + size / 2) / cell)}`
  for (let i = 0; i < a.count; i++) if (Math.max(Math.abs(a.getX(i)), Math.abs(a.getZ(i))) > size / 2 - cell / 4) tops.set(key(a.getX(i), a.getZ(i)), a.getY(i))
  let worst = 0
  for (let v = 0; v < b.count; v++) {
    const [x, z] = [b.getX(v), b.getZ(v)]
    const off = Math.max(Math.abs(x), Math.abs(z)) - size / 2
    if (off < 0 || off > 1.5 * cell) continue
    const held = (u: number) => Math.max(-size / 2, Math.min(size / 2, u))
    const [ex, ez] = [held(x), held(z)]
    const top = tops.get(key(ex, ez))
    if (top === undefined) continue
    // Where the edge itself is dry and the water beyond it lies lower, it is a hillside that stands out of the flood, and no step.
    const bank = land.heightAt(ex, ez)
    if (top - bank < 0.02 * cell && b.getY(v) <= bank + 0.02 * cell) continue
    // Under the land on both sides nothing of it is seen.
    const seen = Math.max(top - land.heightAt(ex, ez), b.getY(v) - land.heightAt(x, z))
    if (seen > 0.02 * cell) worst = Math.max(worst, Math.min(seen, Math.abs(top - b.getY(v))) / cell)
  }
  return worst
}

describe('the edge of the water\'s square', () => {
  it.each(SCENES.map((s) => [named(s), s] as const))('is not seen as a flood goes over it: %s', (_name, scene) => {
    const made = sweepScene(scene)
    const size = scene.size * scene.water
    made.water.wave('left', scene.size * 0.012, size)
    let worst = 0
    for (let k = 0; k < 14; k++) {
      made.run(scene.size / 800, 1 / 20)
      worst = Math.max(worst, stepAt(made, size, scene.cells))
    }
    expect(worst).toBeLessThan(0.35)
  })
})
