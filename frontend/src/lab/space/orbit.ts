import { Vector3 } from 'three'
import type { LabWay as Way } from '../../types/lab/space'

// The way of one body round another by Kepler's laws: an oval with the other body in one of its ends, gone along faster the nearer it is.

const TRIES = 6
const MOST_OVAL = 0.9

const rounded = (oval: number) => Math.max(0, Math.min(MOST_OVAL, oval))
const spot = ({ distance, oval, slope }: Way, angle: number, into: Vector3) => {
  const e = rounded(oval)
  const lean = (slope * Math.PI) / 180
  const across = Math.sin(angle) * distance * Math.sqrt(1 - e * e)
  return into.set((Math.cos(angle) - e) * distance, across * Math.sin(lean), -across * Math.cos(lean))
}

/** Where it is after this share of its year, from the end of its way that is nearest; against the clock, seen from the north (+y). */
export function placeOn(way: Way, share: number, into = new Vector3()): Vector3 {
  const e = rounded(way.oval)
  const mean = (share - Math.floor(share)) * 2 * Math.PI
  let angle = e > 0.6 ? Math.PI : mean
  for (let i = 0; i < TRIES; i++) angle -= (angle - e * Math.sin(angle) - mean) / (1 - e * Math.cos(angle))
  return spot(way, angle, into)
}

const POINTS = 256
/** The whole way, as points of a closed line. */
export const pathOf = (way: Way): Vector3[] => Array.from({ length: POINTS }, (_v, i) => spot(way, (i / POINTS) * 2 * Math.PI, new Vector3()))
