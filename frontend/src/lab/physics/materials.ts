import type { LabMaterial, LabPlace, LabStuff as Stuff } from '../../types/lab/physics'

// What things are made of and where they are, in real numbers (ADR-0193): a model names a material and a place, and writes none of these.

const stuff = (dense: number, grip: number, bounce: number, breaks = Infinity, into: Stuff['into'] = 'chunks', burns = 0, catches = 1): Stuff => ({ dense, grip, bounce, breaks, into, burns, catches })

export const STUFF: Readonly<Record<LabMaterial, Stuff>> = {
  wood: stuff(600, 0.5, 0.2, 14, 'splinters', 16, 1.2),
  stone: stuff(2500, 0.7, 0.1, 16),
  brick: stuff(1900, 0.7, 0.1, 10),
  concrete: stuff(2400, 0.7, 0.05, 13),
  metal: stuff(7800, 0.4, 0.2),
  glass: stuff(2500, 0.3, 0.1, 4, 'shards'),
  ice: stuff(917, 0.05, 0.1, 6, 'shards'),
  rubber: stuff(1100, 0.9, 0.75, Infinity, 'chunks', 25, 2.5),
  plastic: stuff(950, 0.35, 0.35, Infinity, 'chunks', 14, 1.6),
  foam: stuff(50, 0.6, 0.3, Infinity, 'chunks', 6, 0.6),
  paper: stuff(700, 0.5, 0.05, Infinity, 'chunks', 4, 0.3),
  snow: stuff(300, 0.4, 0, 3),
  earth: stuff(1600, 0.8, 0, 7),
  cloth: stuff(300, 0.6, 0, Infinity, 'chunks', 6, 0.4),
  jelly: stuff(1000, 0.5, 0.1),
}
/** What a fixed thing is when nobody says: it never breaks and never burns. */
export const GROUND = stuff(2500, 0.8, 0.1)
export const WATER_DENSE = 1000

export const PLACES: Readonly<Record<LabPlace, { gravity: number; air: number; water?: boolean }>> = {
  earth: { gravity: 9.8, air: 1.2 },
  moon: { gravity: 1.62, air: 0 },
  mars: { gravity: 3.72, air: 0.02 },
  space: { gravity: 0, air: 0 },
  underwater: { gravity: 9.8, air: WATER_DENSE, water: true },
}

/** A chance that is the same each time, so that a thing breaks alike after Start again. */
export function chanceOf(seed: number): () => number {
  let a = seed * 0x9e3779b1
  return () => {
    a = (a + 0x6d2b79f5) | 0
    let t = Math.imul(a ^ (a >>> 15), 1 | a)
    t = (t + Math.imul(t ^ (t >>> 7), 61 | t)) ^ t
    return ((t ^ (t >>> 14)) >>> 0) / 4294967296
  }
}
