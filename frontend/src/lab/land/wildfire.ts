import { airless } from '../field/air'
import { Vector3 } from 'three'
import type { LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import type { LabWildfire, LabWildfireGround } from '../../types/lab/land'
import { isSmall } from '../small'

// Fire that runs through the woods and grass of the land by itself (ADR-0213): from where it is lit it goes to what stands beside it, faster with the wind and up a
// slope, throws embers ahead in a gale, leaves black ground, and ends only where nothing is left to burn, or where rain or water stop it.

/** It is worked out so often, in seconds. */
const EVERY = 0.2
/** A square of the ground is this many trees wide, and there are no more than this many a side. */
const WIDE = 1.2
const MOST_CELLS = 110
/** How fast a square of forest and one of grass heat their neighbour, a second, and how long each burns. */
const SPREADS = { wood: 0.55, grass: 0.3 }
const BURNS = { wood: 10, grass: 3.5 }
/** Rain harder than this stops it spreading, and puts out what burns in a few seconds. */
const DOUSES = 0.25
/** So many burning squares are drawn at each look, and the rest at theirs. */
const DRAWN = { full: 70, few: 28 }
/** A wind in metres a second that doubles the speed downwind, and one that throws embers. */
const [DRIVES, THROWS] = [7, 9]

/** Spent: blackened by something else, such as a blast. There is nothing left to burn, and its trees are that thing's affair. */
const State = { Green: 0, Burning: 1, Burnt: 2, Spent: 3 } as const
interface Cloud { emit(puff: LabPuff): void; clear(): void }
type Particles = (stage: LabStage, options: { kind: string; max: number }) => Cloud

export function wildfireOf(stage: LabStage, ground: LabWildfireGround): LabWildfire {
  const shares = stage.scene.userData as LabSceneShares
  const cell = Math.max(ground.treeHeight * WIDE, ground.size / MOST_CELLS)
  const n = Math.max(4, Math.ceil(ground.size / cell))
  const state = new Uint8Array(n * n)
  const heat = new Float32Array(n * n)
  const age = new Float32Array(n * n)
  let wooded: Uint16Array | null = null
  let burning: number[] = []
  let clouds: { fire: Cloud; smoke: Cloud } | null = null
  let since = 0
  const at = new Vector3()
  const xOf = (i: number) => ((i % n) + 0.5) * cell - ground.size / 2
  const zOf = (i: number) => (Math.floor(i / n) + 0.5) * cell - ground.size / 2
  const indexOf = (x: number, z: number) => {
    const [i, k] = [Math.floor((x + ground.size / 2) / cell), Math.floor((z + ground.size / 2) / cell)]
    return i >= 0 && k >= 0 && i < n && k < n ? k * n + i : -1
  }
  /** What a square has to burn: its trees, or grass, or nothing where it is wet, bare or under water. */
  function fuel(i: number): 'wood' | 'grass' | null {
    const [x, z] = [xOf(i), zOf(i)]
    const y = ground.heightAt(x, z)
    if ((ground.level !== null && y <= ground.level + 0.01 * ground.size) || (shares.water?.(x, z)?.depth ?? 0) > 0) return null
    if (!wooded) {
      wooded = new Uint16Array(n * n)
      ground.eachTree((tx, tz) => {
        const c = indexOf(tx, tz)
        if (c >= 0) wooded![c]!++
      })
    }
    return wooded[i]! > 0 ? 'wood' : ground.bare ? null : 'grass'
  }
  function light(i: number) {
    if (i < 0 || airless(shares) || state[i] !== State.Green || !fuel(i) || (shares.rain ?? 0) > DOUSES) return false
    state[i] = State.Burning
    age[i] = 0
    burning.push(i)
    return true
  }
  function draw() {
    const { particles } = (globalThis as { fx?: { particles?: Particles } }).fx ?? {}
    if (!particles) return
    clouds ??= { fire: particles(stage, { kind: 'fire', max: isSmall() ? 900 : 2600 }), smoke: particles(stage, { kind: 'smoke', max: isSmall() ? 400 : 1000 }) }
    const most = isSmall() ? DRAWN.few : DRAWN.full
    const count = Math.min(most, burning.length)
    // Each is drawn larger when only some of them are drawn at a look, so that the front has no gaps.
    for (let k = 0; k < count; k++) {
      const i = burning.length <= most ? burning[k]! : burning[Math.floor(Math.random() * burning.length)]!
      const [x, z] = [xOf(i) + (Math.random() - 0.5) * cell, zOf(i) + (Math.random() - 0.5) * cell]
      const tall = fuel(i) === 'grass' ? ground.treeHeight * 0.25 : ground.treeHeight
      at.set(x, ground.heightAt(x, z) + tall * 0.35, z)
      clouds.fire.emit({ position: at, count: 4, spread: cell * 0.4, size: tall * 0.6, grow: -0.3, velocity: [0, tall * 0.9, 0], scatter: tall * 0.25, life: 1.3, color: Math.random() < 0.6 ? '#ff5a10' : '#ff9a20', opacity: 0.9, heat: 1.4 })
      if (Math.random() < 0.55) clouds.smoke.emit({ position: at.setY(at.y + tall * 0.8), count: 1, spread: cell * 0.3, size: tall * 0.55, grow: 3.5, velocity: [0, tall * 0.9, 0], life: 9, color: Math.random() < 0.5 ? '#4a4440' : '#6e6660', opacity: 0.45 })
    }
  }
  function look(dt: number) {
    const rain = shares.rain ?? 0
    const wind = shares.wind
    const gale = wind ? Math.hypot(wind.x, wind.z) : 0
    const burnt: number[] = []
    for (const i of burning.slice()) {
      age[i]! += dt * (1 + 8 * Math.max(0, rain - DOUSES))
      const kind = fuel(i)
      if (!kind || age[i]! >= BURNS[kind]) { state[i] = State.Burnt; burnt.push(i); continue }
      // The first moments it only catches: it gives no heat until it burns well.
      if (rain > DOUSES || age[i]! < 0.8) continue
      const [cx, cz, y] = [i % n, Math.floor(i / n), ground.heightAt(xOf(i), zOf(i))]
      for (let dz = -1; dz <= 1; dz++) for (let dx = -1; dx <= 1; dx++) {
        const [x, z] = [cx + dx, cz + dz]
        if ((!dx && !dz) || x < 0 || z < 0 || x >= n || z >= n) continue
        const j = z * n + x
        if (state[j] !== State.Green) continue
        const long = Math.hypot(dx, dz)
        const along = gale ? (wind!.x * dx + wind!.z * dz) / long / DRIVES : 0
        const rise = (ground.heightAt(xOf(j), zOf(j)) - y) / (long * cell)
        const speed = SPREADS[kind] * (along >= 0 ? 1 + along : 1 / (1 - 5 * along)) * Math.max(0.4, Math.min(2.2, 1 + rise * 2))
        heat[j]! += (speed / long) * dt * (0.4 + 1.2 * Math.random())
        if (heat[j]! >= 1) light(j)
      }
      if (gale > THROWS && Math.random() < 0.004 * (gale - THROWS) * dt) {
        const far = (3 + 4 * Math.random()) * cell
        light(indexOf(xOf(i) + (wind!.x / gale) * far, zOf(i) + (wind!.z / gale) * far))
      }
    }
    if (burnt.length) {
      burning = burning.filter((i) => state[i] === State.Burning)
      for (const i of burnt) ground.scorch(xOf(i), zOf(i), cell * 0.9)
      ground.char((x, z) => { const i = indexOf(x, z); return i >= 0 && state[i] === State.Burnt })
    }
    draw()
  }
  function spent(x: number, z: number, radius: number, open?: (x: number, z: number) => boolean) {
    if (!(radius > 0) || !Number.isFinite(x + z + radius)) return
    const first = (v: number) => Math.max(0, Math.floor((v - radius + ground.size / 2) / cell))
    const last = (v: number) => Math.min(n - 1, Math.floor((v + radius + ground.size / 2) / cell))
    for (let k = first(z); k <= last(z); k++) for (let i = first(x); i <= last(x); i++) {
      const c = k * n + i
      if (state[c] === State.Green && Math.hypot(xOf(c) - x, zOf(c) - z) <= radius && (open?.(xOf(c), zOf(c)) ?? true)) state[c] = State.Spent
    }
  }
  stage.onFrame((dt) => {
    since += dt
    if (since < EVERY || !burning.length) return
    look(since)
    since = 0
  })
  return {
    ignite(x, z) {
      return Number.isFinite(x + z) && light(indexOf(x, z))
    },
    spent,
    /** The nearest square that burns within so far of a place: only the squares that close are looked at. */
    near(x: number, z: number, within: number) {
      if (!burning.length) return null
      const reach = Math.max(1, Math.ceil(within / cell))
      const [ci, ck] = [Math.floor((x + ground.size / 2) / cell), Math.floor((z + ground.size / 2) / cell)]
      let [found, least] = [-1, within + cell / 2]
      for (let k = Math.max(0, ck - reach); k <= Math.min(n - 1, ck + reach); k++) for (let i = Math.max(0, ci - reach); i <= Math.min(n - 1, ci + reach); i++) {
        const c = k * n + i
        const far = state[c] === State.Burning ? Math.hypot(xOf(c) - x, zOf(c) - z) : Infinity
        if (far < least) [found, least] = [c, far]
      }
      return found < 0 ? null : { x: xOf(found), z: zOf(found) }
    },
    scorched(x: number, z: number) { return state[indexOf(x, z)] === State.Burnt },
    get burning() { return burning.length },
    reset() {
      state.fill(State.Green)
      heat.fill(0)
      burning = []
      wooded = null
      since = 0
      clouds?.fire.clear()
      clouds?.smoke.clear()
    },
  }
}
