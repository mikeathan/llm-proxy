import { airless } from '../field/air'
import { isSmall } from '../small'
import { DUST_S } from './collapse'
import type { LabPuff, LabSceneShares, LabStage } from '../../types/lab'

// The dust of a house that falls: it rolls out from the foot of its walls and hangs a while. Without air there is none to hang.

/** At most so many puffs at once, over the whole city; fewer on a phone, for they lie over one another and each is drawn over all of the picture it covers. */
const MOST = { full: 900, few: 360 }
/** So long each hangs, in seconds. */
const HANGS_S = 3.5
/** Water this deep round a house, in metres, takes its dust. */
const WET = 0.3
/** One that stands for the dust of many houses is this much larger at most. */
const LARGEST = 1.9

interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud

export function cityDust(stage: LabStage, metre: number, city: { x: number; y: number; z: number }) {
  const particles = (globalThis as { fx?: { particles?: Particles } }).fx?.particles
  const most = isSmall() ? MOST.few : MOST.full
  const cloud = particles ? particles(stage, { kind: 'smoke', max: most }) : null
  return {
    /** So many houses that fall at once have a puff each time they raise one. */
    crowd: (most * DUST_S) / HANGS_S,
    /** A puff at the foot of a house, so far through its fall (0 to 1), for so many houses. `foot` is how high it stands over the rest. */
    at(b: { index: number; x: number; z: number; width: number; depth: number }, t: number, many = 1, foot = 0) {
      const shares = stage.scene.userData as LabSceneShares
      if (airless(shares) || (shares.water?.(city.x + b.x, city.z + b.z)?.depth ?? 0) > WET * metre) return
      const wide = Math.max(b.width, b.depth)
      const turn = (b.index * 2.4 + t * 17) % (Math.PI * 2)
      const [dx, dz] = [Math.cos(turn), Math.sin(turn)]
      cloud?.emit({
        position: [city.x + b.x + dx * wide * 0.5, city.y + foot + 1.5 * metre, city.z + b.z + dz * wide * 0.5],
        velocity: [dx * wide * 0.5, wide * 0.12 + metre, dz * wide * 0.5],
        count: 1, spread: wide * 0.3, size: wide * (0.35 + 0.35 * t) * Math.min(LARGEST, Math.sqrt(many)), grow: 2.2, life: HANGS_S, color: '#9b9084', opacity: 0.45,
      })
    },
    reset() { cloud?.clear() },
  }
}
