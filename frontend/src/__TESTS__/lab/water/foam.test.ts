import { shoals, struckAt, tornUp } from '../../../lab/water/surf'
import { beforeAll, describe, expect, it, vi } from 'vitest'
import type { BufferGeometry } from 'three'
import type { LabStage, LabWaterOptions } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

// Foam is made where a wave breaks, grows and fades there, and does not blink. In the owner's tsunami whole squares of 63 m turned white and clear again with each slosh at the
// coast. What is looked at is the foam as it is drawn, with all that has a say in it, and both ways: water that is never white would not blink either.

vi.setConfig({ testTimeout: 120_000 })
type Block = (x: number, z: number, width: number, deep: number, turn?: number, top?: number, thin?: boolean) => unknown
type Water = (stage: LabStage, options?: LabWaterOptions) => { mesh: { geometry: BufferGeometry }; wave: (side: string, height: number, width: number) => void }
let water: Water
beforeAll(async () => {
  await import('../../../lab/effects')
  water = (globalThis as unknown as { fx: { water: Water } }).fx.water
})

const n = 48
const WET = 0.05
interface Place { name: string; size: number; high: number; ground: (x: number, z: number) => number; stand?: (block: Block) => void; seconds?: number }

/** A wave of so many metres into such a place, whose lengths are in metres; `metre` is how long one is drawn. */
function struck({ size, high, ground, stand, seconds = 110 }: Place, metre = 1, dt = 1 / 10) {
  const { stage, run, shares } = labStage()
  stage.scene.userData.metre = metre
  shares.gravity = 9.8 * metre
  const sea = water(stage, { size: size * metre, cells: n, level: 0, ground: (x, z) => ground(x / metre, z / metre) * metre })
  run(dt, dt)
  stand?.((x, z, width, deep, turn, top = 0) => shares.barrier!(x * metre, z * metre, width * metre, deep * metre, turn ?? 0, top * metre, false))
  sea.wave('left', high * metre, (size / 2) * metre)
  const { foam, deepness } = sea.mesh.geometry.attributes as Record<string, { array: Float32Array }>
  const cell = size / (n - 1)
  const at = (k: number) => (k * cell) - size / 2
  // What lies near land or a wall is where a wave strikes: the open sea has only the wave that passes.
  const solid = new Uint8Array(n * n)
  for (let i = 0; i < n * n; i++) solid[i] = ground(at(i % n), at(Math.floor(i / n))) > 0 || deepness!.array[i]! <= WET ? 1 : 0
  stand?.((x, z, width, deep) => { for (let i = 0; i < n * n; i++) if (Math.abs(at(i % n) - x) <= width / 2 && Math.abs(at(Math.floor(i / n)) - z) <= deep / 2) solid[i] = 1; return null })
  const seen: number[] = []
  /** Where the sea is so deep that nothing of this height breaks: three times what it is there when it breaks, and well off what it strikes. */
  const open: number[] = []
  for (let z = 8; z < n - 8; z++) for (let x = 8; x < n - 8; x++) {
    const i = z * n + x
    if ([-3, -2, -1, 0, 1, 2, 3].some((k) => solid[i + k] || solid[i + k * n])) seen.push(i)
    else if (-ground(at(x), at(z)) > 4 * high) open.push(i)
  }
  const [last, was] = [new Float32Array(n * n), new Float32Array(n * n)]
  const [way, white, wet] = [new Int8Array(n * n), new Uint8Array(n * n), new Uint8Array(n * n)]
  let [swings, jumps, most, offshore] = [0, 0, 0, 0]
  for (let t = 0; t < seconds; t += dt) {
    run(dt, dt)
    let now = 0
    for (const i of open) offshore = Math.max(offshore, foam!.array[i]!)
    for (const i of seen) {
      const v = foam!.array[i]!
      // The white front of a flood that comes to dry ground is no blinking: a place counts from when it is wet.
      if (deepness!.array[i]! <= WET * metre) { wet[i] = way[i] = 0; continue }
      if (!wet[i]) { wet[i] = 1; was[i] = last[i] = v }
      if (v > 0.3) { white[i] = 1; now++ }
      // More than foam can grow in one picture, which here is a tenth of a second.
      if (Math.abs(v - was[i]!) > 0.2) jumps++
      was[i] = v
      if (way[i] !== -1 && v > last[i]!) [last[i], way[i]] = [v, 1]
      else if (way[i] !== 1 && v < last[i]!) [last[i], way[i]] = [v, -1]
      else if (Math.abs(v - last[i]!) > 0.2) { swings++; way[i] = -way[i]!; last[i] = v }
    }
    most = Math.max(most, now)
  }
  return { swings: swings / Math.max(1, white.reduce((a, b) => a + b, 0)), jumps, share: most / seen.length, offshore, open: open.length }
}

const coast = (x: number) => (x < 0 ? -20 : 2)
const places: Place[] = [
  { name: 'a steep island in a deep sea', size: 6000, high: 15, ground: (x, z) => Math.max(-500, 200 - 0.9 * Math.max(0, Math.hypot(x, z) - 700 - 150 * Math.sin(5 * Math.atan2(z, x)))) },
  { name: 'an even beach', size: 3000, high: 12, ground: (x) => (x < 0 ? Math.max(-60, x * 0.05) : x * 0.05) },
  // A wave of 15 m climbs this wall at less than a metre a second, which leaves streaks and no white water; one of 30 m strikes it.
  { name: 'a wall in the open sea', size: 6000, high: 30, ground: () => -60, stand: (block) => block(0, 0, 800, 1000, 0, 200) },
  { name: 'the houses of a city', size: 2000, high: 8, ground: coast, stand: (block) => { for (let k = -3; k <= 3; k++) block(200, k * 200, 100, 100, 0, 200) } },
  { name: 'a hillside on dry land', size: 2000, high: 8, ground: (x) => (x < 300 ? coast(x) : 80) },
]
const cases = [...places.map((place) => ({ ...place, metre: 1 })), ...places.slice(0, 2).map((place) => ({ ...place, metre: 0.3 }))]
describe('foam where a wave or a flood strikes', () => {
  it.each(cases)('grows, is white and fades, and does not blink: $name, a metre of $metre', ({ metre, ...place }) => {
    const { swings, jumps, share, offshore, open } = struck(place, metre)
    expect(jumps).toBeLessThan(10)
    expect(swings).toBeLessThan(1.8)
    // And it is white: of all that lies where the wave strikes so much at once.
    expect(share).toBeGreaterThan(0.03)
    // The wave on its way there is a swell: it carried a band of foam over the whole sea.
    if (place.ground(-place.size / 2, 0) < -4 * place.high) expect(open).toBeGreaterThan(0)
    expect(offshore).toBeLessThan(0.1)
  })
})

describe('running water', () => {
  it('is torn up by the ground it runs over: rock, a wood and houses more than sand or a street', () => {
    const over = (manning: number, deep = 1, speed = 5) => tornUp(manning ** 2, deep, speed)
    const [street, sand, rock, wood] = [0.016, 0.025, 0.045, 0.11].map((m) => over(m)) as [number, number, number, number]
    expect([street, sand]).toEqual([0, 0])
    expect(rock).toBeGreaterThan(0.1)
    expect(wood).toBe(1)
    // The same wood lies still under slow water, and far below a deep flood.
    expect(over(0.11, 1, 0.5)).toBe(0)
    expect(over(0.11, 12, 5)).toBe(0)
  })
})

describe('where a wave breaks', () => {
  it('goes by its height for the depth, also where the bed comes up within a cell', () => {
    // 15 m breaks in 19 m of water (McCowan): not over a deep bed, over the shallow part of a steep shore, and everywhere on a shelf.
    expect(shoals(15, 500, 400)).toBe(0)
    expect(shoals(15, 50, 0)).toBeCloseTo(15 / 0.78 / 50)
    expect(shoals(15, 12, 0)).toBe(1)
    expect(shoals(1, 50, 0)).toBeLessThan(0.05)
  })
  it('is white where water strikes what stops it, and not where it only laps at it', () => {
    expect(struckAt(0.3)).toBe(0)
    expect(struckAt(1.5)).toBeGreaterThan(0.3)
    expect(struckAt(50)).toBeLessThanOrEqual(0.85)
  })
})
