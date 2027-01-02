import { BoxGeometry, type BufferGeometry, Color, CylinderGeometry, Euler, ExtrudeGeometry, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Shape, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { CityPlan, CityWaters } from '../../../types/lab/city'
import type { CityTrack } from '../../../types/lab/cityStreet'
import type { LabLooseHandle } from '../../../types/lab/physics'
import { painted } from '../../land/shapes'
import { NOTED, tracksOf } from './tracks'

// The cars of a city (ADR-0192, ADR-0217). Each keeps its distance to the one before it, lets those of another street go first where that one's turn it is,
// slows down for a bend and stops for whatever stands or walks in its way: a wall of the page, a crate, a person. Water lifts them and takes them along.

const MOST_CARS = 420
/** Cars drive in the streets up to here, in halves of the city: farther off nobody sees them. */
const DRIVEN = 1.25
const CAR_ROADS = 8
const PAINTS = ['#d8d9da', '#1c1d20', '#6d7175', '#8c1f1c', '#23406e', '#b9bcbf', '#3b3d40', '#e6e4de']
const NONE = new Matrix4().makeScale(0, 0, 0)

/** How high a car stands, in metres; then how deep water stops one, how deep it lifts one, and how much of one that floats is under water. */
const ROAD = 0.2
const STALLS = 0.3
const FLOATS = 0.6
const DRAUGHT = 0.5
/** How long a floating car takes to go as fast as the water, and how long to rise or sink to where it belongs, in seconds. */
const CATCHES = 0.7
const SETTLES = 0.25
/** What a floating car goes over, in metres, and how far it rocks and how fast it turns, in radians. */
const CLEARS = 0.5
const ROCKS = 0.28
const TURNS = 0.8
/** The speed of the water, in metres a second, at which a car turns as fast as it does. */
const BRISK = 5
/** Spreads the cars evenly over what differs between them, without a part in the chance that builds the city. */
const GOLDEN = 0.618034

/** A car as a box: its size, where its middle is over the road, in metres, and its weight as one that lets water in, in kilograms. */
const BOX = new Vector3(4.4, 1.35, 1.8)
const MIDDLE = new Vector3(0, 0.85, 0)
const WEIGHT = 2400

/** How long a car is and the room it leaves to the one before it, in metres; how it gathers speed and how it brakes, usually and at the most, in metres a second
 * each second. */
const [LONG, GAP] = [4.4, 2.2]
const [GATHERS, BRAKES, HARDEST] = [2.4, 3, 8]
/** The room a car takes up from its middle to each side and over the ground, in metres. */
const [HALF, TALL] = [0.95, 1.4]
/** How often one looks whether something is in its way, in seconds, and at every how many metres of it. */
const [LOOKS, EACH] = [0.2, 1.2]
/** How fast one takes the tightest bend, in metres a second, and how far ahead bends are looked for. */
const [BEND, AHEAD] = [2.8, 7]
/** A crossing stays with one street for so long at least while another waits, in seconds; who has waited so long goes in though it is not free beyond. */
const [TURN, PATIENCE] = [5, 25]
/** Of a street at least so long, in metres, cars are seen to drive along it; and so much of a track there is at least to each car. */
const [LEAST, APART] = [30, 11]
/** Two circles stand for a car where others go round it: so far before and behind its middle, and so wide, in metres. */
export const CAR_ROOM = 1.1
const ENDS = 1.25

/** A shape seen from the side, so wide, with its edges taken off. */
function sideways(points: readonly (readonly [number, number])[], wide: number): BufferGeometry {
  const shape = new Shape()
  points.forEach(([x, y], i) => (i ? shape.lineTo(x, y) : shape.moveTo(x, y)))
  const edge = 0.06
  return new ExtrudeGeometry(shape, { depth: wide - 2 * edge, bevelEnabled: true, bevelSize: 0.03, bevelThickness: edge, bevelSegments: 1, steps: 1 }).translate(0, 0, -wide / 2 + edge)
}
/** All of a car but its windows: paint, roof, wheels, lights. What is dark stays so in any paint. */
function bodyOfCar(): BufferGeometry {
  const wheel = (x: number, z: number) => painted(new CylinderGeometry(0.33, 0.33, 0.24, 9).rotateX(Math.PI / 2).translate(x, 0.33, z), '#101112')
  const block = (x: number, y: number, z: number, w: number, h: number, d: number, color: string) => painted(new BoxGeometry(w, h, d).translate(x, y, z), color)
  return mergeGeometries([
    painted(sideways([[-2.18, 0.36], [-2.2, 0.82], [-1.98, 0.95], [1.02, 0.97], [1.98, 0.78], [2.18, 0.6], [2.16, 0.34]], 1.78), '#ffffff', 0.7, 1),
    painted(sideways([[-1.06, 1.39], [-0.96, 1.46], [0.36, 1.47], [0.5, 1.39]], 1.42), '#ffffff'),
    ...[-1.35, 1.38].flatMap((x) => [wheel(x, 0.82), wheel(x, -0.82)]),
    ...[0.62, -0.62].flatMap((z) => [block(2.17, 0.64, z, 0.08, 0.13, 0.34, '#ffffff'), block(-2.19, 0.78, z, 0.06, 0.14, 0.32, '#7a1210')]),
    block(0, 0.42, 0, 3.9, 0.16, 1.82, '#1a1b1d'),
  ])
}

interface Car { track: CityTrack; at: number; speed: number; now: number; stopped: boolean; x: number; z: number; swept: boolean; y: number; climb: number; turn: number; runX: number; runZ: number; afloat: number; looks: number; blocked: number; waits: number; lent?: LabLooseHandle | null | undefined; loose?: boolean }
/** The share of a way to go that is gone after `dt`, whatever the steps are. */
const nearer = (dt: number, takes: number) => 1 - Math.exp(-dt / takes)
const [spot, front, back] = [{ x: 0, z: 0 }, { x: 0, z: 0 }, { x: 0, z: 0 }]
/** How fast one may go to stand after so many metres. */
const stopsIn = (far: number) => Math.sqrt(2 * BRAKES * Math.max(0, far))

/** The crossing a place of a track lies in, or -1. */
const crossingAt = (track: CityTrack, s: number) => track.crossing[Math.floor((((s % track.long) + track.long) % track.long) / NOTED)] ?? -1

export function carsOf(plan: CityPlan, traffic: number, random: () => number, rise: (x: number, z: number) => number = () => 0) {
  const near = plan.roads.filter((r) => r.width >= CAR_ROADS && r.line.some((_v, i) => i % 2 === 0 && Math.hypot(r.line[i]!, r.line[i + 1]!) < plan.half * DRIVEN))
  const { tracks, crossings } = tracksOf(near, LEAST)
  const total = tracks.reduce((sum, t) => sum + t.long, 0)
  const asked = total ? Math.min(MOST_CARS, Math.round((total / 90) * traffic)) : 0
  // A track is picked by its length, so a long street has more cars than a short one; on each they begin spread out, and none on a crossing.
  const on = tracks.map(() => 0)
  for (let k = 0; k < asked; k++) {
    let left = random() * total
    const i = Math.max(0, tracks.findIndex((t) => (left -= t.long) <= 0))
    if ((on[i]! + 1) * APART <= tracks[i]!.long) on[i]!++
  }
  const cars: Car[] = []
  /** Those of each track, in the order in which they drive: it stays, for none overtakes. */
  const rows = tracks.map((track, i) => {
    const each = track.long / (on[i]! || 1)
    const row: Car[] = []
    const first = random() * each
    let last = -Infinity
    for (let k = 0; k < on[i]!; k++) {
      let at = Math.max(first + each * (k + 0.5 * random() * Math.min(1, each / APART - 1)), last + LONG + GAP)
      while (at < track.long + first && [-LONG / 2, LONG / 2].some((e) => crossingAt(track, at + e) >= 0)) at += NOTED
      if (at > first + track.long - LONG - GAP) break
      last = at
      row.push({ track, at: at % track.long, speed: 7 + 6 * random(), now: 0, stopped: false, x: 0, z: 0, swept: false, y: ROAD, climb: 0, turn: 0, runX: 0, runZ: 0, afloat: 0, looks: random() * LOOKS, blocked: Infinity, waits: 0 })
    }
    cars.push(...row)
    return row
  })
  const count = cars.length
  const start = cars.map((c) => c.at)
  const paint = cars.map(() => new Color(PAINTS[Math.floor(random() * PAINTS.length)]))
  const body = new InstancedMesh(bodyOfCar(), new MeshStandardMaterial({ vertexColors: true, roughness: 0.32, metalness: 0.35 }), count)
  const cab = new InstancedMesh(sideways([[-1.5, 0.92], [-1.02, 1.4], [0.42, 1.42], [1.12, 0.92]], 1.5), new MeshStandardMaterial({ color: '#12161a', roughness: 0.12, metalness: 0.2 }), count)
  const [m, q, one] = [new Matrix4(), new Quaternion(), new Vector3(1, 1, 1)]
  const place = (car: Car, i: number) => {
    // It points from where its back wheels are to where its front wheels are, and so turns into a bend and does not jump round it.
    car.track.at(car.at + ENDS, front)
    car.track.at(car.at - ENDS, back)
    car.x = (front.x + back.x) / 2
    car.z = (front.z + back.z) / 2
    car.turn = Math.atan2(-(front.z - back.z), front.x - back.x)
    const [high, low] = [rise(front.x, front.z), rise(back.x, back.z)]
    car.y = (high + low) / 2 + ROAD
    car.climb = Math.atan2(high - low, 2 * ENDS)
    m.compose(new Vector3(car.x, car.y, car.z), turned(car, q), one)
    body.setMatrixAt(i, m)
    cab.setMatrixAt(i, m)
  }
  const lean = new Euler(0, 0, 0, 'YXZ')
  /** Which way it points, also up and down a hill. */
  const turned = (car: Car, to: Quaternion) => to.setFromEuler(lean.set(0, car.turn, car.climb))
  /** A car that water has lifted: it goes where the water goes, round what stands, and lies where it is let down. */
  function drift(car: Car, i: number, dt: number, { waterAt, topAt }: CityWaters) {
    const water = waterAt(car.x, car.z)
    const floor = Math.max((water?.land ?? rise(car.x, car.z)) + ROAD, rise(car.x, car.z) + topAt(car.x, car.z))
    const floats = !!water?.depth && water.top - floor > DRAUGHT
    car.y += ((floats ? water.top - DRAUGHT : floor) - car.y) * nearer(dt, SETTLES)
    const own = (i * GOLDEN) % 1
    if (floats) {
      const share = nearer(dt, CATCHES)
      car.runX += (water.runX - car.runX) * share
      car.runZ += (water.runZ - car.runZ) * share
      car.afloat += dt
      car.turn += (own - 0.5) * 2 * TURNS * Math.min(1, Math.hypot(car.runX, car.runZ) / BRISK) * dt
      const free = (x: number, z: number) => !!waterAt(x, z) && rise(x, z) + topAt(x, z) <= car.y + CLEARS
      const [x, z] = [car.x + car.runX * dt, car.z + car.runZ * dt]
      // Along a wall it slides.
      if (free(x, z)) [car.x, car.z] = [x, z]
      else if (free(x, car.z)) [car.x, car.runZ] = [x, 0]
      else if (free(car.x, z)) [car.runX, car.z] = [0, z]
      else car.runX = car.runZ = 0
    } else car.runX = car.runZ = 0
    // It begins level, rocks each in its own time, and keeps the lean it is let down with.
    const rocks = ROCKS * Math.min(1, car.afloat)
    lean.set(rocks * Math.sin(car.afloat * (1 + own)), car.turn, rocks * Math.sin(car.afloat * (1.7 - own)))
    m.compose(new Vector3(car.x, car.y, car.z), q.setFromEuler(lean), one)
    body.setMatrixAt(i, m)
    cab.setMatrixAt(i, m)
  }
  /** A car of a scene with a world is a thing of it: it drives as before until water, a blast or something that hits it sets it free. */
  function lend(car: Car, i: number, give: NonNullable<CityWaters['lend']>) {
    const [at, turn] = [new Vector3(), new Quaternion()]
    car.lent = give({
      material: 'metal', size: BOX, weight: WEIGHT, carried: true,
      read(p, r) { turned(car, r); p.copy(MIDDLE).applyQuaternion(r); p.x += car.x; p.y += car.y; p.z += car.z },
      write(p, r) {
        at.copy(MIDDLE).applyQuaternion(turn.copy(r)).negate().add(p)
        car.x = p.x
        car.z = p.z
        m.compose(at, turn, one)
        body.setMatrixAt(i, m)
        cab.setMatrixAt(i, m)
      },
      freed() { car.loose = car.stopped = true },
      reset() { car.lent = undefined; car.loose = false },
    })
  }
  const shown = () => { body.instanceMatrix.needsUpdate = cab.instanceMatrix.needsUpdate = true }
  /** One that the city drives, or that stands on its street. */
  const drives = (car: Car) => !car.loose && !car.swept
  /** How far ahead something is in the way, up to `most` metres from the middle of the car. */
  function clearFor(car: Car, most: number, { stands, near: others }: CityWaters): number {
    if (!stands && !others) return Infinity
    for (let far = LONG / 2 + HALF; far < most; far += EACH) {
      const { x, z } = car.track.at(car.at + far, spot)
      let met = stands?.(x, z, HALF, TALL) ?? false
      if (!met) others?.(x, z, HALF, (i) => { const other = i < 0 ? null : cars[i]!; met ||= !other || (other !== car && !drives(other)) })
      if (met) return far - HALF
    }
    return Infinity
  }
  /** Whose turn it is at each crossing: that of the street whose cars are in it, and then of the one that waits. */
  function turns(dt: number) {
    for (const c of crossings) { c.inside = 0; c.since += dt }
    for (const car of cars) {
      if (!drives(car)) continue
      const c = crossingOf(car)
      if (c < 0) continue
      crossings[c]!.inside++
      if (crossings[c]!.inside === 1) crossings[c]!.holder = car.track.lane
    }
    for (const c of crossings) {
      if (!c.inside && c.wants >= 0) Object.assign(c, { holder: c.wants, since: 0 })
      c.waiting = c.wants === c.holder ? -1 : c.wants
      c.wants = -1
    }
  }
  const crossingOf = (car: Car) => { const c = crossingAt(car.track, car.at + LONG / 2); return c >= 0 ? c : crossingAt(car.track, car.at - LONG / 2) }
  /** How far a car may go before a crossing it has to wait at. `room` is how far the one before it is. */
  function mayGo(car: Car, room: number, ahead: Car | null, dt: number): number {
    const { track } = car
    const nose = car.at + LONG / 2
    const own = crossingOf(car)
    const look = (car.now * car.now) / (2 * BRAKES) + NOTED * 3
    for (let far = 0; far < look; far += NOTED) {
      const c = crossingAt(track, nose + far)
      if (c < 0 || c === own) continue
      const crossing = crossings[c]!
      const mine = crossing.holder === track.lane
      let through = far
      while (through < far + 60 && crossingAt(track, nose + through) === c) through += NOTED
      const fits = room > through + LONG || (!!ahead && ahead.now > 2) || car.waits > PATIENCE
      const stops = Math.max(0, far - NOTED)
      const late = (car.now * car.now) / (2 * HARDEST) > stops
      if (mine && fits && (crossing.waiting < 0 || crossing.since < TURN || late)) return Infinity
      if (!mine) crossing.wants = track.lane
      if (car.now < 0.1) car.waits += dt
      return stops
    }
    car.waits = 0
    return Infinity
  }
  /** How fast the bends right ahead let one go. */
  function bends(car: Car): number {
    const { x, z } = car.track.at(car.at + AHEAD / 2, front)
    const [ax, az] = [Math.cos(car.turn), -Math.sin(car.turn)]
    const to = car.track.at(car.at + AHEAD, back)
    const far = Math.hypot(to.x - x, to.z - z) || 1
    const along = Math.max(-1, Math.min(1, ((to.x - x) * ax + (to.z - z) * az) / far))
    return BEND + (car.speed - BEND) * Math.max(0, along) ** 6
  }
  function go(car: Car, i: number, ahead: Car | null, dt: number, around: CityWaters) {
    const { long } = car.track
    const room = ahead ? ((((ahead.at - car.at) % long) + long) % long) - LONG - GAP : Infinity
    car.looks -= dt
    if (car.looks <= 0) {
      car.looks = LOOKS
      const far = clearFor(car, LONG / 2 + HALF + GAP + (car.now * car.now) / (2 * BRAKES) + 2, around)
      car.blocked = far - LONG / 2 - GAP / 2
    }
    const free = Math.min(room, car.blocked, mayGo(car, room, ahead, dt))
    const wants = Math.min(car.speed, bends(car), stopsIn(free))
    car.now = wants > car.now ? Math.min(wants, car.now + GATHERS * dt) : Math.max(wants, car.now - HARDEST * dt)
    const goes = Math.max(0, Math.min(car.now * dt, free))
    if (!goes) car.now = 0
    car.blocked -= goes
    car.at = (car.at + goes) % long
    if (goes) place(car, i)
  }
  const reset = () => {
    // One that was set free is taken from the world, and is lent to it anew.
    for (const car of cars) if (car.loose) { car.lent?.back(); car.lent = undefined; car.loose = false }
    for (const c of crossings) Object.assign(c, { holder: -1, wants: -1, waiting: -1, inside: 0, since: 0 })
    cars.forEach((car, i) => { Object.assign(car, { at: start[i]!, now: car.speed / 2, stopped: false, swept: false, y: ROAD, runX: 0, runZ: 0, afloat: 0, blocked: 0, looks: 0, waits: 0 }); body.setColorAt(i, paint[i]!); place(car, i) })
    if (body.instanceColor) body.instanceColor.needsUpdate = true
    shown()
  }
  reset()
  const numbers = new Map(cars.map((car, i) => [car, i]))
  return {
    meshes: count ? [body, cab] : [],
    /** For whoever goes about in the scene: two to a car, the front one first; null for one that is gone. */
    count: 2 * count,
    whereIs(k: number): { x: number; z: number; speed: number } | null {
      const car = cars[k >> 1]!
      if (car.loose && !car.lent) return null
      const off = k % 2 ? -ENDS : ENDS
      return { x: car.x + Math.cos(car.turn) * off, z: car.z - Math.sin(car.turn) * off, speed: drives(car) && !car.stopped ? car.now : Math.hypot(car.runX, car.runZ) }
    },
    /** Lets the cars go on. Water stops them first, whatever drove or burnt them, and then takes them along. */
    drive(dt: number, around: CityWaters) {
      if (!count) return
      turns(dt)
      for (const row of rows) for (let k = row.length - 1; k >= 0; k--) {
        const car = row[k]!
        const i = numbers.get(car)!
        if (around.lend && car.lent === undefined && !car.swept) lend(car, i, around.lend)
        if (car.loose) continue
        if (!car.swept) {
          const water = around.waterAt(car.x, car.z)
          const deep = water?.depth ? water.top - ROAD - rise(car.x, car.z) : 0
          if (deep > STALLS) car.stopped = true
          car.swept = deep > FLOATS
          if (car.swept && car.lent) { car.lent.free(); continue }
        }
        if (car.swept) { drift(car, i, dt, around); continue }
        // Nobody drives on where harm was done.
        if (car.stopped || around.alarm?.(car.x, car.z)) { car.now = 0; continue }
        // The next of the row that is still on the street.
        let ahead: Car | null = null
        for (let n = 1; n < row.length && !ahead; n++) { const other = row[(k + n) % row.length]!; if (drives(other)) ahead = other }
        go(car, i, ahead, dt, around)
      }
      shown()
    },
    /** Burns out the cars for which `struck` says so. */
    strike(struck: (x: number, z: number) => boolean) {
      const burnt = new Color('#171513')
      cars.forEach((car, i) => { if (!car.stopped && struck(car.x, car.z)) { car.stopped = true; body.setColorAt(i, burnt) } })
      if (body.instanceColor) body.instanceColor.needsUpdate = true
    },
    /** Takes away those for which `gone` says so, until the city is put back. */
    lose(gone: (x: number, z: number) => boolean) {
      cars.forEach((car, i) => {
        if (!gone(car.x, car.z)) return
        car.lent?.back()
        // As one set free: it is neither driven nor drawn by the city any more, and is lent anew at the next start.
        car.lent = null
        car.loose = car.stopped = true
        for (const mesh of [body, cab]) mesh.setMatrixAt(i, NONE)
      })
      shown()
    },
    reset,
  }
}
