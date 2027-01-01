import { Quaternion, Vector3 } from 'three'
import type { LabAround as Around, LabPull as Pull } from '../../types/lab/physics'
import type { LabThickFelt } from '../../types/lab/liquid'
import { WATER_DENSE } from './materials'
import type { Thing } from './thing'

// What acts on things between two steps of the engine (ADR-0193): the air and its wind, water, pulls and pushes. Each is a change of speed, held back so that no
// step can overshoot, however light the thing.


const [rel, way, at, felt, sum, turn, arm, back] = Array.from({ length: 8 }, () => new Vector3()) as [Vector3, Vector3, Vector3, Vector3, Vector3, Vector3, Vector3, Vector3]
const inverse = new Quaternion()
const DRAG = 0.5
/** The least a pull changes by to wake what sleeps where nothing falls. */
const LEAST_PULL = 1e-6
/** What water has to be pushed out of the way by a thing that speeds up in it, as a share of what it holds. */
const ADDED = 0.5
/** Even slow water holds a thing back, by this much of its speed in a second; a light thing by more, as it has to move the more water for its weight, up to so many times. */
const [THICK, LIGHTEST] = [0.8, 30]
/** What rolls is slowed by this share of its weight, and it rolls where its turning and its going agree to this share. */
const [ROLLS, AGREE] = [0.015, 0.12]
/** A wind this strong for the weight of a thing, as a share of its fall, wakes it. */
const STIRS = 0.15

/** How much of a thing a stream meets, in square units: the shadow of its box along the stream. */
function meets(thing: Thing, along: Vector3): number {
  const { half } = thing
  back.copy(along).applyQuaternion(inverse.copy(thing.q).invert())
  return thing.slip * 4 * (Math.abs(back.x) * half.y * half.z + Math.abs(back.y) * half.x * half.z + Math.abs(back.z) * half.x * half.y)
}

/** The change of speed by a stream of something `dense` (kilograms a cubic metre) in `dt`: towards its own speed, by the square of the difference, never past it. */
function carriedBy(thing: Thing, stream: Vector3, dense: number, metre: number, dt: number, into: Vector3) {
  const fast = into.copy(stream).length()
  if (!(fast > 0) || !(thing.kilos > 0)) return into.set(0, 0, 0)
  const area = meets(thing, way.copy(stream).divideScalar(fast))
  const k = (DRAG * dense * (area / metre ** 2) * (fast / metre) * dt) / thing.kilos
  return into.multiplyScalar(k / (1 + k))
}

function blown(thing: Thing, { air, wind, metre, gravity }: Around, dt: number) {
  rel.copy(wind).multiplyScalar(metre).sub(thing.lin)
  carriedBy(thing, rel, air * (1 - thing.wet), metre, dt, felt)
  if (thing.asleep) {
    if (felt.length() < STIRS * gravity * dt || felt.lengthSq() === 0) return
    thing.rigid!.wakeUp()
    thing.asleep = false
  }
  sum.add(felt)
}

const shares = new Float32Array(8)
const streams = Array.from({ length: 8 }, () => new Vector3())
const corners = Array.from({ length: 8 }, () => new Vector3())
/** Water on the eight corners of a thing, half way out: so it rights itself, tips on a wave and is turned by a stream. */
function wetted(thing: Thing, around: Around, dt: number) {
  const { half, middle, kilos, volume } = thing
  const { metre, gravity } = around
  // Each corner stands for a part half as high as the thing is, as it lies: by how wide it is, a flat raft hung in the air over the water.
  back.set(0, 1, 0).applyQuaternion(inverse.copy(thing.q).invert())
  const high = Math.max(1e-6, Math.abs(back.x) * half.x + Math.abs(back.y) * half.y + Math.abs(back.z) * half.z)
  let wet = 0
  let line = -Infinity
  for (let c = 0; c < 8; c++) {
    const away = corners[c]!.set(c & 1 ? half.x : -half.x, c & 2 ? half.y : -half.y, c & 4 ? half.z : -half.z).multiplyScalar(0.5).add(middle).applyQuaternion(thing.q)
    at.copy(thing.p).add(away)
    const stream = streams[c]!.copy(around.wind).multiplyScalar(metre)
    shares[c] = 1
    if (!around.submerged) {
      const water = around.water!(at.x, at.z)
      shares[c] = water?.depth ? Math.max(0, Math.min(1, (water.top - at.y) / high + 0.5)) : 0
      if (!water?.depth) continue
      line = Math.max(line, water.top)
      stream.set(water.runX, 0, water.runZ)
    }
    wet += shares[c]! / 8
  }
  thing.wet = wet
  thing.waterline = line
  if (!wet) return
  // It is lifted by the weight of the water it pushes aside, and has to take some of that water along: a cork does not shoot out.
  const light = (WATER_DENSE * volume) / metre ** 3 / kilos
  const lifts = (gravity * dt * (1 + ADDED) * light) / (1 + ADDED * light * wet)
  const holds = THICK * dt * Math.max(1, Math.min(LIGHTEST, light))
  for (let c = 0; c < 8; c++) {
    const share = shares[c]!
    if (!share) continue
    const away = corners[c]!
    rel.copy(streams[c]!).sub(arm.crossVectors(thing.ang, away)).sub(thing.lin)
    carriedBy(thing, rel, WATER_DENSE * share, metre, dt, felt).addScaledVector(rel, holds * share)
    felt.y += lifts * share
    sum.addScaledVector(felt, 1 / 8)
    turn.add(arm.crossVectors(away, felt).multiplyScalar(kilos / 8))
  }
}

/** How hard a thick liquid as heavy as the thing itself takes it along, as a share of the difference in speed a second, and how it pushes out what is in the rock under it. */
const TAKES = 6
const OUT = 4
/** The share of a thing that is in a thick liquid. */
export function miredIn(thing: Thing, thick: LabThickFelt | null | undefined): number {
  if (!thick || !(thick.depth > 0)) return 0
  const r = (thing.half.x + thing.half.y + thing.half.z) / 3
  return Math.max(0, Math.min(1, (thick.top - thing.p.y + r) / (2 * r || 1)))
}
/** A thick liquid carries things rather than washing round them: slowly, by what they weigh against it, and what is heavier sinks. */
function mired(thing: Thing, { thick, metre, gravity }: Around, dt: number) {
  const here = thick!(thing.p.x, thing.p.z)
  const share = miredIn(thing, here)
  if (!here || !share) return
  if (thing.asleep) {
    if (Math.hypot(here.runX, here.runZ) < 0.02 * thing.radius) return
    thing.rigid!.wakeUp()
    thing.asleep = false
  }
  const light = Math.min(4, (here.dense * thing.volume) / metre ** 3 / (thing.kilos || 1))
  const takes = 1 - Math.exp(-TAKES * Math.min(1.5, light) * share * dt)
  sum.x += (here.runX - thing.lin.x) * takes
  sum.z += (here.runZ - thing.lin.z) * takes
  sum.y += gravity * dt * light * share - thing.lin.y * takes
  const r = (thing.half.x + thing.half.y + thing.half.z) / 3
  const under = here.floor - (thing.p.y - r)
  // What has hardened is no solid of the engine's: it lifts what is in it out by itself.
  if (under > 0 && here.floor > here.top - here.depth * 2) sum.y += Math.max(0, Math.min(under * OUT, r * OUT) - thing.lin.y) * takes
  turn.addScaledVector(thing.ang, -takes * 0.5 * thing.kilos * r * r * 0.4)
}

/** Whether water has come to a thing at rest, gone from it, or runs by it. */
function stirred(thing: Thing, around: Around): boolean {
  if (around.submerged) return around.wind.lengthSq() > 0.25
  const water = around.water!(thing.p.x, thing.p.z)
  const low = thing.p.y - thing.radius
  const line = water?.depth ? water.top : -Infinity
  if (line < low && thing.wet === 0) return false
  return Math.abs(line - thing.waterline) > 0.02 * Math.max(thing.radius, around.metre) || (!!water && line > low && Math.hypot(water.runX, water.runZ) > 0.5 * around.metre)
}

/** How fast all the pulls together change the speed of a thing where it is. */
function pullOn(thing: Thing, pulls: readonly Pull[], into: Vector3): Vector3 {
  into.set(0, 0, 0)
  for (const pull of pulls) {
    if (pull.from === thing) continue
    const to = pull.to()
    if (!to) continue
    way.copy(to).sub(thing.p)
    const far = Math.max(way.length(), pull.radius(), 1e-6)
    into.addScaledVector(way, pull.strength / far ** 3)
  }
  return into
}

function pulled(thing: Thing, pulls: readonly Pull[], dt: number) {
  // The first step gives half: the speed then lies half a step behind the place all along, and a round orbit stays round.
  sum.addScaledVector(pullOn(thing, pulls, thing.pulledBy), dt * (thing.fresh ? 0.5 : 1))
}

/** Whether the pull on a thing at rest is another than the one it came to rest under: a magnet was brought to it, or taken from it. */
function drawnAway(thing: Thing, pulls: readonly Pull[], gravity: number): boolean {
  return pullOn(thing, pulls, felt).distanceTo(thing.pulledBy) > Math.max(STIRS * gravity, LEAST_PULL)
}

/** What rolls over something is held back a little by it: on the best of floors a ball went on for ever. */
function rolled(thing: Thing, gravity: number, metre: number, dt: number) {
  const [fast, turns] = [thing.lin.length(), thing.ang.length()]
  const slows = ROLLS * gravity * dt
  if (fast < 1e-3 * metre || !turns || thing.wet) return
  // Its way lies square to what it turns about, and the two speeds fit its size: nothing that flies or slides does so for long.
  const size = Math.min(thing.half.x, thing.half.y, thing.half.z)
  const widest = thing.radius
  if (fast < turns * size * (1 - AGREE) || fast > turns * widest * (1 + AGREE) || Math.abs(thing.lin.dot(thing.ang)) > AGREE * fast * turns) return
  const less = Math.min(1, slows / fast)
  sum.addScaledVector(thing.lin, -less)
  const r = fast / turns
  turn.addScaledVector(thing.ang, -less * 0.4 * thing.kilos * r * r)
}

/** All that acts on one solid thing in a step. `look` says when a thing at rest is looked at: not each of them at every step. */
export function act(thing: Thing, around: Around, pulls: readonly Pull[], dt: number, look: boolean) {
  const { rigid } = thing
  if (!rigid || (thing.asleep && !look)) return
  sum.set(0, 0, 0)
  turn.set(0, 0, 0)
  if (around.submerged || around.water) {
    if (thing.asleep && stirred(thing, around)) { rigid.wakeUp(); thing.asleep = false }
    if (!thing.asleep) wetted(thing, around, dt)
  }
  if (around.thick) mired(thing, around, dt)
  if (thing.asleep && drawnAway(thing, pulls, around.gravity)) { rigid.wakeUp(); thing.asleep = false }
  if (around.air > 0 && !around.submerged) blown(thing, around, dt)
  // The engine keeps what is given to a body at rest, and lets it all go when it wakes: what lies in balance is left alone.
  if (thing.asleep) return
  rolled(thing, around.gravity, around.metre, dt)
  pulled(thing, pulls, dt)
  thing.fresh = false
  // Spread over the step as its weight is: all at once at its beginning, what was held up in the air rose by some centimetres a second.
  rigid.resetForces(false)
  if (thing.pushes) rigid.addForce(felt.copy(thing.pushes).multiplyScalar(around.metre), false)
  if (sum.lengthSq() > 0) rigid.applyImpulse(sum.multiplyScalar(thing.kilos), false)
  if (turn.lengthSq() > 0) rigid.applyTorqueImpulse(turn, false)
}

/** The same for a soft one, whose points feel wind and water by themselves. */
export function actSoft(thing: Thing, around: Around, pulls: readonly Pull[], dt: number, tick: number) {
  const gel = thing.gel!
  const { metre } = around
  if (gel.body.isSleeping()) {
    if (around.wind.lengthSq() < 0.25 && !thing.pushes && !drawnAway(thing, pulls, around.gravity)) return
    gel.body.wakeUp()
  }
  if (around.submerged) thing.wet = gel.soak(() => ({ top: Infinity, depth: 1, runX: around.wind.x * metre, runZ: around.wind.z * metre }), around.gravity, WATER_DENSE, metre, dt)
  else {
    if (around.water) thing.wet = gel.soak(around.water, around.gravity, WATER_DENSE, metre, dt)
    // Every second step does for the wind, which is most of the work.
    if (around.air > 0 && gel.sheet && tick % 2 === 0) gel.blow(way.copy(around.wind).multiplyScalar(metre), around.air, metre, 2 * dt)
  }
  sum.set(0, 0, 0)
  if (!around.submerged && around.air > 0 && !gel.sheet) sum.copy(carriedBy(thing, rel.copy(around.wind).multiplyScalar(metre).sub(thing.lin), around.air * (1 - thing.wet), metre, dt, felt))
  pulled(thing, pulls, dt)
  if (thing.pushes) sum.addScaledVector(thing.pushes, (metre * dt) / thing.kilos)
  thing.fresh = false
  if (sum.lengthSq() > 0) gel.shift(sum)
}
