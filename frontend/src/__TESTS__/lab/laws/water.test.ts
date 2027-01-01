import { describe, expect, it, vi } from 'vitest'
import { boreAt } from '../../../lab/water/bore'
import { carriedBy } from '../../../lab/water/surf'
import { filmOf, shallowWater } from '../../../lab/water/water'

// The laws of water over scenes that differ only in what must make no difference: how long a metre is, how fine the grid, how wide the square. No picture says what
// is right here: two scenes that are the same in life have to come out the same.

vi.setConfig({ testTimeout: 120_000 })

/** A sea 40 m deep that rises to a beach and a plain behind it, in metres. */
const shore = (x: number) => (x < -100 ? -40 : x < 60 ? -40 + (x + 100) * 0.275 : 4 + (x - 60) * 0.02)
interface Made { metre?: number; cells?: number; size?: number; height?: number; seconds: number; watch?: (at: { water: ReturnType<typeof shallowWater>; metre: number; foam: Float32Array; time: number }) => void }
function flood({ metre = 1, cells = 128, size = 800, height = 8, seconds, watch }: Made) {
  const water = shallowWater(size * metre, cells, 0, (x) => shore(x / metre) * metre)
  water.gravity = 9.8 * metre
  water.metre = metre
  water.film = filmOf(size * metre, metre)
  const tops = new Float32Array(cells * cells)
  const carried = carriedBy(water, cells, tops)
  water.wave('left', height * metre, 600 * metre)
  for (let k = 0; k < seconds * 30; k++) {
    water.advance(1 / 30)
    for (let i = 0; i < tops.length; i++) tops[i] = water.floor[i]! + water.depth[i]!
    carried.update(1 / 30)
    watch?.({ water, metre, foam: carried.foam, time: k / 30 })
  }
  return { water, metre, foam: carried.foam, runs: carried.runs }
}
/** How far inland the water stands deeper than half a metre, in metres along the middle. */
const reach = ({ water, metre }: Pick<ReturnType<typeof flood>, 'water' | 'metre'>) => {
  let far = -Infinity
  for (let i = 0; i < water.depth.length; i++) if (Math.abs(water.zOf(i)) < 20 * metre && water.depth[i]! > 0.5 * metre) far = Math.max(far, water.xOf(i) / metre)
  return far
}
/** How high its surface stands at a place, in metres: between the cells, which lie elsewhere on another grid. */
const topAt = ({ water, metre }: Pick<ReturnType<typeof flood>, 'water' | 'metre'>, x: number) => {
  const n = Math.sqrt(water.depth.length)
  const at = (x * metre - water.xOf(0)) / water.cell
  const top = (k: number) => { const i = Math.floor(n / 2) * n + k; return water.floor[i]! + water.depth[i]! }
  return (top(Math.floor(at)) * (1 - (at % 1)) + top(Math.floor(at) + 1) * (at % 1)) / metre
}

describe('a wave onto a shore', () => {
  const life = flood({ seconds: 34 })
  it('floods the plain at all', () => { expect(reach(life)).toBeGreaterThan(120) })
  it.each([0.1, 0.5, 5])('is the same where a metre is %s units long: depth, reach, foam and front', (metre) => {
    const other = flood({ metre, seconds: 34 })
    for (const x of [-300, -100, 0, 50, 90, 120]) expect(Math.abs(topAt(other, x) - topAt(life, x))).toBeLessThan(0.3)
    // Within one square: with the friction of the ground wrong by the metre it came 13 m less far at 5 units, and farther at a tenth.
    expect(Math.abs(reach(other) - reach(life))).toBeLessThan(7)
    const white = ({ foam }: { foam: Float32Array }) => foam.reduce((a, b) => a + b, 0) / foam.length
    expect(Math.abs(white(other) - white(life))).toBeLessThan(0.02)
    const fronts = (s: ReturnType<typeof flood>) => { let n = 0; for (let i = 0; i < s.water.depth.length; i++) n += boreAt({ n: 128, cell: s.water.cell, film: s.water.film, depth: s.water.depth, rest: s.water.rest, runs: s.runs, gravity: s.water.gravity }, i); return n }
    expect(Math.abs(fronts(other) - fronts(life))).toBeLessThan(1)
  })
  it.each([96, 160])('is much the same on a grid of %s', (cells) => {
    const other = flood({ cells, seconds: 34 })
    expect(Math.abs(reach(other) - reach(life))).toBeLessThan(45)
    for (const x of [-300, -100, 0]) expect(Math.abs(topAt(other, x) - topAt(life, x))).toBeLessThan(1.5)
  })
})

describe('a great wave out at sea', () => {
  /** The steepest face it shows before it is at the shore, and how white and how high it is there. */
  const seen = (more: Partial<Made>) => {
    let [steep, high, white] = [0, 0, 0]
    flood({ seconds: 14, ...more, watch: ({ water, metre, foam }) => {
      const row = Math.floor(water.rest.length / 2 / Math.sqrt(water.rest.length)) * Math.sqrt(water.rest.length)
      for (let i = row + 8; water.xOf(i) < -60 * metre; i++) {
        const top = water.depth[i]! - water.rest[i]!
        steep = Math.max(steep, (top - (water.depth[i + 1]! - water.rest[i + 1]!)) / water.cell)
        high = Math.max(high, top / metre)
        white = Math.max(white, foam[i]!)
      }
    } })
    return { steep, high, white }
  }
  it.each([[1, 5], [1, 12], [0.5, 12], [0.5357, 12], [3, 20]])('is a face and not only a higher sea: a metre of %s, %s m high', (metre, height) => {
    const wave = seen({ metre, height })
    expect(wave.high).toBeGreaterThan(0.75 * height)
    // As steep as its height allows on this grid: a rise over three cells and more is a slope the eye takes for level.
    expect(wave.steep).toBeGreaterThan(Math.min(0.12, height / (4 * 6.3)))
  })
  it.each([[1, 12], [0.5, 12], [3, 20]])('breaks as it comes into the shallows: a metre of %s, %s m high', (metre, height) => {
    expect(seen({ metre, height }).white).toBeGreaterThan(0.3)
  })
})

describe('a great wave over a very deep sea', () => {
  const crest = (height: number) => {
    const [n, size, metre] = [128, 2400, 0.3]
    const water = shallowWater(size, n, 0, () => -500 * metre)
    Object.assign(water, { gravity: 9.8 * metre, metre, film: filmOf(size, metre) })
    const tops = new Float32Array(n * n)
    const carried = carriedBy(water, n, tops)
    water.wave('left', height * metre, 1500)
    for (let k = 0; k < 25 * 30; k++) {
      water.advance(1 / 30)
      for (let i = 0; i < tops.length; i++) tops[i] = water.land[i]! + water.depth[i]!
      carried.update(1 / 30)
    }
    return Array.from({ length: n - 16 }, (_v, x) => carried.foam[64 * n + x + 8]!)
  }
  // It is far too long and low for its depth to break there: only where it comes into shallow water or strikes something is it white.
  it.each([1, 15, 30])('carries no foam: %s m high', (height) => { expect(Math.max(...crest(height))).toBeLessThan(0.02) })
})

describe('a lake behind a broken dam', () => {
  const valley = (metre: number, wide: number) => (_x: number, z: number) => Math.max(0, Math.abs(z / metre) - wide) * 0.5 * metre
  it.each([[1, 40, 6], [0.5, 60, 8], [0.2, 30, 5], [2, 80, 12]])('lies level and held, then runs the length of its valley: a metre of %s, a floor %s wide and %s deep', (metre, wide, deep) => {
    const size = 600 * metre
    const water = shallowWater(size, 96, -10 * metre, valley(metre, wide))
    water.gravity = 9.8 * metre
    water.metre = metre
    water.film = filmOf(size, metre)
    // Asked for above the top of its wall, and past the ends of it.
    water.fill(-200 * metre, 0, 190 * metre, 2 * wide * metre, 3 * deep * metre)
    water.advance(1 / 60)
    const wall = water.block(-100 * metre, 0, 8 * metre, 2 * (wide + 2 * deep) * metre, 0, deep * metre)
    for (let k = 0; k < 120; k++) water.advance(1 / 60)
    const lake = () => { let v = 0; for (let i = 0; i < water.depth.length; i++) if (water.xOf(i) < -100 * metre) v += water.depth[i]!; return v }
    const [full, stands] = [lake(), water.depth[water.indexOf(-200 * metre, 0)]! / metre]
    expect(stands).toBeGreaterThan(0.25 * deep)
    expect(stands).toBeLessThanOrEqual(deep)
    for (let k = 0; k < 300; k++) water.advance(1 / 60)
    expect(lake()).toBeGreaterThan(0.99 * full)
    wall.remove()
    let front = -Infinity
    for (let k = 0; k < 90 * 60; k++) water.advance(1 / 60)
    for (let i = 0; i < water.depth.length; i++) if (water.depth[i]! > 0.1 * metre) front = Math.max(front, water.xOf(i) / metre)
    expect(front).toBeGreaterThan(100)
    for (const d of water.depth) expect(Number.isFinite(d) && d >= 0).toBe(true)
  })
  it('stands under the crest of its dam and not under the tower on it', () => {
    const water = shallowWater(300, 96, -10, valley(1, 30))
    water.gravity = 9.8
    water.film = filmOf(300, 1)
    water.fill(-90, 0, 100, 120, 12)
    water.advance(1 / 60)
    water.block(-40, 0, 8, 100, 0, 5)
    water.block(-40, 0, 8, 8, 0, 14)
    for (let k = 0; k < 600; k++) water.advance(1 / 60)
    const stands = water.depth[water.indexOf(-90, 0)]!
    expect(stands).toBeGreaterThan(2)
    expect(stands).toBeLessThan(5)
    // Only what was poured where the wall then went.
    expect(water.depth[water.indexOf(-20, 0)]).toBeLessThan(0.4)
  })
})

describe('a wave far higher than any that is asked for as a rule', () => {
  // The highest run-up that was ever measured is 524 m (Lituya Bay, 1958).
  const [n, size, metre] = [96, 2400, 0.3]
  const comes = (height: number, deep: number, seconds = 50) => {
    const water = shallowWater(size, n, 0, (x) => (x < 300 ? -deep : Math.min(400, (x - 300) / metre * 0.4 - deep)) * metre)
    Object.assign(water, { gravity: 9.8 * metre, metre, film: filmOf(size, metre) })
    water.wave('left', height * metre, 1500)
    let [top, sound, crease] = [0, true, 0]
    for (let k = 0; k < seconds * 30; k++) {
      water.advance(1 / 30)
      for (let x = 8; x < n / 2; x++) {
        const over = (water.depth[(n / 2) * n + x]! - water.rest[(n / 2) * n + x]!) / metre
        sound &&= Number.isFinite(over)
        top = Math.max(top, over)
      }
      // At the edge it comes in over, the surface goes on as it does a square farther in.
      const [edge, next, after] = [0, 1, 2].map((x) => (water.depth[(n / 2) * n + x]! + water.land[(n / 2) * n + x]!) / metre) as [number, number, number]
      crease = Math.max(crease, Math.abs(next - edge) - Math.abs(after - next))
    }
    return { top, sound, crease }
  }
  it.each([[15, 586], [150, 586], [500, 586], [60, 40], [150, 40], [500, 40]])('comes in as high as it was asked for, and soon: %s m over a sea of %s m', (height, deep) => {
    const { top, sound, crease } = comes(height, deep)
    expect(sound).toBe(true)
    expect(top).toBeGreaterThan(0.75 * height)
    expect(top).toBeLessThan(1.35 * height)
    expect(crease).toBeLessThan(0.04 * height)
  })
  it('stands no higher over what is sunk, or stands out, at the edge it comes in over than beside it', () => {
    const water = shallowWater(size, n, 0, () => -60 * metre)
    Object.assign(water, { gravity: 9.8 * metre, metre, film: filmOf(size, metre) })
    const edge = -size / 2
    water.block(edge, -600, 30, 200, 0, -20 * metre)
    water.block(edge, 600, 30, 200, 0, 100 * metre)
    water.advance(1 / 30)
    water.wave('left', 15 * metre, 1500)
    let [over, dry] = [-Infinity, 0]
    for (let k = 0; k < 40 * 30; k++) {
      water.advance(1 / 30)
      const top = (z: number) => { const i = water.indexOf(edge, z); return (water.floor[i]! + water.depth[i]!) / metre }
      over = Math.max(over, top(-600) - top(0))
      dry = Math.max(dry, water.depth[water.indexOf(edge, 600)]! / metre)
    }
    expect(over).toBeLessThan(3)
    expect(dry).toBe(0)
  })
})
