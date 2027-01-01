import { beforeAll, describe, expect, it, vi } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
import { land } from '../../../lab/land/land'
import type { LabStage, LabWaterOptions } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

type Water = (stage: LabStage, options?: LabWaterOptions) => Record<string, any>
let water: Water
beforeAll(async () => {
  await import('../../../lab/effects')
  water = (globalThis as unknown as { fx: { water: Water } }).fx.water
})

/** A beach: deep to the left, dry land to the right of x = 0, in metres. */
const beach = (x: number) => x / 10
/** Places on the sand, above the water at rest, where someone would sit or walk. */
const SAND = [2, 5, 10, 20].flatMap((x) => [-20, 0, 20].map((z) => [x, z] as const))

function shore() {
  const { stage, run } = labStage()
  stage.scene.userData.metre = 1
  const sea = water(stage, { size: 100, cells: 100, level: 0, ground: beach })
  let most = 0
  const watch = (seconds: number) => {
    for (let t = 0; t < seconds; t += 0.5) {
      run(0.5, 1 / 30)
      most += SAND.filter(([x, z]) => fieldOf(stage).alarm(x, z)).length
    }
    return most
  }
  return { sea, watch }
}

describe('water and the people on a beach', () => {
  it('leaves them be beside a river that runs', () => {
    const { stage, run } = labStage()
    const made = land(stage, vi.fn(), { seed: 5, size: 120, form: 'river', level: 0 })
    water(stage, { size: 120, cells: 48, level: made.level ?? 0, ground: made.heightAt })
    let most = 0
    for (let t = 0; t < 30; t += 1) {
      run(1)
      for (let x = -50; x <= 50; x += 20) for (let z = -50; z <= 50; z += 20) if (made.heightAt(x, z) > 2 && fieldOf(stage).alarm(x, z)) most++
    }
    expect(most).toBe(0)
  }, 120000)
  it('leaves them be by water at rest', () => {
    expect(shore().watch(10)).toBe(0)
  }, 60000)
  it('leaves them be in ordinary surf', () => {
    const s = shore()
    // A tenth of the square: a wave that breaks and runs back.
    for (let i = 0; i < 3; i++) {
      s.sea.wave('left', 1, 10)
      s.watch(10)
    }
    expect(s.watch(5)).toBe(0)
  }, 120000)
  it('sends them off when a great wave comes in', () => {
    const s = shore()
    s.sea.wave('left', 5, 30)
    expect(s.watch(20)).toBeGreaterThan(0)
  }, 120000)
})
