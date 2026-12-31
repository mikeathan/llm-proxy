import { beforeAll, describe, expect, it, vi } from 'vitest'
import { land } from '../../../lab/land/land'
import type { LabLandForm } from '../../../types/lab/land'
import type { LabStage, LabWaterOptions } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

type Water = (stage: LabStage, options?: LabWaterOptions) => Record<string, any>
let water: Water
beforeAll(async () => {
  await import('../../../lab/effects')
  water = (globalThis as unknown as { fx: { water: Water } }).fx.water
})

function wetRuns(form: LabLandForm) {
  const { stage, run, shares } = labStage()
  shares.setting = { light: 'studio', plain: true }
  const made = land(stage, vi.fn(), { seed: 5, size: 120, form, level: 0 })
  const sea = water(stage, { size: 120, cells: 48, level: made.level ?? 0, ground: made.heightAt })
  run(3)
  const runs = sea.mesh.geometry.attributes.runs.array as Float32Array
  const deep = sea.mesh.geometry.attributes.deepness.array as Float32Array
  const at: { x: number; z: number }[] = []
  for (let i = 0; i < deep.length; i++) if (deep[i]! > 0.3) at.push({ x: runs[2 * i]!, z: runs[2 * i + 1]! })
  return { shares, at, mean: (axis: 'x' | 'z') => at.reduce((s, r) => s + r[axis], 0) / at.length }
}

describe('a river', () => {
  it('runs from -x to +x along its course, in water that otherwise lies still', () => {
    const { at, mean } = wetRuns('river')
    expect(at.length).toBeGreaterThan(20)
    expect(mean('x')).toBeGreaterThan(0.5)
    expect(at.every((r) => r.x > 0)).toBe(true)
  })
  it('is no lake: a lake lies still', () => {
    const { mean } = wetRuns('lake')
    expect(Math.abs(mean('x'))).toBeLessThan(0.05)
  })
})
