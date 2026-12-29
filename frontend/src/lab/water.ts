import type { LabFlowingWater, LabIncomingWave, LabWaterOptions, LabWaterSide } from '../types/lab'

// Water that flows, for the Lab's stage: the shallow water rules on a square grid, as columns joined by pipes (Mei, Decaudin and Hu, 2007). A wave goes at
// sqrt(g·depth), so it slows and steepens as it nears a shore, runs up over land, goes round an island and drains back, with none of it scripted.

export const G = 9.8
/** What is left of a flow, and of how far the outer cells are from rest, after a sixtieth of a second, so that a slow computer's larger steps come to the same. */
const DRAG = 0.998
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
const LONGEST = 1.5
const AHEAD = 2
/** How far back the front of a wave still lifts the water at the edge, in its lengths, before it is over. */
const BEHIND = 2.2
const SIDES = ['left', 'right', 'back', 'front'] as const
/** How long the sides beside a wave take to give way again once it is through, in seconds. */
const EASES = 4
/** A film thinner than this share of the size soaks into land that is dry at rest, by this much of itself in a second. In a scene of real sizes that share may be
 * metres deep (9 in a town on a sea of 3 kilometres), so there the film is set instead (`filmOf`). */
const FILM = 3e-3
const SOAKS = 0.8
/** The most a film of water is, in metres, and the least it can be for the edge of the water to be drawn. */
const FILM_METRES = 0.4
const LEAST_FILM = 2 * DRY

/** How deep a wet film is in a scene where a metre is so long; the usual share of the size where nobody knows. */
export const filmOf = (size: number, metre?: number) => (metre ? Math.min(FILM * size, Math.max(LEAST_FILM, FILM_METRES * metre)) : FILM * size)

export function shallowWater(size: number, n: number, level: number, ground: NonNullable<LabWaterOptions['ground']>): LabFlowingWater {
  const cell = size / (n - 1)
  const land = new Float32Array(n * n)
  const depth = new Float32Array(n * n)
  const [left, right, back, front] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n)]
  const rest = new Float32Array(n * n)
  const xOf = (i: number) => (i % n) * cell - size / 2
  const zOf = (i: number) => Math.floor(i / n) * cell - size / 2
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
  /** The still sea, and what stood here at the start, as they are where nothing solid is: `rest` and `start` again when what is solid goes. */
  const sea = Float32Array.from(rest)
  const start = Float32Array.from(depth)
  let film = filmOf(size)
  /** How many walls or houses stand on each cell: where any does, no water goes in. */
  const solid = new Uint16Array(n * n)
  let gravity = G
  /** For how long nothing has moved, in seconds: after REST of them it is not worked out until something is written to it. */
  let calm = 0
  const stir = () => { calm = 0 }

  const cellOf = (side: LabWaterSide, k: number) => (side === 'left' ? k * n : side === 'right' ? k * n + n - 1 : side === 'back' ? k : n * (n - 1) + k)
  /** How high a wave lifts the water where it has gone `way` since it began: a front, its top, and a back that may be far longer. */
  const liftOf = (wave: LabIncomingWave, way: number) => {
    const past = way - AHEAD * wave.front
    return wave.height * Math.exp(-((past / (past < 0 ? wave.front : wave.back)) ** 2))
  }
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
        const way = Math.sqrt(gravity * rest[i]!) * wave.time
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
      const flow = { left: right, right: left, back: front, front: back }[side]
      const within = { left: 1, right: -1, back: n, front: -n }[side]
      for (let k = 0; k < n; k++) {
        const i = cellOf(side, k)
        // A lake filled above the sea ends here: it does not run off over the edge.
        if (rest[i]! <= 0 || (!lift && start[i]! > rest[i]!)) continue
        const still = Math.sqrt(gravity * rest[i]!)
        if (lift) {
          const came = Math.sqrt(gravity * Math.max(0, rest[i]! + lift[k]!))
          // Where water that comes back from inside stands higher, less goes in.
          const speed = Math.min(2 * (came - still), 4 * came - 2 * still - 2 * Math.sqrt(gravity * Math.max(0, land[i + within]! + depth[i + within]! - land[i]!)))
          depth[i] = Math.max(0, rest[i]! + lift[k]!)
          flow[i] = Math.max(0, speed * depth[i]! * cell)
        } else depth[i] = Math.max(0, depth[i]! - (gives[side] * h * 2 * (Math.sqrt(gravity * depth[i]!) - still) * depth[i]!) / cell)
      }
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
  const deepestRest = rest.reduce((most, d) => Math.max(most, d), DRY)
  const through = () => size / Math.sqrt(gravity * deepestRest)

  // Water takes its speed along with it: that is what steepens a wave into a breaking front and throws it up a beach.
  function carry(flow: Float32Array, against: number, h: number, inside: (i: number) => boolean) {
    const ahead = against < 0
    for (let k = 0; k < flow.length; k++) {
      // From the far end of the flow to where it comes from, so that each cell reads what its neighbour had.
      const i = ahead ? flow.length - 1 - k : k
      if (!inside(i)) continue
      const came = flow[i + against]!
      const d = depth[i + against]!
      if (d <= DRY || depth[i]! <= DRY / 10 || solid[i] || (came === 0 && flow[i] === 0)) continue
      flow[i]! += Math.min(1, (h * came) / (d * cell * cell)) * (came - flow[i]!)
    }
  }
  /** How deep each cell was before the last picture. */
  const before = new Float32Array(n * n)
  /** Whether that picture left every cell as deep as it was and nothing running over its sides. */
  function idle(h: number): boolean {
    if (coming.length) return false
    const [deeper, runs] = [STILL * h, STILL * cell * cell]
    for (let i = 0; i < depth.length; i++) {
      if (Math.abs(depth[i]! - before[i]!) > deeper || left[i]! > runs || right[i]! > runs || back[i]! > runs || front[i]! > runs) return false
    }
    return true
  }
  function step(h: number) {
    openSides(h, comeIn(h))
    carry(right, -1, h, (i) => i % n > 0)
    carry(left, 1, h, (i) => i % n < n - 1)
    carry(front, -n, h, (i) => i >= n)
    carry(back, n, h, (i) => i < n * (n - 1))
    const share = h * gravity
    const drag = DRAG ** (h * TICKS)
    const area = cell * cell
    for (let i = 0; i < depth.length; i++) {
      const d = depth[i]!
      if (d <= 0) { left[i] = right[i] = back[i] = front[i] = 0; continue }
      const x = i % n
      const top = land[i]! + d
      const out = (flow: Float32Array, inside: boolean, j: number) => (inside && !solid[j] ? Math.max(0, flow[i]! * drag + share * d * (top - land[j]! - depth[j]!)) : 0)
      const l = out(left, x > 0, i - 1), r = out(right, x < n - 1, i + 1), b = out(back, i >= n, i - n), f = out(front, i < n * (n - 1), i + n)
      const all = (l + r + b + f) * h
      const keep = all > d * area ? (d * area) / all : 1
      left[i] = l * keep; right[i] = r * keep; back[i] = b * keep; front[i] = f * keep
    }
    easeSides(h)
    const pull = 1 - (1 - GIVES) ** (h * TICKS)
    for (let i = 0; i < depth.length; i++) {
      const x = i % n
      const z = (i - x) / n
      const came = (x > 0 ? right[i - 1]! : 0) + (x < n - 1 ? left[i + 1]! : 0) + (z > 0 ? front[i - n]! : 0) + (z < n - 1 ? back[i + n]! : 0)
      depth[i] = Math.max(0, depth[i]! + ((came - left[i]! - right[i]! - back[i]! - front[i]!) * h) / area)
      if (rest[i] === 0 && depth[i]! < film) depth[i]! *= 1 - Math.min(1, SOAKS * h)
      if (rest[i]! <= 0 || start[i]! > rest[i]!) continue
      let edge = 0
      if (x < SHORE_CELLS) edge = gives.left * (1 - x / SHORE_CELLS)
      if (n - 1 - x < SHORE_CELLS) edge = Math.max(edge, gives.right * (1 - (n - 1 - x) / SHORE_CELLS))
      if (z < SHORE_CELLS) edge = Math.max(edge, gives.back * (1 - z / SHORE_CELLS))
      if (n - 1 - z < SHORE_CELLS) edge = Math.max(edge, gives.front * (1 - (n - 1 - z) / SHORE_CELLS))
      if (edge > 0) depth[i]! += (rest[i]! - depth[i]!) * pull * edge
    }
  }
  function advance(dt: number) {
    if (!(dt > 0) || calm >= REST) return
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
  return {
    cell, land, depth, advance, xOf, zOf, indexOf,
    /** Nothing of it moves, and nothing will until something is written to it. */
    get still() { return calm >= REST },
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
    rest,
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
    runX: (i: number) => (depth[i]! > DRY ? (right[i]! - left[i]!) / (depth[i]! * cell) : 0),
    runZ: (i: number) => (depth[i]! > DRY ? (front[i]! - back[i]!) / (depth[i]! * cell) : 0),
    /** How high the waves that come in over a side stand this far outside it: they are seen on their way. Null when none does. */
    offshore(side: LabWaterSide): ((off: number) => number) | null {
      const here = coming.filter((wave) => wave.side === side)
      if (!here.length) return null
      let deep = 0
      for (let k = 0; k < n; k++) deep = Math.max(deep, rest[cellOf(side, k)]!)
      const speed = Math.sqrt(gravity * deep)
      return (off) => here.reduce((sum, wave) => sum + liftOf(wave, speed * wave.time + off), 0)
    },
    /** Something solid that water goes round, never through: `width` along x and `deep` along z, turned round y as a mesh is. `remove` takes it away again. */
    block(x: number, z: number, width: number, deep: number, turn = 0) {
      const [c, s] = [Math.cos(turn), Math.sin(turn)]
      // Thinner than this a wall slips between the cells, and the water through it.
      const least = cell * (Math.abs(c) + Math.abs(s)) * 1.001
      let cells = cellsOf(x, z, Math.max(width, least), Math.max(deep, least), turn)
      stir()
      for (const i of cells) {
        solid[i]!++
        depth[i] = rest[i] = left[i] = right[i] = back[i] = front[i] = 0
      }
      return {
        remove() {
          for (const i of cells) if (--solid[i]! === 0) rest[i] = sea[i]!
          stir()
          cells = []
        },
      }
    },
    /** Fills a rectangle up to a level, which may lie above the sea's: a lake behind a dam, or a tank. It stays only where something holds it. */
    fill(x: number, z: number, width: number, deep: number, to: number, turn = 0) {
      if (!Number.isFinite(x + z + width + deep + to + turn)) return
      stir()
      for (const i of cellsOf(x, z, width, deep, turn)) {
        start[i] = Math.max(sea[i]!, to - land[i]!)
        if (!solid[i]) depth[i] = start[i]!
      }
    },
    /** A long wave that comes in over one side and travels away from it. */
    wave(side: LabWaterSide, height: number, width = size / 12) {
      if (!Number.isFinite(height)) return
      stir()
      const long = Math.max(Number.isFinite(width) ? width : size / 12, 3 * cell)
      coming.push({ side, height, front: Math.min(long, WIDEST * size), back: Math.min(long, LONGEST * size), time: 0 })
    },
    reset() {
      stir()
      coming = []
      runs = { x: 0, z: 0 }
      gives.left = gives.right = gives.back = gives.front = 1
      for (let i = 0; i < depth.length; i++) depth[i] = solid[i] ? 0 : start[i]!
      for (const f of [left, right, back, front]) f.fill(0)
    },
  }
}
