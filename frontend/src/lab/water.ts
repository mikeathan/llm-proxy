import type { LabWaterOptions, LabWaterSide } from '../types/lab'

// Water that flows, for the Lab's stage: the shallow water rules on a square grid, as columns joined by pipes (Mei, Decaudin and Hu, 2007). A wave goes at
// sqrt(g·depth), so it slows and steepens as it nears a shore, runs up over land, goes round an island and drains back, with none of it scripted.

const G = 9.8
const DRAG = 0.998
/** The share of a cell a wave may cross in one step before the sums stop being right, and the most steps in one picture. */
const COURANT = 0.45
const MOST_STEPS = 8
/** Less water than this is a wet floor. */
export const DRY = 0.01
/** The outer cells give way, so that a wave leaves instead of coming back. */
const SHORE_CELLS = 6
const GIVES = 0.06
/** A sea floor that lies just at the sea's level is a floor drawn flat, not land: it is given this share of the size as depth. */
const AT_LEVEL = 1e-3
const SHELF = 0.03
/** The widest wave, as a share of the size, and how many of its widths ahead of its top it begins. */
const WIDEST = 0.125
const AHEAD = 2
/** A film thinner than this share of the size soaks into land that is dry at rest, by this much of itself in a second. */
const FILM = 3e-3
const SOAKS = 0.8

export function shallowWater(size: number, n: number, level: number, ground: NonNullable<LabWaterOptions['ground']>) {
  const cell = size / (n - 1)
  const land = new Float32Array(n * n)
  const depth = new Float32Array(n * n)
  const [left, right, back, front] = [new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n), new Float32Array(n * n)]
  const rest = new Float32Array(n * n)
  const xOf = (i: number) => (i % n) * cell - size / 2
  const zOf = (i: number) => Math.floor(i / n) * cell - size / 2
  for (let i = 0; i < land.length; i++) {
    land[i] = ground(xOf(i), zOf(i))
    if (Math.abs(land[i]! - level) < AT_LEVEL * size) land[i] = level - SHELF * size
    rest[i] = depth[i] = Math.max(0, level - land[i]!)
  }

  const cellOf = (side: LabWaterSide, k: number) => (side === 'left' ? k * n : side === 'right' ? k * n + n - 1 : side === 'back' ? k : n * (n - 1) + k)
  /** Waves on their way in: each lifts the water of its side's outer cells as it passes them. */
  let coming: { side: LabWaterSide; height: number; width: number; time: number }[] = []
  const sides = { left: 0, right: 0, back: 0, front: 0 }
  function comeIn(h: number) {
    if (!coming.length) return
    const lifts = new Map<LabWaterSide, Float32Array>()
    for (const wave of coming) {
      wave.time += h
      const lift = lifts.get(wave.side) ?? new Float32Array(n)
      lifts.set(wave.side, lift)
      let gone = true
      for (let k = 0; k < n; k++) {
        const i = cellOf(wave.side, k)
        if (rest[i]! <= 0) continue
        const speed = Math.sqrt(G * rest[i]!)
        const past = (speed * wave.time) / wave.width - AHEAD
        if (past < AHEAD) gone = false
        lift[k]! += wave.height * Math.exp(-(past ** 2))
      }
      if (gone) wave.time = Infinity
    }
    // Waves that come in over the same side together add up.
    for (const [side, lift] of lifts) {
      const flow = { left: right, right: left, back: front, front: back }[side]
      for (let k = 0; k < n; k++) {
        const i = cellOf(side, k)
        if (rest[i]! <= 0) continue
        depth[i] = Math.max(0, rest[i]! + lift[k]!)
        flow[i] = Math.max(0, lift[k]! * Math.sqrt(G / rest[i]!) * depth[i]! * cell)
      }
    }
    coming = coming.filter((wave) => wave.time < Infinity)
  }

  // Water takes its speed along with it: that is what steepens a wave into a breaking front and throws it up a beach.
  function carry(flow: Float32Array, against: number, h: number, inside: (i: number) => boolean) {
    const ahead = against < 0
    for (let k = 0; k < flow.length; k++) {
      // From the far end of the flow to where it comes from, so that each cell reads what its neighbour had.
      const i = ahead ? flow.length - 1 - k : k
      if (!inside(i)) continue
      const came = flow[i + against]!
      const d = depth[i + against]!
      if (d <= DRY || depth[i]! <= DRY / 10 || (came === 0 && flow[i] === 0)) continue
      flow[i]! += Math.min(1, (h * came) / (d * cell * cell)) * (came - flow[i]!)
    }
  }
  function step(h: number) {
    comeIn(h)
    carry(right, -1, h, (i) => i % n > 0)
    carry(left, 1, h, (i) => i % n < n - 1)
    carry(front, -n, h, (i) => i >= n)
    carry(back, n, h, (i) => i < n * (n - 1))
    const share = h * G
    const area = cell * cell
    for (let i = 0; i < depth.length; i++) {
      const d = depth[i]!
      if (d <= 0) { left[i] = right[i] = back[i] = front[i] = 0; continue }
      const x = i % n
      const top = land[i]! + d
      const out = (flow: Float32Array, inside: boolean, j: number) => (inside ? Math.max(0, flow[i]! * DRAG + share * d * (top - land[j]! - depth[j]!)) : 0)
      const l = out(left, x > 0, i - 1), r = out(right, x < n - 1, i + 1), b = out(back, i >= n, i - n), f = out(front, i < n * (n - 1), i + n)
      const all = (l + r + b + f) * h
      const keep = all > d * area ? (d * area) / all : 1
      left[i] = l * keep; right[i] = r * keep; back[i] = b * keep; front[i] = f * keep
    }
    const film = FILM * size
    // A side that a wave comes in over does not give way.
    for (const side of ['left', 'right', 'back', 'front'] as const) sides[side] = coming.some((wave) => wave.side === side) ? n : 0
    const { left: l, right: r, back: b, front: f } = sides
    for (let i = 0; i < depth.length; i++) {
      const x = i % n
      const z = (i - x) / n
      const came = (x > 0 ? right[i - 1]! : 0) + (x < n - 1 ? left[i + 1]! : 0) + (z > 0 ? front[i - n]! : 0) + (z < n - 1 ? back[i + n]! : 0)
      depth[i] = Math.max(0, depth[i]! + ((came - left[i]! - right[i]! - back[i]! - front[i]!) * h) / area)
      if (rest[i] === 0 && depth[i]! < film) depth[i]! *= 1 - Math.min(1, SOAKS * h)
      const edge = Math.min(x + l, z + b, n - 1 - x + r, n - 1 - z + f)
      if (edge < SHORE_CELLS && rest[i]! > 0) depth[i]! += (rest[i]! - depth[i]!) * GIVES * (1 - edge / SHORE_CELLS)
    }
  }
  function advance(dt: number) {
    if (!(dt > 0)) return
    let deepest = DRY
    for (const d of depth) if (d > deepest) deepest = d
    const steps = Math.min(MOST_STEPS, Math.ceil((dt * Math.sqrt(G * deepest)) / (COURANT * cell)))
    const h = Math.min(dt / steps, (COURANT * cell) / Math.sqrt(G * deepest))
    for (let k = 0; k < steps; k++) step(h)
  }
  const indexOf = (x: number, z: number) => {
    const at = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + size / 2) / cell)))
    return at(z) * n + at(x)
  }
  return {
    cell, land, depth, advance, xOf, zOf, indexOf,
    /** How fast the water goes at a cell. */
    speedAt: (i: number) => (depth[i]! > DRY ? Math.hypot(right[i]! - left[i]!, front[i]! - back[i]!) / (depth[i]! * cell) : 0),
    /** Lifts (or with a negative amount, lowers) the water round a point. */
    push(x: number, z: number, radius: number, amount: number) {
      for (let i = 0; i < depth.length; i++) {
        const r2 = ((xOf(i) - x) ** 2 + (zOf(i) - z) ** 2) / (radius * radius)
        if (r2 < 9 && rest[i]! + depth[i]! > 0) depth[i] = Math.max(0, depth[i]! + amount * Math.exp(-r2))
      }
    },
    /** Water less deep than this on dry land is only a wet film. */
    film: FILM * size,
    /** How much of its height the water at a cell is drawn with: none at the edge, where the still sea begins. */
    shown: (i: number) => Math.min(1, Math.min(i % n, Math.floor(i / n), n - 1 - (i % n), n - 1 - Math.floor(i / n)) / SHORE_CELLS),
    /** A long wave that comes in over one side and travels away from it. */
    wave(side: LabWaterSide, height: number, width = size / 12) {
      coming.push({ side, height, width: Math.min(Math.max(width, 3 * cell), WIDEST * size), time: 0 })
    },
    reset() {
      coming = []
      depth.set(rest)
      for (const f of [left, right, back, front]) f.fill(0)
    },
  }
}
