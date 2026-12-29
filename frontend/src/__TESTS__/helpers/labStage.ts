import { PerspectiveCamera, Scene, Vector3 } from 'three'
import type { LabSceneShares, LabStage, LabStep } from '../../types/lab'

/**
 * A stage as far as a part of the Lab's library asks of one, whose time the test moves. `more` adds to it, or replaces what it has.
 * `run` moves time on by so many seconds, in steps of `dt`.
 */
export function labStage(more: object = {}) {
  const steps: LabStep[] = []
  const stage = {
    scene: new Scene(), camera: new PerspectiveCamera(), sun: null, controls: { target: new Vector3() },
    onFrame: (step: LabStep) => { steps.push(step) },
    ...more,
  } as unknown as LabStage
  let time = 0
  const run = (seconds: number, dt = 1 / 60) => {
    for (let t = 0; t < seconds - 1e-9; t += dt) {
      time += dt
      for (const step of steps) step(dt, time)
    }
  }
  return { stage, steps, run, scene: stage.scene, shares: stage.scene.userData as LabSceneShares }
}
