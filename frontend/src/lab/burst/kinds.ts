import type { LabBurstKind } from '../../types/lab/burst'

/** What a kind of burst is made of, for one of power 1. Shares are of the height it reaches. */
interface BurstKind {
  /** Seconds in which most of it comes out. */
  lasts: number
  spread: number
  /** Solid pieces, how long they glow, and their colour once they are cold. */
  clots: number
  cools: number
  rock: string
  /** Puffs of burning gas, of what billows up after it, and of drops, and how far the second gets. */
  flames: number
  billows: number
  drops: number
  reach: number
  colors: readonly string[]
  opacity: number
  life: number
  /** Whether it goes on smoking a little between two bursts. */
  smoulders: boolean
  /** How far what billows is broken into drops (particles.ts). */
  speckle?: number
}
export const BURSTS: Record<LabBurstKind, BurstKind> = {
  lava: { lasts: 0.9, spread: 0.36, clots: 420, cools: 7, rock: '#2f2927', flames: 60, billows: 210, drops: 0, reach: 1, colors: ['#857c73', '#a0968b', '#bab0a4'], opacity: 0.8, life: 14, smoulders: true },
  fire: { lasts: 0.3, spread: 0.8, clots: 90, cools: 2.5, rock: '#26221f', flames: 110, billows: 100, drops: 0, reach: 0.75, colors: ['#544e49', '#696159', '#81786e'], opacity: 0.85, life: 6, smoulders: false },
  water: { lasts: 2.4, spread: 0.07, clots: 0, cools: 0, rock: '#ffffff', flames: 0, billows: 70, drops: 900, reach: 0.75, colors: ['#eef3f5', '#dfe7ea'], opacity: 0.4, life: 5, smoulders: true, speckle: 0.65 },
  earth: { lasts: 0.35, spread: 0.55, clots: 260, cools: 0, rock: '#54432f', flames: 0, billows: 120, drops: 0, reach: 0.6, colors: ['#a8957a', '#978468', '#b9a88d'], opacity: 0.6, life: 6, smoulders: false },
}
