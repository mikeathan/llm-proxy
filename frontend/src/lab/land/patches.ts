import { noise } from '../looks/noise'
import type { LabLandPatch } from '../../types/lab/land'

/** How far a patch reaches so far round: its edge is ragged, and a round one looked planted with a compass. */
export function patchRadius({ x, z, radius }: LabLandPatch, turn: number, seed: number): number {
  return radius * (1 + noise(Math.cos(turn) * 1.7 + x * 0.13, seed * 0.29, Math.sin(turn) * 1.7 + z * 0.13, 3) * 0.6)
}
