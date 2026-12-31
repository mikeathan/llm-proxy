import type { LabSteered } from '../../types/lab/life'

// How one who goes about finds the way round what stands or comes in it. Everyone tries the same side first, so that two who meet pass each other, and keeps
// to the side they chose for a while: who tries both by turns stays before the wall.

/** So far off the way one would go, in radians, one looks for a free one, the least first. */
const TRIES = [0, 0.35, 0.7, 1.05, 1.4, 1.75, 2.2, 2.7]
/** So long one keeps to a side, in seconds. */
export const KEEPS_S = 2.5

export const steered = (): LabSteered => ({ side: 1, keeps: 0 })

/** The way to go, in radians, for one who would go the way `want`: the nearest to it that is free as far as one looks; null where there is none.
 *  `clear` says whether one could stand at a place; `step` is how far apart it is asked. */
export function wayRound(one: LabSteered, x: number, z: number, want: number, ahead: number, step: number, clear: (x: number, z: number) => boolean): number | null {
  const free = (way: number) => {
    for (let far = step; far < ahead + step; far += step) {
      const at = Math.min(far, ahead)
      if (!clear(x + Math.cos(way) * at, z - Math.sin(way) * at)) return false
    }
    return true
  }
  if (free(want)) return want
  for (const side of one.keeps > 0 ? [one.side] : [1, -1]) for (const off of TRIES) {
    if (off && free(want - side * off)) {
      Object.assign(one, { side, keeps: KEEPS_S })
      return want - side * off
    }
  }
  one.keeps = 0
  return null
}
