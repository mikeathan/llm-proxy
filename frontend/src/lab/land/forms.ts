import { noise } from '../looks/noise'
import type { LabAround, LabLandForm, LabLandShape, LabLandShaping } from '../../types/lab/land'
import { smooth } from './relief'

// Whole shapes of land by name (ADR-0208): fx.land(stage, { form: 'island' }). A page that had to work out its own island made a smooth disc with a bump on it.
// Each is worked out in shares of the side of the square, and fills most of it: a coast that wanders, with bays and headlands, beaches and cliffs, ridges and
// valleys inland, and small islands off it. The level of the sea is 0 here.

export const FORMS = ['island', 'great-island', 'volcano', 'archipelago', 'atoll', 'coast', 'mountains', 'valley', 'hills', 'lake', 'river'] as const

/** How high the summit is, in sizes, when the page does not say. */
const PEAK: Record<LabLandForm, number> = { island: 0.13, 'great-island': 0.12, volcano: 0.22, archipelago: 0.1, atoll: 0.018, coast: 0.13, mountains: 0.3, valley: 0.2, hills: 0.07, lake: 0.1, river: 0.09 }
/** How deep the sea floor lies away from a coast, and over how far it gets there. */
const DEEP = 0.07
const DROPS = 0.16
/** A shelf that a scene asks for (ADR-0225) is no wider than this. From its end the floor goes down to the deep over this share of its width, and that of an island ends so far before the edge of its square. */
const WIDEST = 0.3
const FALLS = 0.5
const MARGIN = [0.01, 0.06] as const
/** How high the sand lies, and how far in it reaches. */
const SAND = 0.008
const BEACH = 0.016
/** Behind the sand the land rises at once above where sand lies (soil.ts). */
const BANK = 0.022
/** A cliff is this high and no wider than this. */
const CLIFF = 0.03
const WALL = 0.012
/** The crater of a volcano: its radius and depth. */
const MOUTH = 0.05
const HOLLOW = 0.045

/** Where the small islands lie: how far round, how far out and how wide; so many of them stand as are asked for. */
const ISLETS = [[0.7, 0.43, 0.03], [2.6, 0.44, 0.025], [4.4, 0.41, 0.04], [1.6, 0.43, 0.02], [3.5, 0.42, 0.028], [5.4, 0.44, 0.022], [0.0, 0.42, 0.024], [5.9, 0.43, 0.018]] as const
const OWN_ISLETS = 3
/** Land that lies this high, in sizes, is dry and grown. */
const BASE = 0.015
/** Mountains have snow from this share of their summit. */
const SNOWY = 0.6
const CLUSTER = [[-0.1, 0.02, 0.2, 1], [0.26, -0.2, 0.12, 0.7], [0.24, 0.24, 0.1, 0.55], [-0.3, -0.29, 0.08, 0.4], [-0.33, 0.3, 0.07, 0.35], [0.4, 0.04, 0.05, 0.25]] as const
/** Islands on the horizon, beyond the square and its water: how far round, how far out, how wide and how high. */
const FAR = [[3.9, 2.3, 0.55, 0.2], [5.3, 3.4, 0.8, 0.26], [1.2, 2.9, 0.45, 0.14]] as const

const wander = (u: number, v: number, seed: number, scale: number) => noise(u * scale + seed * 1.31, seed * 0.77, v * scale - seed * 0.53, 4)
/** How far from nought, with no sharp turn there: weather wears a crest round, and one like a knife's edge falls between the points of the ground. */
const rounded = (v: number) => Math.sqrt(v * v + WORN * WORN) - WORN
const WORN = 0.12
/** 1 along the crest of a ridge, 0 in the valleys beside it. */
const ridge = (u: number, v: number, seed: number) => (1 - Math.min(1, rounded(wander(u, v, seed + 11, 5.5) * 1.8))) ** 2

/** What a shape is multiplied by: 1 is its own. */
interface Shaped { rough: number; cliffs: number; beach: number; islets: number; shelf: Shelf | null }
/** In sizes. `endless` is that of a coast, which goes on beyond its square. */
interface Shelf { width: number; depth: number; endless: boolean }

const part = (v: number | undefined) => (typeof v === 'number' && Number.isFinite(v) ? Math.max(0, Math.min(1, v)) : 0.5)
const above = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? v : 0)
function shelfOf(shelf: LabLandShaping['shelf'], size: number, endless: boolean): Shelf | null {
  const [width, depth] = [above(shelf?.width) / size, above(shelf?.depth) / size]
  return width > 0 && depth > 0 ? { width: Math.min(WIDEST, width), depth, endless } : null
}
function shapedBy({ rough, cliffs, beach, islets, shelf }: LabLandShaping, size: number, endless: boolean): Shaped {
  const count = typeof islets === 'number' && Number.isFinite(islets) ? Math.round(Math.max(0, Math.min(ISLETS.length, islets))) : OWN_ISLETS
  return { rough: 0.2 + 1.6 * part(rough), cliffs: 2 * part(cliffs), beach: 0.2 + 1.6 * part(beach), islets: count, shelf: shelfOf(shelf, size, endless) }
}

/** How far inland a place lies of a coast that wanders round a middle: below 0 out at sea. A rougher one is drawn in, to stay in its square. */
function inland(u: number, v: number, radius: number, seed: number, rough = 1) {
  const way = Math.atan2(v, u)
  const bays = noise(Math.cos(way) * 1.6 + seed, Math.sin(way) * 1.6, seed * 0.37, 3) * 0.34 * rough
  return (radius / (1 + Math.max(0, rough - 1) * 0.3)) * (1 + bays) + wander(u, v, seed + 3, 7) * radius * 0.2 * rough - Math.hypot(u, v)
}

/** Where a coast has its cliffs: 1 there, 0 at a beach. */
const steepAt = (u: number, v: number, seed: number) => smooth(0.08, 0.28, wander(u, v, seed + 5, 3.2))

/** The floor of the sea so far `out` from the shore, with the shelf that was asked for: wide off the beaches, and next to nothing under the cliffs. */
function floorAt(u: number, v: number, out: number, seed: number, by: Shaped) {
  const own = -DEEP * smooth(0, DROPS, out) - 0.004 * smooth(0, 0.01, out)
  if (!by.shelf || -own <= by.shelf.depth) return own
  const { depth, endless } = by.shelf
  const width = by.shelf.width * (1 - Math.min(1, by.cliffs) * steepAt(u, v, seed))
  if (out >= width * (1 + FALLS)) return own
  const room = endless ? 1 : smooth(...MARGIN, 0.5 - Math.max(Math.abs(u), Math.abs(v)))
  return own + (-depth - own) * (1 - smooth(width, width * (1 + FALLS), out)) * room
}

/** Land by how far inland: sea floor, sand, a cliff here and there, and hills that rise to `rise` with their ridges. */
function ashore(u: number, v: number, d: number, rise: number, seed: number, by: Shaped) {
  if (d < 0) return floorAt(u, v, -d, seed, by)
  const sand = BEACH * by.beach
  const steep = steepAt(u, v, seed)
  const hills = rise * smooth(BEACH * 0.6, 0.3, d) * (0.3 + 0.5 * ridge(u, v, seed) * by.rough + 0.2 * (0.5 + wander(u, v, seed + 7, 13)))
  return SAND * smooth(0, sand, d) + BANK * smooth(sand * 0.7, sand * 4, d) * Math.min(1, rise * 12) + CLIFF * by.cliffs * steep * smooth(0, WALL, d) + hills
}

type Height = (u: number, v: number) => number

/** Land with no sea round it: mountains, rolling hills, or a valley between two ranges. */
function uplandOf(form: 'mountains' | 'valley' | 'hills', peak: number, seed: number, by: Shaped): Height {
  const fine = (u: number, v: number) => (0.5 + wander(u, v, seed + 9, 11)) * 0.006 * by.rough
  const steps = (u: number, v: number) => CLIFF * by.cliffs * smooth(0.08, 0.28, wander(u, v, seed + 5, 3.2))
  if (form === 'hills') return (u, v) => BASE + fine(u, v) + peak * (0.6 * ridge(u * 0.8, v * 0.8, seed) + 0.4 * Math.max(0, 0.5 + wander(u, v, seed + 7, 3)))
  if (form === 'mountains') return (u, v) => {
    // A few great massifs with valleys between them, their crests bent: ridges of one size all over read as rows of teeth.
    const [wu, wv] = [u + wander(u, v, seed + 17, 2.2) * 0.14, v + wander(v, u, seed + 19, 2.2) * 0.14]
    const massif = smooth(-0.3, 0.35, noise(wu * 2.6 + seed * 1.31, seed * 0.77, wv * 2.6 - seed * 0.53, 2))
    const crest = (scale: number, at: number) => (1 - Math.min(1, rounded(noise(wu * scale + at, seed * 0.31 + at, wv * scale - at, 1) * 1.5))) ** 2
    const first = crest(2.4, seed * 2.1)
    const second = crest(5.2, seed * 3.7 + 5) * (0.35 + 0.65 * first)
    const range = 0.62 * first + 0.26 * second + 0.12 * crest(11, seed * 5.3 + 9) * (0.2 + second)
    // Lower in the middle, where what a page shows stands.
    const open = 0.25 + 0.75 * smooth(0.08, 0.4, Math.hypot(u, v))
    const high = massif * (0.3 + 0.7 * range * by.rough ** 0.25) + 0.12 * range
    return BASE + fine(u, v) + (peak * high ** 1.25 + steps(u, v) * smooth(0.2, 0.6, high)) * open
  }
  return (u, v) => {
    const wall = smooth(0.07, 0.42, Math.abs(v - wander(u, 0, seed, 1.7) * 0.22))
    return BASE + fine(u, v) * wall + wall * (peak * (0.65 + 0.5 * ridge(u, v, seed)) + steps(u, v))
  }
}

/** Where a river runs at u, across its square. */
const course = (u: number, seed: number) => wander(u, 0, seed, 2) * 0.3

/** A river runs at so many metres a second in its middle, slower by its banks; beyond so far from its course, in sizes, nothing runs. */
const [FLOW, BANKS] = [1.8, 0.08]
/** Which way the water of the river form goes at a place, down its course from -x to +x, in units a second for a metre of `metre` units. */
export function riverCurrent(size: number, seed: number, metre: number) {
  const step = 1e-3
  return (x: number, z: number) => {
    const u = x / size
    const off = Math.abs(z / size - course(u, seed)) / BANKS
    if (!(off < 1)) return { x: 0, z: 0 }
    const slope = (course(u + step, seed) - course(u - step, seed)) / (2 * step)
    const speed = (FLOW * metre * (1 - 0.6 * off * off)) / Math.hypot(1, slope)
    return { x: speed, z: speed * slope }
  }
}

/** Land with water in it at the level 0: a lake in the middle, or a river from one side to the other. */
function inlandWater(form: 'lake' | 'river', peak: number, seed: number, by: Shaped): Height {
  if (form === 'lake') return (u, v) => ashore(u, v, -inland(u, v, 0.24, seed, by.rough), peak, seed, by)
  return (u, v) => {
    const d = Math.abs(v - course(u, seed)) - 0.04 - 0.02 * wander(u, 0, seed + 2, 5) * by.rough
    return d < 0 ? -0.018 * smooth(0, 0.03, -d) - 0.002 * smooth(0, 0.004, -d) : ashore(u, v, d, peak, seed, by)
  }
}

/** A volcanic island as such islands are (Tenerife, La Palma, Réunion): long and uneven, a young cone in the middle, beside it the worn mountain of an older volcano
 * cut by deep valleys, ridges that run out to headlands, small cones on the flanks and a low fan of lava where it meets the sea towards +z. Ways are angles round
 * the middle (0: +x, a quarter turn: +z). */
const RIDGES = [-0.12, Math.PI + 0.12] as const
/** The older volcano: where its middle is, how wide it is and how high, as a share of the summit. */
const OLD = { x: -0.23, z: -0.07, wide: 0.19, high: 0.62 }
/** The small cones: how far round from +z, how far out and how high, as a share of the summit. */
const CINDERS = [[2.6, 0.2, 0.11], [-2.35, 0.27, 0.09], [1.25, 0.25, 0.08], [-1.1, 0.17, 0.1], [-1.5, 0.3, 0.07]] as const
/** How wide the young cone is, and each small one. */
const CONE = 0.24
const CINDER = 0.035

/** How far apart two ways are, 0 to a half turn. */
const apart = (a: number, b: number) => Math.abs(Math.atan2(Math.sin(a - b), Math.cos(a - b)))

function cindersAt(u: number, v: number, seed: number) {
  return CINDERS.reduce((most, [round, far, high], i) => {
    const way = Math.PI / 2 + round + 0.3 * noise(seed, i * 3.7, 0.5, 2)
    const near = Math.hypot(u - Math.cos(way) * far, v - Math.sin(way) * far) / CINDER
    // A cone with a hollow in its top.
    return near >= 1 ? most : Math.max(most, high * ((1 - near) - 0.8 * Math.max(0, 0.3 - near)))
  }, 0)
}

/** Valleys that run down from a middle: 0 on the spurs between them, 1 along the bottom of one. */
const valleys = (u: number, v: number, seed: number, many: number) => {
  const way = Math.atan2(v, u)
  return (1 - Math.min(1, Math.abs(noise(Math.cos(way) * many + seed, Math.sin(way) * many, Math.hypot(u, v) * 1.5, 3)) * 2.2)) ** 2
}

/** The older volcano, its top fallen in and open to one side. */
function oldAt(u: number, v: number, seed: number) {
  const [x, z] = [u - OLD.x, v - OLD.z]
  const off = Math.hypot(x, z)
  if (off >= OLD.wide) return 0
  const up = 1 - off / OLD.wide
  const open = smooth(0.4, 0.95, Math.cos(Math.atan2(z, x) - 2.4))
  const fallen = (1 - smooth(0.02, 0.07, off)) * 0.3 + open * (1 - smooth(0.02, 0.11, off)) * 0.2
  return OLD.high * Math.max(0, up ** 1.1 - fallen) * (1 - 0.6 * valleys(x, z, seed + 4, 3.5) * smooth(0.03, 0.09, off))
}

/** How far out the shore of a volcanic island may lie along its square's sides, and over how much it is drawn in to that. */
const [ENDS, EASES] = [0.457, 0.022]

function volcanoOf(peak: number, seed: number, by: Shaped): Height {
  const turn = 0.25 * noise(seed, 0.5, 2.5, 2)
  return (u, v) => {
    const off = Math.hypot(u, v)
    const way = Math.atan2(v, u)
    const spurs = RIDGES.map((r) => apart(way, r + turn))
    const fan = Math.exp(-((apart(way, Math.PI / 2) / 0.35) ** 2))
    // Longer from -x to +x than from -z to +z.
    const long = 0.47 * 0.38 / Math.hypot(0.38 * Math.cos(way - turn * 0.5), 0.47 * Math.sin(way - turn * 0.5))
    const bays = noise(Math.cos(way) * 2.6 + seed, Math.sin(way) * 2.6, seed * 0.37, 3) * 0.24 * by.rough
    const reach = (long + 0.04 * Math.max(...spurs.map((a) => Math.exp(-((a / 0.3) ** 2)))) + 0.04 * fan) * (1 + bays)
    // Drawn in before the edge of the square, by more the farther it would go beyond, and wandering all the same: cut off there, every third side was a straight wall.
    const most = ENDS / Math.hypot(Math.cos(way) ** 2, Math.sin(way) ** 2) ** 0.5
    const drawn = -EASES * Math.log(Math.exp(-reach / EASES) + Math.exp(-most / EASES))
    const d = Math.min(0.49 - Math.max(Math.abs(u), Math.abs(v)), drawn + wander(u, v, seed + 3, 8) * 0.07 * by.rough - off)
    const clear = smooth(MOUTH * 1.5, 0.15, off)
    const worn = 1 - 0.3 * valleys(u, v, seed, 6) * clear
    const cone = 0.85 * Math.max(0, 1 - off / CONE) ** 1.6
    // A ridge is as wide at its end as at its start, and sinks towards the sea.
    const ridges = Math.max(...spurs.map((a) => (a < Math.PI / 2 ? Math.exp(-(((off * Math.sin(a)) / 0.05) ** 2)) : 0))) * 0.28 * Math.max(0, 1 - off / 0.52) * clear
    const foot = 0.15 * smooth(0.02, 0.3, d)
    const hills = (cone + Math.max(ridges, oldAt(u, v, seed))) * worn * smooth(0, 0.09, d)
    const land = d > 0 ? peak * (hills + foot + cindersAt(u, v, seed)) : 0
    // Where the lava met the sea the shore is low: no cliff stands on its fan.
    const h = ashore(u, v, d, peak * 0.08, seed, { ...by, cliffs: by.cliffs * (1 - fan) }) + land
    if (off > MOUTH * 1.5) return h
    // The crater, with its rim broken towards +z: what fills it runs out there.
    const rim = peak * (0.85 * (1 - MOUTH / CONE) ** 1.6 + 0.15)
    const breach = smooth(0.8, 1, Math.sin(way)) * HOLLOW * 0.75
    const bowl = rim - breach - (HOLLOW - breach) * Math.max(0, 1 - (off / MOUTH) ** 2)
    return Math.min(h, bowl + Math.max(0, off - MOUTH) * peak * 4)
  }
}

/** The parts a great island is made of: where each lies, how wide it is, and how high its mountains are as a share of the summit. They run into each other, with deep
 * bays where they meet. */
const MASSES = [[-0.13, 0.03, 0.25, 1], [0.17, -0.1, 0.19, 0.74], [0.13, 0.17, 0.15, 0.55], [-0.27, -0.19, 0.11, 0.4], [0.29, 0.1, 0.09, 0.3]] as const
/** How far from the middle of the square its land may reach. */
const WITHIN = 0.47

function greatOf(peak: number, seed: number, by: Shaped): Height {
  // Turned and nudged by the seed, so that no two have their parts in the same places.
  const turn = noise(seed * 0.71, 3.5, 1.5, 2) * Math.PI * 2
  const masses = MASSES.map(([x, z, radius, high], i) => ({
    x: x * Math.cos(turn) - z * Math.sin(turn) + noise(seed, i * 5.3, 0.5, 2) * 0.09,
    z: x * Math.sin(turn) + z * Math.cos(turn) + noise(i * 5.3, seed, 2.5, 2) * 0.09,
    radius: radius * (1 + noise(seed * 1.7, i * 2.9, 4.5, 2) * 0.35),
    high,
  }))
  // Sand and cliffs are a share of the square: as on a small island they would be hundreds of metres across here.
  const coast = { ...by, beach: by.beach * 0.3, cliffs: by.cliffs * 0.5 }
  return (u, v) => {
    let [d, high] = [-1, 0]
    for (const [i, m] of masses.entries()) {
      const [x, z] = [u - m.x, v - m.z]
      d = Math.max(d, inland(x, z, m.radius, seed + i * 17, by.rough))
      // Each has its range: long one way, with valleys that run down from it.
      const way = turn + i * 1.9
      const [along, across] = [x * Math.cos(way) + z * Math.sin(way), z * Math.cos(way) - x * Math.sin(way)]
      const range = Math.exp(-((along / (m.radius * 0.75)) ** 2 + (across / (m.radius * 0.34)) ** 2))
      high = Math.max(high, m.high * range * (0.55 + 0.6 * ridge(u * 1.6, v * 1.6, seed + i)) * (1 - 0.45 * valleys(x, z, seed + i, 5) * smooth(0.02, 0.09, Math.hypot(x, z))))
    }
    // Inlets that bite far into the coast.
    const inlet = Math.max(0, wander(u, v, seed + 13, 6.5) - 0.12) * 0.34 * by.rough * (1 - smooth(0.04, 0.16, d))
    d = Math.min(d - inlet, WITHIN - Math.max(Math.abs(u), Math.abs(v)))
    const h = ashore(u, v, d, peak * 0.24, seed, coast)
    return d > 0 ? h + peak * high * smooth(0, 0.11, d) : h
  }
}

/** Where the shore of a coast lies on average, in shares of the size from the middle, and how far along it from there it is held to that. */
const [INSHORE, MIDDLE] = [-0.08, 0.12]
/** Round the middle a coast is a low plain, for a town by the sea: so much of the height is left there, out to so far, and all of it farther out. */
const [PLAIN, PLAIN_ENDS, PLAIN_LEFT] = [0.06, 0.2, 0.12]

function shapeOf(form: LabLandForm, peak: number, seed: number, by: Shaped): Height {
  if (form === 'mountains' || form === 'valley' || form === 'hills') return uplandOf(form, peak, seed, by)
  if (form === 'lake' || form === 'river') return inlandWater(form, peak, seed, by)
  if (form === 'coast') return (u, v) => {
    // The sea is on the side of -x, where a wave from the left comes in. The middle, where a page builds its town, is dry whatever the shore does elsewhere.
    const winds = (at: number) => (wander(0, at, seed, 2.4) * 0.22 + wander(0, at, seed + 1, 8) * 0.06) * by.rough
    const shore = INSHORE + winds(v) - winds(0) * Math.exp(-((v / MIDDLE) ** 2))
    const d = u - shore
    // Far inland it goes on to the horizon as hills.
    const hills = d > 0 ? peak * (0.45 + 0.35 * ridge(u * 0.5, v * 0.5, seed)) * smooth(0.12, 0.45, d) : 0
    const plain = d > 0 ? PLAIN_LEFT + (1 - PLAIN_LEFT) * smooth(PLAIN, PLAIN_ENDS, Math.hypot(u, v)) : 1
    return (ashore(u, v, d, peak * 0.55, seed, by) + hills) * plain
  }
  if (form === 'atoll') return (u, v) => {
    const off = Math.hypot(u, v) * (1 + wander(u, v, seed + 2, 4) * 0.25 * by.rough)
    const way = Math.atan2(v, u)
    const open = smooth(0.14, 0.3, noise(Math.cos(way) * 2.3 + seed, Math.sin(way) * 2.3, 4.2, 2))
    const band = (off - 0.32) / ((0.04 + 0.02 * wander(u, v, seed, 6)) * (0.5 + 0.5 * by.beach))
    const reef = Math.exp(-band * band) * (1 - open)
    const floor = off < 0.32 ? -0.02 : -0.02 - (DEEP - 0.02) * smooth(0.32, 0.47, off)
    return floor + (peak * (0.7 + 0.6 * ridge(u, v, seed)) - floor) * reef
  }
  if (form === 'archipelago') return (u, v) => CLUSTER.reduce((most, [x, z, radius, share], i) => {
    const d = inland(u - x, v - z, radius, seed + i * 17, by.rough)
    return Math.max(most, ashore(u, v, d, peak * share, seed + i, by))
  }, -DEEP)
  if (form === 'volcano') return volcanoOf(peak, seed, by)
  if (form === 'great-island') return greatOf(peak, seed, by)
  const [px, pz] = [wander(1, 2, seed, 1) * 0.3, wander(2, 1, seed, 1) * 0.3]
  return (u, v) => {
    const d = inland(u, v, 0.4, seed, by.rough)
    const summit = peak * 0.55 * Math.exp(-((u - px) ** 2 + (v - pz) ** 2) / 0.012) * smooth(0, 0.12, d)
    let h = ashore(u, v, d, peak * 0.75, seed, by) + summit
    for (const [way, far, wide] of ISLETS.slice(0, by.islets)) {
      const near = inland(u - Math.cos(way + seed) * far, v - Math.sin(way + seed) * far, wide, seed + far * 90)
      if (near > -wide) h = Math.max(h, ashore(u, v, near, wide * 1.2, seed + 2, by))
    }
    return h
  }
}

/** The islands on the horizon of a form in the sea: how far they stand above the floor there, in sizes. */
function horizonOf(seed: number) {
  return (u: number, v: number) => FAR.reduce((sum, [way, far, wide, high], i) => {
    const [x, z] = [u - Math.cos(way + seed) * far, v - Math.sin(way + seed) * far]
    const d = inland(x, z, wide, seed + i * 7)
    if (d <= -DROPS) return sum
    return sum + (DEEP + far * 0.09) * smooth(-DROPS, 0, d) + high * smooth(0, wide, d) * (0.5 + 0.5 * ridge(u * 0.4, v * 0.4, seed + i))
  }, 0)
}

/** What lies round each form; the sea where none is said. */
const AROUND: Partial<Record<LabLandForm, LabAround>> = { coast: 'hills', mountains: 'mountains', valley: 'mountains', hills: 'hills', lake: 'hills', river: 'hills' }

export function formShape(form: LabLandForm, size: number, level: number, seed: number, peak?: number, settings: LabLandShaping = {}): LabLandShape {
  const high = (peak ?? PEAK[form] * size) / size
  const around = AROUND[form] ?? 'sea'
  const dry = form === 'mountains' || form === 'valley' || form === 'hills'
  // A height that is said everywhere goes on as it says: an edge that is high was drawn out into bars.
  const endless = form === 'coast' || form === 'lake' || form === 'river' || dry
  const shape = shapeOf(form, high, seed, shapedBy(settings, size, endless))
  // Beside a great island those on the horizon were flat cut-outs.
  const horizon = around === 'sea' && form !== 'great-island' ? horizonOf(seed) : null
  return {
    height: (x, z) => level + size * shape(x / size, z / size),
    beyond: horizon ? (x, z) => size * horizon(x / size, z / size) : undefined,
    around,
    endless,
    dry,
    inner: form === 'lake' ? [0, 0] : form === 'river' ? [0, course(0, seed) * size] : undefined,
    snow: form === 'mountains' ? high * SNOWY : undefined,
  }
}

/** The highest place of the square, and how wide the crater there is for a volcano. */
export function summitOf(form: LabLandForm | undefined, size: number, heightAt: (x: number, z: number) => number) {
  if (form === 'volcano') return { x: 0, y: heightAt(0, 0), z: 0, radius: MOUTH * size }
  const at = { x: 0, y: -Infinity, z: 0, radius: 0 }
  for (let i = -24; i <= 24; i++) for (let k = -24; k <= 24; k++) {
    const [x, z] = [(i / 50) * size, (k / 50) * size]
    const y = heightAt(x, z)
    if (y > at.y) [at.x, at.y, at.z] = [x, y, z]
  }
  return at
}

/** The first place above the water that is met coming in from the edge of the square, so far round (0: +x, a quarter turn: +z); or going out from `inner`, the
 * water of a lake or a river. */
export function shoreOf(size: number, level: number, heightAt: (x: number, z: number) => number, angle: number, inner?: readonly [number, number]) {
  const [cos, sin] = [Math.cos(angle), Math.sin(angle)]
  const [cx, cz] = inner ?? [0, 0]
  for (let step = 0; step < 125; step++) {
    const off = (inner ? step : 125 - step) * 0.004 * size
    const [x, z] = [cx + cos * off, cz + sin * off]
    if (heightAt(x, z) > level) return { x, z }
  }
  return { x: cx, z: cz }
}
