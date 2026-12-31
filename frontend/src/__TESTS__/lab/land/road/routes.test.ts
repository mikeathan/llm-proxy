import { describe, expect, it } from 'vitest'
import { routesOf } from '../../../../lab/land/road/routes'
import type { LabRouteSpec } from '../../../../types/lab/land'

const spec = (more: Partial<LabRouteSpec> = {}): LabRouteSpec => ({ metre: 1, level: null, heightAt: () => 5, blocked: () => false, villages: [{ x: -300, z: 0, r: 60 }, { x: 300, z: 0, r: 60 }], ends: [], lanes: false, ...more })
const points = (lines: readonly (readonly number[])[]) => lines.flatMap((l) => Array.from({ length: l.length / 2 }, (_v, i) => ({ x: l[2 * i]!, z: l[2 * i + 1]! })))
/** Whether two places are joined by the lines, ends that meet within so far taken as one. */
function joined(lines: readonly (readonly number[])[], a: { x: number; z: number }, b: { x: number; z: number }, near = 30) {
  const all = points(lines)
  const seen = new Set<number>()
  const open = all.flatMap((p, i) => (Math.hypot(p.x - a.x, p.z - a.z) < near ? [i] : []))
  open.forEach((i) => seen.add(i))
  while (open.length) {
    const p = all[open.pop()!]!
    if (Math.hypot(p.x - b.x, p.z - b.z) < near) return true
    all.forEach((q, j) => { if (!seen.has(j) && Math.hypot(q.x - p.x, q.z - p.z) < near) { seen.add(j); open.push(j) } })
  }
  return false
}

describe('the roads of a land', () => {
  it('join the villages', () => {
    expect(joined(routesOf(spec()), { x: -300, z: 0 }, { x: 300, z: 0 })).toBe(true)
  })

  it('go round a mountain and not over it', () => {
    const hill = (x: number, z: number) => Math.max(0, 150 - Math.hypot(x, z))
    const lines = routesOf(spec({ heightAt: hill }))
    expect(joined(lines, { x: -300, z: 0 }, { x: 300, z: 0 })).toBe(true)
    for (const p of points(lines)) expect(hill(p.x, p.z)).toBeLessThan(45)
  })

  it('go round what the page built, and round water too wide to bridge', () => {
    const lake = (x: number, z: number) => (Math.hypot(x, z) < 160 ? -5 : 5)
    for (const lines of [routesOf(spec({ blocked: (x, z) => Math.hypot(x, z) < 160 })), routesOf(spec({ level: 0, heightAt: lake }))]) {
      expect(joined(lines, { x: -300, z: 0 }, { x: 300, z: 0 })).toBe(true)
      for (const p of points(lines)) expect(Math.hypot(p.x, p.z)).toBeGreaterThan(110)
    }
  })

  it('cross a river, which the road then bridges', () => {
    const river = (x: number) => (Math.abs(x) < 25 ? -5 : 5)
    expect(joined(routesOf(spec({ level: 0, heightAt: river })), { x: -300, z: 0 }, { x: 300, z: 0 })).toBe(true)
  })

  it('end at a street of the city and not in the open', () => {
    const lines = routesOf(spec({ ends: [[0, 200]] }))
    expect(joined(lines, { x: 0, z: 200 }, { x: 300, z: 0 })).toBe(true)
  })

  it('lead out of the picture from a town that has no village to go to', () => {
    const valley = (_x: number, z: number) => Math.abs(z) / 4
    const lines = routesOf(spec({ villages: [], ends: [[-100, 0], [100, 0]], heightAt: valley }))
    const out = points(lines)
    expect(Math.max(...out.map((p) => p.x))).toBeGreaterThan(250)
    expect(Math.min(...out.map((p) => p.x))).toBeLessThan(-250)
  })

  it('make lanes in a village that has no streets of its own', () => {
    const lines = routesOf(spec({ lanes: true, villages: [{ x: 0, z: 0, r: 100 }] }))
    expect(points(lines).some((p) => Math.hypot(p.x, p.z) > 55)).toBe(true)
    expect(points(lines).every((p) => Math.hypot(p.x, p.z) < 110)).toBe(true)
  })
})

describe('a wall thinner than a square of the map', () => {
  it('is gone round, not stepped over', () => {
    const wall = (x: number, z: number) => x > 40 && x < 43 && Math.abs(z) < 120
    for (const line of routesOf(spec({ blocked: wall }))) for (let i = 0; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
      if ((ax - 41.5) * (bx - 41.5) < 0) expect(Math.abs(az + ((bz - az) * (41.5 - ax)) / (bx - ax))).toBeGreaterThan(110)
    }
  })
})
