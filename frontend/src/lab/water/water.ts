import { breakingIn } from './flow/breaking'
import { channelsIn } from './flow/channels'
import { give, settle } from './lakes'
import { narrowsOf } from './narrows'
import type { Lake, LabFlowingWater, LabIncomingWave, LabWaterOptions, LabWaterSide } from '../../types/lab'

// Water that flows, for the Lab's stage: the shallow water rules on a square grid, as columns with a flow between each two, after the pipes of Mei, Decaudin and Hu (2007). A wave goes at
// sqrt(g·depth), so it slows and steepens as it nears a shore, runs up over land, goes round an island and drains back, with none of it scripted.

export const G = 9.8
/** What is left of a flow after a sixtieth of a second over the sea, which hardly slows a long wave at all. Counted by time, so that a slow computer's larger
 * steps come to the same. */
const OPEN = 0.9999
/** How rough land is that is dry at rest, after Manning (the square of 0.035: fields and scattered stones), where nobody says what it is (cover.ts). It holds back a thin sheet far more than deep water:
 * with one share for every depth, a flood from a broken dam came to a stop in the middle of its valley. */
export const ROUGH = 0.0012
const TICKS = 60
/** The share of a cell a wave may cross in one step before the sums stop being right, and the most steps in one picture. */
const COURANT = 0.45
const MOST_STEPS = 8
/** Less water than this is a wet floor. */
export const DRY = 0.01
/** Slower than this, in the scene's units a second, nothing is seen to move; and for so many seconds, so that the turn of a slosh is not taken for rest. */
const [STILL, REST] = [1e-3, 1]
/** The outer cells give way, so that a wave leaves instead of coming back. */
const SHORE_CELLS = 6
const GIVES = 0.06
/** A sea floor that lies just at the sea's level is a floor drawn flat, not land: it is given this share of the size as depth. */
const AT_LEVEL = 1e-3
const SHELF = 0.03
/** A floor that differs from the one beside it by less than this share of a cell lies flat. */
const FLAT = 1e-3
/** The longest front of a wave, as a share of the size: a longer one would let nothing happen for a long time. What comes behind its top is as long as was asked,
 * up to the second share. A front begins this many of its lengths ahead of the top. */
const WIDEST = 0.125
/** Nor longer than so many times its height: a wave of 12 metres that rose over hundreds was not seen to come, only the sea to stand higher. */
const FACE = 4
const LONGEST = 1.5
const AHEAD = 2
/** How far back the front of a wave still lifts the water at the edge, in its lengths, before it is over. */
const BEHIND = 2.2
/** Land that rises to the edge of the square is taken to go on rising for so many cells beyond it. */
const UPHILL = 3
const SIDES = ['left', 'right', 'back', 'front'] as const
/** How long the sides beside a wave take to give way again once it is through, in seconds. */
const EASES = 4
/** Water on land that is dry at rest seeps into it, slowly: what is thinner than this share of the size, by so much of itself in a second, and only the merest wet
 * floor fast. In a scene of real sizes that share may be metres deep (9 in a town on a sea of 3 kilometres), so there the film is set instead (`filmOf`). Soaked
 * away fast, a flood was gone from a village half a minute after it came. */
const FILM = 3e-3
const SOAKS = 0.8
const SEEPS = 0.03
/** The most a film of water is, in metres, and the least it can be for the edge of the water to be drawn. */
const FILM_METRES = 0.4
const LEAST_FILM = 2 * DRY
/** It seeps away where it stands, not where it runs: faster than this share of the speed of a film's own waves. A flood lost its front as it went. */
const RUNS = 0.3

/** How deep a wet film is in a scene where a metre is so long; the usual share of the size where nobody knows. */
export const filmOf = (size: number, metre?: number) => (metre ? Math.min(FILM * size, Math.max(LEAST_FILM, FILM_METRES * metre)) : FILM * size)

export function shallowWater(size: number, n: number, level: number, ground: NonNullable<LabWaterOptions['ground']>): LabFlowingWater {
  const cell = size / (n - 1)
  const land = new Float32Array(n * n)
  const depth = new Float32Array(n * n)
  // What flows over each side between two cells, in cubic units a second: towards +x from a cell to the next, and towards +z. One flow, that is slowed and
  // turned about: with one for each way, a wave lost most of its height as it went.
  const [alongX, alongZ] = [new Float32Array(n * n), new Float32Array(n * n)]
  /** How fast it goes there, which is what water takes along with it; and as it was before a step, for each to be worked out from the same. */
  const [paceX, paceZ, wasX, wasZ] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n)]
  /** How much is to leave each cell in this step. */
  const leaves = new Float32Array(n * n)
  const rest = new Float32Array(n * n)
  const [rough, soaks] = [new Float32Array(n * n).fill(ROUGH), new Float32Array(n * n).fill(1)]
  const xOf = (i: number) => (i % n) * cell - size / 2
  const zOf = (i: number) => Math.floor(i / n) * cell - size / 2
  /** Reads the land, and lays the still sea on it. */
  function lay() {
    const atLevel: number[] = []
    for (let i = 0; i < land.length; i++) {
      const [x, z] = [xOf(i), zOf(i)]
      // One place without a height would spoil all of the water, little by little.
      land[i] = Number(ground(x, z)) || 0
      // Only a flat floor: where a beach comes out of the sea it passes the same level, and would be given a ditch along the whole shore.
      const flat = () => [ground(x + cell, z), ground(x - cell, z), ground(x, z + cell), ground(x, z - cell)].filter((h) => Math.abs(h - land[i]!) < FLAT * cell).length > 2
      if (Math.abs(land[i]! - level) < AT_LEVEL * size && flat()) atLevel.push(i)
    }
    // Where the floor goes down into a sea elsewhere, what lies flat above the water is land: a town on a coast, a few metres up.
    const hasSea = land.some((h) => h < level - AT_LEVEL * size)
    const dug = atLevel.filter((i) => !hasSea || land[i]! <= level)
    // As the array holds it: a cell already dug must not look a little higher than the bottom.
    const bottom = Math.fround(level - SHELF * size)
    for (const i of dug) land[i] = bottom
    // What goes down from such a floor begins at its depth: left as it was, its slope showed as a line of shallows round the floor.
    for (let i = dug.pop(); i !== undefined; i = dug.pop()) {
      const x = i % n
      for (const j of [x > 0 ? i - 1 : -1, x < n - 1 ? i + 1 : -1, i - n, i + n]) {
        if (j < 0 || j >= land.length || land[j]! > level || land[j]! <= bottom) continue
        land[j] = bottom
        dug.push(j)
      }
    }
    for (let i = 0; i < land.length; i++) rest[i] = depth[i] = Math.max(0, level - land[i]!)
  }
  lay()
  /** The ground as it was last read. */
  const was = Float32Array.from(land, (_h, i) => Number(ground(xOf(i), zOf(i))) || 0)
  /** The still sea, and what stood here at the start, as they are where nothing solid is: `rest` and `start` again when what is solid goes. */
  const sea = Float32Array.from(rest)
  const start = Float32Array.from(depth)
  let film = filmOf(size)
  /** How long a metre is: a unit, where nobody says. */
  let metre = 1
  /** The lakes the page filled, and those whose hollow is still to be found: a picture later, when the walls of the scene stand. */
  let lakes: Lake[] = []
  /** What the page asked to be filled, for a land that is laid anew under it. */
  let asked: Parameters<LabFlowingWater['fill']>[] = []
  let unsought: Lake[] = []
  let waited = false
  /** Whether it has been stepped: the walls of the scene's own things stand from then on. */
  let begun = false
  /** Whether it has not been stepped since it was last put back. */
  let rested = false
  /** How many walls or houses stand on each cell: where any does, no water goes in. */
  const solid = new Uint16Array(n * n)
  /** How high the walls on a cell reach that a lake may be held by, where that is known. */
  const tops = new Float32Array(n * n).fill(-Infinity)
  /** What the water of a cell stands on: its land, or the top of what stands there. It never rises over what has no known top, which is Infinity. */
  const floor = Float32Array.from(land)
  /** What is smaller than a cell and shuts a part of the way from one to the next. */
  const narrows = narrowsOf(n, cell, size)
  const breaking = breakingIn({ n, film: () => film, cell, depth, sea, solid, alongX, alongZ })
  const channels = channelsIn(n, sea, depth)
  /** What stands on each cell. */
  const walls = new Map<number, { top: number; thin: boolean }[]>()
  /** Works a cell out anew when what stands on it comes or goes: water that stood over it stays over it. */
  function build(i: number) {
    const here = walls.get(i) ?? []
    // A rail on a dam is no part of its height.
    const thick = here.filter((wall) => !wall.thin)
    const top = Math.max(...(thick.length ? thick : here).map((wall) => wall.top))
    const stood = floor[i]! < Infinity ? floor[i]! + depth[i]! : -Infinity
    const still = sea[i]! > 0 ? land[i]! + sea[i]! : -Infinity
    solid[i] = here.length
    breaking.moved()
    tops[i] = thick.length && top < Infinity ? top : -Infinity
    floor[i] = Math.max(land[i]!, top)
    // Where it goes down, what ran over it falls, and is no more than it was: kept at the height it stood at, water came out of nothing up to the old top of a thing on dry ground.
    if (here.length && floor[i]! + depth[i]! > stood) depth[i] = Math.max(0, stood - floor[i]!)
    rest[i] = here.length ? Math.max(0, still - floor[i]!) : sea[i]!
  }
  let gravity = G
  /** For how long nothing has moved, in seconds: after REST of them it is not worked out until something is written to it. */
  let calm = 0
  const stir = () => { calm = 0 }

  const cellOf = (side: LabWaterSide, k: number) => (side === 'left' ? k * n : side === 'right' ? k * n + n - 1 : side === 'back' ? k : n * (n - 1) + k)
  /** How far on the cell beside one of a side lies, towards the middle. */
  const inFrom = (side: LabWaterSide) => ({ left: 1, right: -1, back: n, front: -n })[side]
  /** How high a wave lifts the water where it has gone `way` since it began: a front, its top, and a back that may be far longer. */
  const liftOf = (wave: LabIncomingWave, way: number) => {
    const past = way - AHEAD * wave.front
    return wave.height * Math.exp(-((past / (past < 0 ? wave.front : wave.back)) ** 2))
  }
  /** How fast a wave comes in over a sea so deep: as its top goes, which has the wave's own height under it as well. By the still sea alone one of 300 m over 40 m of water took minutes to come. */
  const comesAt = (wave: LabIncomingWave, deep: number) => Math.sqrt(gravity * (deep + Math.max(0, wave.height)))
  /** Waves on their way in: each lifts the water of its side's outer cells as it passes them. */
  let coming: LabIncomingWave[] = []
  /** How far each side gives way, from 0 to 1. The sides a wave runs along do not, or they would eat its ends. */
  const gives = { left: 1, right: 1, back: 1, front: 1 }
  let runs = { x: 0, z: 0 }
  /** How much the waves of each side lift the water at its outer cells just now. */
  function comeIn(h: number) {
    const lifts = new Map<LabWaterSide, Float32Array>()
    for (const wave of coming) {
      wave.time += h
      const lift = lifts.get(wave.side) ?? new Float32Array(n)
      lifts.set(wave.side, lift)
      let gone = true
      for (let k = 0; k < n; k++) {
        const i = cellOf(wave.side, k)
        if (rest[i]! <= 0) continue
        const way = comesAt(wave, rest[i]!) * wave.time
        if (way < AHEAD * wave.front + BEHIND * wave.back) gone = false
        // Waves that come in over the same side together add up.
        lift[k]! += liftOf(wave, way)
      }
      if (gone) wave.time = Infinity
    }
    coming = coming.filter((wave) => wave.time < Infinity)
    return lifts
  }
  /** What the open sea beyond the edge does to the outer cells. Under a wave it is as high as the wave and pushes the water in; else what reaches it from
   * inside goes out and does not come back. Both at the speed of a wave of that height that goes one way only: that of a low wave, used for a high one, is too
   * fast and tears a hole in the sea behind it. */
  function openSides(h: number, lifts: Map<LabWaterSide, Float32Array>) {
    for (const side of SIDES) {
      const lift = lifts.get(side)
      if (!lift && gives[side] <= 0) continue
      const [flow, pace, at, way] = { left: [alongX, paceX, 0, 1], right: [alongX, paceX, -1, -1], back: [alongZ, paceZ, 0, 1], front: [alongZ, paceZ, -n, -1] }[side] as [Float32Array, Float32Array, number, number]
      const within = inFrom(side)
      for (let k = 0; k < n; k++) {
        const i = cellOf(side, k)
        // A lake filled above the sea ends here: it does not run off over the edge.
        if (!lift && start[i]! > rest[i]!) continue
        if (rest[i]! <= 0) {
          // The land goes on beyond the edge: what floods it runs on, and does not stand there as against a wall. Not where it rises steeply to the edge, which holds it.
          // As fast as it came, where that is faster than its own waves: let out at their speed alone, a flood heaped up before the edge to three times its depth. And by a rise of a hand's breadth
          // the edge was a wall, with 20 m of water at it: what is deep or fast enough to get over the land beyond goes out.
          const ran = Math.max(0, -way * pace[i + at]!)
          const rise = Math.max(0, land[i]! - land[i + within]! - FLAT * cell)
          const over = Math.max(0, 1 - (UPHILL * rise) / (depth[i]! + (ran * ran) / (2 * gravity) + DRY))
          depth[i]! *= 1 - Math.min(1, (h * over * Math.max(Math.sqrt(gravity * depth[i]!), ran)) / cell)
          continue
        }
        const still = Math.sqrt(gravity * rest[i]!)
        if (lift) {
          const came = Math.sqrt(gravity * Math.max(0, rest[i]! + lift[k]!))
          // Where water that comes back from inside stands higher, less goes in.
          const speed = Math.min(2 * (came - still), 4 * came - 2 * still - 2 * Math.sqrt(gravity * Math.max(0, land[i + within]! + depth[i + within]! - land[i]!)))
          depth[i] = Math.max(0, rest[i]! + lift[k]!)
          pace[i + at] = way * Math.max(0, speed)
          flow[i + at] = pace[i + at]! * depth[i]! * cell
        } else {
          // A river under a flood goes on under it beyond the edge, and so goes out as the flood does.
          const [own, drowned] = [2 * (Math.sqrt(gravity * depth[i]!) - still), channels.drowned(i)]
          // Only there: below nought it is the sea that comes in again where it has drawn back.
          const out = drowned > 0 ? Math.max(own, -way * pace[i + at]! * drowned) : own
          depth[i] = Math.max(0, depth[i]! - (gives[side] * h * out * depth[i]!) / cell)
        }
      }
    }
  }
  /** Where a wave comes in the sea outside stands as high as it: what ran in from the outer cells in this step has come after. Left without it they stood metres lower than the water beside them, and
   * a dark crease lay along the edge. Where a wave that was thrown back goes out over the same side, the water within is higher still, and they go by that. */
  function refill(lifts: Map<LabWaterSide, Float32Array>) {
    for (const [side, lift] of lifts) for (let k = 0; k < n; k++) {
      const i = cellOf(side, k)
      const j = i + inFrom(side)
      if (rest[i]! > 0) depth[i] = Math.max(0, rest[i]! + lift[k]!, rest[j]! > 0 ? floor[j]! + depth[j]! - floor[i]! : 0)
    }
  }
  /** Which sides give way now: not the one a wave comes in over, nor those it runs along until it is through. */
  function easeSides(h: number) {
    const over = (side: LabWaterSide) => coming.some((wave) => wave.side === side)
    runs = { x: over('left') || over('right') ? through() : Math.max(0, runs.x - h), z: over('back') || over('front') ? through() : Math.max(0, runs.z - h) }
    for (const side of SIDES) {
      const along = side === 'left' || side === 'right' ? runs.z : runs.x
      gives[side] = along > 0 || over(side) ? 0 : Math.min(1, gives[side] + h / EASES)
    }
  }
  /** How long a wave takes to go right across, in the deepest of the still water. */
  let deepestRest = rest.reduce((most, d) => Math.max(most, d), DRY)
  const through = () => size / Math.sqrt(gravity * deepestRest)

  /** How deep each cell was before the last picture. */
  const before = new Float32Array(n * n)
  /** Whether that picture left every cell as deep as it was and nothing running over its sides. */
  function idle(h: number): boolean {
    if (coming.length) return false
    const [deeper, runs] = [STILL * h, STILL * cell * cell]
    for (let i = 0; i < depth.length; i++) {
      if (Math.abs(depth[i]! - before[i]!) > deeper || Math.abs(alongX[i]!) > runs || Math.abs(alongZ[i]!) > runs) return false
    }
    return true
  }
  /** What can run from a cell to another: nothing between two dry ones, and over a wall only what stands higher than its top. */
  function runsOver(i: number, j: number): number {
    if (!(depth[i]! > 0) && !(depth[j]! > 0)) return 0
    return solid[i]! > 0 || solid[j]! > 0 ? Math.max(floor[i]! + depth[i]!, floor[j]! + depth[j]!) - Math.max(floor[i]!, floor[j]!) : Infinity
  }
  /** How fast water goes over each side between two cells along one way; `step` leads from a cell to the next that way, and `cross` across it. It takes its speed along with it, also sideways: that
   * is what steepens a wave into a breaking front, throws it up a beach and spreads a heap of it in a circle. Each side takes on the speed of what comes in to it, as much as comes, so that none is
   * made or lost (Stelling and Duinmeijer, 2003); then the higher side pushes, and the ground holds back. With its speed taken only straight on, a heap spread over a plain as a star of four points. */
  function speedUp(h: number, pace: Float32Array, was: Float32Array, flow: Float32Array, acrossWas: Float32Array, acrossFlow: Float32Array, step: number, cross: number) {
    const share = (h * gravity) / cell
    const heaped = breaking.push
    const open = OPEN ** (h * TICKS)
    // Manning's rule is in metres: in units the square of its roughness, seconds over the cube root of a length, goes by the metre to the two thirds.
    const drags = (h * gravity) / Math.cbrt(metre * metre)
    const [lastX, lastZ] = step === 1 ? [n - 1, n] : [n, n - 1]
    for (let z = 0; z < lastZ; z++) for (let x = 0; x < lastX; x++) {
      const i = z * n + x
      const j = i + step
      if (!(runsOver(i, j) > 0)) { pace[i] = 0; continue }
      const [along, line] = step === 1 ? [x, z] : [z, x]
      const own = was[i]!
      let speed = own
      const mean = (depth[i]! + depth[j]!) / 2
      const back = line > 0
      const on = line < n - 1
      if (mean > DRY / 10) {
        const k = h / (2 * mean * cell * cell)
        const behind = along > 0 ? k * (flow[i - step]! + flow[i]!) : 0
        const before = along < n - 2 ? k * (flow[i]! + flow[j]!) : 0
        const left = back ? k * (acrossFlow[i - cross]! + acrossFlow[j - cross]!) : 0
        const right = on ? k * (acrossFlow[i]! + acrossFlow[j]!) : 0
        // No more can come in than takes its place.
        const all = Math.max(1, Math.max(0, behind) + Math.max(0, -before) + Math.max(0, left) + Math.max(0, -right))
        if (behind > 0) speed += (behind / all) * (was[i - step]! - own)
        if (before < 0) speed -= (before / all) * (was[j]! - own)
        if (left > 0 && !solid[i - cross] && !solid[j - cross]) speed += (left / all) * (was[i - cross]! - own)
        if (right < 0 && !solid[i + cross] && !solid[j + cross]) speed -= (right / all) * (was[i + cross]! - own)
      }
      speed += share * (floor[i]! + depth[i]! + heaped[i]! - floor[j]! - depth[j]! - heaped[j]!)
      if (rest[i]! > 0 || rest[j]! > 0) speed *= open
      else {
        const from = speed > 0 ? i : j
        const deep = Math.max(depth[from]!, DRY)
        // The ground holds back the whole of it, which may run aslant.
        const aslant = (acrossWas[i]! + acrossWas[j]! + (back ? acrossWas[i - cross]! + acrossWas[j - cross]! : 0)) / (back ? 4 : 2)
        speed /= 1 + (drags * rough[from]! * Math.sqrt(speed * speed + aslant * aslant)) / (deep * Math.cbrt(deep))
      }
      pace[i] = speed
    }
  }
  function push(h: number) {
    breaking.step(h, gravity)
    wasX.set(paceX)
    wasZ.set(paceZ)
    speedUp(h, paceX, wasX, alongX, wasZ, alongZ, 1, n)
    speedUp(h, paceZ, wasZ, alongZ, wasX, alongX, n, 1)
    for (const [pace, flow, step, way] of [[paceX, alongX, 1, 0], [paceZ, alongZ, n, 1]] as const) for (let i = 0; i + step < depth.length; i++) {
      const speed = pace[i]!
      // As deep as the water it comes from: dry ground gives none.
      const from = speed > 0 ? i : i + step
      const deep = speed === 0 ? 0 : narrows.passes(way, i, Math.min(runsOver(i, i + step), depth[from]!), floor[from]! + depth[from]!)
      if (!(deep > 0)) pace[i] = flow[i] = 0
      else flow[i] = speed * deep * cell
    }
  }
  /** Lets no more out of a cell in a step than is in it. */
  function limit(h: number) {
    const area = cell * cell
    leaves.fill(0)
    for (let i = 0; i < depth.length; i++) {
      const [x, z] = [alongX[i]!, alongZ[i]!]
      if (x !== 0) leaves[x > 0 ? i : i + 1]! += Math.abs(x) * h
      if (z !== 0) leaves[z > 0 ? i : i + n]! += Math.abs(z) * h
    }
    const trim = (flow: Float32Array, i: number, j: number) => {
      const from = flow[i]! > 0 ? i : j
      if (leaves[from]! > depth[from]! * area) flow[i]! *= (depth[from]! * area) / leaves[from]!
    }
    for (let i = 0; i < depth.length; i++) {
      if (alongX[i] !== 0) trim(alongX, i, i + 1)
      if (alongZ[i] !== 0) trim(alongZ, i, i + n)
    }
  }
  /** Whether a cell is of the sea, which goes on beyond the edge: not land, nor a lake filled above it. */
  const drawnIn = (i: number) => rest[i]! > 0 && start[i]! <= rest[i]!
  /** How much the edge draws a cell to rest: the most of its four sides, each as far as it gives way. */
  function shoreOf(x: number, z: number): number {
    const from = (gives: number, cells: number) => (cells < SHORE_CELLS ? gives * (1 - cells / SHORE_CELLS) : 0)
    return Math.max(from(gives.left, x), from(gives.right, n - 1 - x), from(gives.back, z), from(gives.front, n - 1 - z))
  }
  function step(h: number) {
    const lifts = comeIn(h)
    openSides(h, lifts)
    push(h)
    limit(h)
    const area = cell * cell
    easeSides(h)
    const pull = 1 - (1 - GIVES) ** (h * TICKS)
    const runs = RUNS * Math.sqrt(gravity * film) * cell
    for (let i = 0; i < depth.length; i++) {
      const x = i % n
      const z = (i - x) / n
      const came = (x > 0 ? alongX[i - 1]! : 0) - alongX[i]! + (z > 0 ? alongZ[i - n]! : 0) - alongZ[i]!
      depth[i] = Math.max(0, depth[i]! + (came * h) / area)
      if (rest[i] === 0 && depth[i]! < film) {
        const last = depth[i]! < LEAST_FILM
        if (last || Math.abs(alongX[i]!) + Math.abs(alongZ[i]!) < runs * depth[i]!) depth[i]! *= 1 - Math.min(1, (last ? SOAKS : SEEPS) * soaks[i]! * h)
      }
      // Only the outer cells are drawn to rest.
      if (x >= SHORE_CELLS && z >= SHORE_CELLS && x < n - SHORE_CELLS && z < n - SHORE_CELLS) continue
      if (!drawnIn(i)) continue
      // Nor is a river that a flood has gone over, which was swallowed there between banks that stood under metres of it.
      const edge = shoreOf(x, z) * (1 - channels.drowned(i))
      if (edge <= 0) continue
      depth[i]! += (rest[i]! - depth[i]!) * pull * edge
      // The flows are calmed as much: with the height alone, much of a high wave came back off the edge.
      for (const of of [alongX, alongZ, paceX, paceZ]) of[i]! *= 1 - pull * edge
    }
    refill(lifts)
  }
  function advance(dt: number) {
    if (!(dt > 0)) return
    if (unsought.length) {
      if (waited) { for (const lake of unsought.splice(0)) settle(basin, lake); stir() }
      waited = !waited
    }
    begun = true
    rested = false
    if (calm >= REST) return
    before.set(depth)
    let deepest = DRY
    for (const d of depth) if (d > deepest) deepest = d
    const steps = Math.min(MOST_STEPS, Math.ceil((dt * Math.sqrt(gravity * deepest)) / (COURANT * cell)))
    const h = Math.min(dt / steps, (COURANT * cell) / Math.sqrt(gravity * deepest))
    for (let k = 0; k < steps; k++) step(h)
    calm = idle(h * steps) ? calm + dt : 0
  }
  const indexOf = (x: number, z: number) => {
    const at = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + size / 2) / cell)))
    return at(z) * n + at(x)
  }
  /** What flows through a cell along one way: between what comes in on one side and what goes out on the other. At the edge there is only one side. */
  const flowAt = (flow: Float32Array, i: number, k: number, back: number) => ((k < n - 1 ? flow[i]! : flow[i - back]!) + (k > 0 ? flow[i - back]! : flow[i]!)) / 2
  /** The cells of a rectangle `width` along x and `deep` along z, turned round y as a mesh is. */
  function cellsOf(x: number, z: number, width: number, deep: number, turn: number) {
    const [c, s] = [Math.cos(turn), Math.sin(turn)]
    const out: number[] = []
    for (let i = 0; i < land.length; i++) {
      const [dx, dz] = [xOf(i) - x, zOf(i) - z]
      if (Math.abs(dx * c - dz * s) <= width / 2 && Math.abs(dx * s + dz * c) <= deep / 2) out.push(i)
    }
    return out
  }
  const basin = { n, land, floor, sea, start, depth, solid, tops }
  const water: LabFlowingWater = {
    cell, land, rough, soaks, floor, depth, advance, xOf, zOf, indexOf,
    /** Nothing of it moves, and nothing will until something is written to it. */
    get still() { return calm >= REST },
    /** Whether a lake's hollow is still to be found. */
    get unsettled() { return unsought.length > 0 },
    /** Lifts (or with a negative amount, lowers) the water round a point. */
    push(x: number, z: number, radius: number, amount: number) {
      if (!(radius > 0) || !Number.isFinite(x + z + radius + amount)) return
      stir()
      for (let i = 0; i < depth.length; i++) {
        const r2 = ((xOf(i) - x) ** 2 + (zOf(i) - z) ** 2) / (radius * radius)
        // On dry land only the middle of it is poured, or all round it would be a film of water.
        if (r2 < 9 && !solid[i] && (rest[i]! + depth[i]! > 0 || (amount > 0 && r2 < 1))) depth[i] = Math.max(0, depth[i]! + amount * Math.exp(-r2))
      }
    },
    /** Water less deep than this on dry land is only a wet film. */
    get film() { return film },
    set film(to: number) { if (to !== film) stir(); film = to },
    get metre() { return metre },
    set metre(to: number) { if (to > 0 && to !== metre) { metre = to; stir() } },
    rest,
    start,
    level,
    drowned: channels.drowned,
    /** Set where the scene has a world whose things fall at another speed (fx.world). */
    get gravity() { return gravity },
    set gravity(to: number) { if (to > 0 && to !== gravity) { gravity = to; stir() } },
    /** Puts water round a place, or takes it away: so much, in cubic units, as a thing that lies there pushes aside. It runs off as a wave. */
    displace(x: number, z: number, radius: number, volume: number) {
      if (!Number.isFinite(x + z + radius + volume)) return
      stir()
      const wide = Math.max(radius, 2.5 * cell)
      const [a, b] = [(x + size / 2) / cell, (z + size / 2) / cell]
      const reach = wide / cell
      const met: number[] = []
      let sum = 0
      const share = (i: number) => 1 - ((xOf(i) - x) ** 2 + (zOf(i) - z) ** 2) / (wide * wide)
      for (let k = Math.max(0, Math.ceil(b - reach)); k <= Math.min(n - 1, b + reach); k++) for (let j = Math.max(0, Math.ceil(a - reach)); j <= Math.min(n - 1, a + reach); j++) {
        const i = k * n + j
        if (solid[i] || depth[i]! <= DRY || share(i) <= 0) continue
        met.push(i)
        sum += share(i)
      }
      for (const i of met) depth[i] = Math.max(depth[i]! / 2, depth[i]! + (volume * share(i)) / (sum * cell * cell))
    },
    /** How the water at a cell moves along x and along z. */
    runX: (i: number) => (depth[i]! > DRY ? flowAt(alongX, i, i % n, 1) / (depth[i]! * cell) : 0),
    runZ: (i: number) => (depth[i]! > DRY ? flowAt(alongZ, i, Math.floor(i / n), n) / (depth[i]! * cell) : 0),
    /** How high the waves that come in over a side stand this far outside it: they are seen on their way. Null when none does. */
    offshore(side: LabWaterSide): ((off: number) => number) | null {
      const here = coming.filter((wave) => wave.side === side)
      if (!here.length) return null
      let deep = 0
      for (let k = 0; k < n; k++) deep = Math.max(deep, rest[cellOf(side, k)]!)
      return (off) => here.reduce((sum, wave) => sum + liftOf(wave, comesAt(wave, deep) * wave.time + off), 0)
    },
    /** Something solid that water goes round, never through, and over where it stands higher than its `top`: `width` along x and `deep` along z, turned round y as
     * a mesh is. What is `thin` holds no lake. `remove` takes it away again. */
    block(x: number, z: number, width: number, deep: number, turn = 0, top = Infinity, thin = false) {
      const [c, s] = [Math.cos(turn), Math.sin(turn)]
      // Thinner than this a wall slips between the cells, and the water through it.
      const least = cell * (Math.abs(c) + Math.abs(s)) * 1.001
      let cells = cellsOf(x, z, Math.max(width, least), Math.max(deep, least), turn)
      const wall = { top, thin }
      for (const i of cells) walls.set(i, [...(walls.get(i) ?? []), wall])
      stir()
      for (const i of cells) {
        build(i)
        alongX[i] = alongZ[i] = paceX[i] = paceZ[i] = 0
        if (i % n > 0) alongX[i - 1] = paceX[i - 1] = 0
        if (i >= n) alongZ[i - n] = paceZ[i - n] = 0
      }
      return {
        remove() {
          for (const i of cells) {
            const others = walls.get(i)!.filter((w) => w !== wall)
            if (others.length) walls.set(i, others)
            else walls.delete(i)
            build(i)
          }
          stir()
          cells = []
        },
      }
    },
    /** Something solid that is smaller than a cell, or not much wider: it shuts as much of the way between two cells as it stands across, up to its `top`. */
    narrow(x: number, z: number, width: number, deep: number, turn = 0, top = Infinity) {
      stir()
      const house = narrows.add(x, z, width, deep, turn, top)
      return { remove() { stir(); house.remove() } }
    },
    /** Whether it has not been stepped yet. */
    get fresh() { return !begun },
    /** Reads the land once more, where something levelled it after this was made, such as a town that is built on it. False once the water has moved. */
    relay() {
      if (begun) return false
      lay()
      for (const [to, from] of [[sea, rest], [start, depth], [floor, land]] as const) to.set(from)
      for (let i = 0; i < was.length; i++) was[i] = Number(ground(xOf(i), zOf(i))) || 0
      for (const i of walls.keys()) build(i)
      breaking.moved()
      channels.moved()
      deepestRest = rest.reduce((most, d) => Math.max(most, d), DRY)
      const again = asked
      ;[lakes, unsought, asked] = [[], [], []]
      for (const lake of again) water.fill(...lake)
      stir()
      return true
    },
    redig() {
      for (let i = 0; i < land.length; i++) {
        const now = Math.fround(Number(ground(xOf(i), zOf(i))) || 0)
        // A floor that was given a depth of its own is under what the page drew.
        if (now === was[i]) continue
        land[i] = land[i]! + now - was[i]!
        was[i] = now
        if (sea[i]! > 0) sea[i] = Math.max(0, level - land[i]!)
        build(i)
      }
      channels.moved()
      // At a new start the land is put back, before or after its water: that stands as it did.
      if (rested) water.reset()
      stir()
    },
    /** Fills a rectangle up to a level, which may lie above the sea's: a lake behind a dam, or a tank. It stays only where something holds it. */
    fill(x: number, z: number, width: number, deep: number, to: number, turn = 0) {
      if (!Number.isFinite(x + z + width + deep + to + turn)) return
      stir()
      if (!begun) asked = [...asked, [x, z, width, deep, to, turn]]
      const cells = cellsOf(x, z, width, deep, turn)
      // A level under all of the ground it is asked for would leave it dry: the page took the floor to be at 0, so it is a depth above the lowest of it.
      const lowest = Math.min(...cells.filter((i) => !solid[i]).map((i) => land[i]!))
      const level = to > 0 && lowest >= to && cells.every((i) => sea[i]! <= 0) ? lowest + to : to
      // A lake filled here before gives back what it spread to: this one may be lower.
      const named = new Set(cells)
      for (const lake of lakes.filter((l) => l.cells.some((i) => named.has(i)))) give(basin, lake, sea)
      lakes = lakes.filter((l) => !l.cells.some((i) => named.has(i)))
      for (const i of cells) {
        start[i] = Math.max(sea[i]!, level - land[i]!)
        if (!solid[i]) depth[i] = start[i]!
      }
      const lake: Lake = { level, cells, added: [] }
      lakes.push(lake)
      unsought = [...unsought.filter((l) => lakes.includes(l)), lake]
      waited = false
      // Filled anew where the walls already stand, as from a slider while time stands still: its hollow is found at once.
      if (begun && tops.some((top) => top > -Infinity)) {
        for (const l of unsought.splice(0)) settle(basin, l)
      }
    },
    /** A long wave that comes in over one side and travels away from it. */
    wave(side: LabWaterSide, height: number, width = size / 12) {
      if (!Number.isFinite(height)) return
      stir()
      const long = Math.max(Number.isFinite(width) ? width : size / 12, 3 * cell)
      coming.push({ side, height, front: Math.min(long, WIDEST * size, Math.max(3 * cell, FACE * Math.abs(height))), back: Math.min(long, LONGEST * size), time: 0 })
    },
    reset() {
      stir()
      rested = true
      coming = []
      runs = { x: 0, z: 0 }
      gives.left = gives.right = gives.back = gives.front = 1
      for (let i = 0; i < depth.length; i++) depth[i] = solid[i] ? Math.max(0, start[i]! > 0 ? land[i]! + start[i]! - floor[i]! : 0) : start[i]!
      for (const f of [alongX, alongZ, paceX, paceZ]) f.fill(0)
    },
  }
  return water
}
