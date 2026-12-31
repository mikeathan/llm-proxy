import { Vector3 } from 'three'
import type { LabPoint } from '../types/lab/physics'

/** A place or a direction, given as three numbers or as a vector: a page mixes the two. What is no number is 0. */
export const vec = (v: LabPoint | undefined, into = new Vector3()) => (!v ? into.set(0, 0, 0) : 'x' in v ? into.copy(v) : into.set(Number(v[0]) || 0, Number(v[1]) || 0, Number(v[2]) || 0))
