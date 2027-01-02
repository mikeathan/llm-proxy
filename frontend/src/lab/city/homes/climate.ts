import type { CityGrowing, CitySolid } from '../../../types/lab/city'
import type { LabClimate, LabPlant } from '../../../types/lab/land'
import { CLIMATES } from '../../land/climates'
import { chance } from '../shapes'

// What a city has of its climate (ADR-0231): the walls and roofs of its houses, and what grows in its streets and parks. A temperate one is as it always was.
// What the map says of a house, its colour or its form, stays.

interface Homes { walls: readonly number[]; roofs?: readonly number[]; flat?: boolean }
const WHITEWASHED: Homes = { walls: [0xefece4, 0xeae5d9, 0xe6dec9, 0xf1efe9, 0xddd0b2], flat: true }
const HOMES: Partial<Record<LabClimate, Homes>> = {
  mediterranean: { walls: [0xe2d6bd, 0xd6bf96, 0xdfc8a0, 0xcc9d78, 0xd4ae86, 0xe8e1d0], roofs: [0xa9634a, 0xa05b41, 0xb0704f, 0x965640, 0xae7c5d] },
  desert: { walls: [0xd5bd97, 0xc8ac85, 0xdccaa8, 0xbb9b75, 0xd0b28a], flat: true },
  tropical: { walls: [0xe0d9c6, 0xd5c89f, 0xa2b6ac, 0xd2a688, 0xddd2b2, 0xbcc1ba], roofs: [0x8d4a38, 0x6f7479, 0x9a8f82, 0x7c4b3a] },
  savanna: { walls: [0xd9c8a6, 0xc9a77c, 0xddd3bd, 0xb98a62, 0xcbb692], roofs: [0x8a4f38, 0x7e766c, 0x9a6a4c] },
  boreal: { walls: [0x84392c, 0xcdb877, 0xdfdacd, 0x7f909a, 0xbfa062, 0x9a4a38], roofs: [0x45474b, 0x5b3a31, 0x55595e, 0x3d4043] },
}
/** Higher than this, in metres, is no house of its country but a block like those of any city. */
const HOUSE = 30
/** Its own number of the chance, apart from that of its roof and what stands there. */
const OWN = 17

/** Gives the houses whose colour nobody knows that of their country, and the roofs that are usual there. */
export function dressedFor(solids: CitySolid[], climate: LabClimate, flat = false): CitySolid[] {
  const homes = flat && climate === 'mediterranean' ? WHITEWASHED : HOMES[climate]
  if (!homes) return solids
  const one = (list: readonly number[], s: CitySolid, k: number) => list[Math.floor(chance(s.x, s.z, k) * list.length) % list.length]!
  return solids.map((s) => (s.height > HOUSE ? s : {
    ...s,
    parts: s.parts.map((p) => ({ ...p, color: p.color >= 0 ? p.color : one(homes.walls, s, OWN), ...(homes.roofs ? { roof: one(homes.roofs, s, OWN + 1) } : {}), ...(homes.flat ? { pitched: false } : {}) })),
  }))
}

/** What is not planted in a town, and what stands there instead: nobody lines a street with cactus or dead wood. */
const INSTEAD: Partial<Record<LabPlant, LabPlant>> = { cactus: 'palm', dead: 'broadleaf' }
export function growingIn(climate: LabClimate, usual: readonly string[]): readonly CityGrowing[] {
  if (climate === 'meadow') return [['broadleaf', 1, usual]]
  const { plants, leaves, needles } = CLIMATES[climate]
  return plants.map(([kind, share]) => [INSTEAD[kind] ?? kind, share, kind === 'conifer' ? needles ?? leaves : leaves] as const)
}
