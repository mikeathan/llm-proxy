import { particles } from '../looks/particles'
import { isSmall } from '../small'
import { boreAt } from './bore'
import type { LabStage } from '../../types/lab'

// The spray and mist of water that breaks: the front of a tsunami, the rush below a dam, surf on a shore (ADR-0210). The surface alone is a smooth sheet with
// white painted on it; what says that it moves with force is what is thrown off it.

/** How white it is being churned, how many films deep and how fast (as a share of the speed of its own waves) water has to be to throw anything. */
const [WHITE, DEEP, FAST] = [0.3, 4, 0.12]
/** The share of the squares that is looked at in a second, so that a finer grid and slower pictures throw as much, and the most puffs a second. */
const [LOOKS, MOST] = [4, 1100]
/** However long a picture took, no more than this share of them is looked at for it. */
const MOST_LOOKS = 0.25
const PUFFS = 2600
/** What a flood throws up is as brown as it is. */
const MUDDY = '#a89a84'

interface Flowing { n: number; cell: number; film: number; rest: Float32Array; foam: Float32Array; depth: Float32Array; runs: Float32Array; gravity: number; drowned?: (i: number) => number }
/** How much of a cell is flood and not sea, 0 to 1: all land, and the bed of a river that it has gone over. */
const floodAt = ({ rest, drowned }: Flowing, i: number) => (rest[i]! > 0 ? (drowned?.(i) ?? 0) : 1)

/** How hard the water breaks at a cell, 0 to 1; 0 where it throws nothing. Over land only the front of a flood does: thrown up wherever it ran hard, the spray lay on a flooded
 * town as a bank of cotton. */
export function breakingAt(water: Flowing, i: number): number {
  const { film, foam, depth, runs, gravity } = water
  if (foam[i]! < WHITE || depth[i]! < DEEP * film) return 0
  const speed = Math.hypot(runs[2 * i]!, runs[2 * i + 1]!) / Math.sqrt(gravity * depth[i]!)
  if (speed < FAST) return 0
  const hard = Math.min(1, ((foam[i]! - WHITE) / 0.4) * (speed / (FAST * 4)) + 0.15)
  const flood = floodAt(water, i)
  return flood > 0 ? hard * (1 - flood + flood * boreAt(water, i)) : hard
}

/** How far from the middle of its cell a puff begins, in cells: thinning out to the middle of the next one, where that one's own take over. Strewn evenly over one cell alone, the spray lay
 * on a wide sea as white squares. */
const strewn = () => Math.random() - Math.random()

export function frontSpray(stage: LabStage) {
  const share = isSmall() ? 0.5 : 1
  let puffs: ReturnType<typeof particles> | null = null
  let owed = 0
  return {
    step(dt: number, water: Flowing & { tops: Float32Array; size: number }) {
      const { n, cell, size, depth, runs, tops, gravity } = water
      owed = Math.min(owed + MOST * share * dt, MOST * share * 0.2)
      for (let k = 0; k < Math.min(MOST_LOOKS, LOOKS * dt) * share * depth.length && owed >= 1; k++) {
        const i = Math.floor(Math.random() * depth.length)
        const hard = breakingAt(water, i)
        if (!hard || Math.random() > hard) continue
        owed--
        // As high as a fall of this water's own depth would throw it, and not far beyond a cell.
        const up = Math.sqrt(2 * gravity * Math.min(depth[i]!, cell * 2.5) * (0.2 + hard * Math.random()))
        puffs ??= particles(stage, { kind: 'spray', max: Math.round(PUFFS * share), gravity: () => gravity })
        const mist = Math.random() < 0.3
        puffs.emit({
          position: [(i % n) * cell - size / 2 + strewn() * cell, tops[i]!, Math.floor(i / n) * cell - size / 2 + strewn() * cell],
          velocity: [runs[2 * i]! * 0.8, mist ? up * 0.35 : up, runs[2 * i + 1]! * 0.8],
          scatter: up * 0.3, size: cell * (mist ? 0.45 : 0.18), grow: mist ? 2 : 1.2, life: mist ? 1.6 : 1, opacity: mist ? 0.2 : 0.65, ...(floodAt(water, i) < 0.5 ? {} : { color: MUDDY }),
        })
      }
    },
    reset() { owed = 0; puffs?.clear() },
  }
}
