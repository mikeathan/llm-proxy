import { beforeAll, describe, expect, it } from 'vitest'
import { fieldOf } from '../../../lab/field/field'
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
      run(0.5)
      most += SAND.filter(([x, z]) => fieldOf(stage).alarm(x, z)).length
    }
    return most
  }
  return { sea, watch }
}

describe('water and the people on a beach', () => {
  it('leaves them be in ordinary surf', () => {
    expect(shore().watch(30)).toBe(0)
  }, 60000)
  it('sends them off when a great wave comes in', () => {
    const s = shore()
    s.sea.wave('left', 5, 30)
    expect(s.watch(20)).toBeGreaterThan(0)
  }, 60000)
})
