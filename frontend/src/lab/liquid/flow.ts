import { noise } from '../looks/noise'
import type { LabLiquidSource, LabThickFlow, LabThickFlowOptions } from '../../types/lab/liquid'

// A thick liquid on a ground (ADR-0197): a layer on a square grid that creeps downhill by the cube of its depth, as thick liquids do, and not at all where the
// slope is too little for its own stiffness. So it keeps together as a stream, has a steep front, fills hollows and goes round what stands high. What is hot stiffens as it cools
// and hardens to rock, which is ground to all that comes after it. All sizes are shares of the scene's, so that a table and a mountain behave alike.

const STEP = 1 / 60
const MOST_STEPS = 6
/** The usual depth and speed of a stream, for a scene of size 1, and the slope at which it has that speed. */
const DEPTH = 0.008
const SPEED = 0.05
const SLOPE = 0.4
/** An ordinary stream is so wide, which sets what a source gives. */
const WIDE = 0.05
/** No step takes more of a cell over one side than this share, nor more than this share of what the levels differ by: it can then never swing. */
const LEAVES = 0.22
const LEVELS = 0.2
/** How uneven the ground is to it, so that a front has tongues. */
const UNEVEN = 0.55
/** Hardens below the first, runs freely above the second. */
const HARD = 0.2
const FREE = 0.62
/** What is thinner cools faster, but no more than this share of the usual depth says. */
const THIN = 0.35
const QUENCHED = 14
/** What has hardened goes dark this much slower than it cooled. */
const DARKENS = 0.5
const NOTHING = 1e-7

const ok = (...v: number[]) => v.every(Number.isFinite)

export function thickFlow({ size, cells: n, ground: heightOf, speed, stands, cools }: LabThickFlowOptions): LabThickFlow {
  const count = n * n
  const cell = size / (n - 1)
  const e = size / 2
  const usual = DEPTH * size
  const [ground, rock, depth, heat, runX, runZ, gains, warms, steep, eases] = Array.from({ length: 10 }, () => new Float32Array(count)) as [Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array, Float32Array]
  const xOf = (i: number) => (i % n) * cell - e
  const zOf = (i: number) => Math.floor(i / n) * cell - e
  const at = (v: number) => Math.max(0, Math.min(n - 1, Math.round((v + e) / cell)))
  const indexOf = (x: number, z: number) => at(z) * n + at(x)
  function survey() {
    for (let i = 0; i < count; i++) {
      const y = heightOf(xOf(i), zOf(i))
      ground[i] = ok(y) ? y : 0
    }
  }
  survey()
  for (let i = 0; i < count; i++) eases[i] = 1 + UNEVEN * noise((xOf(i) / size) * 22, 3.7, (zOf(i) / size) * 22, 3)

  const sources: LabLiquidSource[] = []
  /** The part of the grid that holds anything: the rest costs nothing. */
  const box = { x0: n, x1: -1, z0: n, z1: -1 }
  let lively = false
  const reach = (x: number, z: number) => {
    box.x0 = Math.min(box.x0, x); box.x1 = Math.max(box.x1, x); box.z0 = Math.min(box.z0, z); box.z1 = Math.max(box.z1, z)
  }
  /** Puts it in round a place, thickest in the middle; `much` is cubic units. */
  function put(x: number, z: number, radius: number, much: number) {
    if (!ok(x, z, radius, much) || !(radius > 0) || !(much > 0) || Math.abs(x) > e || Math.abs(z) > e) return
    const r = Math.max(radius, cell * 1.2)
    const [a0, a1, b0, b1] = [at(x - r), at(x + r), at(z - r), at(z + r)]
    const share = (i: number) => Math.max(0, 1 - ((xOf(i) - x) ** 2 + (zOf(i) - z) ** 2) / (r * r))
    let all = 0
    for (let k = b0; k <= b1; k++) for (let a = a0; a <= a1; a++) all += share(k * n + a)
    if (!all) return
    for (let k = b0; k <= b1; k++) for (let a = a0; a <= a1; a++) {
      const i = k * n + a
      const more = (share(i) / all) * (much / (cell * cell))
      if (!more) continue
      heat[i] = (heat[i]! * depth[i]! + more) / (depth[i]! + more)
      depth[i]! += more
    }
    reach(a0, b0)
    reach(a1, b1)
    lively = true
  }

  const pace = (speed * SPEED * size) / (usual * usual * SLOPE)
  const stiff = stands * usual
  /** Lets it cross from a cell to the one beside it, one way or the other. */
  function cross(i: number, j: number, dt: number, runs: Float32Array) {
    const drop = ground[i]! + rock[i]! + depth[i]! - ground[j]! - rock[j]! - depth[j]!
    const from = drop > 0 ? i : j
    const h = depth[from]!
    if (h <= NOTHING || !drop) { runs[i] = 0; return }
    const to = drop > 0 ? j : i
    const fall = Math.abs(drop) / cell
    const slope = Math.max(steep[from]!, fall)
    const drives = 1 - stiff / (h * slope)
    const t = cools ? (heat[from]! - HARD) / (FREE - HARD) : 1
    if (drives <= 0 || t <= 0) { runs[i] = 0; return }
    const warm = t < 1 ? t * t : 1
    const goes = (pace * eases[from]! * warm * drives * h * h * h * fall * dt) / cell
    const over = Math.min(goes, h * LEAVES, Math.abs(drop) * LEVELS)
    gains[from]! -= over
    gains[to]! += over
    warms[from]! -= over * heat[from]!
    warms[to]! += over * heat[from]!
    runs[i] = (Math.sign(drop) * over * cell) / (h * dt)
  }
  function step(dt: number) {
    for (const s of sources) if (s.rate > 0) put(s.x, s.z, s.radius, s.rate * WIDE * DEPTH * SPEED * size ** 3 * dt)
    if (!lively) return
    const [x0, x1, z0, z1] = [Math.max(1, box.x0 - 1), Math.min(n - 2, box.x1 + 1), Math.max(1, box.z0 - 1), Math.min(n - 2, box.z1 + 1)]
    const top = (i: number) => ground[i]! + rock[i]! + depth[i]!
    for (let k = z0; k <= z1; k++) for (let a = x0; a <= x1; a++) {
      const i = k * n + a
      steep[i] = depth[i]! > NOTHING ? Math.hypot(top(i + 1) - top(i - 1), top(i + n) - top(i - n)) / (2 * cell) : 0
    }
    for (let k = z0; k <= z1; k++) for (let a = x0; a <= x1; a++) {
      const i = k * n + a
      cross(i, i + 1, dt, runX)
      cross(i, i + n, dt, runZ)
    }
    lively = false
    for (let k = Math.max(0, z0 - 1); k <= z1 + 1; k++) for (let a = Math.max(0, x0 - 1); a <= x1 + 1; a++) {
      const i = k * n + a
      const h = depth[i]! + gains[i]!
      if (gains[i] !== 0) {
        heat[i] = h > NOTHING ? Math.max(0, Math.min(1, (heat[i]! * depth[i]! + warms[i]!) / h)) : heat[i]!
        depth[i] = Math.max(0, h)
        gains[i] = warms[i] = 0
        if (h > NOTHING) reach(a, k)
      }
      // At the edge of the square it is gone.
      if (a === 0 || k === 0 || a === n - 1 || k === n - 1) depth[i] = 0
      if (cools) cool(i, dt)
      if (depth[i]! > NOTHING) lively = true
    }
  }
  function cool(i: number, dt: number) {
    if (heat[i]! <= 0) return
    const h = depth[i]!
    if (h <= NOTHING) {
      heat[i] = Math.max(0, heat[i]! - (DARKENS * dt) / cools)
      if (heat[i]! > 0) lively = true
      return
    }
    const quick = wetAt(i) ? QUENCHED : 1
    heat[i] = Math.max(0, heat[i]! - ((quick * dt) / cools) * (usual / Math.max(h, THIN * usual)) ** 0.5)
    if (heat[i]! > HARD) return
    rock[i]! += h
    depth[i] = 0
    lively = true
  }
  const wetAt = (i: number) => !!flow.wet && flow.wet(xOf(i), zOf(i), ground[i]! + rock[i]!)

  let owed = 0
  const flow: LabThickFlow = {
    cell, usual, ground, rock, depth, heat, runX, runZ, wet: null, xOf, zOf, indexOf, survey,
    advance(dt, by = STEP) {
      if (!lively && !sources.some((s) => s.rate > 0)) return false
      owed = Math.min(owed + dt, MOST_STEPS * by)
      if (owed < by) return false
      for (; owed >= by; owed -= by) step(by)
      return true
    },
    source(x, z, { radius = WIDE * size * 0.5, rate = 1 } = {}) {
      const source = { x, z, radius, rate }
      sources.push(source)
      return source
    },
    pour: (x, z, radius, deep) => put(x, z, radius, (Math.PI / 2) * radius * radius * deep),
    reset() {
      for (const a of [rock, depth, heat, runX, runZ]) a.fill(0)
      Object.assign(box, { x0: n, x1: -1, z0: n, z1: -1 })
      lively = false
      owed = 0
      survey()
    },
  }
  return flow
}
