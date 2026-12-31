import { BufferAttribute, BufferGeometry, Color } from 'three'
import type { LabRoadLine, LabRoadRules } from '../../../types/lab/land'

// The roads between villages (ADR-0195): laid on the ground every few metres, so that they follow each hill and hollow, ended where houses begin, and carried
// over a river on a bridge.

/** In metres: how wide a road is, how far above the ground it lies, and how often it is told its height. */
const [WIDE, OVER, STEP] = [7, 0.4, 2]
/** The surface is so many strips side by side, each on the ground by itself: in two, a hill poked through between them. */
const STRIPS = 4
/** A road is at most this many steps long. */
const MOST_STEPS = 2000
/** No shorter piece of road is laid, and no wider water is bridged, in metres. */
const [SHORTEST, SPAN] = [30, 120]
/** Ground that falls to the water faster than this, in metres a metre, is the wall of a gorge. */
const STEEP = 0.25
/** A deck stands this far above the water at its middle, is this thick and has walls this high; its piers stand so far apart. */
const [CLEAR, DECK, WALL, PIERS] = [2.5, 0.9, 0.9, 14]
/** Ground less than this above the water is taken for water, in metres. */
const SHORE = 0.3
const [ASPHALT, STONE] = [new Color('#4d4b48'), new Color('#9b948a')]

type Ground = { heightAt(x: number, z: number): number }
interface Point { x: number; z: number; y: number; on: 'land' | 'water' | 'bridge' | 'houses' | 'own' }
type Corner = readonly [number, number, number]

/** The places along a line, each with the ground under it, so many metres apart. */
function pointsOf(line: LabRoadLine, rules: LabRoadRules, ground: Ground): Point[] {
  const { metre, level } = rules
  const out: Point[] = []
  const at = (x: number, z: number) => {
    const y = ground.heightAt(x, z)
    const wet = level !== null && y < level + SHORE * metre
    out.push({ x, z, y, on: rules.own(x, z) ? 'own' : wet ? 'water' : rules.closed(x, z) ? 'houses' : 'land' })
  }
  if (line.length < 4) return out
  at(line[0]!, line[1]!)
  for (let i = 0; i + 3 < line.length && out.length < MOST_STEPS; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const long = Math.hypot(bx - ax, bz - az)
    if (!(long > 0)) continue
    const steps = Math.min(MOST_STEPS, Math.ceil(long / (STEP * metre)))
    for (let k = 1; k <= steps; k++) at(ax + ((bx - ax) * k) / steps, az + ((bz - az) * k) / steps)
  }
  return out
}

const apart = (a: Point, b: Point) => Math.hypot(b.x - a.x, b.z - a.z)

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
      points[k] = { ...points[k]!, y: from.y + (to.y - from.y) * t + rise * Math.sin(t * Math.PI), on: 'bridge' }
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

/** One step of a road from one place to the next: its surface in two halves, and under a bridge its sides, walls and a pier now and then. */
function lay(out: Builder, a: Point, b: Point, [across, onward]: readonly [Aside, Aside], rules: LabRoadRules, ground: Ground, pier: boolean) {
  const { metre } = rules
  const long = apart(a, b) || 1
  const [nx, nz] = [-(b.z - a.z) / long, (b.x - a.x) / long]
  const carried = a.on === 'bridge' && b.on === 'bridge'
  const at = (p: Point, side: number, lift = OVER): Corner => {
    const [ax, az] = p === a ? across : onward
    const [x, z] = [p.x + ax * side * metre, p.z + az * side * metre]
    return [x, (p.on === 'bridge' ? p.y : ground.heightAt(x, z)) + lift * metre, z]
  }
  const half = WIDE / 2
  for (let s = 0; s < STRIPS; s++) {
    const [from, to] = [half - (s / STRIPS) * WIDE, half - ((s + 1) / STRIPS) * WIDE]
    out.quad(ASPHALT, at(a, from), at(a, to), at(b, from), at(b, to))
  }
  if (!carried) return
  for (const side of [half, -half]) out.quad(STONE, at(a, side, OVER + WALL), at(a, side, OVER - DECK), at(b, side, OVER + WALL), at(b, side, OVER - DECK))
  out.quad(STONE, at(a, half, OVER - DECK), at(a, -half, OVER - DECK), at(b, half, OVER - DECK), at(b, -half, OVER - DECK))
  if (!pier) return
  const foot = ground.heightAt(a.x, a.z) - metre
  const [tx, tz] = [(b.x - a.x) / long, (b.z - a.z) / long]
  const post = (side: number, fore: number, y: number): Corner => [a.x + nx * side * metre + tx * fore * metre, y, a.z + nz * side * metre + tz * fore * metre]
  const [w, t, top] = [half * 0.7, 1, a.y + (OVER - DECK) * metre]
  const round = [[w, -t], [w, t], [-w, t], [-w, -t], [w, -t]] as const
  for (let i = 0; i < 4; i++) {
    const [[s, f], [s2, f2]] = [round[i]!, round[i + 1]!]
    out.quad(STONE, post(s, f, top), post(s, f, foot), post(s2, f2, top), post(s2, f2, foot))
  }
}

type Aside = readonly [number, number]
/** Which way is aside at a place of a road: across the line from the place before it to the place after, so that the steps of a bend meet and do not fan out. */
function asideAt(piece: readonly Point[], i: number): Aside {
  const [a, b] = [piece[Math.max(0, i - 1)]!, piece[Math.min(piece.length - 1, i + 1)]!]
  const long = apart(a, b) || 1
  return [-(b.z - a.z) / long, (b.x - a.x) / long]
}

export function roadsOf(lines: readonly LabRoadLine[], rules: LabRoadRules, ground: Ground): BufferGeometry | null {
  const out = builder()
  const every = Math.max(1, Math.round(PIERS / STEP))
  for (const line of lines) {
    const points = pointsOf(line, rules, ground)
    bridge(points, rules)
    for (const piece of piecesOf(points, rules.metre)) {
      let carried = 0
      for (let i = 1; i < piece.length; i++) {
        const [a, b] = [piece[i - 1]!, piece[i]!]
        carried = a.on === 'bridge' ? carried + 1 : 0
        lay(out, a, b, [asideAt(piece, i - 1), asideAt(piece, i)], rules, ground, carried % every === Math.ceil(every / 2))
      }
    }
  }
  if (!out.index.length) return null
  const g = new BufferGeometry()
  g.setAttribute('position', new BufferAttribute(new Float32Array(out.position), 3))
  g.setAttribute('color', new BufferAttribute(new Float32Array(out.color), 3))
  g.setIndex(out.index)
  g.computeVertexNormals()
  return g
}
