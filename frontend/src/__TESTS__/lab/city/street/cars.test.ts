import { InstancedMesh, Matrix4, Vector3 } from 'three'
import { describe, expect, it } from 'vitest'
import { carsOf } from '../../../../lab/city/street/cars'
import { joinedRoads, tracksOf } from '../../../../lab/city/street/tracks'
import { invent, randomOf } from '../../../../lab/city/invent'
import type { CityPlan, CityWaters } from '../../../../types/lab/city'

const planOf = (roads: CityPlan['roads'], half = 200) => ({ half, parts: [], water: [], green: [], roads }) as unknown as CityPlan
const cross = planOf([{ width: 10, line: [-200, 0, 200, 0] }, { width: 10, line: [0, -200, 0, 200] }])
const dry: CityWaters = { waterAt: () => null, topAt: () => 0 }

/** Where each car is and which way it points, from the picture itself. */
function seen(cars: ReturnType<typeof carsOf>) {
  const body = cars.meshes[0] as InstancedMesh
  const m = new Matrix4()
  return Array.from({ length: body.count }, (_v, i) => { body.getMatrixAt(i, m); return { at: new Vector3().setFromMatrixPosition(m), way: new Vector3(1, 0, 0).transformDirection(m) } })
}
type Seen = ReturnType<typeof seen>[number]
/** Whether two boxes of 4.2 by 1.7 metres on the ground lie over each other (no line parts them). */
function overlap(a: Seen, b: Seen): boolean {
  const off = b.at.clone().sub(a.at)
  if (off.length() > 5) return false
  const side = (s: Seen) => new Vector3(-s.way.z, 0, s.way.x)
  const wide = (s: Seen, along: Vector3) => 2.1 * Math.abs(s.way.dot(along)) + 0.85 * Math.abs(side(s).dot(along))
  return [a.way, b.way, side(a), side(b)].every((axis) => Math.abs(off.dot(axis)) < wide(a, axis) + wide(b, axis))
}
const crashes = (all: Seen[]) => all.reduce((n, a, i) => n + all.slice(i + 1).filter((b) => overlap(a, b)).length, 0)

describe('the ways cars drive', () => {
  it('makes one street of two that go on in one another, and leaves those that turn off', () => {
    const joined = joinedRoads([{ width: 10, line: [0, 0, 100, 0] }, { width: 9, line: [200, 5, 100, 0] }, { width: 10, line: [100, 0, 100, 90] }])
    expect(joined).toHaveLength(2)
    expect(joined[0]!.width).toBe(9)
  })
  it('has no gap and no jump anywhere along a track, and says where it crosses another', () => {
    const { tracks, crossings } = tracksOf(cross.roads, 30)
    expect([tracks.length, crossings.length]).toEqual([2, 1])
    const [a, b] = [{ x: 0, z: 0 }, { x: 0, z: 0 }]
    for (const t of tracks) for (let s = 0; s < t.long; s += 0.5) expect(Math.hypot(t.at(s, a).x - t.at(s + 0.5, b).x, a.z - b.z)).toBeLessThan(0.51)
    expect([...tracks[0]!.crossing].filter((c) => c === 0).length).toBeGreaterThan(8)
  })
})

describe('the cars of a city', () => {
  it.each([['two streets that cross', cross], ...(['modern', 'old', 'low'] as const).map((style, i) => [`an invented ${style} town`, invent({ style, park: 0.1, river: i === 1, seed: 5 + i, width: 500 })]), ['a round street', planOf([{ width: 10, line: Array.from({ length: 25 }, (_v, i) => [80 * Math.cos((i / 24) * 6.28318), 80 * Math.sin((i / 24) * 6.28318)]).flat() }])]] as [string, CityPlan][])('never lie over one another and never stand still for good: %s', (_name, plan) => {
    const cars = carsOf(plan, 1, randomOf(7))
    expect(seen(cars).length).toBeGreaterThan(4)
    expect(crashes(seen(cars))).toBe(0)
    let hits = 0
    const far = seen(cars).map(() => 0)
    let last = seen(cars)
    for (let t = 0; t < 90 * 20; t++) {
      cars.drive(0.05, dry)
      const now = seen(cars)
      now.forEach((c, i) => { const step = c.at.distanceTo(last[i]!.at); if (step > 0.9) throw new Error(`a car jumps ${step} m`); if (t > 45 * 20) far[i]! += step })
      last = now
      if (t % 5 === 0) hits += crashes(now)
    }
    expect(hits).toBe(0)
    expect(far.filter((f) => f > 5).length).toBeGreaterThan(far.length * 0.9)
  }, 60000)
  it('stop before what stands or walks on their street, and go on when it is gone', () => {
    const cars = carsOf(planOf([{ width: 10, line: [-200, 0, 200, 0] }]), 1, randomOf(7))
    let there = true
    const around: CityWaters = { ...dry, stands: (x, _z, room) => there && Math.abs(x) < 3 + room }
    // Those that begin right in it leave it alone.
    for (let t = 0; t < 40 * 20; t++) cars.drive(0.05, around)
    const inside = () => seen(cars).filter((c) => Math.abs(c.at.x) < 3 + 2.1).length
    const stood = inside()
    const at = seen(cars).map((c) => c.at.x)
    for (let t = 0; t < 100; t++) cars.drive(0.05, around)
    expect(inside()).toBe(stood)
    expect(stood).toBeLessThanOrEqual(1)
    there = false
    for (let t = 0; t < 200; t++) cars.drive(0.05, around)
    expect(seen(cars).filter((c, i) => Math.abs(c.at.x - at[i]!) > 5).length).toBeGreaterThan(at.length * 0.7)
  })
})
