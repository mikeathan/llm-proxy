import { describe, expect, it } from 'vitest'
import { leadsOf, routesOf } from '../../../../lab/land/road/routes'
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

  it('never climb a cliff, neither on the way nor from a street that ends at its foot', () => {
    // A wall 80 m high that runs across all of it, and a town whose own ground reaches up to it.
    const cliff = (_x: number, z: number) => 5 + 80 * Math.max(0, Math.min(1, (z - 100) / 40))
    const lines = routesOf(spec({ heightAt: cliff, villages: [{ x: 0, z: -300, r: 60 }, { x: 0, z: 400, r: 60 }], ends: [[0, 90], [-90, 0]], blocked: (x, z) => Math.max(Math.abs(x), Math.abs(z)) < 110 }))
    expect(joined(lines, { x: 0, z: -300 }, { x: -90, z: 0 })).toBe(true)
    for (const l of lines) for (let k = 0; k + 3 < l.length; k += 2) {
      const long = Math.hypot(l[k + 2]! - l[k]!, l[k + 3]! - l[k + 1]!)
      expect(Math.abs(cliff(0, l[k + 3]!) - cliff(0, l[k + 1]!))).toBeLessThanOrEqual(0.75 * long + 1)
    }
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

/** How far a place is from the nearest stretch of the lines. */
function offRoad(lines: readonly (readonly number[])[], x: number, z: number, but?: readonly number[]) {
  let least = Infinity
  for (const line of lines) if (line !== but) for (let i = 0; i + 3 < line.length; i += 2) {
    const [ax, az, bx, bz] = line.slice(i, i + 4) as [number, number, number, number]
    const long = (bx - ax) ** 2 + (bz - az) ** 2
    const t = long ? Math.max(0, Math.min(1, ((x - ax) * (bx - ax) + (z - az) * (bz - az)) / long)) : 0
    least = Math.min(least, Math.hypot(ax + (bx - ax) * t - x, az + (bz - az) * t - z))
  }
  return least
}
const FAR_PLACES = [{ x: -2310, z: 137, r: 60 }, { x: 1877, z: -1403, r: 60 }, { x: 411, z: 1999, r: 60 }]

describe('roads that meet', () => {
  it('reach each place itself and not the nearest square of the map', () => {
    const ends: [number, number][] = [[203, 11], [-187, 63]]
    const lines = routesOf(spec({ villages: FAR_PLACES, ends }))
    for (const [x, z] of [...FAR_PLACES.map((v) => [v.x, v.z] as const), ...ends]) expect(offRoad(lines, x, z)).toBeLessThan(1)
  })

  it('leave one another where the other runs, with no gap between', () => {
    const lines = routesOf(spec({ villages: FAR_PLACES, ends: [[203, 11], [-187, 63]] }))
    const places = [...FAR_PLACES.map((v) => [v.x, v.z] as const), [203, 11], [-187, 63]]
    const out = 3 * Math.hypot(203, 11)
    expect(lines.length).toBeGreaterThan(3)
    for (const line of lines) for (const [x, z] of [line.slice(0, 2), line.slice(-2)] as [number, number][]) {
      // A road may end at a place, or where it goes out of the picture.
      if (places.some(([a, b]) => Math.hypot(a! - x, b! - z) < 1) || Math.abs(Math.hypot(x, z) - out) < 1) continue
      expect(offRoad(lines, x, z, line)).toBeLessThan(1)
    }
  })

  it('still join all that can be joined where one place lies cut off', () => {
    // The middle one stands on an island: the other two were each to be joined to it.
    const moat = (x: number, z: number) => (Math.abs(Math.hypot(x, z) - 400) < 150 ? -20 : 5)
    const lines = routesOf(spec({ level: 0, heightAt: moat, villages: [{ x: 0, z: 0, r: 60 }, { x: -900, z: 0, r: 60 }, { x: 900, z: 0, r: 60 }] }))
    expect(joined(lines, { x: -900, z: 0 }, { x: 900, z: 0 })).toBe(true)
  })
})

describe('roads out of a town by the sea', () => {
  it('go inland, and none ends on the bed of the sea', () => {
    const coast = (_x: number, z: number) => (z > 600 ? -30 : 5 + Math.max(0, -z) / 50)
    const lines = routesOf(spec({ level: 0, villages: [], ends: [[-500, 0], [500, 0], [0, -500], [0, 500]], heightAt: coast }))
    const out = points(lines)
    expect(Math.max(...out.map((p) => Math.hypot(p.x, p.z)))).toBeGreaterThan(1400)
    for (const p of out) expect(p.z).toBeLessThan(620)
  })
})

describe('water on a wide map', () => {
  const across = (half: number, wide: number) => {
    const river = (x: number) => (Math.abs(x - 90) < wide / 2 ? -5 : 5)
    return joined(routesOf(spec({ level: 0, heightAt: river, villages: [{ x: -half, z: 0, r: 60 }, { x: half, z: half / 3, r: 60 }] })), { x: -half, z: 0 }, { x: half, z: half / 3 }, half / 20)
  }
  it.each([2000, 5000, 6000, 10_000])('is bridged where it is narrow, %i m from the middle', (half) => {
    for (const wide of [40, 80]) expect(across(half, wide)).toBe(true)
  })
  it.each([2000, 6000, 10_000])('is not bridged where it is wide, %i m from the middle', (half) => {
    expect(across(half, 420)).toBe(false)
  })
})

describe('the work of planning', () => {
  it('asks what is built only where a road may go, and the height of a place once', () => {
    let [heights, blocks] = [0, 0]
    routesOf(spec({ level: 0, heightAt: () => { heights++; return 5 }, blocked: () => { blocks++; return false }, lanes: true, villages: [...FAR_PLACES, { x: 0, z: 0, r: 600 }] }))
    expect(heights).toBeLessThan(45_000)
    // 4 for each of its 36,864 squares, had it asked of all.
    expect(blocks).toBeLessThan(80_000)
  })

  it('leave a town straight on from a street, by the next street where the farthest leads to a wall, and through no house', () => {
    const wall = (x: number, _z: number) => (x > 120 ? 5 + 2 * (x - 120) : 5)
    const inTown = (x: number, z: number) => Math.max(Math.abs(x), Math.abs(z)) < 110
    const from = (more: Partial<LabRouteSpec>) => leadsOf(spec({ blocked: inTown, heightAt: wall, ...more })).map(({ end }) => end.join())
    expect(from({ ends: [[0, 100, 0, 1], [30, 90, 0, 1], [100, 0, 1, 0]] })).toEqual(['0,100'])
    expect(from({ ends: [[0, 100, 0, 1], [30, 90, 0, 1]], built: (x, z) => Math.abs(x) < 8 && z > 100 && z < 108 })).toEqual(['30,90'])
  })
  it('bend no tighter than a road can, where they zigzag too', () => {
    const fence = (x: number, z: number) => ([-120, -40, 40, 120].some((at, i) => Math.abs(x - at) < 8 && (i % 2 ? z > -150 : z < 150)) ? 60 : 5)
    for (const line of routesOf(spec({ heightAt: fence }))) for (let i = 2; i + 3 < line.length; i += 2) {
      const [ax, az, bx, bz, cx, cz] = line.slice(i - 2, i + 4) as [number, number, number, number, number, number]
      const turn = Math.abs(Math.atan2((bx - ax) * (cz - bz) - (bz - az) * (cx - bx), (bx - ax) * (cx - bx) + (bz - az) * (cz - bz)))
      const long = (Math.hypot(bx - ax, bz - az) + Math.hypot(cx - bx, cz - bz)) / 2
      expect(turn / Math.max(long, 1.2)).toBeLessThan(1 / 6)
    }
  })

  it('go round the corner of what the page built and not over it', () => {
    const built = (x: number, z: number) => Math.max(Math.abs(x), Math.abs(z)) < 150
    for (const line of routesOf(spec({ blocked: built, villages: [{ x: -300, z: 40, r: 40 }, { x: 60, z: 320, r: 40 }, { x: 290, z: -110, r: 40 }] }))) for (let i = 0; i + 3 < line.length; i += 2) {
      for (let t = 0; t <= 1; t += 0.1) expect(built(line[i]! + (line[i + 2]! - line[i]!) * t, line[i + 1]! + (line[i + 3]! - line[i + 1]!) * t)).toBe(false)
    }
  })

  it('lead to the middle of a town that the land goes round', () => {
    const lines = routesOf(spec({ ends: [[0, 0]], villages: [{ x: -300, z: 120, r: 60 }] }))
    expect(offRoad(lines, 0, 0)).toBeLessThan(1)
    expect(offRoad(lines, -300, 120)).toBeLessThan(1)
  })
})
