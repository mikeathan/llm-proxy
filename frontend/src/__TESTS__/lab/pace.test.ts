import { describe, expect, it } from 'vitest'
import { paceOf } from '../../lab/pace'

/** The ratios a stage goes through when a picture takes `ms(ratio)`. */
const through = (ms: (ratio: number) => number, start = 2) => {
  const pace = paceOf(start)
  const seen = [start]
  let ratio = start
  for (let i = 0; i < 800; i++) {
    const next = pace(ms(ratio))
    if (next !== ratio) seen.push(next)
    ratio = next
  }
  return seen
}

describe('the pixels a stage draws', () => {
  it('stay as they are when it keeps up', () => { expect(through(() => 17)).toEqual([2]) })
  it('go down until it keeps up, with one try at more once it does', () => {
    expect(through((ratio) => (ratio > 1.2 ? 33.3 : 16.7))).toEqual([2, 1.5, 1.125, 1.5, 1.125])
  })
  it('are given back when what was slow is over, and are not lowered by one picture that hung', () => {
    let n = 0
    expect(through(() => (++n < 60 ? 40 : 16.7))).toEqual([2, 1.5, 2])
    n = 0
    expect(through(() => (++n % 40 === 5 ? 390 : 16.7))).toEqual([2])
  })
  it('are given back when they were not what was slow', () => {
    const seen = through(() => 33.3)
    expect(Math.min(...seen)).toBe(0.5)
    expect(seen[seen.length - 1]).toBe(2)
  })
  it('stay few on a computer that is slow even so, but faster for it', () => { expect(through((ratio) => 30 + 40 * ratio).slice(-1)).toEqual([0.5]) })
  it('go down on a very slow computer too, and within seconds', () => {
    expect(through((ratio) => 200 + 700 * ratio, 1).slice(-1)).toEqual([0.5])
    const pace = paceOf(2)
    let waited = 0
    while (pace(150) === 2 && waited < 60_000) waited += 150
    expect(waited).toBeLessThan(4000)
  })
  it('do not take a page that was away now and then for a slow one', () => { let n = 0; expect(through(() => (++n % 3 ? 16.7 : 900))).toEqual([2]) })
  it('do not count the time a page was away', () => { expect(through(() => 5000)).toEqual([2]) })
  it('are tried again and again after a slow spell, ever more seldom where it does not work', () => {
    const pace = paceOf(2)
    let ratio = 2
    const rises: number[] = []
    for (let i = 0; i < 20_000; i++) {
      const next = pace(ratio > 1.2 ? 33.3 : 16.7)
      if (next > ratio) rises.push(i)
      ratio = next
    }
    expect(rises.length).toBeGreaterThan(2)
    expect(rises.length).toBeLessThan(9)
    const waits = rises.slice(1).map((at, i) => at - rises[i]!)
    expect(waits[1]!).toBeGreaterThan(waits[0]!)
  })
  describe('at the fewest', () => {
    /** A picture that costs so much for each pixel ratio, and never less than a screen of 30 shows one. */
    const run = (pace: ReturnType<typeof paceOf>, ratio: number, per: number, pictures = 2000) => {
      for (let i = 0; i < pictures; i++) ratio = pace(Math.max(16.7, per * ratio))
      return ratio
    }
    it('are given back once what was slow is over, and lowered again in a second slow spell', () => {
      const pace = paceOf(2)
      expect(run(pace, 2, 70, 600)).toBe(0.5)
      expect(run(pace, 0.5, 4, 20_000)).toBe(2)
      expect(run(pace, 2, 70, 600)).toBe(0.5)
    })
    it('stay few when the load grows heavier there', () => {
      const pace = paceOf(2)
      expect(run(pace, 2, 70, 600)).toBe(0.5)
      expect(run(pace, 0.5, 600)).toBe(0.5)
    })
  })
})
