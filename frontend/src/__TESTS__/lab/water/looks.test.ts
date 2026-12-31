import { describe, expect, it } from 'vitest'
import source from '../../../lab/effects.ts?raw'
import { FAR_OFF, looksOf, offShore } from '../../../lab/water/looks'

describe('how far the sea is from dry land', () => {
  it('counts from the land outwards, and no farther than matters', () => {
    const n = 12
    const depth = new Float32Array(n * n).fill(5)
    for (let z = 0; z < n; z++) depth[z * n] = 0
    const out = new Float32Array(n * n)
    offShore(n, 8, 0.1, depth, out)
    expect([out[0], out[1], out[2], out[3]]).toEqual([0, 8, 16, 24])
    expect(out[n - 1]).toBe(FAR_OFF)
  })

  it('has no shore where all is sea', () => {
    const out = new Float32Array(16)
    offShore(4, 1, 0.1, new Float32Array(16).fill(1), out)
    expect([...out].every((d) => d === FAR_OFF)).toBe(true)
  })
})

describe('the face of the water', () => {
  it('moves nothing by the speed of the current times the time: neighbours would drift apart for ever, and the picture end as noise', () => {
    expect(source).not.toMatch(/vRuns\s*\*\s*time|time\s*\*\s*vRuns/)
  })
  it('takes less work on a phone', () => {
    const trains = (glsl: string) => Number(/i < (\d+); i\+\+/.exec(glsl)![1])
    expect(trains(looksOf(true))).toBeLessThan(trains(looksOf(false)))
  })
  it('looks nothing up plainly where only some places come to it', () => {
    for (const name of ['surfAt', 'laceThreads']) expect(looksOf(false).split(`float ${name}(`)[1]!.split('\n}')[0]).not.toContain('texture2D')
  })
})
