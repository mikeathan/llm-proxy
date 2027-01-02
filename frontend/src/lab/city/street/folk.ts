import { knocked, upright } from '../../life/knock'
import type { Vector3 } from 'three'
import type { CityPlan, CityRoad, CityWaters } from '../../../types/lab/city'
import type { LabHerd, LabMember } from '../../../types/lab/life'

// The people of a city (ADR-0196). Only as many as can be seen are there: they walk the pavements near the place the camera looks at, and whoever is left
// behind walks on in a street that is in sight. They go round each other and what stands on the pavement (ADR-0217), wait for a car that passes and turn back where there is no way. A city seen from high up has none, for nobody could make them out.

/** How far from the place looked at they are about, in metres, and the farthest a camera stands that still sees them. */
const ABOUT = 150
const SEEN = 420
const GONE_FAR = 1.35
const WALKS = 1.35
const RUNS = 4.8
/** Water over the street that sweeps one away, and what no one walks through, in metres. */
const SWEPT = 0.5
const KERB = 0.14
/** Where on the pavement each walks, from the edge of the street, in metres: past the trees at the kerb; and how near the street one goes to get by. */
const [NEAREST, MORE, AT_THE_KERB] = [1.6, 0.8, 0.35]
/** To which side, in metres, one tries to get by, and how far ahead and how often one looks, in metres and seconds. */
const ASIDE = [0, 0.7, -0.7, 1.4, -1.4, 2.1]
const [STEPS, LOOKS] = [[0.7, 1.4, 2.1], 0.2]
/** How fast one steps aside, and how long one waits before there is no way, in metres a second and seconds. */
const [SIDLES, TURNS_BACK] = [0.9, 2.5]
const [ROOM, TALL] = [0.3, 1.8]
/** A car that goes faster than the first, in metres a second, within so many metres is let pass. */
const [PASSES, CAR_NEAR] = [0.8, 2.4]

interface Walk { road: CityRoad; leg: number; at: number; way: number; side: number; pace: number; usual: number; aside: number; goal: number; looks: number; waits: number }
type Around = Pick<CityWaters, 'waterAt' | 'topAt' | 'alarm' | 'shaken' | 'stands' | 'near'>

export function folkOf(herd: LabHerd, plan: CityPlan, draw: () => () => number, rise: (x: number, z: number) => number = () => 0) {
  const paces = draw()
  // Drawn anew at each start, so that it is the same start.
  let random = draw()
  const roads = plan.roads.filter((r) => r.width >= 7)
  const walks = herd.members.map((): Walk => ({ road: roads[0]!, leg: 0, at: 0, way: 1, side: 1, pace: WALKS * (0.75 + 0.5 * paces()), usual: 0, aside: 0, goal: 0, looks: 0, waits: 0 }))
  let seen = false
  for (const m of herd.members) m.gone = true

  const legOf = (w: Walk) => w.road.line.slice(w.leg * 2, w.leg * 2 + 4) as [number, number, number, number]
  /** The way out of a street to its right at one of its corners, between those of the two parts that meet there: beside a bend nobody jumps. */
  function outAt(line: readonly number[], i: number): readonly [number, number] {
    const last = line.length / 2 - 1
    let [x, z] = [0, 0]
    for (const k of [i - 1, i]) {
      if (k < 0 || k >= last) continue
      const [dx, dz] = [line[2 * k + 2]! - line[2 * k]!, line[2 * k + 3]! - line[2 * k + 1]!]
      const far = Math.hypot(dx, dz) || 1
      x -= dz / far
      z += dx / far
    }
    const long = Math.hypot(x, z)
    if (long < 0.3) return [0, 0]
    // As far out as the corner of the pavement lies.
    const out = Math.min(1.8, (i > 0 && i < last ? 2 : 1) / long)
    return [(x / long) * out, (z / long) * out]
  }
  /** Where one is who has gone so far along a part of a street, so far to its side. */
  function spotOf(w: Walk, at: number, aside: number): readonly [number, number] {
    const [ax, az, bx, bz] = legOf(w)
    const t = at / (Math.hypot(bx - ax, bz - az) || 1)
    const [from, to] = [outAt(w.road.line, w.leg), outAt(w.road.line, w.leg + 1)]
    const inside = Math.max(0, Math.min(1, t))
    const off = (w.road.width / 2 + aside) * w.side
    return [ax + (bx - ax) * t + (from[0] + (to[0] - from[0]) * inside) * off, az + (bz - az) * t + (from[1] + (to[1] - from[1]) * inside) * off]
  }
  function place(m: LabMember, w: Walk) {
    const [ax, az, bx, bz] = legOf(w)
    const [x, z] = spotOf(w, w.at, w.aside)
    Object.assign(m, { x, z, y: KERB + rise(x, z), turn: Math.atan2(-(bz - az) * w.way, (bx - ax) * w.way) })
  }
  /** Whether one could stand there: no wall, no trunk, nobody else, and no car that comes. One who is too near already may go away. */
  function clear(m: LabMember, x: number, z: number, around: Around): boolean {
    if (around.topAt(x, z) > 0 || around.stands?.(x, z, ROOM, TALL)) return false
    let met = false
    around.near?.(x, z, CAR_NEAR, (car, speed, ox, oz, room) => {
      const far = Math.hypot(x - ox, z - oz)
      if (car >= 0 && speed > PASSES) met = true
      const was = Math.hypot(m.x - ox, m.z - oz)
      if (far < room + ROOM && was > 0.05 && far < was) met = true
    })
    return !met
  }
  /** The side one goes on by, or null where there is no way. */
  function byWhere(m: LabMember, w: Walk, around: Around): number | null {
    const long = legLong(w)
    for (const off of ASIDE) {
      const aside = w.usual + off
      if (aside < AT_THE_KERB) continue
      if (STEPS.every((far) => { const at = w.at + w.way * far; return at < 0 || at > long || clear(m, ...spotOf(w, at, aside), around) })) return aside
    }
    return null
  }
  const legLong = (w: Walk) => { const [ax, az, bx, bz] = legOf(w); return Math.hypot(bx - ax, bz - az) }
  /** Puts one somewhere on a pavement near a place; false where there is none just now. */
  function settle(m: LabMember, w: Walk, x: number, z: number, around: Around): boolean {
    for (let tries = 0; tries < 12; tries++) {
      const road = roads[Math.floor(random() * roads.length)]!
      const legs = road.line.length / 2 - 1
      // Of a long street the part that is nearest to the place is tried first.
      let [leg, least] = [0, Infinity]
      for (let k = 0; k < legs; k++) { const far = Math.hypot(road.line[2 * k]! - x, road.line[2 * k + 1]! - z) * (0.6 + 0.8 * random()); if (far < least) { least = far; leg = k } }
      if (least > ABOUT) continue
      Object.assign(w, { road, leg, way: random() < 0.5 ? 1 : -1, side: random() < 0.5 ? 1 : -1 })
      const [ax, az, bx, bz] = legOf(w)
      w.at = random() * Math.hypot(bx - ax, bz - az)
      w.usual = w.aside = w.goal = NEAREST + MORE * random()
      Object.assign(w, { looks: LOOKS * random(), waits: 0 })
      place(m, w)
      // Nobody comes out strolling where harm was done.
      if (around.alarm?.(m.x, m.z) || !clear(m, m.x, m.z, around) || herd.members.some((o) => o !== m && !o.gone && Math.hypot(o.x - m.x, o.z - m.z) < 2 * ROOM) || (around.waterAt(m.x, m.z)?.depth ?? 0) > 0.1) continue
      upright(m)
      m.gone = false
      return true
    }
    return false
  }
  /** Whether going on along a leg, the way one goes, leads away from a place. */
  function away(w: Walk, m: LabMember, from: { x: number; z: number }) {
    const [ax, az, bx, bz] = legOf(w)
    return ((bx - ax) * (m.x - from.x) + (bz - az) * (m.z - from.z)) * w.way >= 0
  }
  function walk(m: LabMember, w: Walk, dt: number, from: { x: number; z: number } | null, shaken: boolean, around: Around) {
    if (from && !away(w, m, from)) w.way = -w.way
    w.looks -= dt
    if (w.looks <= 0) {
      w.looks = LOOKS
      const aside = byWhere(m, w, around)
      w.waits = aside === null ? w.waits + LOOKS : 0
      if (aside !== null) w.goal = aside
      else if (w.waits > TURNS_BACK && !from) { w.way = -w.way; w.waits = 0; w.looks = 0 }
    }
    m.speed = w.waits > 0 ? 0 : from || shaken ? RUNS : w.pace
    if (!m.speed) return
    const steps = Math.max(-SIDLES * dt, Math.min(SIDLES * dt, w.goal - w.aside))
    // Only so far as there is room at once: who comes from the side is not run into between two looks.
    if (!clear(m, ...spotOf(w, w.at + w.way * m.speed * dt, w.aside + steps), around)) { m.speed = 0; w.looks = 0; return }
    w.aside += steps
    w.at += w.way * m.speed * dt
    const [ax, az, bx, bz] = legOf(w)
    const long = Math.hypot(bx - ax, bz - az)
    if (w.at > long || w.at < 0) {
      const [leg, at] = [w.leg, Math.max(0, Math.min(long, w.at))]
      const next = w.leg + w.way
      const goesOn = next >= 0 && next * 2 + 3 < w.road.line.length
      if (goesOn) w.leg = next
      // One who flees does not turn back toward what it fled: at the end of the street, or a bend that leads back, it stands.
      if (from && (!goesOn || !away(w, m, from))) { Object.assign(w, { leg, at }); m.speed = 0; place(m, w); return }
      if (!goesOn) w.way = -w.way
      const [cx, cz, dx, dz] = legOf(w)
      w.at = w.way > 0 ? 0 : Math.hypot(dx - cx, dz - cz)
    }
    place(m, w)
  }
  return {
    herd,
    /** Lets them walk on. The camera and what it looks at are in metres of the city. */
    step(dt: number, eye: Vector3, aim: Vector3, around: Around) {
      const far = eye.distanceTo(aim)
      // What is looked at may be far beyond the street the camera stands in.
      const along = Math.min(1, ABOUT * 0.6 / (far || 1))
      const [x, z] = far < ABOUT ? [aim.x, aim.z] : [eye.x + (aim.x - eye.x) * along, eye.z + (aim.z - eye.z) * along]
      const now = roads.length > 0 && eye.y - rise(x, z) < SEEN
      if (!now && !seen) return
      let tries = 14
      herd.members.forEach((m, i) => {
        const w = walks[i]!
        if (!now) { m.gone = true; return }
        if (!m.gone && Math.hypot(m.x - x, m.z - z) > ABOUT * GONE_FAR) m.gone = true
        // At the start all of them, and later a few at a time.
        if (m.gone) { if (!seen || tries-- > 0) settle(m, w, x, z, around); return }
        const harm = around.alarm?.(m.x, m.z) ?? null
        if (!knocked(m, harm, dt)) walk(m, w, dt, harm, !!around.shaken?.(), around)
        if ((around.waterAt(m.x, m.z)?.depth ?? 0) > SWEPT || harm?.gone) m.gone = true
      })
      seen = now
      herd.show(dt)
    },
    reset() { random = draw(); seen = false; for (const m of herd.members) m.gone = true },
  }
}
