import { BoxGeometry, Color, IcosahedronGeometry, InstancedMesh, Matrix4, MeshStandardMaterial, Quaternion, Vector3 } from 'three'
import type { CityPlan, CityRoad } from '../../types/labCity'
import { gridOf, insideRing } from './shapes'

// What is in a city besides its buildings (ADR-0192): cars that drive along its streets, trees in its parks and along the wide streets, and rubble.

const MOST_CARS = 420
const MOST_TREES = 1400
const CAR_ROADS = 8
const PAINTS = ['#d8d9da', '#1c1d20', '#6d7175', '#8c1f1c', '#23406e', '#b9bcbf', '#3b3d40', '#e6e4de']
const UP = new Vector3(0, 1, 0)
const NONE = new Matrix4().makeScale(0, 0, 0)

interface Lane { road: CityRoad; ends: number[]; long: number }
interface Car { lane: Lane; at: number; speed: number; side: number; stopped: boolean; x: number; z: number }

export function carsOf(plan: CityPlan, traffic: number, random: () => number) {
  const lanes = plan.roads.filter((r) => r.width >= CAR_ROADS).map((road): Lane => {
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
    return { lane, at: random() * lane.long, speed: 7 + 6 * random(), side: random() < 0.5 ? -1 : 1, stopped: false, x: 0, z: 0 }
  })
  const start = cars.map((c) => c.at)
  const paint = cars.map(() => new Color(PAINTS[Math.floor(random() * PAINTS.length)]))
  const body = new InstancedMesh(new BoxGeometry(4.4, 0.85, 1.8).translate(0, 0.72, 0), new MeshStandardMaterial({ roughness: 0.3, metalness: 0.4 }), count)
  const cab = new InstancedMesh(new BoxGeometry(2.3, 0.6, 1.55).translate(0, 1.42, 0), new MeshStandardMaterial({ color: '#15191d', roughness: 0.15 }), count)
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
    m.compose(new Vector3(car.x, 0.2, car.z), q.setFromAxisAngle(UP, Math.atan2(-uz, ux)), one)
    body.setMatrixAt(i, m)
    cab.setMatrixAt(i, m)
  }
  const shown = () => { body.instanceMatrix.needsUpdate = cab.instanceMatrix.needsUpdate = true }
  const reset = () => {
    cars.forEach((car, i) => { car.at = start[i]!; car.stopped = false; body.setColorAt(i, paint[i]!); place(car, i) })
    if (body.instanceColor) body.instanceColor.needsUpdate = true
    shown()
  }
  reset()
  return {
    meshes: count ? [body, cab] : [],
    drive(dt: number) {
      if (!count) return
      cars.forEach((car, i) => {
        if (car.stopped) return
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
    reset,
  }
}

export function treesOf(plan: CityPlan, taken: (x: number, z: number) => boolean, random: () => number) {
  const at: [number, number, number][] = []
  const near = (x: number, z: number) => Math.hypot(x, z) < plan.half * 1.3
  const wet = gridOf<number[]>(80)
  for (const [outline] of plan.water) if (outline) wet.add(outline, outline)
  const free = (x: number, z: number) => near(x, z) && !taken(x, z) && !wet.at(x, z).some((ring) => insideRing(ring, x, z))
  for (const area of plan.green) {
    const ring = area[0]
    if (!ring) continue
    const [xs, zs] = [ring.filter((_v, i) => i % 2 === 0), ring.filter((_v, i) => i % 2 === 1)]
    // Only the part of a large park that is near is planted.
    const side = (list: number[]) => [Math.max(-plan.half * 1.3, Math.min(...list)), Math.min(plan.half * 1.3, Math.max(...list))] as const
    const [[x0, x1], [z0, z1]] = [side(xs), side(zs)]
    if (x1 <= x0 || z1 <= z0) continue
    for (let k = 0; k < Math.min(500, ((x1 - x0) * (z1 - z0)) / 160); k++) {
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
        if (random() > 0.45) continue
        const off = (width / 2 + 1.6) * s
        const [x, z] = [ax + ((bx - ax) * t - (bz - az) * off) / long, az + ((bz - az) * t + (bx - ax) * off) / long]
        if (free(x, z)) at.push([x, z, 0.5 + 0.4 * random()])
      }
    }
  }
  while (at.length > MOST_TREES) at[Math.floor(random() * at.length)] = at.pop()!
  const shape = new IcosahedronGeometry(3, 1)
  const points = shape.attributes.position!
  for (let i = 0; i < points.count; i++) {
    const [x, y, z] = [points.getX(i), points.getY(i), points.getZ(i)]
    const k = 1 + 0.16 * Math.sin(x * 2.1 + y) + 0.12 * Math.sin(z * 2.7 - y * 1.3)
    points.setXYZ(i, x * k, y * k, z * k)
  }
  shape.computeVertexNormals()
  const crowns = new InstancedMesh(shape, new MeshStandardMaterial({ roughness: 1 }), at.length)
  const trunks = new InstancedMesh(new BoxGeometry(0.4, 4, 0.4).translate(0, 2, 0), new MeshStandardMaterial({ color: '#4d3c2c', roughness: 1 }), at.length)
  const [m, q, color] = [new Matrix4(), new Quaternion(), new Color()]
  at.forEach(([x, z, k], i) => {
    q.setFromAxisAngle(UP, random() * 6.3)
    crowns.setMatrixAt(i, m.compose(new Vector3(x, 5.6 * k, z), q, new Vector3(k, k * (0.9 + 0.35 * random()), k)))
    trunks.setMatrixAt(i, m.compose(new Vector3(x, 0, z), q, new Vector3(k, k, k)))
    crowns.setColorAt(i, color.set('#3c5227').offsetHSL(-0.03 + 0.06 * random(), -0.1 + 0.15 * random(), -0.05 + 0.1 * random()))
  })
  const first = crowns.instanceMatrix.array.slice()
  return {
    meshes: at.length ? [crowns, trunks] : [],
    strike(struck: (x: number, z: number) => boolean) {
      at.forEach(([x, z], i) => { if (struck(x, z)) crowns.setMatrixAt(i, NONE) })
      crowns.instanceMatrix.needsUpdate = true
    },
    reset() { crowns.instanceMatrix.array.set(first); crowns.instanceMatrix.needsUpdate = true },
  }
}
