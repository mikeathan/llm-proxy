import { land as makeLand } from '../../lab/land/land'
import type { LabWaterOptions } from '../../types/lab'
import { labStage } from './labStage'

/** One scene of the sweep: what a page may ask for, and in which order it may ask. */
interface SweepScene { form: string; seed: number; size: number; /** The water's square, in sizes of the land. */ water: number; cells: number; /** The town's side, in shares of the land, and its width in metres. */ town: number; width: number; order: 'water first' | 'town first' }

interface Fx { water: (stage: unknown, options: LabWaterOptions) => Record<string, any>; city: (stage: unknown, options: object) => Record<string, any> }

/** Builds a scene as a page would, through the library's own calls: a land by its form, a water over it and a town in the middle. `effects` and `city` are loaded by the test. */
export function sweepScene(scene: SweepScene) {
  const { fx } = globalThis as unknown as { fx: Fx }
  Object.assign(globalThis, { labCity: undefined })
  const lab = labStage()
  const land = makeLand(lab.stage, () => {}, { form: scene.form, size: scene.size, seed: scene.seed, trees: 0, rocks: 0, villages: 0 } as never)
  const level = land.level ?? 0
  const pour = () => fx.water(lab.stage, { size: scene.size * scene.water, cells: scene.cells, level, ground: land.heightAt })
  const build = () => fx.city(lab.stage, { size: scene.size * scene.town, width: scene.width, style: 'old', seed: 7, ground: false, traffic: 0, people: 0 })
  let [water, city] = [null, null] as [ReturnType<typeof pour> | null, ReturnType<typeof build> | null]
  if (scene.order === 'water first') { water = pour(); city = build() } else { city = build(); water = pour() }
  return { ...lab, land, level, water: water!, city: city! }
}

export const named = (scene: SweepScene) => Object.values(scene).join(' ')
