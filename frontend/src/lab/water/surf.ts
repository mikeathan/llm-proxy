import { BufferAttribute, BufferGeometry } from 'three'
import { spreadOf } from './flow/spread'
import { DRY } from './water'
import type { LabCarried, LabFlowingWater, LabWaterFelt } from '../../types/lab'
import type { LabLandShare } from '../../types/lab/land'

// What the Lab's water carries (foam, and the mud of a flood) and the sea it stands in: the parts of its look that need the flow and not only its height.

/** Foam is made where a surface that a page gives is steeper than this, and where a thin sheet runs faster than its own waves; so much is left after a second. */
export const STEEP = 0.28
/** A wave breaks where its surface rises faster than a share of the speed of its own waves: the first white, and over how much more it is all white. As a ratio it is the same for a ripple in
 * a tank and a tsunami. A front begins to break by 0.65 of it and goes on down to 0.15 (Kennedy and others, 2000): white from between the two, and wholly where it begins. */
const [RISES, RISING] = [0.3, 0.35]
export const FOAM_KEPT = 0.75
/** What the flow has churned up lasts longer: so much is left after a second. Real white water lies in threads for a good while behind what made it. */
const CHURNED_KEPT = 0.84
/** Foam is churned up, and not there at once: it takes as long as a wave takes to cross a cell, and at most so many seconds. With one time for all, the front of a wave in a pool was gone before
 * the water was white. */
const CHURNS = 0.35
/** How much of the way to what is being churned up now foam goes in `dt`, where waves go at such a `pace`. */
export const churnedIn = (dt: number, cell: number, pace: number) => 1 / (1 + Math.min(CHURNS, cell / pace) / dt)
/** A wave cannot stand higher over the bed than a share of the still water's depth, whatever its size, and breaks (McCowan: 0.78 of it): where that begins, and over how much more it is all white. */
const [STEEPENS, TOPPLES] = [0.4, 0.5]
/** McCowan's share itself, and the least part of a cell, as a share of its depth, over which its bed is taken to rise: a shore is often narrower than a cell, and the part of it that is shallow
 * enough for a wave to break is as white as it is wide (ADR-0221). Asked of the depth in the middle of the cell alone, a wave struck a steep shore with no white at all. */
const [MCCOWAN, RISES_BY] = [0.78, 0.1]
/** How much of its own height the front of a wave falls in two cells for it to be one that comes on, and over how much more. */
const [DROPS, DROPPING] = [0.15, 0.35]
/** Water that runs against what stands out of it (a cliff, a wall, a house) is stopped there and thrown up white: from so many metres a second on, over how much more, and how white (ADR-0221). */
const [STRIKES, STRIKING, STRUCK] = [0.5, 2, 0.85]
/** Even a breaking wave shows water through its foam. */
export const MOST_FOAM = 0.85
/** A flood whose speed is so much of that of its own waves is white at its front, and by so much more it is as white as that gets. */
const [LEADS, LEADING, LEAD] = [0.35, 0.8, 0.7]
/** Water on land is thick with soil, and shows so much less white than clean water does: where it only runs fast, and where it breaks. Its front is white all the same. */
const [MURKY, CLOUDY] = [0.3, 0.55]
/** Water that runs over dry land faster than this, in metres a second, takes up soil, and lets it settle again slowly. */
const SCOURS = 1
const MUD_KEPT = 0.93
/** Less of them than this is not seen. */
const [FAINT_FOAM, FAINT_MUD] = [0.01, 0.02]
/** What is left a second later of the mud that a flood leaves on the land: it is seen for minutes. */
const STAIN_KEPT = 0.996
/** What a sea has brought onto the land is thick with soil: so muddy at the least, where the water is so many wet films deep. */
const [SILTED, SILTS] = [0.8, 2]
/** Land just over the sea is a beach, and its sand clouds little: in wet films, how high over the sea soil begins, and over how many more it is all soil. */
const [SAND, SOIL] = [1, 3]
/** Unless the water on it is so many films deep, which is a flood and carries what it has torn up elsewhere; and over how many more it is all of that. */
const [DEEP, DEEPER] = [2.5, 2.5]
/** It does so on the bed of a sea too, where that is shallower than this share of its deepest. */
const SHOAL = 0.2
/** A thin sheet that pours down ground steeper than this is not drawn white: it showed as stripes down every hill. */
const HILL = [0.2, 0.45] as const
const SHEET = 25
/** What the ground takes from running water goes into tumbling it: as the fall, in metres by the metre, that would just make up for it after Manning's rule. So much begins to be white, as in a
 * stream that turns to rapids, and over how much more it is all of that. So a street and sand leave a flood smooth, and a wood, houses and rock tear it up. */
const [RAPID, RAPIDS] = [0.02, 0.15]
/** Its front is so many cells deep: farther behind it a flood is brown, and white only where it breaks. All of it was white, as a field of snow. */
const FRONT = 3
/** So many cells at each edge of the square are pushed from outside. */
const OUTER = 4
/** So many cells each way are looked at to tell how far ashore a place lies. */
const ROUND = 2

const share = (past: number, over: number) => Math.max(0, Math.min(1, past / over))

/** How steeply the front of a wave comes on at a place. In a wave that travels the surface rises as fast as its slope goes by, and the water runs down it; where water only slops to and fro
 * against something, the one is there while the other is not. So it is the lesser of the two, and grows from nothing: no place turns white from one picture to the next. */
function comesOn(rises: number, steep: number, downhill: number): number {
  return Math.min(rises, steep) * Math.max(0, downhill)
}

/** How much of a cell is so shallow that a wave breaks there which stands `lifted` over the still sea, 0 to 1: the sea is `deep` in the middle of it and `least` deep at its shallowest side. */
export const shoals = (lifted: number, deep: number, least: number) => share(lifted / MCCOWAN - least, Math.max(deep - least, RISES_BY * deep))

/** How white water is that strikes what stops it, 0 to 1, at so many metres a second. */
export const struckAt = (speed: number) => STRUCK * share(speed - STRIKES, STRIKING)

/** How much running water is torn up by the ground under it, 0 to 1: deep and speed in metres, and how `rough` that ground is (cover.ts). */
export const tornUp = (rough: number, deep: number, speed: number) => share((rough * speed * speed) / (deep * Math.cbrt(deep)) - RAPID, RAPIDS)

/** Foam and mud are made by the flow and go along with it. `tops` is the surface of the water. */
export function carriedBy(flow: LabFlowingWater, n: number, tops: Float32Array, natural: () => boolean = () => false) {
  const [foam, mud, wasFoam, wasMud, runs] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n * 2)]
  /** Where water has stood on land that is dry at rest, and how long ago. */
  const stain = new Float32Array(n * n)
  // Mud is left on a country, not on a rock in the sea: how strongly goes by how much of the water's square is land that is dry at rest.
  const inland = Math.max(0, Math.min(1, (flow.rest.reduce((dry, d) => dry + (d === 0 ? 1 : 0), 0) / flow.rest.length - 0.2) / 0.3))
  // And the sea stirs up little on a rock in it, where big waves would else turn the whole of it to mud.
  const churns = 0.15 + 0.85 * inland
  const { cell, depth, rest } = flow
  /** Whether water that runs so towards a cell beside it is stopped there, by what stands out of it. */
  const stops = (to: number, top: number, runs: number) => runs > 0 && flow.floor[to]! > top
  /** How much of what lies round a cell is dry at rest, 0 to 1. A flood is white from the shore on, and the shore is no line of squares: begun at once on the first
   * dry cell, the foam showed the sides of the cells. */
  const ashore = new Float32Array(n * n)
  let surveyed = false
  function survey() {
    surveyed = true
    for (let i = 0; i < ashore.length; i++) {
      const x = i % n
      const z = (i - x) / n
      let [dry, all] = [0, 0]
      for (let b = Math.max(0, z - ROUND); b <= Math.min(n - 1, z + ROUND); b++) for (let a = Math.max(0, x - ROUND); a <= Math.min(n - 1, x + ROUND); a++) {
        if (rest[b * n + a] === 0) dry++
        all++
      }
      ashore[i] = dry / all
    }
  }
  const shoal = SHOAL * rest.reduce((most, d) => Math.max(most, d), DRY)
  const sea = rest.some((d) => d > DRY)
  /** How near the front of the water a cell is: 1 beside dry ground, and nothing FRONT cells in from it. */
  const fronts = new Float32Array(n * n)
  function findFronts(film: number) {
    for (let i = 0; i < fronts.length; i++) fronts[i] = depth[i]! > film ? 0 : 1
    for (let way = 0; way < 2; way++) {
      const step = way ? n : 1
      const less = 1 / FRONT
      for (let i = step; i < fronts.length; i++) fronts[i] = Math.max(fronts[i]!, fronts[i - step]! - less)
      for (let i = fronts.length - 1 - step; i >= 0; i--) fronts[i] = Math.max(fronts[i]!, fronts[i + step]! - less)
    }
  }
  /** Each cell takes the foam and the mud that were where its water came from. Written out number by number, like all that goes over every cell of every picture. */
  function along(dt: number) {
    wasFoam.set(foam)
    wasMud.set(mud)
    for (let i = 0, row = 0; row < n; row++) for (let column = 0; column < n; column++, i++) {
      if (depth[i]! <= DRY) { foam[i] = mud[i] = 0; continue }
      const x = Math.max(0, Math.min(n - 1.001, column - (runs[2 * i]! * dt) / cell))
      const z = Math.max(0, Math.min(n - 1.001, row - (runs[2 * i + 1]! * dt) / cell))
      const x0 = Math.floor(x)
      const z0 = Math.floor(z)
      const u = x - x0
      const v = z - z0
      const j = z0 * n + x0
      foam[i] = (wasFoam[j]! * (1 - u) + wasFoam[j + 1]! * u) * (1 - v) + (wasFoam[j + n]! * (1 - u) + wasFoam[j + n + 1]! * u) * v
      mud[i] = (wasMud[j]! * (1 - u) + wasMud[j + 1]! * u) * (1 - v) + (wasMud[j + n]! * (1 - u) + wasMud[j + n + 1]! * u) * v
    }
  }
  /** How white the water is being churned at each cell, and the same over the cells round it: churned water spreads, and the sides of the cells are not seen in it. */
  const [made, half] = [new Float32Array(n * n), new Float32Array(n * n)]
  function spread() {
    for (const [from, to, step] of [[made, half, 1], [half, made, n]] as const) for (let i = 0, z = 0; z < n; z++) for (let x = 0; x < n; x++, i++) {
      if (depth[i]! <= DRY) { to[i] = 0; continue }
      const own = from[i]!
      const at = step === 1 ? x : z
      // Dry ground has no say: beside it water is as white as itself.
      const before = at > 0 && depth[i - step]! > DRY ? from[i - step]! : own
      const after = at < n - 1 && depth[i + step]! > DRY ? from[i + step]! : own
      to[i] = (before + 2 * own + after) / 4
    }
  }
  /** Whether any foam or mud is left that is seen to fade. */
  let fading = false
  /** Whether any is there at all, for the water to take along: over a sea that only swells there is none. */
  let laden = false
  return {
    foam, mud, runs, stain,
    /** How white the water is being churned just now, which throws spray: foam that is left over from before throws none. */
    made,
    get still() { return !fading },
    update(dt: number) {
      if (!surveyed && dt > 0) survey()
      fading = false
      /** Whether any water stands on land that is dry at rest. */
      let floods = false
      for (let i = 0, z = 0; z < n; z++) for (let x = 0; x < n; x++, i++) {
        // Nothing is known of what flows over the edge itself: the outer cells go as the ones beside them.
        const inner = i + (x === 0 ? 1 : x === n - 1 ? -1 : 0) + (z === 0 ? n : z === n - 1 ? -n : 0)
        runs[2 * i] = flow.runX(inner)
        runs[2 * i + 1] = flow.runZ(inner)
        floods ||= rest[i] === 0 && depth[i]! > DRY
      }
      if (laden) along(dt)
      laden = false
      const [foamKept, mudKept] = [CHURNED_KEPT ** dt, MUD_KEPT ** dt]
      const stained = STAIN_KEPT ** dt
      // Whether there is water here to flood from: a sea or a river, or on a land a lake that the page filled, which may be after this was made. What is only
      // poured onto a dry floor, or let out of a tank, stays clear.
      const waters = sea || (natural() && flow.start.some((d) => d > DRY))
      const { film, gravity, land, start, level } = flow
      if (waters && floods) findFronts(film)
      made.fill(0)
      let churning = false
      for (let i = 0; i < depth.length; i++) {
        const d = depth[i]!
        // The bed of a river under a flood looks as the flood does: it lay there as a clear white stripe over brown water. Once that has run off the river clears.
        const drowned = waters ? flow.drowned(i) : 0
        if (rest[i]! > 0) stain[i] = Math.max(drowned * inland, stain[i]! * mudKept)
        else stain[i] = d > film ? Math.min(1, stain[i]! + d / film * dt * inland) : stain[i]! * stained
        if (d <= DRY) continue
        const x = i % n
        const z = (i - x) / n
        const l = x > 0 ? i - 1 : i
        const r = x < n - 1 ? i + 1 : i
        const b = z > 0 ? i - n : i
        const f = z < n - 1 ? i + n : i
        const runX = runs[2 * i]!
        const runZ = runs[2 * i + 1]!
        const swift = runX * runX + runZ * runZ
        // Water that runs together breaks; the back of a wave, which runs apart, is as steep at times and smooth.
        const together = -(runs[2 * r]! - runs[2 * l]! + runs[2 * f + 1]! - runs[2 * b + 1]!) / (2 * cell)
        // Most of a sea is deep and slow and breaks nowhere: what follows would come to nothing there, and only what it carries fades.
        if (together <= 0 && rest[i]! > 0 && d > SHEET * film && swift < gravity * d && swift < (SCOURS * flow.metre) ** 2 && flow.rough[i]! * swift < RAPID * d * Math.min(flow.metre, d)) {
          foam[i]! *= foamKept
          mud[i] = Math.min(churns, mud[i]! * mudKept)
          fading ||= foam[i]! > FAINT_FOAM || mud[i]! > FAINT_MUD
          laden ||= foam[i]! > 0 || mud[i]! > 0
          continue
        }
        const speed = Math.sqrt(swift)
        const pace = speed / Math.sqrt(gravity * d)
        const flooded = waters && rest[i] === 0 && start[i]! <= DRY
        /** How much of what is white here is seen through the soil of a flood. */
        const [cloudy, murky] = flooded ? [CLOUDY, MURKY] : [1 - drowned * (1 - CLOUDY), 1 - drowned * (1 - MURKY)]
        // The outer cells are pushed from outside, which is no breaking.
        const inside = x >= OUTER && z >= OUTER && x < n - OUTER && z < n - OUTER
        let breaks = 0
        if (inside && together > 0) {
          const rises = (together * d) / Math.sqrt(gravity * d)
          const top = tops[i]!
          const dx = (depth[r]! > DRY ? tops[r]! : top) - (depth[l]! > DRY ? tops[l]! : top)
          const dz = (depth[f]! > DRY ? tops[f]! : top) - (depth[b]! > DRY ? tops[b]! : top)
          const steep = Math.sqrt(dx * dx + dz * dz) / (2 * cell)
          // What only runs together and is flat, such as two streams that meet, does not break.
          breaks = cloudy * share(rises - RISES, RISING) * Math.min(1, steep / RISES)
          const lifted = top - level
          // How high a wave can stand over still water says nothing of a river that is no longer there.
          const stands = 1 - drowned
          if (rest[i]! > 0 && stands > 0 && lifted > film && steep > 0 && speed > 0) {
            const front = comesOn(rises, steep, -(runX * dx + runZ * dz) / (2 * cell * steep * speed))
            breaks = Math.max(breaks, stands * share(lifted / rest[i]! - STEEPENS, TOPPLES) * share((front * 2 * cell) / lifted - DROPS, DROPPING))
            // Where the bed comes up within the cell the wave breaks over that part of it, as fast as it rises for the speed of waves in water so shallow.
            const least = Math.max(0, level - (land[i]! + Math.max(land[l]!, land[r]!, land[b]!, land[f]!)) / 2)
            const part = shoals(lifted, rest[i]!, least)
            if (part > 0) breaks = Math.max(breaks, stands * part * share((together * d) / Math.sqrt((gravity * lifted) / MCCOWAN), RISES))
          }
        }
        // What is stopped goes up instead: on a wide grid it has slowed down before the last cell, and how fast it climbs there tells of it.
        if (inside && together > 0) {
          const top = tops[i]!
          if (stops(r, top, runX) || stops(l, top, -runX) || stops(f, top, runZ) || stops(b, top, -runZ)) breaks = Math.max(breaks, cloudy * struckAt(Math.max(speed, together * d) / flow.metre))
        }
        let races = murky * 0.5 * Math.max(0, pace - 1.1)
        // Most water is far too deep or too slow for the ground to tear it up, and is not worked out.
        const [deep, fast] = [d / flow.metre, speed / flow.metre]
        if (flow.rough[i]! * fast * fast > RAPID * Math.min(deep, deep * deep)) races = Math.max(races, 0.5 * cloudy * tornUp(flow.rough[i]!, deep, fast))
        // A film that runs off a hill is as steep and as fast, and is no breaking wave.
        let sheet = 0
        if (d < SHEET * film) {
          const [riseX, riseZ] = [land[r]! - land[l]!, land[f]! - land[b]!]
          const fall = Math.sqrt(riseX * riseX + riseZ * riseZ) / (2 * cell)
          sheet = Math.max(0, Math.min(1, (fall - HILL[0]) / (HILL[1] - HILL[0]))) * (1 - d / (SHEET * film))
        }
        const body = Math.min(1, d / (3 * film)) * (1 - sheet)
        const scour = Math.max(0, 1 - rest[i]! / shoal) * Math.min(1, Math.max(0, speed / flow.metre - SCOURS) / 3) * body
        const lead = flooded && inside ? share(pace - LEADS, LEADING) * LEAD * ashore[i]! * fronts[i]! : 0
        made[i] = Math.min(MOST_FOAM, breaks + races + lead) * body
        churning ||= made[i]! > 0
        foam[i]! *= sheet > 0 ? foamKept * (1 - sheet * churnedIn(dt, cell, Math.sqrt(gravity * d))) : foamKept
        const soil = flooded ? Math.max(share((land[i]! - level) / film - SAND, SOIL), share(d / film - DEEP, DEEPER)) : drowned * share(d / film - DEEP, DEEPER)
        const silted = soil * SILTED * Math.min(1, d / (SILTS * film)) * (1 - sheet)
        mud[i] = Math.max(silted, Math.min(flooded ? soil : churns, mud[i]! * mudKept + scour * dt * 1.6))
        fading ||= foam[i]! > FAINT_FOAM || mud[i]! > FAINT_MUD
        laden ||= foam[i]! > 0 || mud[i]! > 0
      }
      // Most of the time no water is white anywhere.
      if (churning) spread()
      laden ||= churning
      for (let i = 0; churning && i < foam.length; i++) {
        const more = made[i]! - foam[i]!
        if (more > 0) foam[i]! += more * churnedIn(dt, cell, Math.sqrt(gravity * depth[i]!))
        fading ||= foam[i]! > FAINT_FOAM
      }
      // The outer cells, where no breaking is seen, are as white as the water beside them: the crest of a wave ended short of the edge, in a straight cut.
      const within = (k: number) => Math.max(OUTER, Math.min(n - 1 - OUTER, k))
      for (let z = 0; z < n; z++) for (let x = 0; x < n; x++) {
        if (x === within(x) && z === within(z)) { x = n - 1 - OUTER; continue }
        const i = z * n + x
        if (rest[i]! > 0 && depth[i]! > DRY) foam[i] = foam[within(z) * n + within(x)]!
      }
    },
    reset() { for (const field of [foam, mud, runs, stain, made]) field.fill(0); fading = laden = false },
  }
}

/** Calls `see` for each of the up to eight cells beside one, and says which of them share a side with it. Plain loops: it runs for every cell of every picture. */
function beside(i: number, n: number, see: (j: number, side: boolean) => void): void {
  const x = i % n
  const z = (i - x) / n
  for (let b = z > 0 ? z - 1 : 0; b <= z + 1 && b < n; b++) for (let a = x > 0 ? x - 1 : 0; a <= x + 1 && a < n; a++) if (a !== x || b !== z) see(b * n + a, a === x || b === z)
}

/** Shallow water that stands so many cell widths over water beside it, and is under so many wet films deep, is a skin left on a cliff. */
const [WALL, SKIN] = [1, 4]
/** On a slope that is no cliff it is one where it stands so many cell widths over water that is more than a wet film, and is no deeper than this share of that. */
const [RISE, THIN] = [0.25, 0.1]

/** A skin of water on a cliff is joined to the sea below it by one steep face, which stood up the rock as a wedge of sea. It is drawn at the level of the
 * water below it, inside the rock. So it is on a steep slope over open water, where the land between the two lies under that face: it was a mound of water up
 * the side of a valley. A stream over a slope of its own kind is left. Over dry ground it is the same, up a cliff or on the top of a wall. `hung` says which cells that was done to. */
export function offCliffs(n: number, cell: number, film: number, depth: Float32Array, tops: Float32Array, hung: Uint8Array): void {
  const isFilm = (i: number) => depth[i]! > DRY && depth[i]! < SKIN * film
  /** The lowest of what is beside a cell, water or dry ground; and the lowest water there that is more than a wet film, across a corner too. */
  let [low, body, deep] = [0, 0, 0]
  const look = (j: number, side: boolean) => {
    if (side && tops[j]! < low) low = tops[j]!
    if (tops[j]! < body && depth[j]! >= film && depth[j]! > deep) body = tops[j]!
  }
  const below = (i: number) => {
    low = body = Infinity
    deep = depth[i]!
    beside(i, n, look)
  }
  const found: number[] = []
  hung.fill(0)
  for (let i = 0; i < tops.length; i++) {
    if (!isFilm(i)) continue
    below(i)
    const fall = tops[i]! - body
    if (tops[i]! - low > WALL * cell || (fall > RISE * cell && depth[i]! < THIN * fall)) found.push(i)
  }
  // From the lowest up, so that one that hangs over another goes down as far as that did.
  found.sort((a, b) => tops[a]! - tops[b]!)
  for (const i of found) {
    below(i)
    tops[i] = Math.min(tops[i]!, low, body)
    hung[i] = 1
  }
}

/** Whether what a flood stained is drawn on the land at a dry cell. Where the edge of the water is carried on well under it (`runAshore`), it stays there: lifted
 * onto the land it drew the water up the slope with it. */
export const onLand = (top: number, land: number, cell: number) => top <= land && land - top < RISE * cell

/** A dry cell beside water carries that water's level on under the land, so the land itself cuts the edge of the water and not the grid. It is as muddy and as
 * white as that water, or a flood would have a clear rim. Beside is across a corner too: a dry cell left up on a hill shares a triangle with the water, and a
 * blue wedge of sea stood up the slope to it. The dry cells beyond those lie at that level too, but take nothing: the sheet between the two, coloured still,
 * came out of the land wherever a slope is hollow at its foot. Water that stands far, in widths of a `cell`, over the lowest beside it has no say: with a wet
 * skin up a cliff in the mean, the water stood up the rock. `looks` gives the foam and the mud of a wet cell and `take` hands them to a dry one. */
export function runAshore(n: number, depth: Float32Array, tops: Float32Array, looks: (i: number) => readonly [number, number], take: (i: number, foam: number, mud: number) => void, cell = Infinity): void {
  const edge: number[] = []
  const isEdge = new Uint8Array(tops.length)
  let [sum, wet, foam, mud, lowest] = [0, 0, 0, 0, 0]
  const sink = (j: number) => { if (depth[j]! > DRY && tops[j]! < lowest) lowest = tops[j]! }
  const mix = (j: number) => {
    if (depth[j]! <= DRY || tops[j]! > lowest + RISE * cell) return
    const [white, brown] = looks(j)
    sum += tops[j]!
    foam += white
    mud += brown
    wet++
  }
  for (let i = 0; i < tops.length; i++) {
    if (depth[i]! > DRY) continue
    lowest = Infinity
    beside(i, n, sink)
    if (lowest === Infinity) continue
    sum = wet = foam = mud = 0
    beside(i, n, mix)
    tops[i] = Math.min(tops[i]!, sum / wet)
    take(i, foam / wet, mud / wet)
    isEdge[i] = 1
    edge.push(i)
  }
  let level = 0
  const carry = (j: number) => { if (!isEdge[j] && depth[j]! <= DRY && tops[j]! > level) tops[j] = level }
  for (const i of edge) {
    level = tops[i]!
    beside(i, n, carry)
  }
}

/** Water runs no faster than this many times the speed of its own waves: in the thinnest of it the sums give more. */
const FASTEST = 2

/** A value of a square field of `n` by `n` at a place given in cells: between the cells, as it is drawn, or all that floats would jump from one to the next. A
 * place beyond the field takes its edge. */
export function between(field: Float32Array, n: number, a: number, b: number, wide = 1, off = 0): number {
  const [x, y] = [Math.max(0, Math.min(n - 1, a || 0)), Math.max(0, Math.min(n - 1, b || 0))]
  const [i, k] = [Math.min(n - 2, Math.floor(x)), Math.min(n - 2, Math.floor(y))]
  const [u, v, j] = [x - i, y - k, k * n + i]
  const at = (c: number) => field[c * wide + off]!
  return (at(j) * (1 - u) + at(j + 1) * u) * (1 - v) + (at(j + n) * (1 - u) + at(j + n + 1) * u) * v
}

/** What the water is like at a place of its square, for what stands or floats there; null beyond it. `tops` is its surface and `runs` its speed. */
export function feltIn(flow: LabFlowingWater, size: number, n: number, tops: Float32Array, runs: Float32Array) {
  return (x: number, z: number): LabWaterFelt | null => {
    const [a, b] = [(x + size / 2) / flow.cell, (z + size / 2) / flow.cell]
    if (!(a >= 0 && b >= 0 && a <= n - 1 && b <= n - 1)) return null
    const mix = (field: Float32Array, wide = 1, off = 0) => between(field, n, a, b, wide, off)
    const [top, land] = [mix(tops), mix(flow.land)]
    // Between deep water and the dry top of a cliff beside it lies the face of the cliff, and water only as far up that as it stands: by the mean of their depths alone a village over the sea
    // stood in a flood, and was washed away before any wave came.
    const deep = Math.min(mix(flow.depth), top - land)
    const depth = deep > DRY ? deep : 0
    const [runX, runZ] = [mix(runs, 2), mix(runs, 2, 1)]
    const slowed = Math.min(1, (FASTEST * Math.sqrt(flow.gravity * depth)) / (Math.hypot(runX, runZ) || 1))
    return { top, depth, land, runX: runX * slowed, runZ: runZ * slowed, flood: depth > 0 && flow.rest[flow.indexOf(x, z)] === 0 }
  }
}

/** How far out the lines of the sea round the square lie, in its sizes: close together near it, for a wave to go on in them. */
const LINES = [...Array.from({ length: 24 }, (_l, k) => ((k + 1) / 24) ** 1.3 * 0.9), 1.3, 2.5, 12]
/** Beyond this, in sizes of the square, the sea is still. */
const CALM = 0.9
/** So far out, in sizes, what the water is like at the edge has gone over into the open sea. */
const OPEN = 0.12
/** And what stands at the edge otherwise than the wave that comes in over it, such as one thrown back that goes out there: over a shorter way it stood off the edge as a dark bank. */
const SETTLES = 0.5
const WIDE = { normal: 3, runs: 2, foam: 1, mud: 1, stain: 1, deepness: 1 } as const

/** What is left of the height of a flood one cell further along the edge of the square, inside the land that stands out of it there. */
const INTO = 0.97

/** How high the water stands over the still sea at each cell of the outline of the square, where a land goes on beyond it; or what it carries there, over nought. A dry cell takes the height of the water
 * beside it along its side: the sheet outside then lies under that land, which cuts it off, and does not break down to the sea in a wall.
 * With `under` it is never higher than what is drawn at that cell itself, where the two are joined. */
export function edgesOf(n: number, level: number, { depth, film }: Pick<LabFlowingWater, 'depth' | 'film'>, field: Float32Array, out: Float32Array, under = false): void {
  for (const [from, by] of [[0, 1], [n * (n - 1), 1], [0, n], [n - 1, n]] as const) {
    const wet = (k: number) => depth[from + k * by]! > Math.min(film, 2 * DRY)
    for (let k = 0; k < n; k++) if (wet(k)) out[from + k * by] = field[from + k * by]! - level
    // Forth, then back: a dry one takes what the water on both sides of it leaves there, the higher of the two.
    let [last, k] = [0, 0]
    for (; k < n; k++) out[from + k * by] = last = wet(k) ? out[from + k * by]! : last * INTO
    for (last = 0, k = n - 1; k >= 0; k--) {
      last = wet(k) ? out[from + k * by]! : last * INTO
      if (!wet(k) && Math.abs(last) > Math.abs(out[from + k * by]!)) out[from + k * by] = last
    }
    if (under) for (k = 0; k < n; k++) if (!wet(k)) out[from + k * by] = Math.min(out[from + k * by]!, field[from + k * by]! - level)
  }
}

/** The sea round the square, joined to its edge: a wave goes on in it and dies away, and one that comes in is seen on its way. Where a land goes on beyond the
 * square, a flood goes on over it as well, until the land rises out of it. */
export function seaRound(size: number, n: number, level: number, fathom: number, flow: LabFlowingWater | null, landRound: () => LabLandShare | undefined = () => undefined) {
  const e = size / 2
  const out = LINES.length
  const across = n + 2 * out
  // The lines run on from those of the square, so a wave that runs along its edge keeps its shape beyond it.
  const lines = [...LINES.map((far) => -e - far * size).reverse(), ...Array.from({ length: n }, (_l, k) => (k / (n - 1)) * size - e), ...LINES.map((far) => e + far * size)]
  const within = (a: number) => a > out && a < out + n - 1
  const inSquare = (a: number) => Math.max(0, Math.min(n - 1, a - out))
  const names = Object.keys(WIDE) as (keyof typeof WIDE)[]
  // One place for each crossing, those of the square too, whose height the ones beside it lean on; only the places round it are drawn.
  const drawn: number[] = []
  const place = new Int32Array(across * across).fill(-1)
  for (let i = 0; i < place.length; i++) if (!within(i % across) || !within(Math.floor(i / across))) place[i] = drawn.push(i) - 1
  const position = new BufferAttribute(new Float32Array(drawn.length * 3), 3)
  const own = Object.fromEntries(names.map((name) => [name, new BufferAttribute(new Float32Array(drawn.length * WIDE[name]), WIDE[name])])) as Record<keyof typeof WIDE, BufferAttribute>
  const beside = new Uint32Array(drawn.length)
  const fade = new Float32Array(drawn.length)
  const near = new Float32Array(drawn.length)
  /** The same where a wave comes in over a side, by how far out a place lies over that side alone, along x and z: how white it still is, and how much of what stands otherwise at the edge than
   * the wave does is still there. By how far out it lies in all, the line through each corner of the square went by another rule than the ones beside it, and stood in the sea as a crease. */
  const nears = new Float32Array(drawn.length * 2)
  const joined = new Float32Array(drawn.length * 2)
  drawn.forEach((i, v) => {
    const [a, b] = [i % across, Math.floor(i / across)]
    const [x, z] = [lines[a]!, lines[b]!]
    position.setXYZ(v, x, level, z)
    own.normal.setXYZ(v, 0, 1, 0)
    own.deepness.setX(v, fathom)
    beside[v] = inSquare(b) * n + inSquare(a)
    const far = Math.max(0, Math.abs(x) - e, Math.abs(z) - e) / size
    const left = 1 - Math.min(1, far / CALM)
    fade[v] = left * left * (3 - 2 * left)
    near[v] = 1 - Math.min(1, far / OPEN)
    ;[x, z].forEach((o, k) => {
      const out1 = Math.max(0, Math.abs(o) - e) / size
      const held = 1 - Math.min(1, out1 / SETTLES)
      nears[2 * v + k] = 1 - Math.min(1, out1 / OPEN)
      // Level at the edge itself, or the water would fall off steeply right where the two meet.
      joined[2 * v + k] = held * held * (3 - 2 * held)
    })
  })
  const index: number[] = []
  for (let b = 0; b < across - 1; b++) for (let a = 0; a < across - 1; a++) {
    if (a >= out && a < out + n - 1 && b >= out && b < out + n - 1) continue
    const i = b * across + a
    const [p, q, s, t] = [place[i]!, place[i + 1]!, place[i + across]!, place[i + across + 1]!]
    index.push(p, s, q, q, s, t)
  }
  const geometry = new BufferGeometry()
  geometry.setAttribute('position', position)
  for (const name of names) geometry.setAttribute(name, own[name])
  geometry.setIndex(index)

  /** False at first, so that it takes on the depth at the square's edge before anything moves: shallows ended at a straight line there. */
  let calm = false
  const lifts = new Float32Array(across * across)
  /** Which side of the square each place lies beyond: left, right, back or front of it, the first that holds, and the places beside it with how far apart they lie. */
  const beyond = new Uint8Array(drawn.length)
  const besides = new Uint32Array(drawn.length * 4)
  const [wideX, wideZ] = [new Float64Array(drawn.length), new Float64Array(drawn.length)]
  /** How many cells each place lies out from the square along x and z, below nought to the left and the back. */
  const outs = new Float32Array(drawn.length * 2)
  drawn.forEach((i, v) => {
    const [a, b] = [i % across, Math.floor(i / across)]
    // As the card holds them: what a wave has gone is counted from there.
    const [x, z] = [position.getX(v), position.getZ(v)]
    beyond[v] = x < -e ? 1 : x > e ? 2 : 0
    outs.set([x, z].map((o) => (Math.sign(o) * Math.max(0, Math.abs(o) - e) * (n - 1)) / size), 2 * v)
    if (z < -e) beyond[v]! |= 4
    else if (z > e) beyond[v]! |= 8
    const [l, r, k, f] = [Math.max(0, a - 1), Math.min(across - 1, a + 1), Math.max(0, b - 1), Math.min(across - 1, b + 1)]
    besides.set([b * across + l, b * across + r, k * across + a, f * across + a], v * 4)
    wideX[v] = lines[r]! - lines[l]!
    wideZ[v] = lines[f]! - lines[k]!
  })
  /** How high the water stands along the edge, and how high the land lies at each place beyond it: worked out anew when something digs it. */
  const [edges, muddy, stained] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n)]
  const spread = spreadOf(n)
  const under = new Float32Array(drawn.length)
  let surveyed = -1
  function survey(land: LabLandShare) {
    if (surveyed === land.dug) return
    surveyed = land.dug
    calm = false
    for (let v = 0; v < drawn.length; v++) under[v] = land.heightAt(position.getX(v), position.getZ(v))
  }
  /** Whether water stands at a cell that is sea at rest. A lake or a flood on land ends with its square: beyond it lies land, and not more of them. */
  const open = (c: number) => flow!.rest[c]! > 0 && flow!.depth[c]! > DRY
  /** `tops` is the surface of the square; what it carries is given on. */
  function update(tops: Float32Array, carried: LabCarried) {
    if (!flow) return
    const { rest, depth } = flow
    const land = landRound()
    if (land) {
      survey(land)
      edgesOf(n, level, flow, tops, edges, true)
      edgesOf(n, 0, flow, carried.mud, muddy)
      // A flood is drawn as one by what it stained. Without that it was clean sea from the edge on, and its froth, brown inside, began there as a white line.
      edgesOf(n, 0, flow, carried.stain, stained)
      spread.take(flow, edges, DRY)
    }
    const { left, right, back, front } = { left: flow.offshore('left'), right: flow.offshore('right'), back: flow.offshore('back'), front: flow.offshore('front') }
    const comes = !!(left || right || back || front)
    const inward = (left ? 1 : 0) | (right ? 2 : 0) | (back ? 4 : 0) | (front ? 8 : 0)
    const at = position.array
    /** The waves that come in over each side, along which way a place lies out from it, how far, and how high they stand at the edge itself. */
    const sides = [[left, 1, 0, -1], [right, 2, 0, 1], [back, 4, 1, -1], [front, 8, 1, 1]] as const
    const atEdge = sides.map(([wave]) => wave?.(0) ?? 0)
    /** The first of those sides that a place lies beyond; -1 where none does. */
    const sideOf = (v: number) => (beyond[v]! & inward ? sides.findIndex(([wave, bit]) => wave && beyond[v]! & bit) : -1)
    const [foams, muds, flows, normals, deeps, stains] = [own.foam.array, own.mud.array, own.runs.array, own.normal.array, own.deepness.array, own.stain.array]
    let moved = false
    for (let v = 0; v < drawn.length; v++) {
      const c = beside[v]!
      const here = (!!land || rest[c]! > 0) && depth[c]! > DRY
      const edge = land ? spread.at(c, outs[2 * v]!, outs[2 * v + 1]!, edges[c]!) : here ? tops[c]! - level : 0
      const side = comes ? sideOf(v) : -1
      let lift = edge * fade[v]!
      if (side >= 0) {
        const [wave, , along, way] = sides[side]!
        // It begins at what is drawn at the edge, whatever that is, and goes over into the wave on its way.
        lift = (wave!(way * at[3 * v + 2 * along]! - e) + (edge - atEdge[side]!) * joined[2 * v + along]!) * fade[v]!
      }
      const mud = land ? muddy[c]! * fade[v]! ** 2 : here ? carried.mud[c]! * fade[v]! ** 2 : 0
      if (lift > 1e-4 || lift < -1e-4 || mud > 1e-3) moved = true
      lifts[drawn[v]!] = lift
      muds[v] = mud
    }
    if (!moved && calm) return
    calm = !moved
    // The line of cells just inside the edge, for the slope at the edge.
    for (let k = 0; k < n; k++) for (const [a, b] of [[1, k], [n - 2, k], [k, 1], [k, n - 2]] as const) {
      const c = b * n + a
      if (within(a + out) && within(b + out)) lifts[(b + out) * across + a + out] = open(c) || (land && depth[c]! > DRY) ? tops[c]! - level : 0
    }
    for (let v = 0; v < drawn.length; v++) {
      const c = beside[v]!
      const dx = (lifts[besides[4 * v + 1]!]! - lifts[besides[4 * v]!]!) / wideX[v]!
      const dz = (lifts[besides[4 * v + 3]!]! - lifts[besides[4 * v + 2]!]!) / wideZ[v]!
      const long = 1 / Math.sqrt(dx * dx + 1 + dz * dz)
      normals[3 * v] = -dx * long
      normals[3 * v + 1] = long
      normals[3 * v + 2] = -dz * long
      at[3 * v + 1] = level + lifts[drawn[v]!]!
      const share = near[v]!
      // Beside a wave that runs along the edge its crest goes on outside, and dies away with its height; over a side that one comes in by, it is not drawn out behind it.
      const side = comes ? sideOf(v) : -1
      foams[v] = carried.foam[c]! * (comes ? fade[v]! ** 2 * (side < 0 ? 1 : nears[2 * v + sides[side]![2]]!) : share)
      flows[2 * v] = carried.runs[2 * c]! * share
      flows[2 * v + 1] = carried.runs[2 * c + 1]! * share
      stains[v] = land ? stained[c]! * fade[v]! ** 2 : 0
      // Dry land at the edge has the open sea beyond it, where nothing is known of a land there.
      deeps[v] = land ? Math.max(0, at[3 * v + 1]! - under[v]!) : depth[c]! > DRY ? fathom + (depth[c]! - fathom) * share : fathom
    }
    position.needsUpdate = true
    for (const name of names) own[name].needsUpdate = true
  }
  return { geometry, update }
}
