import { BufferAttribute, BufferGeometry } from 'three'
import { DRY } from './water'
import type { LabCarried, LabFlowingWater, LabWaterFelt } from '../../types/lab'

// What the Lab's water carries (foam, and the mud of a flood) and the sea it stands in: the parts of its look that need the flow and not only its height.

/** Foam is made where the front of a wave is steeper than this, and where a thin sheet runs faster than its own waves; so much is left after a second. */
export const STEEP = 0.28
export const FOAM_KEPT = 0.75
/** Even a breaking wave shows water through its foam. */
export const MOST_FOAM = 0.85
/** A flood whose speed is so much of that of its own waves is white at its front, and by so much more it is as white as that gets. */
const [LEADS, LEADING, LEAD] = [0.35, 0.8, 0.7]
/** Water that runs over dry land faster than this takes up soil, and lets it settle again slowly. */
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

const share = (past: number, over: number) => Math.max(0, Math.min(1, past / over))

/** Foam and mud are made by the flow and go along with it. `tops` is the surface of the water. */
export function carriedBy(flow: LabFlowingWater, n: number, tops: Float32Array, natural: () => boolean = () => false) {
  const [foam, mud, was, runs] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n * 2)]
  /** Where water has stood on land that is dry at rest, and how long ago. */
  const stain = new Float32Array(n * n)
  // Mud is left on a country, not on a rock in the sea: how strongly goes by how much of the water's square is land that is dry at rest.
  const inland = Math.max(0, Math.min(1, (flow.rest.reduce((dry, d) => dry + (d === 0 ? 1 : 0), 0) / flow.rest.length - 0.2) / 0.3))
  // And the sea stirs up little on a rock in it, where big waves would else turn the whole of it to mud.
  const churns = 0.15 + 0.85 * inland
  const { cell, depth, rest } = flow
  const shoal = SHOAL * rest.reduce((most, d) => Math.max(most, d), DRY)
  const sea = rest.some((d) => d > DRY)
  /** Each cell takes what was where its water came from. */
  function along(field: Float32Array, dt: number) {
    was.set(field)
    for (let i = 0; i < field.length; i++) {
      if (depth[i]! <= DRY) { field[i] = 0; continue }
      const x = Math.max(0, Math.min(n - 1.001, (i % n) - (runs[2 * i]! * dt) / cell))
      const z = Math.max(0, Math.min(n - 1.001, Math.floor(i / n) - (runs[2 * i + 1]! * dt) / cell))
      const [x0, z0] = [Math.floor(x), Math.floor(z)]
      const [u, v, j] = [x - x0, z - z0, z0 * n + x0]
      field[i] = (was[j]! * (1 - u) + was[j + 1]! * u) * (1 - v) + (was[j + n]! * (1 - u) + was[j + n + 1]! * u) * v
    }
  }
  /** Whether any foam or mud is left that is seen to fade. */
  let fading = false
  return {
    foam, mud, runs, stain,
    get still() { return !fading },
    update(dt: number) {
      fading = false
      for (let i = 0; i < depth.length; i++) {
        // Nothing is known of what flows over the edge itself: the outer cells go as the ones beside them.
        const x = i % n
        const inner = i + (x === 0 ? 1 : x === n - 1 ? -1 : 0) + (i < n ? n : i >= n * (n - 1) ? -n : 0)
        runs[2 * i] = flow.runX(inner)
        runs[2 * i + 1] = flow.runZ(inner)
      }
      along(foam, dt)
      along(mud, dt)
      const [foamKept, mudKept] = [FOAM_KEPT ** dt, MUD_KEPT ** dt]
      const stained = STAIN_KEPT ** dt
      // Whether there is water here to flood from: a sea or a river, or on a land a lake that the page filled, which may be after this was made. What is only
      // poured onto a dry floor, or let out of a tank, stays clear.
      const waters = sea || (natural() && flow.start.some((d) => d > DRY))
      for (let i = 0; i < depth.length; i++) {
        const d = depth[i]!
        stain[i] = rest[i] === 0 && d > flow.film ? Math.min(1, stain[i]! + d / flow.film * dt * inland) : stain[i]! * stained
        if (d <= DRY) continue
        const x = i % n
        const [l, r, b, f] = [x > 0 ? i - 1 : i, x < n - 1 ? i + 1 : i, i >= n ? i - n : i, i < n * (n - 1) ? i + n : i]
        const wet = (j: number) => (depth[j]! > DRY ? tops[j]! : tops[i]!)
        const steep = Math.hypot(wet(r) - wet(l), wet(f) - wet(b)) / (2 * cell)
        const speed = Math.hypot(runs[2 * i]!, runs[2 * i + 1]!)
        // Water that runs together breaks; the back of a wave, which runs apart, is as steep at times and smooth.
        const together = -(runs[2 * r]! - runs[2 * l]! + runs[2 * f + 1]! - runs[2 * b + 1]!) / (2 * cell)
        // The outer cells are pushed from outside, which is no breaking.
        const inside = Math.min(x, n - 1 - x, Math.floor(i / n), n - 1 - Math.floor(i / n)) > 3
        const breaks = inside && together > 0 ? Math.min(1, together * 3) * Math.max(0, (steep - STEEP) / STEEP) : 0
        const races = 0.5 * Math.max(0, speed / Math.sqrt(flow.gravity * d) - 1.1)
        // A film that runs off a hill is as steep and as fast, and is no breaking wave.
        const fall = Math.hypot(flow.land[r]! - flow.land[l]!, flow.land[f]! - flow.land[b]!) / (2 * cell)
        const sheet = Math.max(0, Math.min(1, (fall - HILL[0]) / (HILL[1] - HILL[0]))) * Math.max(0, 1 - d / (SHEET * flow.film))
        const body = Math.min(1, d / (3 * flow.film)) * (1 - sheet)
        const scour = Math.max(0, 1 - rest[i]! / shoal) * Math.min(1, Math.max(0, speed - SCOURS) / 3) * body
        const flooded = waters && rest[i] === 0 && flow.start[i]! <= DRY
        const lead = flooded && inside ? share(speed / Math.sqrt(flow.gravity * d) - LEADS, LEADING) * LEAD : 0
        foam[i] = Math.min(MOST_FOAM, Math.max(foam[i]! * foamKept * (1 - sheet), Math.min(MOST_FOAM, breaks + races + lead) * body))
        const soil = flooded ? Math.max(share((flow.land[i]! - flow.level) / flow.film - SAND, SOIL), share(d / flow.film - DEEP, DEEPER)) : 0
        const silted = soil * SILTED * Math.min(1, d / (SILTS * flow.film)) * (1 - sheet)
        mud[i] = Math.max(silted, Math.min(flooded ? soil : churns, mud[i]! * mudKept + scour * dt * 1.6))
        fading ||= foam[i]! > FAINT_FOAM || mud[i]! > FAINT_MUD
      }
    },
    reset() { for (const field of [foam, mud, runs, stain]) field.fill(0); fading = false },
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
    const deep = mix(flow.depth)
    const depth = deep > DRY ? deep : 0
    const [runX, runZ] = [mix(runs, 2), mix(runs, 2, 1)]
    const slowed = Math.min(1, (FASTEST * Math.sqrt(flow.gravity * depth)) / (Math.hypot(runX, runZ) || 1))
    return { top: mix(tops), depth, land: mix(flow.land), runX: runX * slowed, runZ: runZ * slowed, flood: depth > 0 && flow.rest[flow.indexOf(x, z)] === 0 }
  }
}

/** How far out the lines of the sea round the square lie, in its sizes: close together near it, for a wave to go on in them. */
const LINES = [...Array.from({ length: 24 }, (_l, k) => ((k + 1) / 24) ** 1.3 * 0.9), 1.3, 2.5, 12]
/** Beyond this, in sizes of the square, the sea is still. */
const CALM = 0.9
/** So far out, in sizes, what the water is like at the edge has gone over into the open sea. */
const OPEN = 0.12
const WIDE = { normal: 3, runs: 2, foam: 1, mud: 1, deepness: 1 } as const

/** The sea round the square, joined to its edge: a wave goes on in it and dies away, and one that comes in is seen on its way. */
export function seaRound(size: number, n: number, level: number, fathom: number, flow: LabFlowingWater | null) {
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
  /** Whether water stands at a cell that is sea at rest. A lake or a flood on land ends with its square: beyond it lies land, and not more of them. */
  const open = (c: number) => flow!.rest[c]! > 0 && flow!.depth[c]! > DRY
  /** `tops` is the surface of the square; what it carries is given on. */
  function update(tops: Float32Array, carried: LabCarried) {
    if (!flow) return
    const comes = { left: flow.offshore('left'), right: flow.offshore('right'), back: flow.offshore('back'), front: flow.offshore('front') }
    const liftOf = (x: number, z: number, c: number) => {
      if (comes.left && x < -e) return comes.left(-x - e)
      if (comes.right && x > e) return comes.right(x - e)
      if (comes.back && z < -e) return comes.back(-z - e)
      if (comes.front && z > e) return comes.front(z - e)
      return open(c) ? tops[c]! - level : 0
    }
    let moved = false
    drawn.forEach((i, v) => {
      const c = beside[v]!
      const lift = liftOf(position.getX(v), position.getZ(v), c) * fade[v]!
      const mud = open(c) ? carried.mud[c]! * fade[v]! ** 2 : 0
      if (Math.abs(lift) > 1e-4 || mud > 1e-3) moved = true
      lifts[i] = lift
      own.mud.setX(v, mud)
    })
    if (!moved && calm) return
    calm = !moved
    // The line of cells just inside the edge, for the slope at the edge.
    for (let k = 0; k < n; k++) for (const [a, b] of [[1, k], [n - 2, k], [k, 1], [k, n - 2]] as const) {
      const c = b * n + a
      if (within(a + out) && within(b + out)) lifts[(b + out) * across + a + out] = open(c) ? tops[c]! - level : 0
    }
    drawn.forEach((i, v) => {
      const [a, b, c] = [i % across, Math.floor(i / across), beside[v]!]
      const [l, r, k, f] = [Math.max(0, a - 1), Math.min(across - 1, a + 1), Math.max(0, b - 1), Math.min(across - 1, b + 1)]
      const dx = (lifts[b * across + r]! - lifts[b * across + l]!) / (lines[r]! - lines[l]!)
      const dz = (lifts[f * across + a]! - lifts[k * across + a]!) / (lines[f]! - lines[k]!)
      const long = 1 / Math.hypot(dx, 1, dz)
      own.normal.setXYZ(v, -dx * long, long, -dz * long)
      position.setY(v, level + lifts[i]!)
      own.foam.setX(v, carried.foam[c]! * near[v]!)
      own.runs.setXY(v, carried.runs[2 * c]! * near[v]!, carried.runs[2 * c + 1]! * near[v]!)
      // Dry land at the edge has the open sea beyond it.
      own.deepness.setX(v, flow.depth[c]! > DRY ? fathom + (flow.depth[c]! - fathom) * near[v]! : fathom)
    })
    position.needsUpdate = true
    for (const name of names) own[name].needsUpdate = true
  }
  return { geometry, update }
}
