import type { LabBlastSize, LabMeteor } from '../../types/lab/strike'

// How large the blast of a meteor or a bomb is, in metres from where it strikes (ADR-0210). The rules are those of Collins, Melosh and Marcus (2005), "Earth
// Impact Effects Program" (Meteoritics & Planetary Science 40, 817), which takes its damage from the tests of nuclear bombs (Glasstone and Dolan 1977). They are
// rough: a real one differs by the ground, the hills and the weather.

/** The energy of a kiloton of explosive, in joules, and the bomb of Hiroshima, in kilotons. */
const KILOTON = 4.184e12
const HIROSHIMA = 15
/** Kilograms a cubic metre of what a meteor may be, and of the rock it strikes. */
export const METEOR_KINDS = { ice: 1000, stone: 3000, iron: 8000 } as const
const ROCK = 2500
const GRAVITY = 9.81
/** Where the distances from a blast of 1 kiloton stand (table 4): wood houses fall, taller ones fall, glass breaks. */
const [HOUSES, BLOCKS, GLASS] = [502, 389, 1160]
/** The same for one that goes off high in the air, where the wave comes down on all at once: at Hiroshima (15 kt) nearly every building within 1.8 km was
 * destroyed, and they were heavily damaged to 4.8 km. */
const AIR = { flattened: 730, blocks: 566, windows: 1950 }
/** Grass takes fire at so many joules a square metre from a blast of a megaton (table 1), and more from a larger one. */
const KINDLES = 0.38e6
/** The share of the energy that is light: of a meteor (equation 34), and of a bomb. */
const LIGHT = { meteor: 3e-3, bomb: 0.35 }
/** A stone or ice smaller than this many metres breaks up high in the air, and iron smaller than a few. */
const BURSTS_HIGH = { ice: 130, stone: 60, iron: 5 }
/** Beyond this wide, a crater falls in on itself and is wider and shallower (equation 27). */
const SIMPLE = 3200
const MOST_KILOTONS = 1e8

const within = (v: unknown, usual: number, least: number, most: number) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.max(least, Math.min(most, v)) : usual)

/** What the air blast and the light of so much energy reach. */
function reachOf(kilotons: number, light: number, sphere: number) {
  const scaled = Math.cbrt(kilotons)
  const kindles = KINDLES * (kilotons / 1000) ** (1 / 6)
  return {
    kilotons,
    hiroshimas: kilotons / HIROSHIMA,
    fireball: 0.002 * Math.cbrt(kilotons * KILOTON),
    blocks: BLOCKS * scaled,
    flattened: HOUSES * scaled,
    windows: GLASS * scaled,
    fire: Math.sqrt((light * kilotons * KILOTON) / (sphere * Math.PI * kindles)),
  }
}

/** A meteor: `diameter` in metres, `speed` in kilometres a second, `angle` in degrees from the ground. */
export function meteorSize(given: LabMeteor = {}): LabBlastSize {
  const kind = given.kind && given.kind in METEOR_KINDS ? given.kind : 'stone'
  const diameter = within(given.diameter, 100, 1, 20_000)
  const speed = within(given.speed, 20, 11, 72) * 1000
  const angle = within(given.angle, 45, 5, 90)
  const density = METEOR_KINDS[kind]
  const energy = 0.5 * (Math.PI / 6) * diameter ** 3 * density * speed ** 2
  const airburst = diameter < BURSTS_HIGH[kind]
  const dug = 1.161 * (density / ROCK) ** (1 / 3) * diameter ** 0.78 * speed ** 0.44 * GRAVITY ** -0.22 * Math.sin((angle * Math.PI) / 180) ** (1 / 3)
  const wide = 1.25 * dug < SIMPLE ? 1.25 * dug : (1.17 * dug ** 1.13) / SIMPLE ** 0.13
  return { ...reachOf(Math.min(MOST_KILOTONS, energy / KILOTON), LIGHT.meteor, 2), crater: airburst ? 0 : wide / 2, airburst }
}

/** A bomb. One that goes off on the ground digs a crater that is small beside what it flattens, about 150 m across the radius for a megaton; one that goes off
 * high in the air (`inAir`) digs none, and reaches farther over the ground. */
export function bombSize(kilotons: number, inAir = false): LabBlastSize {
  const kt = within(kilotons, HIROSHIMA, 0.001, MOST_KILOTONS)
  const reach = reachOf(kt, LIGHT.bomb, 4)
  if (!inAir) return { ...reach, crater: 19 * kt ** 0.3, airburst: false }
  const scaled = Math.cbrt(kt)
  return { ...reach, flattened: AIR.flattened * scaled, blocks: AIR.blocks * scaled, windows: AIR.windows * scaled, crater: 0, airburst: true }
}
