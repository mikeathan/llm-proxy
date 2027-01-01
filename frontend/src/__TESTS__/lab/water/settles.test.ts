import { beforeAll, describe, expect, it, vi } from 'vitest'
import { churn } from '../../../lab/water/bore'
import { filmOf, shallowWater } from '../../../lab/water/water'
import type { LabStage, LabWaterOptions } from '../../../types/lab'
import { labStage } from '../../helpers/labStage'

// Water that meets a shore or something solid rises, runs off and settles: it does not go on bouncing. In the owner's tsunami it swung by ten metres every eight
// seconds for more than a minute, in the flow itself and once more in how its edge was drawn. Still pictures show none of it: what is counted is how often a place turns.

vi.setConfig({ testTimeout: 120_000 })
type Water = (stage: LabStage, options?: LabWaterOptions) => Record<string, any>
let water: Water
beforeAll(async () => {
  await import('../../../lab/effects')
  water = (globalThis as unknown as { fx: { water: Water } }).fx.water
})

/** How often a line turns back by more than `by`. */
function turns(line: readonly number[], by: number): number {
  let [way, far, count] = [0, line[0]!, 0]
  for (const v of line) {
    if (way !== -1 && v > far) [far, way] = [v, 1]
    else if (way !== 1 && v < far) [far, way] = [v, -1]
    else if (Math.abs(v - far) > by) { count++; way = -way; far = v }
  }
  return count
}
const [n, size] = [96, 6000]
/** A wave of 15 m into the sea over such a ground, in metres; `see` is asked twice a second. */
function struck(ground: (x: number, z: number) => number, see: (w: ReturnType<typeof shallowWater>, t: number) => void, stand?: (w: ReturnType<typeof shallowWater>) => void) {
  const flow = shallowWater(size, n, 0, ground)
  flow.metre = 1
  flow.film = filmOf(size, 1)
  flow.advance(1 / 30)
  stand?.(flow)
  flow.wave('left', 15, 3000)
  for (let k = 0; k < 200 * 30; k++) {
    flow.advance(1 / 30)
    if (k % 15 === 0) see(flow, k / 30)
  }
}
const mean = (a: readonly number[]) => a.reduce((s, v) => s + v, 0) / a.length

describe('a great wave that meets', () => {
  it('a steep island rises and runs off round it, and does not bounce', () => {
    const island = (x: number, z: number) => Math.max(-150, 200 - Math.max(0, Math.hypot(x, z) - 700 - 150 * Math.sin(5 * Math.atan2(z, x))))
    const shore = Array.from({ length: 48 }, (_v, k) => { const a = (k / 48) * 2 * Math.PI; const far = 960 + 150 * Math.sin(5 * a); return [Math.cos(a) * far, Math.sin(a) * far] as const })
    const lines = shore.map(() => [] as number[])
    // Against the four beside it: a long wave lifts them all alike.
    const odd = new Map<number, number>()
    const late: number[] = []
    struck(island, (w, t) => {
      const { rest, floor, depth } = w
      const top = (k: number) => floor[k]! + depth[k]!
      shore.forEach(([x, z], j) => lines[j]!.push(top(w.indexOf(x, z))))
      for (let z = 20; z < n - 20; z++) for (let x = 20; x < n - 20; x++) {
        const i = z * n + x
        const round = [i - 1, i + 1, i - n, i + n]
        if (Math.hypot(x + 0.5 - n / 2, z + 0.5 - n / 2) * (size / n) > 1400 || ![i, ...round].every((k) => rest[k]! > 2)) continue
        const own = top(i) - mean(round.map(top))
        if (t > 80) late.push(Math.abs(own - (odd.get(i) ?? own)))
        odd.set(i, own)
      }
    })
    // And at the shore as a whole: what moves quicker than in 20 s, as the surge itself does not.
    const quick = lines.map((l) => { const from = 120; return Math.sqrt(mean(Array.from({ length: 200 }, (_v, k) => (l[from + k]! - mean(l.slice(from + k - 20, from + k + 20))) ** 2))) })
    expect(mean(quick)).toBeLessThan(0.95)
    // From one cell to the next.
    expect(mean(late)).toBeLessThan(0.008)
    // It is a great wave still.
    expect(Math.max(...lines.flat())).toBeGreaterThan(20)
  })
  it('a wall in the open sea settles against it', () => {
    const places = [[-460, 0], [-460, 200], [-460, -200], [-460, 500], [0, 560], [0, -560]] as const
    const lines = places.map(() => [] as number[])
    struck(() => -60, (w) => places.forEach(([x, z], j) => { const i = w.indexOf(x, z); lines[j]!.push(w.floor[i]! + w.depth[i]!) }), (w) => w.block(0, 0, 800, 1000, 0, 200))
    expect(mean(lines.map((l) => turns(l, 1)))).toBeLessThan(2.5)
    expect(Math.max(...lines[0]!)).toBeGreaterThan(18)
  })
  it('a beach runs as far up it as its force takes it: what it loses by breaking is its ringing and not its flood', () => {
    const wide = size / n
    let most = 0
    struck((x) => (x < 0 ? Math.max(-60, x * 0.05) : x * 0.05), (w) => {
      let land = 0
      for (let x = 31; x < 2800; x += wide) land += w.depth[w.indexOf(x, 0)]! * wide
      most = Math.max(most, land)
    })
    // How much water stands on the land for each metre of shore: 6326 m² with nothing lost at all, 6026 as it is, and 5074 with a loss for long waves too, when a tsunami flooded 40% less of a
    // great island. How far up it came tells them not apart: that goes by whole cells of 62 m, and by a centimetre of water in the last.
    expect(most).toBeGreaterThan(5700)
  })
})

describe('whatever a wave or a flood strikes, it does not bounce there', () => {
  const coast = (x: number) => (x < 0 ? -20 : 2)
  /** `quick` is the most that is let move quicker than in 10 s, in metres: between what moves with the loss where water breaks and without it, which the comments give. */
  const places = [
    { name: 'a wall at the shore', ground: coast, at: -60, wide: 100, quick: 0.5 }, // 0.41 and 0.61
    { name: 'the houses of a city on dry land', ground: coast, at: 200, wide: 100, quick: 0.125 }, // 0.11 and 0.14
    { name: 'a hillside on dry land', ground: (x: number) => (x < 300 ? coast(x) : 80), at: 300, wide: 0, quick: 0.2 }, // 0.12 and 0.40
  ]
  it.each(places)('$name', ({ ground, at, wide, quick }) => {
    const [side, apart] = [2000, 200]
    const flow = shallowWater(side, n, 0, ground)
    flow.metre = 1
    flow.film = filmOf(side, 1)
    flow.advance(1 / 30)
    if (wide) for (let k = -3; k <= 3; k++) flow.block(at, k * apart, wide, wide, 0, 200)
    flow.wave('left', 8, side / 2)
    const off = wide / 2 + (1.5 * side) / n
    const round = wide ? [[-1, 0], [1, 0], [0, 1], [0, -1], [-1, 0.6]] as const : [[-1, 0]] as const
    const seen = [-2, -1, 0, 1, 2].flatMap((k) => round.map(([x, z]) => flow.indexOf(at + x * off, k * apart + z * off)))
    const lines = seen.map(() => [] as number[])
    for (let k = 0; k < 110 * 30; k++) {
      flow.advance(1 / 30)
      if (k % 15 === 0) seen.forEach((i, j) => lines[j]!.push(flow.floor[i]! + flow.depth[i]!))
    }
    const moves = lines.map((l) => Math.sqrt(mean(Array.from({ length: 140 }, (_v, k) => (l[60 + k]! - mean(l.slice(50 + k, 70 + k))) ** 2))))
    expect(mean(moves)).toBeLessThan(quick)
    expect(Math.max(...lines.flat())).toBeGreaterThan(8)
  })
})

describe('the edge of the water as it is drawn', () => {
  it('sinks with the water that runs off, and never stands over it by more than a wet film', () => {
    const { stage, run, scene } = labStage()
    scene.userData.metre = 1
    const ground = (x: number) => (x < 0 ? -60 : Math.min(40, -60 + x * 0.1))
    const sea = water(stage, { size, cells: n, level: 0, ground })
    sea.wave('left', 12, 900)
    const [place, deep] = [sea.mesh.geometry.attributes.position, sea.mesh.geometry.attributes.deepness]
    let [over, wetted] = [0, 0]
    for (let t = 0; t < 260; t += 0.5) {
      run(0.5, 1 / 10)
      for (let i = 0; i < place.count; i++) {
        const land = ground(place.getX(i))
        if (land <= 0.5) continue
        if (deep.getX(i) > 1) wetted++
        // Where it is no more than a wet film: deeper water may have the heap of its front on it.
        if (deep.getX(i) < 0.4) over = Math.max(over, place.getY(i) - land)
      }
    }
    expect(wetted).toBeGreaterThan(0)
    expect(over).toBeLessThan(0.5)
  })
})

describe('the heap at the front of a wave', () => {
  it('is as high as the wave allows, and not as the sea under it is deep', () => {
    const side = 16
    const rest = new Float32Array(side * side).fill(100)
    const runs = new Float32Array(side * side * 2).map((_v, i) => (i % 2 ? 0 : 30))
    const tops = new Float32Array(side * side)
    const shallow = rest.map((_d, i) => (i % side < 8 ? 12 : 0))
    for (const under of [rest, shallow]) {
      tops.fill(0)
      churn({ n: side, cell: 60, film: 0.4, gravity: 9.8, rest: under, depth: under.map((d, i) => d + (i % side < 8 ? 10 : 0)), runs, tops, foam: new Float32Array(side * side) })
      expect(Math.max(...tops)).toBeLessThanOrEqual(0.45 * 10 + 1e-6)
    }
  })
})
