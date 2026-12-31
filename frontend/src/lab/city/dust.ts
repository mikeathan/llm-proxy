import { airless } from '../field/air'
import type { LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import type { LabCityBuilding } from '../../types/lab/city'

// The dust of a house that falls: it rolls out from the foot of its walls and hangs a while. Without air there is none to hang.

/** At most so many puffs at once, over the whole city. */
const MOST = 900

interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud

export function cityDust(stage: LabStage, metre: number, city: { x: number; y: number; z: number }) {
  const particles = (globalThis as { fx?: { particles?: Particles } }).fx?.particles
  const cloud = particles ? particles(stage, { kind: 'smoke', max: MOST }) : null
  return {
    /** A puff at the foot of a house, so far through its fall (0 to 1). */
    at(b: LabCityBuilding, t: number) {
      if (airless(stage.scene.userData as LabSceneShares)) return
      const wide = Math.max(b.width, b.depth)
      const turn = (b.index * 2.4 + t * 17) % (Math.PI * 2)
      const [dx, dz] = [Math.cos(turn), Math.sin(turn)]
      cloud?.emit({
        position: [city.x + b.x + dx * wide * 0.5, city.y + 1.5 * metre, city.z + b.z + dz * wide * 0.5],
        velocity: [dx * wide * 0.5, wide * 0.12 + metre, dz * wide * 0.5],
        count: 1, spread: wide * 0.3, size: wide * (0.35 + 0.35 * t), grow: 2.2, life: 3.5, color: '#9b9084', opacity: 0.45,
      })
    },
    reset() { cloud?.clear() },
  }
}
