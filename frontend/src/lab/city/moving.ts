import { BoxGeometry, type BufferGeometry, Color, CylinderGeometry, Euler, ExtrudeGeometry, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Shape, Vector3 } from 'three'
import { mergeGeometries } from 'three/examples/jsm/utils/BufferGeometryUtils.js'
import type { CityPlan, CityRoad, CityWaters } from '../../types/lab/city'
import type { LabLooseHandle } from '../../types/lab/physics'
import { painted, shapesOf } from '../land/shapes'
import { CHARRED, GONE, standsOf, WHOLE } from '../land/stands'
import { gridOf, insideRing } from './shapes'

// What is in a city besides its buildings (ADR-0192): cars that drive along its streets, trees in its parks and along the wide streets, and rubble.

const MOST_CARS = 420
const MOST_TREES = 2200
/** Cars drive in the streets up to here, in halves of the city: farther off nobody sees them. */
const DRIVEN = 1.25
const CAR_ROADS = 8
const PAINTS = ['#d8d9da', '#1c1d20', '#6d7175', '#8c1f1c', '#23406e', '#b9bcbf', '#3b3d40', '#e6e4de']
const UP = new Vector3(0, 1, 0)
/** How high a tree of a street is, in metres; how many are drawn with their near shape; and their colours. */
const TREE = 10
const NEAR_TREES = 90
/** How far from the edge of a road a trunk stands at least, in metres. */
const ROOM_FOR_A_TRUNK = 0.5
/** How far beside a street its trees stand, in metres: by the kerb, so that people pass between them and the walls (folk.ts). */
const BY_THE_KERB = 0.7
/** How wide a crown is, from its trunk, against the height of its tree; how much of it may touch a wall, in metres; how near a wall a trunk stands at the
 * nearest; and the smallest tree that is planted, against the usual one. */
const [CROWN, BRUSHES, OFF_A_WALL, SAPLING] = [0.34, 0.5, 1, 0.3]
const LEAVES = ['#4f6638', '#5d7345', '#435834', '#6b7a49']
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

interface Lane { road: CityRoad; ends: number[]; long: number }
interface Car { lane: Lane; at: number; speed: number; side: number; stopped: boolean; x: number; z: number; swept: boolean; y: number; turn: number; runX: number; runZ: number; afloat: number; lent?: LabLooseHandle | null | undefined; loose?: boolean }
/** The share of a way to go that is gone after `dt`, whatever the steps are. */
const nearer = (dt: number, takes: number) => 1 - Math.exp(-dt / takes)

export function carsOf(plan: CityPlan, traffic: number, random: () => number) {
  const lanes = plan.roads.filter((r) => r.width >= CAR_ROADS && r.line.some((_v, i) => i % 2 === 0 && Math.hypot(r.line[i]!, r.line[i + 1]!) < plan.half * DRIVEN)).map((road): Lane => {
    const ends = [0]
    for (let i = 0; i + 3 < road.line.length; i += 2) ends.push(ends[ends.length - 1]! + Math.hypot(road.line[i + 2]! - road.line[i]!, road.line[i + 3]! - road.line[i + 1]!))
    return { road, ends, long: ends[ends.length - 1]! }
  }).filter((lane) => lane.long > 30)
  const total = lanes.reduce((sum, lane) => sum + lane.long, 0)
  const count = total ? Math.min(MOST_CARS, Math.round((total / 45) * traffic)) : 0
  // A lane is picked by its length, so a long street has more cars than a short one.
  const cars = Array.from({ length: count }, (): Car => {
    let left = random() * total
    const lane = lanes.find((l) => (left -= l.long) <= 0) ?? lanes[0]!
    return { lane, at: random() * lane.long, speed: 7 + 6 * random(), side: random() < 0.5 ? -1 : 1, stopped: false, x: 0, z: 0, swept: false, y: ROAD, turn: 0, runX: 0, runZ: 0, afloat: 0 }
  })
  const start = cars.map((c) => c.at)
  const paint = cars.map(() => new Color(PAINTS[Math.floor(random() * PAINTS.length)]))
  const body = new InstancedMesh(bodyOfCar(), new MeshStandardMaterial({ vertexColors: true, roughness: 0.32, metalness: 0.35 }), count)
  const cab = new InstancedMesh(sideways([[-1.5, 0.92], [-1.02, 1.4], [0.42, 1.42], [1.12, 0.92]], 1.5), new MeshStandardMaterial({ color: '#12161a', roughness: 0.12, metalness: 0.2 }), count)
  const [m, q, one] = [new Matrix4(), new Quaternion(), new Vector3(1, 1, 1)]
  const place = (car: Car, i: number) => {
    const { ends, road, long } = car.lane
    const at = car.side > 0 ? car.at : long - car.at
    let k = 1
    while (k < ends.length - 1 && ends[k]! < at) k++
    const [ax, az, bx, bz] = road.line.slice(2 * k - 2, 2 * k + 2) as [number, number, number, number]
    const [run, t] = [ends[k]! - ends[k - 1]! || 1, (at - ends[k - 1]!) / (ends[k]! - ends[k - 1]! || 1)]
    const [ux, uz] = [((bx - ax) / run) * car.side, ((bz - az) / run) * car.side]
    const off = road.width / 4
    car.x = ax + (bx - ax) * t - uz * off
    car.z = az + (bz - az) * t + ux * off
    car.turn = Math.atan2(-uz, ux)
    m.compose(new Vector3(car.x, ROAD, car.z), q.setFromAxisAngle(UP, car.turn), one)
    body.setMatrixAt(i, m)
    cab.setMatrixAt(i, m)
  }
  const lean = new Euler(0, 0, 0, 'YXZ')
  /** A car that water has lifted: it goes where the water goes, round what stands, and lies where it is let down. */
  function drift(car: Car, i: number, dt: number, { waterAt, topAt }: CityWaters) {
    const water = waterAt(car.x, car.z)
    const floor = Math.max((water?.land ?? 0) + ROAD, topAt(car.x, car.z))
    const floats = !!water?.depth && water.top - floor > DRAUGHT
    car.y += ((floats ? water.top - DRAUGHT : floor) - car.y) * nearer(dt, SETTLES)
    const own = (i * GOLDEN) % 1
    if (floats) {
      const share = nearer(dt, CATCHES)
      car.runX += (water.runX - car.runX) * share
      car.runZ += (water.runZ - car.runZ) * share
      car.afloat += dt
      car.turn += (own - 0.5) * 2 * TURNS * Math.min(1, Math.hypot(car.runX, car.runZ) / BRISK) * dt
      const free = (x: number, z: number) => !!waterAt(x, z) && topAt(x, z) <= car.y + CLEARS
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
      read(p, r) { r.setFromAxisAngle(UP, car.turn); p.set(car.x, ROAD, car.z).add(MIDDLE) },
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
  const reset = () => {
    // One that was set free is taken from the world, and is lent to it anew.
    for (const car of cars) if (car.loose) { car.lent?.back(); car.lent = undefined; car.loose = false }
    cars.forEach((car, i) => { Object.assign(car, { at: start[i]!, stopped: false, swept: false, y: ROAD, runX: 0, runZ: 0, afloat: 0 }); body.setColorAt(i, paint[i]!); place(car, i) })
    if (body.instanceColor) body.instanceColor.needsUpdate = true
    shown()
  }
  reset()
  return {
    meshes: count ? [body, cab] : [],
    /** Lets the cars go on. Water stops them first, whatever drove or burnt them, and then takes them along. */
    drive(dt: number, around: CityWaters) {
      if (!count) return
      cars.forEach((car, i) => {
        if (around.lend && car.lent === undefined && !car.swept) lend(car, i, around.lend)
        if (car.loose) return
        if (!car.swept) {
          const water = around.waterAt(car.x, car.z)
          const deep = water?.depth ? water.top - ROAD : 0
          if (deep > STALLS) car.stopped = true
          car.swept = deep > FLOATS
          if (car.swept && car.lent) return car.lent.free()
        }
        if (car.swept) return drift(car, i, dt, around)
        // Nobody drives on where harm was done.
        if (car.stopped || around.alarm?.(car.x, car.z)) return
        car.at = (car.at + car.speed * dt) % car.lane.long
        place(car, i)
      })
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

/** Whether a place is on a road: a tree beside one street may else stand on the one that crosses it. */
function pavedOf(roads: readonly CityRoad[]) {
  const near = gridOf<[number, number, number, number, number]>(80)
  for (const { width, line } of roads) for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const half = width / 2 + ROOM_FOR_A_TRUNK
    near.add([ax, az, bx, bz, half], [Math.min(ax, bx) - half, Math.min(az, bz) - half, Math.max(ax, bx) + half, Math.max(az, bz) + half])
  }
  return (x: number, z: number) => near.at(x, z).some(([ax, az, bx, bz, half]) => {
    const [dx, dz] = [bx - ax, bz - az]
    const along = Math.max(0, Math.min(1, ((x - ax) * dx + (z - az) * dz) / (dx * dx + dz * dz || 1)))
    return Math.hypot(x - ax - dx * along, z - az - dz * along) < half
  })
}

/** How far from a place the nearest wall is, up to `most`, told by looking round it ever farther out. */
function roomAt(x: number, z: number, most: number, taken: (x: number, z: number) => boolean): number {
  for (let far = OFF_A_WALL; far < most; far += 0.6) for (let k = 0; k < 8; k++) if (taken(x + far * Math.cos(k * Math.PI / 4), z + far * Math.sin(k * Math.PI / 4))) return far - 0.3
  return most
}

/** `paths`: the ways through its parks, which stay clear as its streets do. */
export function treesOf(plan: CityPlan, taken: (x: number, z: number) => boolean, random: () => number, paths: readonly CityRoad[] = []) {
  const at: [number, number, number][] = []
  const near = (x: number, z: number) => Math.hypot(x, z) < plan.half * 1.3
  const wet = gridOf<number[]>(80)
  for (const [outline] of plan.water) if (outline) wet.add(outline, outline)
  const paved = pavedOf([...plan.roads, ...paths])
  const free = (x: number, z: number) => near(x, z) && !taken(x, z) && !paved(x, z) && !wet.at(x, z).some((ring) => insideRing(ring, x, z))
  // A wood is in the green as well, and is planted again far closer.
  const areas = [...plan.green.map((a) => [a, 160] as const), ...(plan.woods ?? []).map((a) => [a, 45] as const)]
  for (const [area, apart] of areas) {
    const ring = area[0]
    if (!ring) continue
    const [xs, zs] = [ring.filter((_v, i) => i % 2 === 0), ring.filter((_v, i) => i % 2 === 1)]
    // Only the part of a large park that is near is planted.
    const side = (list: number[]) => [Math.max(-plan.half * 1.3, Math.min(...list)), Math.min(plan.half * 1.3, Math.max(...list))] as const
    const [[x0, x1], [z0, z1]] = [side(xs), side(zs)]
    if (x1 <= x0 || z1 <= z0) continue
    for (let k = 0; k < Math.min(500, ((x1 - x0) * (z1 - z0)) / apart); k++) {
      const [x, z] = [x0 + (x1 - x0) * random(), z0 + (z1 - z0) * random()]
      if (insideRing(ring, x, z) && free(x, z)) at.push([x, z, 0.7 + 0.9 * random()])
    }
  }
  for (const { width, line } of plan.roads) {
    if (width < 11) continue
    for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
      const long = Math.hypot(bx - ax, bz - az)
      for (let t = 9; t < long; t += 13) for (const s of [-1, 1]) {
        if (random() > 0.62) continue
        const off = (width / 2 + BY_THE_KERB) * s
        const [x, z] = [ax + ((bx - ax) * t - (bz - az) * off) / long, az + ((bz - az) * t + (bx - ax) * off) / long]
        if (free(x, z)) at.push([x, z, 0.5 + 0.4 * random()])
      }
    }
  }
  while (at.length > MOST_TREES) at[Math.floor(random() * at.length)] = at.pop()!
  // The trees of the land (lab/land), one by one where a park or a street has them.
  const stands = standsOf<'broadleaf'>(plan.half * 2)
  const stand = stands.add('broadleaf', shapesOf('broadleaf'), at.length, NEAR_TREES)
  const [m, q, color] = [new Matrix4(), new Quaternion(), new Color()]
  for (const [x, z, k] of at) {
    // Its crown has room beside the walls, or it is a smaller tree; where there is none for any, none is planted.
    const asked = TREE * k * (0.85 + 0.3 * random())
    const room = roomAt(x, z, asked * CROWN, taken)
    const high = Math.min(asked, (room + BRUSHES) / CROWN)
    if (room < OFF_A_WALL || high < TREE * SAPLING) continue
    m.compose(new Vector3(x, 0, z), q.setFromAxisAngle(UP, random() * 6.3), new Vector3(high * (0.8 + 0.3 * random()), high, high * (0.8 + 0.3 * random())))
    stands.put(stand!, m, color.set(LEAVES[Math.floor(random() * LEAVES.length)]!).offsetHSL((random() - 0.5) * 0.04, (random() - 0.5) * 0.1, (random() - 0.5) * 0.06))
  }
  return {
    stands,
    /** Burns the crowns, and with `whole` takes the trunks as well. */
    strike(struck: (x: number, z: number) => boolean, whole = false) { stands.mark((_kind, x, z) => (struck(x, z) ? (whole ? GONE : CHARRED) : WHOLE)) },
    reset: stands.reset,
  }
}
