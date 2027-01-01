import { Color, PointLight, Quaternion, Vector3 } from 'three'
import type { LabFrameClock, LabPuff, LabSceneShares, LabStage } from '../../types/lab'
import type { LabBurst, LabBurstOptions } from '../../types/lab/burst'
import type { LabPoint } from '../../types/lab/physics'
import { clotsOf } from './clots'
import { BURSTS } from './kinds'
import { particles } from '../looks/particles'
import { isSmall } from '../small'
import { footingOf } from '../field/footing'
import { solidsOf } from '../field/solids'
import { vec } from '../vec'

// What goes off, for the Lab's stage (ADR-0198): fx.burst(stage, options). A flash, burning gas, pieces thrown out in arcs that land and cool, and behind them a
// cloud that shoots up in several jets, slows and drifts off with the wind. All of it is given by the height it reaches, so that a page names no speeds: those a
// model guesses are too slow to be seen.

const HEIGHT = 12
const OF_LAND = 0.4
/** The radius of what it comes out of, and the pieces and puffs, as shares of the height. */
const WIDTH = 0.04
const CLOT = [0.0035, 0.018] as const
/** Only those larger than this steam where they fall into water: a puff for each would hide the shore. */
const STEAMS = 0.0085
const FLAME = 0.055
const BILLOW = 0.05
const DROP = 0.01
/** To its top it takes no longer than this, in seconds, nor so long where the scene has no gravity of its own. */
const SLOWEST = 2.6
const USUAL = 1.7
/** The air holds a cloud back by this share of its speed a second, and hot gas goes on rising by this share of the height. */
const HELD = 1.5
const RISES = 0.05
/** The cloud follows the fire after so many seconds, or it would hide it. */
const AFTER = 0.14
/** It comes out in so many jets, each its own way and as far as it gets. */
const JETS = 9
/** Seconds a flash lasts, and its strength at a distance of the whole height. */
const FLASH = 0.7
const BRIGHT = 5
const SMOULDERS = 5
const FIRST = 0.7
const MOST = { full: { clots: 900, puffs: 1800 }, few: { clots: 450, puffs: 900 } } as const
const STRONGEST = 2
/** How far a colour darker than such a cloud is goes towards it. */
const PALER = 0.8
const RIGHT = Math.PI / 2

interface Jet { way: Vector3; far: number }
interface Outburst { age: number; power: number; height: number; from: Vector3; jets: Jet[]; clots: number; flames: number; billows: number; drops: number }

const sure = (v: unknown, usual: number, least = 0) => (typeof v === 'number' && Number.isFinite(v) && v >= least ? v : usual)
const pick = <T>(list: readonly T[]) => list[Math.floor(Math.random() * list.length)]!

/** The colours of the cloud. A page names what it is made of, such as dark rock: broken fine and hanging in the air that is paler, up to what the kind has, and as it
 * varies there. Taken as it came, the ash of a volcano was one black shape. */
export function cloudOf(asked: LabBurstOptions['color'], own: readonly string[]): Color[] {
  return own.map((shade) => {
    const usual = new Color(shade)
    if (!asked) return usual
    const colour = new Color(asked)
    return bright(colour) < bright(usual) ? colour.lerp(usual, PALER) : colour
  })
}
const bright = (c: Color) => 0.2126 * c.r + 0.7152 * c.g + 0.0722 * c.b

export function burst(stage: LabStage, given: LabBurstOptions = {}, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabBurst {
  const options = given ?? {}
  const shares = stage.scene.userData as LabSceneShares
  const kind = BURSTS[options.kind as keyof typeof BURSTS] ?? BURSTS.lava
  const home = vec(options.at).clone()
  const axis = vec(options.direction)
  if (axis.lengthSq() > 0) axis.normalize()
  else axis.set(0, 1, 0)
  const lean = new Quaternion().setFromUnitVectors(new Vector3(0, 1, 0), axis)
  const angle = Math.min(1, sure(options.spread, kind.spread)) * RIGHT
  const colors = cloudOf(options.color, kind.colors)
  const most = isSmall() ? MOST.few : MOST.full
  const usual = shares.land ? shares.land.size * OF_LAND : HEIGHT

  const cloud = particles(stage, { kind: 'smoke', speckle: kind.speckle ?? 0, max: most.puffs, drag: HELD, gravity: () => -HELD * RISES * self.height, turbulence: 0.02 * (sure(options.height, 0) || usual) })
  const drops = kind.drops ? particles(stage, { kind: 'spray', max: most.puffs, gravity: () => falls(), drag: 0 }) : null
  const clots = clotsOf(most.clots, kind.rock, kind.cools, (x, y, z, radius) => {
    if (kind.cools && radius > self.height * STEAMS) cloud.emit({ position: [x, y, z], velocity: [0, radius * 3, 0], count: 1, size: radius * 1.6, life: 1.4, grow: 2, color: '#e6ecee', opacity: 0.4 })
  })
  // There from the start: a light that came with the first burst would hold the picture up.
  const light = new PointLight('#ff8a3c', 0)
  light.userData.backdrop = true
  stage.scene.add(clots.mesh, light)

  let running: Outburst[] = []
  let next = FIRST
  let flash = { left: 0, power: 0, height: 0 }
  let smoulder = 0
  /** What the page asked for before the opening: it is done again at each start, as its own code is not run again, unless it asks anew by then. */
  const firsts: (() => void)[] = []
  let opened = false
  let again = true
  let first = true

  const [footing, solids] = [footingOf(stage.scene), solidsOf(stage.scene)]
  const groundAt = (x: number, z: number) => {
    const y = options.ground?.(x, z) ?? (shares.land || shares.city || footing.own() ? footing(x, z) : undefined)
    return y !== undefined && Number.isFinite(y) ? y : Math.min(0, home.y)
  }
  const waterAt = (x: number, z: number) => {
    const water = shares.water?.(x, z) ?? shares.sea?.(x, z)
    return water && water.depth > 0 ? water.top : null
  }
  /** Never so slow that it seems to hang, however large the scene says it is. */
  const falls = () => Math.max(shares.gravity ?? (2 * self.height) / USUAL ** 2, (2 * self.height) / SLOWEST ** 2)

  /** A mouth deep in a crater or a barrel: from here what is thrown clears its rim. */
  function mouth(at: Vector3, high: number, wide: number): Vector3 {
    const from = at.clone()
    if (axis.y < 0.7) return from
    const steep = 1 / Math.tan(Math.max(0.1, angle * 0.8))
    const reach = Math.max(wide * 4, high * 0.2)
    for (let r = 1; r <= 5; r++) for (let a = 0; a < 12; a++) {
      const far = (r / 5) * reach
      const rim = groundAt(at.x + Math.cos((a / 12) * 2 * Math.PI) * far, at.z + Math.sin((a / 12) * 2 * Math.PI) * far)
      from.y = Math.max(from.y, Math.min(at.y + high * 0.6, rim - far * steep))
    }
    return from
  }
  /** A way within so much of the spread, more often near the middle. */
  function wayOf(share = 1): Vector3 {
    const [off, round] = [angle * share * Math.random() ** 0.8, Math.random() * 2 * Math.PI]
    return new Vector3(Math.sin(off) * Math.cos(round), Math.cos(off), Math.sin(off) * Math.sin(round)).applyQuaternion(lean)
  }

  const [spot, speed] = [new Vector3(), new Vector3()]
  const leaves = (o: Outburst, wide: number) => {
    const [a, r] = [Math.random() * 2 * Math.PI, wide * Math.sqrt(Math.random())]
    return spot.set(Math.cos(a) * r, 0, Math.sin(a) * r).applyQuaternion(lean).add(o.from)
  }
  /** How many of `all` come out in this step: most at the beginning. */
  const due = (all: number, was: number, now: number, lasts: number) => {
    const out = (age: number) => all * (1 - (1 - Math.min(1, Math.max(0, age / lasts))) ** 2)
    return Math.floor(out(now)) - Math.floor(out(was))
  }
  function emit(o: Outburst, dt: number) {
    const [was, now] = [o.age, o.age + dt]
    o.age = now
    // The height may be set anew for the next one while this one still comes out.
    const { height } = o
    const high = height * o.power
    const wide = sure(options.width, 0) || height * WIDTH
    const g = falls()
    // What comes later comes with less.
    const force = 1 - 0.55 * Math.min(1, was / kind.lasts)
    for (let n = due(o.clots, was, now, kind.lasts); n > 0; n--) {
      const at = leaves(o, wide)
      const v = wayOf().multiplyScalar(Math.sqrt(2 * g * high * force * (0.12 + 0.88 * Math.random() ** 1.4)))
      clots.throw({ x: at.x, y: at.y, z: at.z, vx: v.x, vy: v.y, vz: v.z, radius: height * (CLOT[0] + (CLOT[1] - CLOT[0]) * Math.random() ** 5) })
    }
    for (let n = due(o.drops, was, now, kind.lasts); n > 0; n--) {
      const up = high * force * (0.35 + 0.65 * Math.random())
      speed.copy(wayOf()).multiplyScalar(Math.sqrt(2 * g * up))
      drops!.emit({ position: leaves(o, wide), velocity: speed, size: height * DROP, grow: 2.5, life: 2 * Math.sqrt((2 * up) / g), opacity: 0.8 })
    }
    for (let n = due(o.flames, was, now, kind.lasts * 0.5); n > 0; n--) {
      speed.copy(wayOf(0.8)).multiplyScalar(HELD * high * (0.1 + 0.55 * Math.random()))
      cloud.emit({ position: leaves(o, wide), velocity: speed, size: height * FLAME * Math.sqrt(o.power), grow: 1.2, life: 0.9, color: '#ff7a24', opacity: 0.9, heat: 2.2 })
    }
    for (let n = due(o.billows, was - AFTER, now - AFTER, kind.lasts); n > 0; n--) {
      const jet = pick(o.jets)
      const part = Math.random() ** 0.7
      speed.copy(jet.way).multiplyScalar(HELD * high * kind.reach * jet.far * part)
      cloud.emit({ position: leaves(o, wide), velocity: speed, scatter: high * 0.09 * part, size: height * BILLOW * (0.55 + 0.75 * part) * Math.sqrt(o.power), grow: 3.2, life: kind.life, color: pick(colors), opacity: kind.opacity, heat: kind.flames ? 0.25 * Math.max(0, 1 - part * 3) : 0 })
    }
  }

  function start(power: number, at: Vector3, height = self.height) {
    const p = Math.min(STRONGEST, power)
    if (!(p > 0)) return
    const wide = sure(options.width, 0) || height * WIDTH
    const jets = Array.from({ length: JETS }, (_v, i) => ({ way: wayOf(i ? 1.15 : 0.15), far: i ? 0.4 + 0.55 * Math.random() : 1 }))
    const count = (n: number) => Math.round(n * Math.min(1.4, 0.35 + 0.65 * p) * (most === MOST.few ? 0.6 : 1))
    const o = { age: 0, power: p, height, from: mouth(at, height * p, wide), jets, clots: count(kind.clots), flames: count(kind.flames), billows: count(kind.billows), drops: count(kind.drops) }
    running.push(o)
    if (!kind.flames) return
    flash = { left: FLASH, power: p, height }
    light.position.copy(o.from).addScaledVector(axis, height * 0.12)
  }
  function go(power: number = self.power, at?: LabPoint) {
    const [from, { height }] = [at ? vec(at).clone() : home, self]
    const run = () => start(sure(power, 1), from, height)
    if (!opened) return void firsts.push(run)
    again = false
    run()
  }
  function smoke(dt: number) {
    if (!kind.smoulders || !(self.every > 0)) return
    smoulder += dt * SMOULDERS
    if (smoulder < 1) return
    smoulder -= 1
    const wide = sure(options.width, 0) || self.height * WIDTH
    const puff: LabPuff = { position: mouth(home, self.height, wide), spread: wide, velocity: speed.copy(axis).multiplyScalar(self.height * 0.25), size: self.height * 0.035, grow: 3, life: 5, color: pick(colors), opacity: kind.opacity * 0.35 }
    cloud.emit(puff)
  }
  stage.onFrame((dt, time) => {
    opened = true
    if (again) for (const run of firsts) run()
    again = false
    if (sure(self.every, 0) > 0) {
      next -= dt
      if (next <= 0) {
        start(sure(self.power, 1) * (first ? 1 : 0.5 + 0.7 * Math.random()), home)
        first = false
        next = self.every * (0.35 + 1.3 * Math.random())
      }
    }
    for (const o of running) emit(o, dt)
    running = running.filter((o) => o.age < kind.lasts + AFTER)
    smoke(dt)
    flash.left = Math.max(0, flash.left - dt)
    light.intensity = kind.flames && flash.left ? BRIGHT * flash.height ** 2 * flash.power * (flash.left / FLASH) ** 2 * (0.8 + 0.2 * Math.random()) : 0
    if (clots.flying) solids.fresh(time)
    clots.step(dt, { gravity: falls(), groundAt, waterAt, within: solids.within, landsOn: (x, z, from) => Math.max(groundAt(x, z), solids.topAt(x, z, from)) })
  })
  const clear = () => {
    running = []
    next = FIRST
    first = true
    flash = { left: 0, power: 0, height: 0 }
    smoulder = light.intensity = 0
    clots.clear()
    cloud.clear()
    drops?.clear()
  }
  const self: LabBurst = {
    mesh: clots.mesh,
    go,
    power: sure(options.power, 1),
    every: sure(options.every, 0),
    height: sure(options.height, 0) || usual,
    get going() { return running.length > 0 },
    /** Start again does it by itself, with what was asked for at the opening. */
    reset() { clear(); again = true },
  }
  clock?.beforeRestart(self.reset)
  return self
}
