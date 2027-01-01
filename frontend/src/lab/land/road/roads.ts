import { BufferAttribute, BufferGeometry, Color } from 'three'
import type { LabRoadLine, LabRoadPoint, LabRoadRules, LabRoadsMade, LabRoadStep } from '../../../types/lab/land'
import { join } from './join'

// The roads between villages (ADR-0195): built on the ground every few metres, so that they follow each hill and hollow, ended where houses begin, and carried
// over a river on a bridge. Across its width a road is level, as roads are: on a slope its lower side stands on a bank. Laid on the ground as a cloth is, it lay as
// steep as the hill, and the hill came through it.

/** In metres: how wide a road is, how far above the ground it lies, and how often it is told its height. */
const [WIDE, OVER, STEP] = [7, 0.4, 2]
/** The surface is so many strips side by side, and the ground is asked at so many places across it. */
const [STRIPS, ACROSS] = [2, 5]
/** It goes on among houses for at most so many metres to meet a street of theirs, and lies so far above the ground there. */
const [ENTERS, LOW] = [90, 0.05]
/** The most a road leans to the side, in metres a metre. */
const LEANS = 0.06
/** Dips and bumps shorter than this to each side are evened out, in steps. */
const EVENS = 4
/** From one place to the next a road climbs no steeper than its way does on the whole, and so much more, in metres a metre. */
const STEEPER = 0.06
/** For that it is filled up by no more than this, in metres: where the ground goes up a wall, so does the road. Where it goes on from a street it is not,
 * and comes down to that over so many steps: a street lies on the ground. */
const [FILLS, BEGINS] = [3, 10]
/** A hollow across its way is filled by no more than this, in metres: a gully it goes down into. */
const HOLLOW = 4
/** Nor does it stand higher over the ground under its middle than this for what rises beside it: along the foot of a cliff the rock takes a little of its width. */
const WALLED = 4
/** A side that stands higher than this over the ground has a bank, which goes out by so much of its height, and no farther than so many metres. */
const [OPEN, SLOPES, BANK] = [0.7, 0.5, 2.5]
/** A road longer than so many steps has longer ones: cut off there, it ended in the middle of a field. */
const MOST_STEPS = 6000
/** No shorter piece of road is laid, and no wider water is bridged, in metres. */
const [SHORTEST, SPAN] = [30, 120]
/** Ground that falls to the water faster than this, in metres a metre, is the wall of a gorge. */
const STEEP = 0.25
/** A deck stands this far above the water at its middle, is this thick and has walls this high; its piers stand so far apart. */
const [CLEAR, DECK, WALL, PIERS] = [2.5, 0.9, 0.9, 14]
/** Ground less than this above the water is taken for water, in metres. */
const SHORE = 0.3
const [ASPHALT, STONE, EARTH] = [new Color('#4d4b48'), new Color('#9b948a'), new Color('#8b8069')]

type Ground = { heightAt(x: number, z: number): number }
type Point = LabRoadPoint
type Corner = readonly [number, number, number]

/** The places along a line, each with the ground under it, so many metres apart. */
function pointsOf(line: LabRoadLine, rules: LabRoadRules, ground: Ground): Point[] {
  const { metre, level } = rules
  const out: Point[] = []
  const at = (x: number, z: number) => {
    const y = ground.heightAt(x, z)
    const wet = level !== null && y < level + SHORE * metre
    out.push({ x, z, y, leans: 0, over: OVER, on: rules.own(x, z) ? 'own' : wet ? 'water' : rules.closed(x, z) ? 'houses' : 'land' })
  }
  if (line.length < 4) return out
  at(line[0]!, line[1]!)
  let whole = 0
  for (let i = 0; i + 3 < line.length; i += 2) whole += Math.hypot(line[i + 2]! - line[i]!, line[i + 3]! - line[i + 1]!)
  const step = Math.max(STEP * metre, whole / MOST_STEPS)
  for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const long = Math.hypot(bx - ax, bz - az)
    if (!(long > 0)) continue
    const steps = Math.ceil(long / step)
    for (let k = 1; k <= steps; k++) at(ax + ((bx - ax) * k) / steps, az + ((bz - az) * k) / steps)
  }
  return out
}

/** Among houses a road goes on until it meets one of their streets, and comes down to it: it ended at the first garden, in the open, and the street somewhere beside it. Where it meets
 * none it ends where the houses begin. */
function enter(points: Point[], { meets }: LabRoadRules) {
  if (!meets) return
  const most = ENTERS / STEP
  // A gap in a village is crossed by its own streets.
  for (let i = 1, from = 0; i < points.length; i++) {
    if (points[i]!.on === 'land') { if (points[i - 1]!.on !== 'land') from = i } else if (points[i]!.on === 'houses' && points[i - 1]!.on === 'land' && from && points[from - 1]!.on === 'houses' && i - from <= most) {
      for (let k = from; k < i; k++) points[k]!.on = 'houses'
    }
  }
  points.map((p) => p.on).forEach((on, i, was) => {
    for (const way of [1, -1] as const) {
      if (on !== 'land' || was[i + way] !== 'houses') continue
      let met = i
      for (let k = i; was[k] === (k === i ? 'land' : 'houses') && Math.abs(k - i) <= most; k += way) if (meets(points[k]!.x, points[k]!.z)) { met = k; break }
      const there = points[met]!
      if (met === i && !meets(there.x, there.z)) continue
      for (let k = i; k !== met + way; k += way) points[k]!.on = 'land'
      for (let k = 0; k <= EVENS && points[met - way * k]; k++) points[met - way * k]!.over = Math.min(points[met - way * k]!.over, LOW + ((OVER - LOW) * k) / EVENS)
    }
  })
}

const apart = (a: Point, b: Point) => Math.hypot(b.x - a.x, b.z - a.z)

/** 1 where a road meets a street that is drawn on the ground, and less and less before it. */
const metOf = (p: Point) => (OVER - p.over) / (OVER - LOW)

/** Gives each place on land the height of a road that is built there: over the ground on the whole of its width, and even along its way. */
function build(points: Point[], { metre, street }: LabRoadRules, ground: Ground) {
  const half = (WIDE / 2) * metre
  const last = points.length - 1
  const grounds = points.map((p, i) => {
    if (p.on !== 'land') return null
    const [ax, az] = asideAt(points, i)
    return Array.from({ length: ACROSS }, (_v, k) => { const s = ((2 * k) / (ACROSS - 1) - 1) * half; return [s, ground.heightAt(p.x + ax * s, p.z + az * s)] as const })
  })
  const falls = grounds.map((sides) => (sides ? Math.max(-LEANS, Math.min(LEANS, (sides[ACROSS - 1]![1] - sides[0]![1]) / (2 * half))) : 0))
  const need = points.map((p, i) => {
    const sides = grounds[i]
    if (!sides) return p.y
    // It turns over from one side to the other by and by. At its ends it lies level, as what it joins may run any way.
    const some = falls.slice(Math.max(0, i - EVENS), i + EVENS + 1)
    p.leans = (some.reduce((sum, by) => sum + by, 0) / some.length) * Math.min(1, Math.min(i, last - i) / EVENS)
    // Where it meets a street that is drawn on the ground it lies as that does.
    const slope = (sides[ACROSS - 1]![1] - sides[0]![1]) / (2 * half)
    p.leans += (slope - p.leans) * metOf(p)
    return Math.min(p.y + WALLED * metre, Math.max(...sides.map(([s, y]) => y - p.leans * s)))
  })
  // Before its first place and after its last a road is taken to go on as it does there, or its end came out as high as the steps before it.
  const more = 3 * EVENS
  const on = Array.from({ length: points.length + 2 * more }, (_v, k) => {
    const i = k - more
    return i < 0 ? 2 * need[0]! - need[Math.min(last, -i)]! : i > last ? 2 * need[last]! - need[Math.max(0, 2 * last - i)]! : need[i]!
  })
  const over = (of: readonly number[], pick: (some: readonly number[]) => number, reach: number) => of.map((_y, i) => pick(of.slice(Math.max(0, i - reach), i + reach + 1)))
  // Hollows are filled, and the edges of what fills them are rounded off.
  const filled = over(over(on, (some) => Math.max(...some), EVENS), (some) => Math.min(...some), EVENS)
  const even = over(filled, (some) => some.reduce((sum, y) => sum + y, 0) / some.length, EVENS >> 1)
  const low = points.map((p, i) => need[i]! + Math.min(HOLLOW * metre, Math.max(0, even[i + more]! - need[i]!)) * (1 - metOf(p)))
  const high = low.slice()
  // Rough ground made a saw of it, up and down by a man's height within a few steps: between two teeth it is filled up.
  const climbs = points.map((_p, i) => Math.abs(on[i + 2 * more]! - on[i]!) / (2 * more * STEP * metre) + STEEPER)
  for (let i = 1; i <= last; i++) high[i] = Math.max(high[i]!, high[i - 1]! - climbs[i]! * apart(points[i - 1]!, points[i]!))
  for (let i = last - 1; i >= 0; i--) high[i] = Math.max(high[i]!, high[i + 1]! - climbs[i]! * apart(points[i]!, points[i + 1]!))
  const by = high.map((y, i) => Math.min(y - low[i]!, FILLS * metre))
  const [first, end] = [0, last].map((i) => (street?.(points[i]!.x, points[i]!.z) ? by[i]! : 0)) as [number, number]
  points.forEach((p, i) => { if (p.on === 'land') p.y = low[i]! + (1 - metOf(p)) * Math.max(0, by[i]! - first * Math.max(0, 1 - i / BEGINS) - end * Math.max(0, 1 - (last - i) / BEGINS)) })
}

const dry = (p: Point | undefined) => p?.on === 'land' || p?.on === 'houses'

/** From a bank, back up the wall of a gorge to where the ground is level again. */
function rimOf(points: Point[], bank: number, way: 1 | -1): number {
  let i = bank
  while (dry(points[i + way]) && points[i + way]!.y - points[i]!.y > STEEP * apart(points[i]!, points[i + way]!)) i += way
  return i
}

/** Makes a bridge of each narrow water that a road leads to: a deck from rim to rim, arched where they are low. It may land among houses. */
function bridge(points: Point[], { metre, level }: LabRoadRules) {
  for (let i = 1; i < points.length; i++) {
    if (points[i]!.on !== 'water' || !dry(points[i - 1])) continue
    let end = i
    while (points[end]?.on === 'water') end++
    if (!dry(points[end])) continue
    const [lo, hi] = [rimOf(points, i - 1, -1), rimOf(points, end, 1)]
    const [from, to] = [points[lo]!, points[hi]!]
    const led = [points[lo - 1], from, to, points[hi + 1]].some((p) => p?.on === 'land')
    if (!led || apart(from, to) > SPAN * metre) continue
    const rise = Math.max(0, level! + CLEAR * metre - (from.y + to.y) / 2)
    for (let k = lo; k <= hi; k++) {
      const t = (k - lo) / (hi - lo)
      points[k] = { ...points[k]!, leans: 0, y: from.y + (to.y - from.y) * t + rise * Math.sin(t * Math.PI), on: 'bridge' }
    }
    i = hi
  }
}

/** The unbroken pieces of a road that are long enough to be one. A short road that nothing breaks was planned so: it joins two others. */
function piecesOf(points: Point[], metre: number): Point[][] {
  const out: Point[][] = [[]]
  for (const p of points) {
    if (p.on === 'land' || p.on === 'bridge') out[out.length - 1]!.push(p)
    else if (out[out.length - 1]!.length) out.push([])
  }
  return out.filter((piece) => piece.length > 1 && (piece.length === points.length || apart(piece[0]!, piece[piece.length - 1]!) >= SHORTEST * metre))
}

function builder() {
  const position: number[] = []
  const color: number[] = []
  const index: number[] = []
  const corner = ([x, y, z]: Corner, tint: Color) => {
    position.push(x, y, z)
    color.push(tint.r, tint.g, tint.b)
    return position.length / 3 - 1
  }
  /** Four corners in turn: two at one end, then the two at the other. */
  const quad = (tint: Color, a: Corner, b: Corner, c: Corner, d: Corner) => {
    const [i, j, k, l] = [a, b, c, d].map((p) => corner(p, tint)) as [number, number, number, number]
    index.push(i, k, j, j, k, l)
  }
  return { position, color, index, quad }
}
type Builder = ReturnType<typeof builder>

/** One step of a road from one place to the next: its surface, its banks where it stands over the ground, and under a bridge its sides, walls and a pier now and then. */
function lay(out: Builder, a: Point, b: Point, [across, onward]: readonly [Aside, Aside], rules: LabRoadRules, ground: Ground, pier: boolean): LabRoadStep | null {
  const { metre } = rules
  const long = apart(a, b) || 1
  const [nx, nz] = [-(b.z - a.z) / long, (b.x - a.x) / long]
  const carried = a.on === 'bridge' && b.on === 'bridge'
  const at = (p: Point, side: number, lift = p.over): Corner => {
    const [ax, az] = p === a ? across : onward
    const [x, z] = [p.x + ax * side * metre, p.z + az * side * metre]
    return [x, p.y + (p.leans * side + lift) * metre, z]
  }
  const half = WIDE / 2
  for (let s = 0; s < STRIPS; s++) {
    const [from, to] = [half - (s / STRIPS) * WIDE, half - ((s + 1) / STRIPS) * WIDE]
    out.quad(ASPHALT, at(a, from), at(a, to), at(b, from), at(b, to))
  }
  if (!carried) {
    let bank = 0
    for (const side of [half, -half]) {
      const [top, next] = [at(a, side), at(b, side)]
      const high = Math.max(top[1] - ground.heightAt(top[0], top[2]), next[1] - ground.heightAt(next[0], next[2])) / metre
      bank = Math.max(bank, Math.min(BANK, SLOPES * high))
      if (high < OPEN) continue
      const foot = (p: Point): Corner => {
        const out = Math.sign(side) * Math.min(BANK, SLOPES * high)
        const [x, , z] = at(p, side + out)
        return [x, Math.min(ground.heightAt(x, z), p.y) - 0.3 * metre, z]
      }
      out.quad(EARTH, top, foot(a), next, foot(b))
    }
    // Aside is to the right of the way it goes, as surface.ts counts it.
    return { ax: a.x, az: a.z, ay: a.y + a.over * metre, aLeans: a.leans, bx: b.x, bz: b.z, by: b.y + b.over * metre, bLeans: b.leans, half: half * metre, bank: bank * metre }
  }
  for (const side of [half, -half]) out.quad(STONE, at(a, side, OVER + WALL), at(a, side, OVER - DECK), at(b, side, OVER + WALL), at(b, side, OVER - DECK))
  out.quad(STONE, at(a, half, OVER - DECK), at(a, -half, OVER - DECK), at(b, half, OVER - DECK), at(b, -half, OVER - DECK))
  if (!pier) return null
  const foot = ground.heightAt(a.x, a.z) - metre
  const [tx, tz] = [(b.x - a.x) / long, (b.z - a.z) / long]
  const post = (side: number, fore: number, y: number): Corner => [a.x + nx * side * metre + tx * fore * metre, y, a.z + nz * side * metre + tz * fore * metre]
  const [w, t, top] = [half * 0.7, 1, a.y + (OVER - DECK) * metre]
  const round = [[w, -t], [w, t], [-w, t], [-w, -t], [w, -t]] as const
  for (let i = 0; i < 4; i++) {
    const [[s, f], [s2, f2]] = [round[i]!, round[i + 1]!]
    out.quad(STONE, post(s, f, top), post(s, f, foot), post(s2, f2, top), post(s2, f2, foot))
  }
  return null
}

type Aside = readonly [number, number]
/** Which way is aside at a place of a road: across the line from the place before it to the place after, so that the steps of a bend meet and do not fan out. */
function asideAt(piece: readonly Point[], i: number): Aside {
  const [a, b] = [piece[Math.max(0, i - 1)]!, piece[Math.min(piece.length - 1, i + 1)]!]
  const long = apart(a, b) || 1
  return [-(b.z - a.z) / long, (b.x - a.x) / long]
}

export function roadsOf(lines: readonly LabRoadLine[], rules: LabRoadRules, ground: Ground): LabRoadsMade | null {
  const out = builder()
  const steps: LabRoadStep[] = []
  const decks: number[] = []
  const every = Math.max(1, Math.round(PIERS / STEP))
  const roads = lines.map((line) => pointsOf(line, rules, ground)).filter((points) => points.length > 1)
  for (const points of roads) enter(points, rules)
  for (const points of roads) build(points, rules, ground)
  join(roads, WIDE * rules.metre, rules.metre)
  for (const points of roads) {
    bridge(points, rules)
    for (const piece of piecesOf(points, rules.metre)) {
      let carried = 0
      for (let i = 1; i < piece.length; i++) {
        const [a, b] = [piece[i - 1]!, piece[i]!]
        carried = a.on === 'bridge' ? carried + 1 : 0
        const from = out.index.length
        const step = lay(out, a, b, [asideAt(piece, i - 1), asideAt(piece, i)], rules, ground, carried % every === Math.ceil(every / 2))
        if (step) steps.push(step)
        else for (let k = from; k < out.index.length; k++) decks.push(out.index[k]!)
      }
    }
  }
  if (!out.index.length) return null
  const g = new BufferGeometry()
  g.setAttribute('position', new BufferAttribute(new Float32Array(out.position), 3))
  g.setAttribute('color', new BufferAttribute(new Float32Array(out.color), 3))
  g.setIndex(out.index)
  g.computeVertexNormals()
  return { geometry: g, steps, decks: Uint32Array.from(decks) }
}
