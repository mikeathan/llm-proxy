import type { LabClimate, LabLandColors, LabPlant } from '../../types/lab/land'

// What a climate looks like: the colours of its ground, how much of it is bare, and what grows there. A page may give colours of its own.

interface Climate extends Required<LabLandColors> {
  /** 0 to 1: how much of the level ground is bare soil. */
  bare: number
  /** Snow lies from this height, in sizes of the scene; none where it is far off. */
  snowline: number
  plants: readonly (readonly [LabPlant, number])[]
  /** The colours of the leaves, and of the woods seen from far off. */
  leaves: readonly string[]
  needles?: readonly string[]
  grows: number
  /** 0 to 1: how much grass stands up, and how many old craters there are. */
  tufts?: number
  pits?: number
  /** How high dunes stand where a page gave no height, in sizes; their sand is rippled by the wind. */
  dunes?: number
  tuft: string
  /** 0 to 1: how much of a whole form's land is under jungle, on slopes too steep for other woods. */
  lush?: number
  /** Houses here have flat roofs. */
  flatRoofs?: boolean
  /** What its houses are painted, where not as anywhere. */
  walls?: readonly string[]
  /** How wide its conifers are against the usual: a cypress is a column. */
  slim?: number
  /** 0 to 1: how parched its fields and gardens are. */
  dry?: number
  /** Its sky, where the page made none. */
  sky: { top: string; horizon: string; sunColor: string; clouds: number; stars: number }
}

const DAY = { top: '#2a68b8', horizon: '#bcd6e8', sunColor: '#fff2d8', clouds: 0.4, stars: 0 }
export const NEVER = 99
const MEADOW: Climate = {
  grass: '#5f7440', grass2: '#83875a', soil: '#7d6646', rock: '#7e7a72', sand: '#cdb88a', snow: '#eef2f6', bare: 0.22, snowline: 0.62,
  plants: [['broadleaf', 0.68], ['conifer', 0.32]], leaves: ['#4f6638', '#62784a', '#445a35', '#72814d'], needles: ['#33493a', '#3f5742', '#4a5f46'], grows: 1, tuft: '#87965c', sky: DAY,
}

export const CLIMATES: Record<LabClimate, Climate> = {
  meadow: MEADOW,
  autumn: { ...MEADOW, grass: '#7a7547', grass2: '#998756', bare: 0.3, leaves: ['#a4683a', '#b58a48', '#834631', '#797548', '#bd9c58'], tuft: '#a99a55' },
  // Dry summers: pale grass between stones, grey-green olives and dark slim cypresses.
  mediterranean: { ...MEADOW, grass: '#8f8a5a', grass2: '#a89a6a', soil: '#a07c56', rock: '#9a9080', sand: '#d8c6a0', bare: 0.4, snowline: 0.8, plants: [['broadleaf', 0.62], ['conifer', 0.38]], leaves: ['#6b7650', '#7c8560', '#5c6a45', '#838a68'], needles: ['#35472f', '#405338', '#3b4c35'], grows: 0.5, tufts: 0.7, tuft: '#b3a66c', walls: ['#e2d6bd', '#d6bf96', '#dfc8a0', '#cc9d78', '#e8e1d0'], slim: 0.36, dry: 0.7, sky: { ...DAY, clouds: 0.15 } },
  // The north: dark firs, few birches, and heath between them.
  boreal: { ...MEADOW, grass: '#5d6a45', grass2: '#7d7a58', soil: '#6b5a48', rock: '#77787a', bare: 0.25, snowline: 0.45, plants: [['conifer', 0.8], ['broadleaf', 0.2]], leaves: ['#66784a', '#75854f', '#586c42'], needles: ['#2c4134', '#37503f', '#42584a'], grows: 1.2, walls: ['#84392c', '#cdb877', '#dfdacd', '#7f909a', '#9a4a38'], tuft: '#8b8a60' },
  tropical: { ...MEADOW, grass: '#55763f', grass2: '#7f8f50', soil: '#8a6a44', sand: '#e6d3a3', lush: 1, bare: 0.18, snowline: NEVER, plants: [['palm', 0.62], ['broadleaf', 0.38]], leaves: ['#557c42', '#6b8c4e', '#456a3a'], tuft: '#7a985a' },
  savanna: { ...MEADOW, grass: '#b09a55', grass2: '#8f8a48', soil: '#a5713f', rock: '#94826c', bare: 0.42, snowline: NEVER, plants: [['acacia', 0.85], ['dead', 0.15]], leaves: ['#74803a', '#87893f', '#61702f'], grows: 0.35, dry: 0.75, tuft: '#c2ab60' },
  desert: { ...MEADOW, grass: '#ccad80', grass2: '#bd9870', soil: '#b5824e', rock: '#a9754c', sand: '#dcbd86', bare: 0.35, dunes: 0.032, snowline: NEVER, plants: [['cactus', 0.8], ['dead', 0.2]], leaves: ['#5f7a45', '#6f8450'], grows: 0.12, flatRoofs: true, dry: 1, tuft: '#a89a5c', sky: { ...DAY, horizon: '#e3d6bd', clouds: 0.12 } },
  snow: { ...MEADOW, grass: '#e6ebf1', grass2: '#d3dce6', soil: '#a9a8a6', rock: '#73757a', bare: 0.08, snowline: 0.02, plants: [['conifer', 0.92], ['dead', 0.08]], leaves: ['#3b5746', '#4d6a58', '#5f7a6c'], needles: ['#3b5246', '#4a6256', '#5b7066'], tuft: '#b8b48f', tufts: 0.25, sky: { ...DAY, top: '#5a86b4', horizon: '#dbe6ee', clouds: 0.5 } },
  volcanic: { ...MEADOW, grass: '#3c3835', grass2: '#4d4641', soil: '#5a4235', rock: '#302d2c', sand: '#3a3634', bare: 0.4, snowline: NEVER, plants: [['dead', 1]], leaves: ['#4c443c'], grows: 0.1, tuft: '#6c6a45', sky: { ...DAY, top: '#6b6f78', horizon: '#c9b5a2', clouds: 0.6 } },
  moon: { ...MEADOW, grass: '#8c8a86', grass2: '#6f6d6a', soil: '#5d5b58', rock: '#7c7a77', sand: '#8c8a86', bare: 0.4, snowline: NEVER, plants: [], leaves: ['#777777'], grows: 0, pits: 1, tuft: '#777777', sky: { top: '#000000', horizon: '#050506', sunColor: '#ffffff', clouds: 0, stars: 1 } },
  mars: { ...MEADOW, grass: '#b0623a', grass2: '#94502f', soil: '#7d4128', rock: '#87513a', sand: '#c07a4d', bare: 0.4, snowline: NEVER, plants: [], leaves: ['#884422'], grows: 0, pits: 0.5, tuft: '#884422', sky: { top: '#a5714e', horizon: '#dcae88', sunColor: '#ffe9d0', clouds: 0.08, stars: 0 } },
}
export const climateOf = (name: unknown): LabClimate => (typeof name === 'string' && Object.keys(CLIMATES).includes(name) ? (name as LabClimate) : 'meadow')
