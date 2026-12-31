import { airless } from './air'
import { shelterOf } from './shelter'
import type { LabAlarm, LabCause, LabField, LabHidden, LabReactor } from '../../types/lab/field'
import type { LabFrameClock, LabSceneShares, LabStage } from '../../types/lab'

// What happens in a scene (the one engine, ADR-0215): a cause writes here, at a place, and what is there reads it. Kept on the scene and not in this file,
// for every part of the frame's library is built by itself and has its own copy of this code.

/** Within so much of what a harm reached they make off. */
const FLEES = 2.2
/** A harm that says nothing of its force leaves nobody within so much of what it reached. */
const GONE = 0.85
/** As hard as this brings down what stands: the last wooden house of a great blast. Nobody is left there; where it is less they can still make off. */
const WRECKS = 0.599
/** So near to what burns, in metres, nothing that lives stays. */
const NEAR_FIRE = 14
/** So near to water that has broken out, in metres, nothing that lives stays. */
const NEAR_WATER = 20
/** The ground swings so far, in metres at 100 m of height, before anything that lives takes notice. */
const FELT = 0.2
/** So long after the last of it, in seconds, the ground is still. */
const STOPS = 0.5
/** So long a blast is arriving: after that nobody is taken by it who was not there, and one who walks up to it flees. */
const ARRIVES = 10
/** So many harms are remembered; past that the smallest is forgotten. */
const MOST = 24

/** How far from its middle a cause still meets what stands so hard that it comes down. */
export function wrecksTo({ force, radius }: LabCause): number {
  if (force(radius) >= WRECKS) return radius
  let [near, far] = [0, radius]
  for (let i = 0; i < 24; i++) {
    const middle = (near + far) / 2
    if (force(middle) >= WRECKS) near = middle
    else far = middle
  }
  return near
}

export function fieldOf(stage: LabStage, clock = (globalThis as { labClock?: LabFrameClock }).labClock): LabField {
  const shares = stage.scene.userData as LabSceneShares
  if (shares.field) return shares.field
  const reactors: LabReactor[] = []
  /** `felt` is as far as a wave of air has come, `burns` as far as its flash does. */
  let harms: { x: number; z: number; radius: number; gone: number; left: number; hidden: LabHidden; felt: number; burns: number; id?: number }[] = []
  const quiet = new Set<LabReactor>()
  let ids = 0
  /** Seconds for which the ground is still taken to move: a quake is told of at every step. */
  let moving = 0
  const heard = () => reactors.filter((r) => !quiet.has(r))
  const metre = () => shares.metre ?? shares.land?.metre ?? 1
  /** What the newest cause is hidden by is kept while its front is told of again; another one, at the same place or not, finds what stands there anew. */
  let shade: { of: string; shelter: ReturnType<typeof shelterOf> } | null = null
  function hiddenFrom(x: number, z: number, near: number, up: number, id?: number): LabHidden {
    const make = () => shelterOf(stage.scene, metre(), x, z, up, shares.land?.heightAt)
    if (id === undefined) return make()(near)
    const of = `${id} ${x} ${z} ${up}`
    if (shade?.of !== of) {
      // A harm that is remembered still holds the one before: it keeps no thousands of answers for the few it will be asked.
      shade?.shelter.forget()
      shade = { of, shelter: make() }
    }
    return shade.shelter(near)
  }
  /** Whether one who stands there is taken by a harm: within what it brings down, while it arrives, and not behind something. */
  const takes = (h: (typeof harms)[number], x: number, z: number, far: number) => h.left > 0 && far < h.gone && !h.hidden(x, z)

  function harmed(harm: Omit<(typeof harms)[number], 'left'>) {
    const { x, z, radius, gone, hidden, felt, burns, id } = harm
    if (!(radius > 0) || !Number.isFinite(x + z)) return
    const here = (h: (typeof harms)[number]) => Math.hypot(h.x - x, h.z - z) < metre()
    // A front that goes out is told of many times: it is one harm. Another blast at the same place is another, or a small one would do again what a great one did.
    const same = harms.find((h) => h.id === id && here(h))
    if (same) {
      Object.assign(same, { radius: Math.max(same.radius, radius), gone: Math.max(same.gone, gone), felt: Math.max(same.felt, felt), burns: Math.max(same.burns, burns), left: ARRIVES, hidden })
      harms.sort((a, b) => b.radius - a.radius)
      return
    }
    // One that is over is remembered for its fright alone, which a wider one at its place takes in.
    const kept = harms.filter((h) => h.left > 0 || h.radius > radius || !here(h))
    // The smallest is forgotten, of those that are over where there are any. What happens now never is.
    const least = kept.filter((h) => h.left <= 0).pop() ?? kept[kept.length - 1]
    if (kept.length >= MOST) kept.splice(kept.indexOf(least!), 1)
    harms = [...kept, { ...harm, left: ARRIVES }].sort((a, b) => b.radius - a.radius)
  }

  const field: LabField = {
    add(reactor, early) { if (early) reactors.unshift(reactor); else reactors.push(reactor) },
    strike(given) {
      // With no air there is no wave: what strikes there still throws the ground about.
      const reaches = given.wave && airless(shares) ? { ...given, radius: Math.min(given.radius, given.crater ?? 0) } : given
      if (!(reaches.radius > 0) || !Number.isFinite(reaches.x + reaches.z)) return
      const near = wrecksTo(reaches)
      const cause = { ...reaches, hidden: hiddenFrom(reaches.x, reaches.z, near, reaches.up ?? 0, reaches.id) }
      harmed({ id: cause.id, x: cause.x, z: cause.z, radius: cause.radius, gone: near, hidden: cause.hidden, felt: cause.wave ? cause.radius : 0, burns: cause.heat ?? 0 })
      for (const r of heard()) r.react?.(cause)
    },
    dig(x, z, radius) { heard().some((r) => r.dig?.(x, z, radius)) },
    ignite(x, z) { if (!airless(shares) && Number.isFinite(x + z)) for (const r of heard()) r.ignite?.(x, z) },
    fire(x, z, within) {
      for (const r of heard()) {
        const found = r.fire?.(x, z, within)
        if (found) return found
      }
      return null
    },
    surge(x, z, within) {
      for (const r of heard()) {
        const found = r.surge?.(x, z, within)
        if (found) return found
      }
      return null
    },
    burning: () => heard().some((r) => r.burning?.()),
    scorched: (x, z) => heard().some((r) => r.scorched?.(x, z)),
    flood(force, seconds, spill) { for (const r of heard()) r.flood?.(force, seconds, spill) },
    dry() { for (const r of heard()) r.dry?.() },
    shake(metres, seconds) {
      if (!(metres > FELT) || !(seconds > 0)) return
      moving = STOPS
      for (const r of heard()) r.shake?.(metres, seconds)
    },
    shaking: () => moving > 0,
    frighten(x, z, radius) { harmed({ x, z, radius, gone: radius * GONE, hidden: hiddenFrom(x, z, radius * GONE, 0), felt: 0, burns: 0 }) },
    alarm(x, z) {
      let near: (typeof harms)[number] | null = null
      let felled: Pick<LabAlarm, 'felled' | 'by'> | null = null
      for (const h of harms) {
        const far = Math.hypot(h.x - x, h.z - z)
        if (takes(h, x, z, far)) return { x: h.x, z: h.z, gone: true }
        // Of two waves that are here at once, the later one.
        if (h.left > 0 && far < h.felt && h.id! > (felled?.by ?? 0) && !h.hidden(x, z)) felled = { felled: far < h.burns ? 'hurt' : 'down', by: h.id! }
        if (!near && far < h.radius * FLEES) near = h
      }
      if (near) return { x: near.x, z: near.z, gone: false, ...felled }
      const comes = field.fire(x, z, NEAR_FIRE * metre()) ?? field.surge(x, z, NEAR_WATER * metre())
      return comes && { x: comes.x, z: comes.z, gone: false }
    },
    without(reactor, run) {
      const was = quiet.has(reactor)
      quiet.add(reactor)
      try { run() } finally { if (!was) quiet.delete(reactor) }
    },
    shelter: (x, z, near, up = 0, id) => hiddenFrom(x, z, near, up, id),
    next: () => ++ids,
    clear() { harms = []; shade = null; moving = 0 },
  }
  stage.onFrame?.((dt) => {
    moving = Math.max(0, moving - dt)
    for (const h of harms) h.left -= dt
  })
  stage.onRestart?.(field.clear)
  clock?.beforeRestart(field.clear)
  shares.field = field
  return field
}
