import type { Vector3 } from 'three'

export interface LabMeteor { diameter?: number; speed?: number; angle?: number; kind?: 'stone' | 'iron' | 'ice' }
/** What a blast reaches, in metres from where it strikes. `crater` is its radius, 0 where nothing is dug. */
export interface LabBlastSize {
  kilotons: number
  hiroshimas: number
  crater: number
  fireball: number
  blocks: number
  flattened: number
  windows: number
  fire: number
  airburst: boolean
}
export interface LabStrikeOptions {
  at?: [number, number, number] | Vector3
  meteor?: LabMeteor
  /** A name of fx.bombs. */
  bomb?: string
  kilotons?: number
  /** Whether a bomb goes off high in the air, which reaches farther and digs nothing, or on the ground. A named one goes off as it did, any other on the ground. */
  burst?: 'air' | 'ground'
  /** False: the camera stays where the page has it. */
  camera?: boolean
}
export interface LabStrike {
  go(given?: LabStrikeOptions): void
  /** Sets what the next one is, and gives back what it reaches. */
  set(given: LabStrikeOptions): LabBlastSize
  reset(): void
  readonly size: LabBlastSize
  /** What it reaches, in words. */
  readonly words: string
  readonly going: boolean
}
