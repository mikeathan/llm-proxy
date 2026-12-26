import type { Vector3 } from 'three'
import type { CityPlan, CityRoad, CityWaters } from '../../types/labCity'
import type { LabHerd, LabMember } from '../../types/labLife'

// The people of a city (ADR-0196). Only as many as can be seen are there: they walk the pavements near the place the camera looks at, and whoever is left
// behind walks on in a street that is in sight. A city seen from high up has none, for nobody could make them out.

/** How far from the place looked at they are about, in metres, and the farthest a camera stands that still sees them. */
const ABOUT = 150
const SEEN = 420
const GONE_FAR = 1.35
const WALKS = 1.35
const RUNS = 4.8
const FEARS_S = 9
/** Water over the street that sweeps one away, and what no one walks through, in metres. */
const SWEPT = 0.5
const KERB = 0.14
const MOST_HARMS = 24

interface Walk { road: CityRoad; leg: number; at: number; way: number; side: number; fear: number; pace: number }

export function folkOf(herd: LabHerd, plan: CityPlan, draw: () => () => number) {
  const paces = draw()
  // Drawn anew at each start, so that it is the same start.
  let random = draw()
  const roads = plan.roads.filter((r) => r.width >= 7)
  const walks = herd.members.map((): Walk => ({ road: roads[0]!, leg: 0, at: 0, way: 1, side: 1, fear: 0, pace: WALKS * (0.75 + 0.5 * paces()) }))
  /** Where nobody goes any more: what was hit, in metres. */
  let harms: { x: number; z: number; radius: number }[] = []
  let seen = false
  for (const m of herd.members) m.gone = true

  const legOf = (w: Walk) => w.road.line.slice(w.leg * 2, w.leg * 2 + 4) as [number, number, number, number]
  function place(m: LabMember, w: Walk) {
    const [ax, az, bx, bz] = legOf(w)
    const long = Math.hypot(bx - ax, bz - az) || 1
    const [ux, uz] = [(bx - ax) / long, (bz - az) / long]
    const off = (w.road.width / 2 + 1.5) * w.side
    Object.assign(m, { x: ax + ux * w.at - uz * off, z: az + uz * w.at + ux * off, y: KERB, turn: Math.atan2(-uz * w.way, ux * w.way) })
    return long
  }
  const harmed = (x: number, z: number) => harms.some((h) => Math.hypot(h.x - x, h.z - z) < h.radius)
  /** Puts one somewhere on a pavement near a place; false where there is none just now. */
  function settle(m: LabMember, w: Walk, x: number, z: number, around: Pick<CityWaters, 'waterAt' | 'topAt'>): boolean {
    for (let tries = 0; tries < 12; tries++) {
      const road = roads[Math.floor(random() * roads.length)]!
      const legs = road.line.length / 2 - 1
      // Of a long street the part that is nearest to the place is tried first.
      let [leg, least] = [0, Infinity]
      for (let k = 0; k < legs; k++) { const far = Math.hypot(road.line[2 * k]! - x, road.line[2 * k + 1]! - z) * (0.6 + 0.8 * random()); if (far < least) { least = far; leg = k } }
      if (least > ABOUT) continue
      Object.assign(w, { road, leg, way: random() < 0.5 ? 1 : -1, side: random() < 0.5 ? 1 : -1, fear: 0 })
      const [ax, az, bx, bz] = legOf(w)
      w.at = random() * Math.hypot(bx - ax, bz - az)
      w.side *= 1 + 0.12 * random()
      place(m, w)
      if (harmed(m.x, m.z) || around.topAt(m.x, m.z) > 0 || (around.waterAt(m.x, m.z)?.depth ?? 0) > 0.1) continue
      m.gone = false
      return true
    }
    return false
  }
  function walk(m: LabMember, w: Walk, dt: number) {
    w.fear = Math.max(0, w.fear - dt)
    m.speed = w.fear ? RUNS : w.pace
    w.at += w.way * m.speed * dt
    const [ax, az, bx, bz] = legOf(w)
    const long = Math.hypot(bx - ax, bz - az)
    if (w.at > long || w.at < 0) {
      const next = w.leg + w.way
      if (next < 0 || next * 2 + 3 >= w.road.line.length) w.way = -w.way
      else w.leg = next
      const [cx, cz, dx, dz] = legOf(w)
      w.at = w.way > 0 ? 0 : Math.hypot(dx - cx, dz - cz)
    }
    place(m, w)
  }
  return {
    herd,
    /** Lets them walk on. The camera and what it looks at are in metres of the city. */
    step(dt: number, eye: Vector3, aim: Vector3, around: Pick<CityWaters, 'waterAt' | 'topAt'>) {
      const far = eye.distanceTo(aim)
      // What is looked at may be far beyond the street the camera stands in.
      const along = Math.min(1, ABOUT * 0.6 / (far || 1))
      const [x, z] = far < ABOUT ? [aim.x, aim.z] : [eye.x + (aim.x - eye.x) * along, eye.z + (aim.z - eye.z) * along]
      const now = roads.length > 0 && eye.y < SEEN
      if (!now && !seen) return
      let tries = 14
      herd.members.forEach((m, i) => {
        const w = walks[i]!
        if (!now) { m.gone = true; return }
        if (!m.gone && Math.hypot(m.x - x, m.z - z) > ABOUT * GONE_FAR) m.gone = true
        // At the start all of them, and later a few at a time.
        if (m.gone) { if (!seen || tries-- > 0) settle(m, w, x, z, around); return }
        walk(m, w, dt)
        if ((around.waterAt(m.x, m.z)?.depth ?? 0) > SWEPT || (harms.length && harmed(m.x, m.z))) m.gone = true
      })
      seen = now
      herd.show(dt)
    },
    /** Nobody is left where it was hit, and those near it run from there. */
    strike(x: number, z: number, radius: number, safe: number) {
      const last = harms[harms.length - 1]
      // A blast that grows is told of many times: it is one place.
      if (last && Math.hypot(last.x - x, last.z - z) < 1) last.radius = Math.max(last.radius, radius)
      else harms = [...harms, { x, z, radius }].slice(-MOST_HARMS)
      herd.members.forEach((m, i) => {
        if (m.gone || Math.hypot(m.x - x, m.z - z) > safe) return
        const w = walks[i]!
        const [ax, az, bx, bz] = legOf(w)
        w.fear = FEARS_S
        w.way = (bx - ax) * (m.x - x) + (bz - az) * (m.z - z) >= 0 ? 1 : -1
      })
    },
    reset() { random = draw(); harms = []; seen = false; for (const m of herd.members) m.gone = true },
  }
}
